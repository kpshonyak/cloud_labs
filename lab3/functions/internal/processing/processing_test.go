package processing

import (
	"errors"
	"testing"

	"github.com/kpshonyak/cloud_labs/lab3/functions/internal/measurement"
)

func f(v float64) *float64 { return &v }

func TestProcess(t *testing.T) {
	cases := []struct {
		name       string
		typ, unit  string
		value      float64
		prev       *float64
		wantNorm   float64
		wantReason string
	}{
		{"temp normal, no prev", "temperature", "C", 22.1, nil, 22.1, ""},
		{"temp small change", "temperature", "C", 22.3, f(22.1), 22.3, ""},
		{"temp spike", "temperature", "C", 31.0, f(22.1), 31.0, "spike"},
		{"temp F converted", "temperature", "F", 71.6, nil, 22.0, ""},
		{"temp K converted", "temperature", "K", 295.15, nil, 22.0, ""},
		{"humidity > 100", "humidity", "%", 120, f(45), 120, "out_of_range"},
		{"humidity spike", "humidity", "%", 70, f(45), 70, "spike"},
		{"light negative", "illuminance", "lx", -50, f(400), -50, "out_of_range"},
		{"light fc converted", "illuminance", "fc", 10, nil, 107.64, ""},
	}
	for _, c := range cases {
		m := measurement.Measurement{SensorType: c.typ, Unit: c.unit, Value: c.value}
		res, err := Process(m, c.prev)
		if err != nil {
			t.Fatalf("%s: unexpected error %v", c.name, err)
		}
		if res.NormValue != c.wantNorm || res.AnomalyReason != c.wantReason || res.IsAnomaly != (c.wantReason != "") {
			t.Errorf("%s: got %+v", c.name, res)
		}
	}
}

func TestProcessUnsupportedUnit(t *testing.T) {
	_, err := Process(measurement.Measurement{SensorType: "humidity", Unit: "g/m3", Value: 5}, nil)
	var u ErrUnsupported
	if !errors.As(err, &u) {
		t.Fatalf("want ErrUnsupported, got %v", err)
	}
}
