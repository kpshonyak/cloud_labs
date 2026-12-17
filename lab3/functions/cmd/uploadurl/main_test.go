package main

import "testing"

func TestParse(t *testing.T) {
	_, key, err := parse("cam-01", []byte(`{"measured_at":"2026-12-17T16:00:00.5+02:00","content_type":"image/jpeg","size_bytes":50000}`))
	if err != nil {
		t.Fatal(err)
	}
	if key != "cameras/cam-01/2026-12-17T14:00:00.500Z.jpg" {
		t.Fatalf("wrong key %s", key)
	}

	bad := []string{
		`{"measured_at":"now","content_type":"image/jpeg","size_bytes":50000}`,
		`{"measured_at":"2026-12-17T16:00:00Z","content_type":"image/gif","size_bytes":50000}`,
		`{"measured_at":"2026-12-17T16:00:00Z","content_type":"image/jpeg","size_bytes":0}`,
		`{"measured_at":"2026-12-17T16:00:00Z","content_type":"image/jpeg","size_bytes":2000000}`,
		`not json`,
	}
	for _, b := range bad {
		if _, _, err := parse("cam-01", []byte(b)); err == nil {
			t.Errorf("%s: expected error", b)
		}
	}
}
