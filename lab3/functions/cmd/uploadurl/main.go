package main

import (
	"context"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/aws/aws-lambda-go/events"
	"github.com/aws/aws-lambda-go/lambda"

	"github.com/kpshonyak/cloud_labs/lab3/functions/internal/blob"
	"github.com/kpshonyak/cloud_labs/lab3/functions/internal/measurement"
	"github.com/kpshonyak/cloud_labs/lab3/functions/internal/raw"
)

var (
	store    *blob.Store
	storeErr error
	apiKey   = []byte(os.Getenv("API_KEY"))
)

var extensions = map[string]string{
	"image/jpeg": "jpg",
	"image/png":  "png",
}

func init() {
	store, storeErr = blob.New(context.Background(), os.Getenv("IMAGES_BUCKET"))
}

type request struct {
	MeasuredAt  string `json:"measured_at"`
	ContentType string `json:"content_type"`
	SizeBytes   int64  `json:"size_bytes"`
}

type response struct {
	UploadURL string            `json:"upload_url"`
	Method    string            `json:"method"`
	Headers   map[string]string `json:"headers"`
	ObjectKey string            `json:"object_key"`
	ExpiresAt time.Time         `json:"expires_at"`
}

func parse(sensorID string, body []byte) (request, string, error) {
	var r request
	if sensorID == "" || len(sensorID) > 64 {
		return r, "", fmt.Errorf("invalid sensor_id")
	}
	if err := json.Unmarshal(body, &r); err != nil {
		return r, "", fmt.Errorf("invalid JSON: %v", err)
	}
	t, err := time.Parse(time.RFC3339Nano, r.MeasuredAt)
	if err != nil {
		return r, "", fmt.Errorf("measured_at must be ISO 8601 UTC")
	}
	ext, ok := extensions[r.ContentType]
	if !ok {
		return r, "", fmt.Errorf("content_type must be image/jpeg or image/png")
	}
	if r.SizeBytes < 1 || r.SizeBytes > measurement.MaxImageBytes {
		return r, "", fmt.Errorf("size_bytes must be from 1 to %d", measurement.MaxImageBytes)
	}
	key := measurement.CameraKeyPrefix(sensorID) + raw.TimeKey(t) + "." + ext
	return r, key, nil
}

func handler(ctx context.Context, req events.APIGatewayV2HTTPRequest) (events.APIGatewayV2HTTPResponse, error) {
	got := []byte(req.Headers["x-api-key"])
	if len(apiKey) == 0 || subtle.ConstantTimeCompare(got, apiKey) != 1 {
		return reply(http.StatusUnauthorized, map[string]string{"error": "missing or invalid x-api-key"}), nil
	}
	if storeErr != nil {
		log.Printf("s3 config: %v", storeErr)
		return reply(http.StatusInternalServerError, map[string]string{"error": "storage unavailable"}), nil
	}

	body := []byte(req.Body)
	if req.IsBase64Encoded {
		if b, err := base64.StdEncoding.DecodeString(req.Body); err == nil {
			body = b
		}
	}

	sensorID := req.PathParameters["sensor_id"]
	r, key, err := parse(sensorID, body)
	if err != nil {
		return reply(http.StatusBadRequest, map[string]string{"error": err.Error()}), nil
	}

	url, expires, err := store.UploadURL(ctx, key, r.ContentType, r.SizeBytes)
	if err != nil {
		log.Printf("presign failed: %v", err)
		return reply(http.StatusInternalServerError, map[string]string{"error": "cannot create upload url"}), nil
	}
	log.Printf("upload url sensor=%s key=%s size=%d expires=%s", sensorID, key, r.SizeBytes, expires.Format(time.RFC3339))

	return reply(http.StatusOK, response{
		UploadURL: url,
		Method:    http.MethodPut,
		Headers:   map[string]string{"Content-Type": r.ContentType},
		ObjectKey: key,
		ExpiresAt: expires,
	}), nil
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
