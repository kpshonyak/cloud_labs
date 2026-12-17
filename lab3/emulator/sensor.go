package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math/rand"
	"net/http"
	"sync"
	"sync/atomic"
	"time"
)

// Location і Measurement — рівно та схема, яку чекає приймач.
type Location struct {
	Lat float64 `json:"lat"`
	Lon float64 `json:"lon"`
}

type Measurement struct {
	SensorID   string   `json:"sensor_id"`
	SensorType string   `json:"sensor_type"`
	Value      float64  `json:"value"`
	Unit       string   `json:"unit"`
	Location   Location `json:"location"`
	MeasuredAt string   `json:"measured_at"`
}

// Sensor — один датчик зі своїм станом і лічильниками.
type Sensor struct {
	cfg   SensorConfig
	value float64
	rnd   *rand.Rand

	sent    atomic.Int64 // успішні відповіді 2xx
	errors  atomic.Int64 // мережеві помилки і не-2xx
	skipped atomic.Int64 // такти, пропущені через переповнення in-flight
}

func NewSensor(cfg SensorConfig) *Sensor {
	return &Sensor{
		cfg:   cfg,
		value: cfg.Base,
		rnd:   rand.New(rand.NewSource(time.Now().UnixNano())),
	}
}

// next генерує наступне значення: випадкове блукання в межах [min, max]
// і зрідка — аномальний викид, щоб обробник мав що позначати.
func (s *Sensor) next() float64 {
	s.value += (s.rnd.Float64()*2 - 1) * s.cfg.Step
	if s.value < s.cfg.Min {
		s.value = s.cfg.Min
	}
	if s.value > s.cfg.Max {
		s.value = s.cfg.Max
	}
	v := s.value
	if s.rnd.Float64() < s.cfg.AnomalyRate {
		span := s.cfg.Max - s.cfg.Min
		if s.rnd.Intn(2) == 0 {
			v = s.cfg.Max + span*(0.5+s.rnd.Float64())
		} else {
			v = s.cfg.Min - span*(0.5+s.rnd.Float64())
		}
	}
	return float64(int64(v*100)) / 100 // 2 знаки після коми
}

// Run надсилає вимірювання з власною частотою, поки не скасовано ctx.
// Запити відправляються асинхронно: затримка мережі (50–100 мс) більша
// за інтервал (20 мс), тому синхронне надсилання не витримало б частоту.
// Кількість одночасних запитів обмежена семафором maxInFlight.
func (s *Sensor) Run(ctx context.Context, client *http.Client, url, apiKey string, maxInFlight int) {
	ticker := time.NewTicker(time.Duration(s.cfg.IntervalMS) * time.Millisecond)
	defer ticker.Stop()

	sem := make(chan struct{}, maxInFlight)
	var wg sync.WaitGroup
	defer wg.Wait() // перед виходом чекаємо незавершені запити

	for {
		select {
		case <-ctx.Done():
			return
		case t := <-ticker.C:
			m := Measurement{
				SensorID:   s.cfg.ID,
				SensorType: s.cfg.Type,
				Value:      s.next(),
				Unit:       s.cfg.Unit,
				Location:   Location{Lat: s.cfg.Lat, Lon: s.cfg.Lon},
				MeasuredAt: t.UTC().Format("2006-01-02T15:04:05.000Z"),
			}
			select {
			case sem <- struct{}{}:
			default:
				s.skipped.Add(1) // приймач не встигає — не накопичуємо черги в пам'яті
				continue
			}
			wg.Add(1)
			go func() {
				defer wg.Done()
				defer func() { <-sem }()
				if err := send(client, url, apiKey, m); err != nil {
					s.errors.Add(1)
					return
				}
				s.sent.Add(1)
			}()
		}
	}
}

func send(client *http.Client, url, apiKey string, m Measurement) error {
	body, err := json.Marshal(m)
	if err != nil {
		return err
	}
	req, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-api-key", apiKey)

	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	io.Copy(io.Discard, resp.Body) // дочитуємо тіло, щоб з'єднання повернулось у пул
	if resp.StatusCode/100 != 2 {
		return fmt.Errorf("status %d", resp.StatusCode)
	}
	return nil
}
