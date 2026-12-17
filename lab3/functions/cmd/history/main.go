package main

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"strconv"
	"time"

	"github.com/aws/aws-lambda-go/events"
	"github.com/aws/aws-lambda-go/lambda"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/kpshonyak/cloud_labs/lab3/functions/internal/blob"
	"github.com/kpshonyak/cloud_labs/lab3/functions/internal/db"
	"github.com/kpshonyak/cloud_labs/lab3/functions/internal/raw"
)

const (
	defaultLimit  = 100
	maxLimit      = 1000
	defaultPeriod = time.Hour
)

var (
	pool    *pgxpool.Pool
	poolErr error
	apiKey  = []byte(os.Getenv("API_KEY"))

	ddb      *dynamodb.Client
	rawTable = os.Getenv("DYNAMODB_TABLE")
	images   *blob.Store
)

func init() {
	pool, poolErr = db.Connect(context.Background())
	if rawTable != "" {
		if cfg, err := config.LoadDefaultConfig(context.Background()); err == nil {
			ddb = dynamodb.NewFromConfig(cfg)
		}
	}
	if bucket := os.Getenv("IMAGES_BUCKET"); bucket != "" {
		images, _ = blob.New(context.Background(), bucket)
	}
}

type historyQuery struct {
	from, to time.Time
	limit    int
}

func parseQuery(q map[string]string, now time.Time) (historyQuery, error) {
	hq := historyQuery{to: now, limit: defaultLimit}

	if v := q["to"]; v != "" {
		t, err := time.Parse(time.RFC3339Nano, v)
		if err != nil {
			return hq, fmt.Errorf("to must be ISO 8601, e.g. 2026-12-17T15:00:00Z")
		}
		hq.to = t
	}
	hq.from = hq.to.Add(-defaultPeriod)
	if v := q["from"]; v != "" {
		t, err := time.Parse(time.RFC3339Nano, v)
		if err != nil {
			return hq, fmt.Errorf("from must be ISO 8601, e.g. 2026-12-17T14:00:00Z")
		}
		hq.from = t
	}
	if !hq.from.Before(hq.to) {
		return hq, fmt.Errorf("from must be earlier than to")
	}

	if v := q["limit"]; v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > maxLimit {
			return hq, fmt.Errorf("limit must be an integer from 1 to %d", maxLimit)
		}
		hq.limit = n
	}

	hq.from, hq.to = hq.from.UTC(), hq.to.UTC()
	return hq, nil
}

func handler(ctx context.Context, req events.APIGatewayV2HTTPRequest) (events.APIGatewayV2HTTPResponse, error) {
	got := []byte(req.Headers["x-api-key"])
	if len(apiKey) == 0 || subtle.ConstantTimeCompare(got, apiKey) != 1 {
		return reply(http.StatusUnauthorized, map[string]string{"error": "missing or invalid x-api-key"}), nil
	}

	if poolErr != nil {
		log.Printf("db: %v", poolErr)
		return reply(http.StatusInternalServerError, map[string]string{"error": "database unavailable"}), nil
	}

	if req.RouteKey == "GET /sensors" {
		stats, err := db.Sensors(ctx, pool)
		if err != nil {
			log.Printf("sensors query failed: %v", err)
			return reply(http.StatusInternalServerError, map[string]string{"error": "database error"}), nil
		}
		return reply(http.StatusOK, stats), nil
	}

	sensorID := req.PathParameters["sensor_id"]
	if sensorID == "" || len(sensorID) > 64 {
		return reply(http.StatusBadRequest, map[string]string{"error": "invalid sensor_id"}), nil
	}

	hq, err := parseQuery(req.QueryStringParameters, time.Now())
	if err != nil {
		return reply(http.StatusBadRequest, map[string]string{"error": err.Error()}), nil
	}

	source := req.QueryStringParameters["source"]
	if source == "" {
		source = "rds"
	}

	started := time.Now()
	var result any
	var count int
	switch source {
	case "rds":
		isCamera, err := db.IsCamera(ctx, pool, sensorID)
		if err != nil {
			log.Printf("camera check failed: %v", err)
			return reply(http.StatusInternalServerError, map[string]string{"error": "database error"}), nil
		}
		if isCamera {
			snaps, err := cameraHistory(ctx, sensorID, hq)
			if err != nil {
				log.Printf("camera history failed: %v", err)
				return reply(http.StatusInternalServerError, map[string]string{"error": "database error"}), nil
			}
			result, count = snaps, len(snaps)
			break
		}
		rows, err := db.History(ctx, pool, sensorID, hq.from, hq.to, hq.limit)
		if err != nil {
			log.Printf("history query failed: %v", err)
			return reply(http.StatusInternalServerError, map[string]string{"error": "database error"}), nil
		}
		result, count = rows, len(rows)
	case "dynamodb":
		if ddb == nil {
			return reply(http.StatusBadRequest, map[string]string{"error": "dynamodb source is not configured"}), nil
		}
		rows, err := raw.History(ctx, ddb, rawTable, sensorID, hq.from, hq.to, hq.limit)
		if err != nil {
			log.Printf("dynamodb query failed: %v", err)
			return reply(http.StatusInternalServerError, map[string]string{"error": "database error"}), nil
		}
		result, count = rows, len(rows)
	default:
		return reply(http.StatusBadRequest, map[string]string{"error": "source must be rds or dynamodb"}), nil
	}

	log.Printf("history source=%s sensor=%s from=%s to=%s limit=%d rows=%d query_ms=%d",
		source, sensorID, hq.from.Format(time.RFC3339), hq.to.Format(time.RFC3339), hq.limit, count,
		time.Since(started).Milliseconds())

	return reply(http.StatusOK, result), nil
}

func cameraHistory(ctx context.Context, sensorID string, hq historyQuery) ([]db.Snapshot, error) {
	snaps, err := db.Snapshots(ctx, pool, sensorID, hq.from, hq.to, hq.limit)
	if err != nil {
		return nil, err
	}
	if images == nil {
		return snaps, nil
	}
	for i := range snaps {
		url, expires, err := images.DownloadURL(ctx, snaps[i].ObjectKey)
		if err != nil {
			return nil, err
		}
		snaps[i].ImageURL, snaps[i].URLExpires = url, expires
	}
	return snaps, nil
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
