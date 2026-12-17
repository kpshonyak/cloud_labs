package db

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/kpshonyak/cloud_labs/lab3/functions/internal/measurement"
)

type Snapshot struct {
	SensorID    string    `json:"sensor_id"`
	SensorType  string    `json:"sensor_type"`
	ObjectKey   string    `json:"object_key"`
	SizeBytes   int64     `json:"size_bytes"`
	Location    Location  `json:"location"`
	MeasuredAt  time.Time `json:"measured_at"`
	ProcessedAt time.Time `json:"processed_at"`
	ImageURL    string    `json:"image_url,omitempty"`
	URLExpires  time.Time `json:"image_url_expires_at,omitzero"`
}

func InsertSnapshot(ctx context.Context, pool *pgxpool.Pool, m measurement.Measurement, messageID string) (bool, error) {
	tag, err := pool.Exec(ctx, `
		INSERT INTO camera_snapshots (sensor_id, object_key, size_bytes, lat, lon, measured_at, message_id)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		ON CONFLICT (sensor_id, measured_at) DO NOTHING`,
		m.SensorID, m.ObjectKey, int64(m.Value), m.Location.Lat, m.Location.Lon, m.MeasuredAt, messageID)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() == 1, nil
}

func IsCamera(ctx context.Context, pool *pgxpool.Pool, sensorID string) (bool, error) {
	var ok bool
	err := pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM camera_snapshots WHERE sensor_id = $1)`, sensorID).Scan(&ok)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "42P01" {
		return false, nil
	}
	return ok, err
}

func Snapshots(ctx context.Context, pool *pgxpool.Pool, sensorID string, from, to time.Time, limit int) ([]Snapshot, error) {
	rows, err := pool.Query(ctx, `
		SELECT sensor_id, object_key, size_bytes, lat, lon, measured_at, processed_at
		FROM camera_snapshots
		WHERE sensor_id = $1 AND measured_at >= $2 AND measured_at < $3
		ORDER BY measured_at DESC
		LIMIT $4`, sensorID, from, to, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]Snapshot, 0, limit)
	for rows.Next() {
		s := Snapshot{SensorType: "camera"}
		if err := rows.Scan(&s.SensorID, &s.ObjectKey, &s.SizeBytes, &s.Location.Lat, &s.Location.Lon,
			&s.MeasuredAt, &s.ProcessedAt); err != nil {
			return nil, err
		}
		s.MeasuredAt, s.ProcessedAt = s.MeasuredAt.UTC(), s.ProcessedAt.UTC()
		out = append(out, s)
	}
	return out, rows.Err()
}
