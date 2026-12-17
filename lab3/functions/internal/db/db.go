// Package db — підключення до PostgreSQL і запити, спільні для функцій.
package db

import (
	"context"
	_ "embed"
	"fmt"
	"os"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/kpshonyak/cloud_labs/lab3/functions/internal/measurement"
	"github.com/kpshonyak/cloud_labs/lab3/functions/internal/processing"
)

//go:embed schema.sql
var schemaSQL string

func Connect(ctx context.Context) (*pgxpool.Pool, error) {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		return nil, fmt.Errorf("DATABASE_URL is not set")
	}
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		return nil, fmt.Errorf("parse DATABASE_URL: %w", err)
	}
	cfg.MaxConns = 1
	cfg.MinConns = 0
	cfg.MaxConnIdleTime = 5 * time.Minute
	cfg.ConnConfig.ConnectTimeout = 5 * time.Second
	return pgxpool.NewWithConfig(ctx, cfg)
}

func EnsureSchema(ctx context.Context, pool *pgxpool.Pool) (string, error) {
	conn, err := pool.Acquire(ctx)
	if err != nil {
		return "", err
	}
	defer conn.Release()

	if _, err := conn.Exec(ctx, "SELECT pg_advisory_lock(3003)"); err != nil {
		return "", fmt.Errorf("advisory lock: %w", err)
	}
	defer conn.Exec(context.Background(), "SELECT pg_advisory_unlock(3003)")

	if _, err := conn.Exec(ctx, schemaSQL); err != nil {
		return "", fmt.Errorf("create table: %w", err)
	}

	var dbName, user, searchPath string
	var table *string
	err = conn.QueryRow(ctx, `SELECT current_database(), current_user,
		current_setting('search_path'), to_regclass('measurements')::text`).
		Scan(&dbName, &user, &searchPath, &table)
	if err != nil {
		return "", fmt.Errorf("check table: %w", err)
	}
	info := fmt.Sprintf("db=%s user=%s search_path=%q table=%v", dbName, user, searchPath, deref(table))
	if table == nil {
		return info, fmt.Errorf("table measurements is not visible after CREATE (%s)", info)
	}
	return info, nil
}

func deref(s *string) string {
	if s == nil {
		return "<nil>"
	}
	return *s
}

func PrevNormal(ctx context.Context, pool *pgxpool.Pool, sensorID string, at time.Time) (*float64, error) {
	var v float64
	err := pool.QueryRow(ctx, `
		SELECT norm_value FROM measurements
		WHERE sensor_id = $1 AND measured_at < $2 AND NOT is_anomaly
		ORDER BY measured_at DESC
		LIMIT 1`, sensorID, at).Scan(&v)
	if err == pgx.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &v, nil
}

func Insert(ctx context.Context, pool *pgxpool.Pool, m measurement.Measurement, r processing.Result, messageID string) (bool, error) {
	var reason *string
	if r.AnomalyReason != "" {
		reason = &r.AnomalyReason
	}
	tag, err := pool.Exec(ctx, `
		INSERT INTO measurements
			(sensor_id, sensor_type, value, unit, norm_value, norm_unit, delta,
			 is_anomaly, anomaly_reason, lat, lon, measured_at, message_id)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)
		ON CONFLICT (sensor_id, measured_at) DO NOTHING`,
		m.SensorID, m.SensorType, m.Value, m.Unit, r.NormValue, r.NormUnit, r.Delta,
		r.IsAnomaly, reason, m.Location.Lat, m.Location.Lon, m.MeasuredAt, messageID)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() == 1, nil
}
