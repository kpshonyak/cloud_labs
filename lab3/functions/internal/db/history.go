package db

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

type Location struct {
	Lat float64 `json:"lat"`
	Lon float64 `json:"lon"`
}

type Row struct {
	SensorID      string    `json:"sensor_id"`
	SensorType    string    `json:"sensor_type"`
	Value         float64   `json:"value"`
	Unit          string    `json:"unit"`
	NormValue     float64   `json:"norm_value"`
	NormUnit      string    `json:"norm_unit"`
	Delta         *float64  `json:"delta"`
	IsAnomaly     bool      `json:"is_anomaly"`
	AnomalyReason *string   `json:"anomaly_reason"`
	Location      Location  `json:"location"`
	MeasuredAt    time.Time `json:"measured_at"`
	ProcessedAt   time.Time `json:"processed_at"`
}

type SensorStat struct {
	SensorID   string    `json:"sensor_id"`
	SensorType string    `json:"sensor_type"`
	Count      int64     `json:"count"`
	Anomalies  int64     `json:"anomalies"`
	First      time.Time `json:"first_measured_at"`
	Last       time.Time `json:"last_measured_at"`
}

const historySQL = `
SELECT sensor_id, sensor_type, value, unit, norm_value, norm_unit, delta,
       is_anomaly, anomaly_reason, lat, lon, measured_at, processed_at
FROM measurements
WHERE sensor_id = $1 AND measured_at >= $2 AND measured_at < $3
ORDER BY measured_at DESC
LIMIT $4`

func History(ctx context.Context, pool *pgxpool.Pool, sensorID string, from, to time.Time, limit int) ([]Row, error) {
	rows, err := pool.Query(ctx, historySQL, sensorID, from, to, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]Row, 0, limit)
	for rows.Next() {
		var r Row
		if err := rows.Scan(&r.SensorID, &r.SensorType, &r.Value, &r.Unit, &r.NormValue, &r.NormUnit,
			&r.Delta, &r.IsAnomaly, &r.AnomalyReason, &r.Location.Lat, &r.Location.Lon,
			&r.MeasuredAt, &r.ProcessedAt); err != nil {
			return nil, err
		}
		r.MeasuredAt = r.MeasuredAt.UTC()
		r.ProcessedAt = r.ProcessedAt.UTC()
		out = append(out, r)
	}
	return out, rows.Err()
}

func Sensors(ctx context.Context, pool *pgxpool.Pool) ([]SensorStat, error) {
	rows, err := pool.Query(ctx, `
		SELECT sensor_id, sensor_type, count(*), count(*) FILTER (WHERE is_anomaly),
		       min(measured_at), max(measured_at)
		FROM measurements
		GROUP BY sensor_id, sensor_type
		ORDER BY sensor_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]SensorStat, 0)
	for rows.Next() {
		var s SensorStat
		if err := rows.Scan(&s.SensorID, &s.SensorType, &s.Count, &s.Anomalies, &s.First, &s.Last); err != nil {
			return nil, err
		}
		s.First, s.Last = s.First.UTC(), s.Last.UTC()
		out = append(out, s)
	}
	return out, rows.Err()
}
