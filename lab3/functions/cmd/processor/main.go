// Lambda-обробник: тригер — нові повідомлення в SQS (пакетами до 10).
// Для кожного повідомлення: розбір -> обробка за типом -> запис у базу.
// Невдалі повідомлення повертаються в batchItemFailures — SQS доставить
// повторно лише їх, а не весь пакет (див. docs/PROCESSING.md).
package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"sync"

	"github.com/aws/aws-lambda-go/events"
	"github.com/aws/aws-lambda-go/lambda"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/kpshonyak/cloud_labs/lab3/functions/internal/db"
	"github.com/kpshonyak/cloud_labs/lab3/functions/internal/measurement"
	"github.com/kpshonyak/cloud_labs/lab3/functions/internal/processing"
	"github.com/kpshonyak/cloud_labs/lab3/functions/internal/raw"
)

var (
	pool     *pgxpool.Pool
	schemaMu sync.Mutex
	schemaOK bool

	ddb      *dynamodb.Client
	rawTable = os.Getenv("DYNAMODB_TABLE")
)

func init() {
	var err error
	pool, err = db.Connect(context.Background())
	if err != nil {
		log.Fatalf("db: %v", err)
	}
	if rawTable != "" {
		cfg, err := config.LoadDefaultConfig(context.Background())
		if err != nil {
			log.Fatalf("aws config: %v", err)
		}
		ddb = dynamodb.NewFromConfig(cfg)
	}
}

// ensureSchema виконується при першому виклику кожного екземпляра.
// Якщо база ще недоступна — спробуємо на наступному виклику.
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
		// База недоступна — весь пакет повернеться в чергу і буде повторений.
		return events.SQSEventResponse{}, fmt.Errorf("schema: %w", err)
	}

	var resp events.SQSEventResponse
	var inserted, duplicates, anomalies int

	fail := func(rec events.SQSMessage, err error) {
		log.Printf("FAILED message_id=%s receive_count=%s: %v",
			rec.MessageId, rec.Attributes["ApproximateReceiveCount"], err)
		resp.BatchItemFailures = append(resp.BatchItemFailures,
			events.SQSBatchItemFailure{ItemIdentifier: rec.MessageId})
	}

	parsed := make(map[string]measurement.Measurement, len(ev.Records))
	records := make([]raw.Record, 0, len(ev.Records))
	for _, rec := range ev.Records {
		m, err := measurement.Parse([]byte(rec.Body))
		if err != nil {
			fail(rec, fmt.Errorf("invalid message: %w", err))
			continue
		}
		parsed[rec.MessageId] = m
		records = append(records, raw.Record{MessageID: rec.MessageId, Body: rec.Body, M: m})
	}

	rawFailed := map[string]error{}
	rawWritten := 0
	if ddb != nil {
		var err error
		rawFailed, err = raw.WriteBatch(ctx, ddb, rawTable, records)
		if err != nil {
			return events.SQSEventResponse{}, fmt.Errorf("raw store: %w", err)
		}
		rawWritten = len(records) - len(rawFailed)
	}

	for _, rec := range ev.Records {
		m, ok := parsed[rec.MessageId]
		if !ok {
			continue
		}
		if err := rawFailed[rec.MessageId]; err != nil {
			fail(rec, err)
			continue
		}
		ok, anomaly, err := handleOne(ctx, rec, m)
		switch {
		case err != nil:
			fail(rec, err)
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

	log.Printf("batch size=%d inserted=%d duplicates=%d anomalies=%d failed=%d raw=%d",
		len(ev.Records), inserted, duplicates, anomalies, len(resp.BatchItemFailures), rawWritten)
	return resp, nil
}

// handleOne повертає: чи вставлено рядок, опис аномалії (або ""), помилку.
func handleOne(ctx context.Context, rec events.SQSMessage, m measurement.Measurement) (bool, string, error) {
	if m.SensorType == "camera" {
		ok, err := db.InsertSnapshot(ctx, pool, m, rec.MessageId)
		if err != nil {
			return false, "", fmt.Errorf("insert snapshot: %w", err)
		}
		if ok {
			log.Printf("SNAPSHOT sensor=%s key=%s size=%d", m.SensorID, m.ObjectKey, int64(m.Value))
		}
		return ok, "", nil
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
