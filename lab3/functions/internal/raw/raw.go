package raw

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb/types"

	"github.com/kpshonyak/cloud_labs/lab3/functions/internal/measurement"
)

const (
	timeLayout = "2006-01-02T15:04:05.000Z"
	ttl        = 30 * 24 * time.Hour
	maxRetries = 3
)

func TimeKey(t time.Time) string {
	return t.UTC().Format(timeLayout)
}

type Record struct {
	MessageID string
	Body      string
	M         measurement.Measurement
}

func item(r Record, now time.Time) map[string]types.AttributeValue {
	it := baseItem(r, now)
	if r.M.ObjectKey != "" {
		it["object_key"] = &types.AttributeValueMemberS{Value: r.M.ObjectKey}
	}
	return it
}

func baseItem(r Record, now time.Time) map[string]types.AttributeValue {
	num := func(f float64) types.AttributeValue {
		return &types.AttributeValueMemberN{Value: strconv.FormatFloat(f, 'f', -1, 64)}
	}
	str := func(s string) types.AttributeValue {
		return &types.AttributeValueMemberS{Value: s}
	}
	return map[string]types.AttributeValue{
		"sensor_id":   str(r.M.SensorID),
		"measured_at": str(TimeKey(r.M.MeasuredAt)),
		"sensor_type": str(r.M.SensorType),
		"value":       num(r.M.Value),
		"unit":        str(r.M.Unit),
		"lat":         num(r.M.Location.Lat),
		"lon":         num(r.M.Location.Lon),
		"payload":     str(r.Body),
		"message_id":  str(r.MessageID),
		"received_at": str(TimeKey(now)),
		"expires_at":  &types.AttributeValueMemberN{Value: strconv.FormatInt(now.Add(ttl).Unix(), 10)},
	}
}

func WriteBatch(ctx context.Context, client *dynamodb.Client, table string, records []Record) (map[string]error, error) {
	failed := map[string]error{}
	if len(records) == 0 {
		return failed, nil
	}

	now := time.Now()
	seen := map[string]bool{}
	pending := make([]types.WriteRequest, 0, len(records))
	for _, r := range records {
		if k := key(r.M.SensorID, TimeKey(r.M.MeasuredAt)); !seen[k] {
			seen[k] = true
			pending = append(pending, types.WriteRequest{PutRequest: &types.PutRequest{Item: item(r, now)}})
		}
	}

	for attempt := 0; len(pending) > 0 && attempt <= maxRetries; attempt++ {
		if attempt > 0 {
			time.Sleep(time.Duration(50<<attempt) * time.Millisecond)
		}
		var next []types.WriteRequest
		for start := 0; start < len(pending); start += 25 {
			end := min(start+25, len(pending))
			out, err := client.BatchWriteItem(ctx, &dynamodb.BatchWriteItemInput{
				RequestItems: map[string][]types.WriteRequest{table: pending[start:end]},
			})
			if err != nil {
				return nil, fmt.Errorf("batch write: %w", err)
			}
			next = append(next, out.UnprocessedItems[table]...)
		}
		pending = next
	}

	unprocessed := map[string]bool{}
	for _, wr := range pending {
		unprocessed[key(s(wr.PutRequest.Item["sensor_id"]), s(wr.PutRequest.Item["measured_at"]))] = true
	}
	for _, r := range records {
		if unprocessed[key(r.M.SensorID, TimeKey(r.M.MeasuredAt))] {
			failed[r.MessageID] = fmt.Errorf("dynamodb: item not written after %d retries", maxRetries)
		}
	}
	return failed, nil
}

func key(sensorID, measuredAt string) string {
	return sensorID + "|" + measuredAt
}

type Row struct {
	SensorID   string   `json:"sensor_id"`
	SensorType string   `json:"sensor_type"`
	Value      float64  `json:"value"`
	Unit       string   `json:"unit"`
	Location   Location `json:"location"`
	MeasuredAt string   `json:"measured_at"`
	ReceivedAt string   `json:"received_at"`
	MessageID  string   `json:"message_id"`
	ObjectKey  string   `json:"object_key,omitempty"`
}

type Location struct {
	Lat float64 `json:"lat"`
	Lon float64 `json:"lon"`
}

func History(ctx context.Context, client *dynamodb.Client, table, sensorID string, from, to time.Time, limit int) ([]Row, error) {
	out, err := client.Query(ctx, &dynamodb.QueryInput{
		TableName:              aws.String(table),
		KeyConditionExpression: aws.String("sensor_id = :id AND measured_at BETWEEN :from AND :to"),
		ExpressionAttributeValues: map[string]types.AttributeValue{
			":id":   &types.AttributeValueMemberS{Value: sensorID},
			":from": &types.AttributeValueMemberS{Value: TimeKey(from)},
			":to":   &types.AttributeValueMemberS{Value: TimeKey(to.Add(-time.Millisecond))},
		},
		ScanIndexForward: aws.Bool(false),
		Limit:            aws.Int32(int32(limit)),
	})
	if err != nil {
		return nil, err
	}

	rows := make([]Row, 0, len(out.Items))
	for _, it := range out.Items {
		rows = append(rows, Row{
			SensorID:   s(it["sensor_id"]),
			SensorType: s(it["sensor_type"]),
			Value:      n(it["value"]),
			Unit:       s(it["unit"]),
			Location:   Location{Lat: n(it["lat"]), Lon: n(it["lon"])},
			MeasuredAt: s(it["measured_at"]),
			ReceivedAt: s(it["received_at"]),
			MessageID:  s(it["message_id"]),
			ObjectKey:  s(it["object_key"]),
		})
	}
	return rows, nil
}

func s(v types.AttributeValue) string {
	if x, ok := v.(*types.AttributeValueMemberS); ok {
		return x.Value
	}
	return ""
}

func n(v types.AttributeValue) float64 {
	if x, ok := v.(*types.AttributeValueMemberN); ok {
		f, _ := strconv.ParseFloat(x.Value, 64)
		return f
	}
	return 0
}
