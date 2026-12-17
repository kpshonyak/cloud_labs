package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"sync"

	"github.com/aws/aws-lambda-go/events"
	"github.com/aws/aws-lambda-go/lambda"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/kpshonyak/cloud_labs/lab3/functions/internal/db"
	"github.com/kpshonyak/cloud_labs/lab3/functions/internal/measurement"
	"github.com/kpshonyak/cloud_labs/lab3/functions/internal/processing"
)

var (
	pool     *pgxpool.Pool
	schemaMu sync.Mutex
	schemaOK bool
)

func init() {
	var err error
	pool, err = db.Connect(context.Background())
	if err != nil {
		log.Fatalf("db: %v", err)
	}
}

func ensureSchema(ctx context.Context) error {
	schemaMu.Lock()
	defer schemaMu.Unlock()
	if schemaOK {
		return nil
	}
	info, err := db.EnsureSchema(ctx, pool)
	if err != nil {
		return err
	}
	log.Printf("schema ready: %s", info)
	schemaOK = true
	return nil
}

func handler(ctx context.Context, ev events.SQSEvent) (events.SQSEventResponse, error) {
	if err := ensureSchema(ctx); err != nil {
		return events.SQSEventResponse{}, fmt.Errorf("schema: %w", err)
	}

	var resp events.SQSEventResponse
	var inserted, duplicates, anomalies int

	for _, rec := range ev.Records {
		ok, anomaly, err := handleOne(ctx, rec)
		switch {
		case err != nil:
			log.Printf("FAILED message_id=%s receive_count=%s: %v",
				rec.MessageId, rec.Attributes["ApproximateReceiveCount"], err)
			resp.BatchItemFailures = append(resp.BatchItemFailures,
				events.SQSBatchItemFailure{ItemIdentifier: rec.MessageId})
		case !ok:
			duplicates++
			log.Printf("DUPLICATE message_id=%s skipped (already in DB)", rec.MessageId)
		default:
			inserted++
			if anomaly != "" {
				anomalies++
				log.Printf("ANOMALY %s", anomaly)
			}
		}
	}

	log.Printf("batch size=%d inserted=%d duplicates=%d anomalies=%d failed=%d",
		len(ev.Records), inserted, duplicates, anomalies, len(resp.BatchItemFailures))
	return resp, nil
}

func handleOne(ctx context.Context, rec events.SQSMessage) (bool, string, error) {
	m, err := measurement.Parse([]byte(rec.Body))
	if err != nil {
		return false, "", fmt.Errorf("invalid message: %w", err)
	}

	prev, err := db.PrevNormal(ctx, pool, m.SensorID, m.MeasuredAt)
	if err != nil {
		return false, "", fmt.Errorf("select previous: %w", err)
	}

	res, err := processing.Process(m, prev)
	var unsupported processing.ErrUnsupported
	if errors.As(err, &unsupported) {
		return false, "", fmt.Errorf("cannot process: %w", err)
	}
	if err != nil {
		return false, "", err
	}

	ok, err := db.Insert(ctx, pool, m, res, rec.MessageId)
	if err != nil {
		return false, "", fmt.Errorf("insert: %w", err)
	}

	anomaly := ""
	if ok && res.IsAnomaly {
		anomaly = fmt.Sprintf("sensor=%s type=%s value=%.2f%s reason=%s delta=%v",
			m.SensorID, m.SensorType, res.NormValue, res.NormUnit, res.AnomalyReason, fmtDelta(res.Delta))
	}
	return ok, anomaly, nil
}

func fmtDelta(d *float64) string {
	if d == nil {
		return "n/a"
	}
	return fmt.Sprintf("%+.2f", *d)
}

func main() {
	lambda.Start(handler)
}
