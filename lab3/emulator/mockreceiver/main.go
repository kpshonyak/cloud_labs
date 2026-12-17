// Локальний приймач для перевірки емулятора без хмари.
// Перевіряє x-api-key і поля повідомлення, відповідає 202 або 400/401.
package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"sync/atomic"
	"time"
)

type msg struct {
	SensorID   *string  `json:"sensor_id"`
	SensorType *string  `json:"sensor_type"`
	Value      *float64 `json:"value"`
	Unit       *string  `json:"unit"`
	Location   *struct {
		Lat *float64 `json:"lat"`
		Lon *float64 `json:"lon"`
	} `json:"location"`
	MeasuredAt *string `json:"measured_at"`
}

var types = map[string]bool{"temperature": true, "humidity": true, "illuminance": true}

func validate(m msg) error {
	switch {
	case m.SensorID == nil || *m.SensorID == "":
		return fmt.Errorf("sensor_id is required")
	case m.SensorType == nil || !types[*m.SensorType]:
		return fmt.Errorf("sensor_type must be one of temperature, humidity, illuminance")
	case m.Value == nil:
		return fmt.Errorf("value is required")
	case m.Unit == nil || *m.Unit == "":
		return fmt.Errorf("unit is required")
	case m.Location == nil || m.Location.Lat == nil || m.Location.Lon == nil:
		return fmt.Errorf("location.lat and location.lon are required")
	case m.MeasuredAt == nil:
		return fmt.Errorf("measured_at is required")
	}
	if _, err := time.Parse(time.RFC3339, *m.MeasuredAt); err != nil {
		return fmt.Errorf("measured_at must be ISO 8601 UTC")
	}
	return nil
}

func main() {
	key := os.Getenv("API_KEY")
	var ok, bad atomic.Int64

	http.HandleFunc("POST /ingest", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Header.Get("x-api-key") != key {
			bad.Add(1)
			w.WriteHeader(http.StatusUnauthorized)
			fmt.Fprint(w, `{"error":"invalid api key"}`)
			return
		}
		var m msg
		if err := json.NewDecoder(r.Body).Decode(&m); err != nil {
			bad.Add(1)
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]string{"error": "invalid JSON"})
			return
		}
		if err := validate(m); err != nil {
			bad.Add(1)
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
			return
		}
		ok.Add(1)
		id := make([]byte, 8)
		rand.Read(id)
		w.WriteHeader(http.StatusAccepted)
		json.NewEncoder(w).Encode(map[string]string{"message_id": hex.EncodeToString(id)})
	})

	go func() {
		for range time.Tick(5 * time.Second) {
			log.Printf("accepted=%d rejected=%d", ok.Load(), bad.Load())
		}
	}()
	log.Println("mock receiver on :8080, POST /ingest")
	log.Fatal(http.ListenAndServe(":8080", nil))
}
