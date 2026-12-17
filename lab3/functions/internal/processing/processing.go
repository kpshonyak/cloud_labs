package processing

import (
	"fmt"
	"math"

	"github.com/kpshonyak/cloud_labs/lab3/functions/internal/measurement"
)

type Result struct {
	NormValue     float64
	NormUnit      string
	Delta         *float64
	IsAnomaly     bool
	AnomalyReason string
}
type rule struct {
	normUnit string
	convert  map[string]func(float64) float64
	min, max float64
	maxJump  float64
}

var rules = map[string]rule{
	"temperature": {
		normUnit: "C",
		convert: map[string]func(float64) float64{
			"C": func(v float64) float64 { return v },
			"F": func(v float64) float64 { return (v - 32) * 5 / 9 },
			"K": func(v float64) float64 { return v - 273.15 },
		},
		min: -60, max: 85,
		maxJump: 3,
	},
	"humidity": {
		normUnit: "%",
		convert: map[string]func(float64) float64{
			"%": func(v float64) float64 { return v },
		},
		min: 0, max: 100,
		maxJump: 10,
	},
	"illuminance": {
		normUnit: "lx",
		convert: map[string]func(float64) float64{
			"lx": func(v float64) float64 { return v },
			"fc": func(v float64) float64 { return v * 10.764 },
		},
		min: 0, max: 150000,
		maxJump: 300,
	},
}

type ErrUnsupported struct{ msg string }

func (e ErrUnsupported) Error() string { return e.msg }

func Process(m measurement.Measurement, prev *float64) (Result, error) {
	r, ok := rules[m.SensorType]
	if !ok {
		return Result{}, ErrUnsupported{fmt.Sprintf("unknown sensor_type %q", m.SensorType)}
	}
	conv, ok := r.convert[m.Unit]
	if !ok {
		return Result{}, ErrUnsupported{fmt.Sprintf("unit %q is not supported for %s", m.Unit, m.SensorType)}
	}

	res := Result{NormValue: round2(conv(m.Value)), NormUnit: r.normUnit}

	if prev != nil {
		d := round2(res.NormValue - *prev)
		res.Delta = &d
	}

	switch {
	case res.NormValue < r.min || res.NormValue > r.max:
		res.IsAnomaly, res.AnomalyReason = true, "out_of_range"
	case res.Delta != nil && math.Abs(*res.Delta) > r.maxJump:
		res.IsAnomaly, res.AnomalyReason = true, "spike"
	}
	return res, nil
}

func round2(v float64) float64 { return math.Round(v*100) / 100 }
