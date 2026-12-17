package main

import (
	"encoding/json"
	"fmt"
	"os"
	"time"
)

// SensorConfig — опис одного датчика у файлі конфігурації.
type SensorConfig struct {
	ID          string  `json:"id"`
	Type        string  `json:"type"`
	Unit        string  `json:"unit"`
	IntervalMS  int     `json:"interval_ms"`
	Lat         float64 `json:"lat"`
	Lon         float64 `json:"lon"`
	Base        float64 `json:"base"` // стартове значення
	Step        float64 `json:"step"` // максимальна зміна за один крок
	Min         float64 `json:"min"`  // нормальний діапазон
	Max         float64 `json:"max"`
	AnomalyRate float64 `json:"anomaly_rate"` // ймовірність викиду за межі діапазону
}

// Config — уся конфігурація емулятора.
type Config struct {
	IngestURL   string         `json:"-"` // з INGEST_URL (не зберігаємо у файлі)
	APIKey      string         `json:"-"` // з API_KEY (секрет, не в репозиторії)
	DurationStr string         `json:"duration"`
	MaxInFlight int            `json:"max_in_flight"`
	Sensors     []SensorConfig `json:"sensors"`
	Cameras     []CameraConfig `json:"cameras"`
	Duration    time.Duration  `json:"-"`
}

var allowedTypes = map[string]bool{"temperature": true, "humidity": true, "illuminance": true}

func loadConfig() (*Config, error) {
	path := getenv("CONFIG_PATH", "sensors.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}
	var cfg Config
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}

	cfg.IngestURL = os.Getenv("INGEST_URL")
	cfg.APIKey = os.Getenv("API_KEY")
	if cfg.IngestURL == "" || cfg.APIKey == "" {
		return nil, fmt.Errorf("INGEST_URL and API_KEY must be set")
	}

	// DURATION зі змінної середовища має пріоритет над файлом
	cfg.DurationStr = getenv("DURATION", cfg.DurationStr)
	if cfg.DurationStr == "" {
		cfg.DurationStr = "5m"
	}
	cfg.Duration, err = time.ParseDuration(cfg.DurationStr)
	if err != nil || cfg.Duration <= 0 || cfg.Duration > 10*time.Minute {
		return nil, fmt.Errorf("duration must be in (0, 10m], got %q", cfg.DurationStr)
	}
	if cfg.MaxInFlight <= 0 {
		cfg.MaxInFlight = 20
	}

	if len(cfg.Sensors) == 0 {
		return nil, fmt.Errorf("no sensors in config")
	}
	for _, s := range cfg.Sensors {
		if s.ID == "" || s.Unit == "" {
			return nil, fmt.Errorf("sensor must have id and unit")
		}
		if !allowedTypes[s.Type] {
			return nil, fmt.Errorf("sensor %s: unknown type %q", s.ID, s.Type)
		}
		// обмеження з умови: від 20 до 100 мс між надсиланнями
		if s.IntervalMS < 20 || s.IntervalMS > 100 {
			return nil, fmt.Errorf("sensor %s: interval_ms must be 20..100, got %d", s.ID, s.IntervalMS)
		}
	}
	for i := range cfg.Cameras {
		c := &cfg.Cameras[i]
		if c.ID == "" {
			return nil, fmt.Errorf("camera must have id")
		}
		if c.IntervalS < 10 || c.IntervalS > 30 {
			return nil, fmt.Errorf("camera %s: interval_s must be 10..30, got %d", c.ID, c.IntervalS)
		}
		if c.Width == 0 {
			c.Width, c.Height = 640, 480
		}
		if c.Width < 16 || c.Height < 16 || c.Width > 1920 || c.Height > 1080 {
			return nil, fmt.Errorf("camera %s: size must be from 16x16 to 1920x1080", c.ID)
		}
	}
	return &cfg, nil
}

func getenv(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
