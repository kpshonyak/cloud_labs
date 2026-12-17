package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"io"
	"log"
	"math"
	"math/rand"
	"net/http"
	"strings"
	"sync/atomic"
	"time"
)

type CameraConfig struct {
	ID        string  `json:"id"`
	IntervalS int     `json:"interval_s"`
	Lat       float64 `json:"lat"`
	Lon       float64 `json:"lon"`
	Width     int     `json:"width"`
	Height    int     `json:"height"`
}

type Camera struct {
	cfg    CameraConfig
	rnd    *rand.Rand
	shots  atomic.Int64
	errors atomic.Int64
}

type uploadTicket struct {
	UploadURL string            `json:"upload_url"`
	Headers   map[string]string `json:"headers"`
	ObjectKey string            `json:"object_key"`
}

type cameraMessage struct {
	SensorID   string   `json:"sensor_id"`
	SensorType string   `json:"sensor_type"`
	Value      float64  `json:"value"`
	Unit       string   `json:"unit"`
	Location   Location `json:"location"`
	MeasuredAt string   `json:"measured_at"`
	ObjectKey  string   `json:"object_key"`
}

func NewCamera(cfg CameraConfig) *Camera {
	return &Camera{cfg: cfg, rnd: rand.New(rand.NewSource(time.Now().UnixNano()))}
}

func (c *Camera) Run(ctx context.Context, client *http.Client, ingestURL, apiKey string) {
	base := strings.TrimSuffix(ingestURL, "/ingest")
	ticker := time.NewTicker(time.Duration(c.cfg.IntervalS) * time.Second)
	defer ticker.Stop()

	for {
		if err := c.shot(ctx, client, base, ingestURL, apiKey); err != nil {
			c.errors.Add(1)
			log.Printf("camera %s: %v", c.cfg.ID, err)
		} else {
			c.shots.Add(1)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (c *Camera) shot(ctx context.Context, client *http.Client, base, ingestURL, apiKey string) error {
	started := time.Now()
	measuredAt := started.UTC().Truncate(time.Millisecond)

	var img bytes.Buffer
	if err := jpeg.Encode(&img, c.render(measuredAt), &jpeg.Options{Quality: 85}); err != nil {
		return fmt.Errorf("encode: %w", err)
	}
	size := img.Len()

	var ticket uploadTicket
	err := postJSON(ctx, client, base+"/cameras/"+c.cfg.ID+"/upload-url", apiKey, map[string]any{
		"measured_at":  measuredAt.Format("2006-01-02T15:04:05.000Z"),
		"content_type": "image/jpeg",
		"size_bytes":   size,
	}, &ticket)
	if err != nil {
		return fmt.Errorf("upload url: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPut, ticket.UploadURL, bytes.NewReader(img.Bytes()))
	if err != nil {
		return err
	}
	for k, v := range ticket.Headers {
		req.Header.Set(k, v)
	}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("s3 put: %w", err)
	}
	io.Copy(io.Discard, resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("s3 put: status %d", resp.StatusCode)
	}

	err = postJSON(ctx, client, ingestURL, apiKey, cameraMessage{
		SensorID:   c.cfg.ID,
		SensorType: "camera",
		Value:      float64(size),
		Unit:       "B",
		Location:   Location{Lat: c.cfg.Lat, Lon: c.cfg.Lon},
		MeasuredAt: measuredAt.Format("2006-01-02T15:04:05.000Z"),
		ObjectKey:  ticket.ObjectKey,
	}, nil)
	if err != nil {
		return fmt.Errorf("ingest: %w", err)
	}

	log.Printf("camera %s: %s uploaded, %d bytes, %d ms", c.cfg.ID, ticket.ObjectKey, size, time.Since(started).Milliseconds())
	return nil
}

func postJSON(ctx context.Context, client *http.Client, url, apiKey string, in, out any) error {
	body, err := json.Marshal(in)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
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
	data, _ := io.ReadAll(resp.Body)
	if resp.StatusCode/100 != 2 {
		return fmt.Errorf("status %d: %s", resp.StatusCode, strings.TrimSpace(string(data)))
	}
	if out != nil {
		return json.Unmarshal(data, out)
	}
	return nil
}

func (c *Camera) render(t time.Time) image.Image {
	w, h := c.cfg.Width, c.cfg.Height
	img := image.NewRGBA(image.Rect(0, 0, w, h))

	phase := float64(t.UnixMilli()%60000) / 60000
	cx := float64(w) * (0.5 + 0.35*math.Cos(2*math.Pi*phase))
	cy := float64(h) * (0.5 + 0.35*math.Sin(2*math.Pi*phase))
	r := float64(min(w, h)) / 8

	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			fx, fy := float64(x)/float64(w), float64(y)/float64(h)
			cr := 40 + 120*fy + c.rnd.Float64()*30
			cg := 60 + 100*fx + c.rnd.Float64()*30
			cb := 120 + 80*phase + c.rnd.Float64()*30
			if math.Hypot(float64(x)-cx, float64(y)-cy) < r {
				cr, cg, cb = 240, 200, 40
			}
			img.Set(x, y, color.RGBA{uint8(min(cr, 255)), uint8(min(cg, 255)), uint8(min(cb, 255)), 255})
		}
	}
	return img
}
