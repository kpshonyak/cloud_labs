package main

import (
	"context"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"

	"github.com/aws/aws-lambda-go/events"
	"github.com/aws/aws-lambda-go/lambda"
	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/sqs"
	"github.com/aws/aws-sdk-go-v2/service/sqs/types"

	"github.com/kpshonyak/cloud_labs/lab3/functions/internal/blob"
	"github.com/kpshonyak/cloud_labs/lab3/functions/internal/measurement"
)

const maxBodyBytes = 4096

var (
	sqsClient *sqs.Client
	queueURL  = os.Getenv("QUEUE_URL")
	apiKey    = []byte(os.Getenv("API_KEY"))
	images    *blob.Store
)

func init() {
	cfg, err := config.LoadDefaultConfig(context.Background())
	if err != nil {
		log.Fatalf("aws config: %v", err)
	}
	sqsClient = sqs.NewFromConfig(cfg)
	if bucket := os.Getenv("IMAGES_BUCKET"); bucket != "" {
		if images, err = blob.New(context.Background(), bucket); err != nil {
			log.Fatalf("s3 config: %v", err)
		}
	}
}

func handler(ctx context.Context, req events.APIGatewayV2HTTPRequest) (events.APIGatewayV2HTTPResponse, error) {
	got := []byte(req.Headers["x-api-key"])
	if len(apiKey) == 0 || subtle.ConstantTimeCompare(got, apiKey) != 1 {
		return reply(http.StatusUnauthorized, map[string]string{"error": "missing or invalid x-api-key"}), nil
	}

	body := []byte(req.Body)
	if req.IsBase64Encoded {
		decoded, err := base64.StdEncoding.DecodeString(req.Body)
		if err != nil {
			return reply(http.StatusBadRequest, map[string]string{"error": "invalid body encoding"}), nil
		}
		body = decoded
	}
	if len(body) > maxBodyBytes {
		return reply(http.StatusBadRequest, map[string]string{"error": "body too large"}), nil
	}

	m, err := measurement.Parse(body)
	if err != nil {
		return reply(http.StatusBadRequest, map[string]string{"error": err.Error()}), nil
	}

	if m.SensorType == "camera" {
		if resp, ok := checkImage(ctx, m); !ok {
			return resp, nil
		}
	}

	msg, _ := json.Marshal(m)
	out, err := sqsClient.SendMessage(ctx, &sqs.SendMessageInput{
		QueueUrl:    aws.String(queueURL),
		MessageBody: aws.String(string(msg)),
		MessageAttributes: map[string]types.MessageAttributeValue{
			"sensor_type": {DataType: aws.String("String"), StringValue: aws.String(m.SensorType)},
		},
	})
	if err != nil {
		log.Printf("sqs send failed: %v", err)
		return reply(http.StatusInternalServerError, map[string]string{"error": "queue unavailable"}), nil
	}

	return reply(http.StatusAccepted, map[string]string{"message_id": aws.ToString(out.MessageId)}), nil
}

func checkImage(ctx context.Context, m measurement.Measurement) (events.APIGatewayV2HTTPResponse, bool) {
	if images == nil {
		return reply(http.StatusBadRequest, map[string]string{"error": "camera messages are not enabled"}), false
	}
	size, err := images.Size(ctx, m.ObjectKey)
	if errors.Is(err, blob.ErrNotFound) {
		return reply(http.StatusBadRequest, map[string]string{"error": "object_key not found: upload the image before sending the message"}), false
	}
	if err != nil {
		log.Printf("s3 head failed: %v", err)
		return reply(http.StatusInternalServerError, map[string]string{"error": "storage unavailable"}), false
	}
	if size != int64(m.Value) {
		return reply(http.StatusBadRequest, map[string]string{"error": fmt.Sprintf("value %d does not match the uploaded image size %d", int64(m.Value), size)}), false
	}
	return events.APIGatewayV2HTTPResponse{}, true
}

func reply(status int, payload any) events.APIGatewayV2HTTPResponse {
	b, _ := json.Marshal(payload)
	return events.APIGatewayV2HTTPResponse{
		StatusCode: status,
		Headers:    map[string]string{"Content-Type": "application/json"},
		Body:       string(b),
	}
}

func main() {
	lambda.Start(handler)
}
