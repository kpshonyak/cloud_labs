package measurement

import (
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"time"
)

var SensorTypes = map[string]bool{
	"temperature": true,
	"humidity":    true,
	"illuminance": true,
	"camera":      true,
}

const MaxImageBytes = 1 << 20

type Location struct {
	Lat float64 `json:"lat"`
	Lon float64 `json:"lon"`
}

type Measurement struct {
	SensorID   string    `json:"sensor_id"`
	SensorType string    `json:"sensor_type"`
	Value      float64   `json:"value"`
	Unit       string    `json:"unit"`
	Location   Location  `json:"location"`
	MeasuredAt time.Time `json:"measured_at"`
	ObjectKey  string    `json:"object_key,omitempty"`
}

type raw struct {
	SensorID   *string  `json:"sensor_id"`
	SensorType *string  `json:"sensor_type"`
	Value      *float64 `json:"value"`
	Unit       *string  `json:"unit"`
	Location   *struct {
		Lat *float64 `json:"lat"`
		Lon *float64 `json:"lon"`
	} `json:"location"`
	MeasuredAt *string `json:"measured_at"`
	ObjectKey  *string `json:"object_key"`
}

func Parse(body []byte) (Measurement, error) {
	var r raw
	if err := json.Unmarshal(body, &r); err != nil {
		return Measurement{}, fmt.Errorf("invalid JSON: %v", err)
	}

	switch {
	case r.SensorID == nil || *r.SensorID == "":
		return Measurement{}, fmt.Errorf("sensor_id is required")
	case len(*r.SensorID) > 64:
		return Measurement{}, fmt.Errorf("sensor_id is too long (max 64)")
	case r.SensorType == nil:
		return Measurement{}, fmt.Errorf("sensor_type is required")
	case !SensorTypes[*r.SensorType]:
		return Measurement{}, fmt.Errorf("sensor_type must be one of temperature, humidity, illuminance, camera")
	case r.Value == nil:
		return Measurement{}, fmt.Errorf("value is required")
	case math.IsNaN(*r.Value) || math.IsInf(*r.Value, 0):
		return Measurement{}, fmt.Errorf("value must be a finite number")
	case r.Unit == nil || *r.Unit == "":
		return Measurement{}, fmt.Errorf("unit is required")
	case r.Location == nil || r.Location.Lat == nil || r.Location.Lon == nil:
		return Measurement{}, fmt.Errorf("location.lat and location.lon are required")
	case *r.Location.Lat < -90 || *r.Location.Lat > 90:
		return Measurement{}, fmt.Errorf("location.lat must be in [-90, 90]")
	case *r.Location.Lon < -180 || *r.Location.Lon > 180:
		return Measurement{}, fmt.Errorf("location.lon must be in [-180, 180]")
	case r.MeasuredAt == nil:
		return Measurement{}, fmt.Errorf("measured_at is required")
	}

	t, err := time.Parse(time.RFC3339Nano, *r.MeasuredAt)
	if err != nil {
		return Measurement{}, fmt.Errorf("measured_at must be ISO 8601, e.g. 2026-12-17T12:00:00.000Z")
	}
	if _, offset := t.Zone(); offset != 0 {
		return Measurement{}, fmt.Errorf("measured_at must be in UTC (suffix Z)")
	}

	objectKey := ""
	if *r.SensorType == "camera" {
		if r.ObjectKey == nil || !strings.HasPrefix(*r.ObjectKey, CameraKeyPrefix(*r.SensorID)) {
			return Measurement{}, fmt.Errorf("object_key is required for camera and must start with %s", CameraKeyPrefix(*r.SensorID))
		}
		if *r.Value < 1 || *r.Value > MaxImageBytes || *r.Value != math.Trunc(*r.Value) {
			return Measurement{}, fmt.Errorf("value for camera is the image size in bytes, from 1 to %d", MaxImageBytes)
		}
		objectKey = *r.ObjectKey
	}

	return Measurement{
		SensorID:   *r.SensorID,
		SensorType: *r.SensorType,
		Value:      *r.Value,
		Unit:       *r.Unit,
		Location:   Location{Lat: *r.Location.Lat, Lon: *r.Location.Lon},
		MeasuredAt: t.UTC(),
		ObjectKey:  objectKey,
	}, nil
}

func CameraKeyPrefix(sensorID string) string {
	return "cameras/" + sensorID + "/"
}
