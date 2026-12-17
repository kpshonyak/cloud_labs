package measurement

import (
	"strings"
	"testing"
)

const valid = `{"sensor_id":"temp-lviv-01","sensor_type":"temperature","value":22.5,"unit":"C",
"location":{"lat":49.84,"lon":24.03},"measured_at":"2026-12-17T12:00:00.100Z"}`

func TestParseValid(t *testing.T) {
	m, err := Parse([]byte(valid))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if m.SensorID != "temp-lviv-01" || m.Value != 22.5 || m.MeasuredAt.Nanosecond() != 100_000_000 {
		t.Fatalf("wrong result: %+v", m)
	}
}

func TestParseZeroValueIsAllowed(t *testing.T) {
	body := strings.Replace(valid, `"value":22.5`, `"value":0`, 1)
	if _, err := Parse([]byte(body)); err != nil {
		t.Fatalf("value 0 must be valid, got %v", err)
	}
}

func TestParseErrors(t *testing.T) {
	cases := map[string]string{
		"not json":        `{`,
		"no sensor_id":    strings.Replace(valid, `"sensor_id":"temp-lviv-01",`, ``, 1),
		"bad type":        strings.Replace(valid, `"temperature"`, `"wind"`, 1),
		"no value":        strings.Replace(valid, `"value":22.5,`, ``, 1),
		"value as string": strings.Replace(valid, `22.5`, `"22.5"`, 1),
		"no location":     strings.Replace(valid, `"location":{"lat":49.84,"lon":24.03},`, ``, 1),
		"bad lat":         strings.Replace(valid, `49.84`, `123`, 1),
		"bad time":        strings.Replace(valid, `2026-12-17T12:00:00.100Z`, `17.12.2026 12:00`, 1),
		"not UTC":         strings.Replace(valid, `.100Z`, `.100+02:00`, 1),
	}
	for name, body := range cases {
		if _, err := Parse([]byte(body)); err == nil {
			t.Errorf("%s: expected error, got nil", name)
		}
	}
}

func TestParseCamera(t *testing.T) {
	ok := `{"sensor_id":"cam-01","sensor_type":"camera","value":52344,"unit":"B","location":{"lat":49.84,"lon":24.03},"measured_at":"2026-12-17T12:00:00.000Z","object_key":"cameras/cam-01/2026-12-17T12:00:00.000Z.jpg"}`
	m, err := Parse([]byte(ok))
	if err != nil || m.ObjectKey == "" {
		t.Fatalf("valid camera message rejected: %v", err)
	}
	bad := map[string]string{
		"no key":     strings.Replace(ok, `,"object_key":"cameras/cam-01/2026-12-17T12:00:00.000Z.jpg"`, ``, 1),
		"other cam":  strings.Replace(ok, `cameras/cam-01/`, `cameras/cam-02/`, 1),
		"too big":    strings.Replace(ok, `52344`, `2000000`, 1),
		"fractional": strings.Replace(ok, `52344`, `523.5`, 1),
	}
	for name, body := range bad {
		if _, err := Parse([]byte(body)); err == nil {
			t.Errorf("%s: expected error", name)
		}
	}
}
