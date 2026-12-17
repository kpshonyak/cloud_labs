// Емулятор IoT-датчиків: кожен датчик надсилає вимірювання окремим
// HTTP POST на адресу приймача зі своєю частотою.
package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"
)

func main() {
	cfg, err := loadConfig()
	if err != nil {
		log.Fatalf("config: %v", err)
	}

	// Зупинка або за таймером (duration), або по Ctrl+C / docker stop.
	ctx, cancel := context.WithTimeout(context.Background(), cfg.Duration)
	defer cancel()
	ctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()

	// Один клієнт на всю програму: перевикористовує TCP/TLS-з'єднання (keep-alive).
	client := &http.Client{
		Timeout: 5 * time.Second,
		Transport: &http.Transport{
			MaxIdleConnsPerHost: cfg.MaxInFlight * len(cfg.Sensors),
			IdleConnTimeout:     30 * time.Second,
		},
	}

	sensors := make([]*Sensor, 0, len(cfg.Sensors))
	var wg sync.WaitGroup
	for _, sc := range cfg.Sensors {
		s := NewSensor(sc)
		sensors = append(sensors, s)
		wg.Add(1)
		go func() {
			defer wg.Done()
			s.Run(ctx, client, cfg.IngestURL, cfg.APIKey, cfg.MaxInFlight)
		}()
		log.Printf("started sensor %s (%s) every %d ms", sc.ID, sc.Type, sc.IntervalMS)
	}
	cameras := make([]*Camera, 0, len(cfg.Cameras))
	for _, cc := range cfg.Cameras {
		c := NewCamera(cc)
		cameras = append(cameras, c)
		wg.Add(1)
		go func() {
			defer wg.Done()
			c.Run(ctx, client, cfg.IngestURL, cfg.APIKey)
		}()
		log.Printf("started camera %s every %d s, %dx%d", cc.ID, cc.IntervalS, cc.Width, cc.Height)
	}
	log.Printf("sending to %s for %s", cfg.IngestURL, cfg.Duration)

	// Кожні 5 секунд пишемо в журнал лічильники.
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	done := make(chan struct{})
	go func() { wg.Wait(); close(done) }()

	for {
		select {
		case <-ticker.C:
			logStats(sensors)
			logCameras(cameras)
		case <-done:
			log.Println("stopped, final stats:")
			logStats(sensors)
			logCameras(cameras)
			return
		}
	}
}

func logStats(sensors []*Sensor) {
	var sent, errs, skipped int64
	for _, s := range sensors {
		a, b, c := s.sent.Load(), s.errors.Load(), s.skipped.Load()
		sent, errs, skipped = sent+a, errs+b, skipped+c
		log.Printf("  %-14s sent=%d errors=%d skipped=%d", s.cfg.ID, a, b, c)
	}
	log.Printf("  TOTAL          sent=%d errors=%d skipped=%d", sent, errs, skipped)
}

func logCameras(cameras []*Camera) {
	for _, c := range cameras {
		log.Printf("  %-14s shots=%d errors=%d", c.cfg.ID, c.shots.Load(), c.errors.Load())
	}
}
