package main

import (
	"testing"
	"time"
)

func TestParseQueryDefaults(t *testing.T) {
	now := time.Date(2026, 12, 17, 15, 0, 0, 0, time.UTC)
	hq, err := parseQuery(map[string]string{}, now)
	if err != nil {
		t.Fatal(err)
	}
	if !hq.to.Equal(now) || !hq.from.Equal(now.Add(-time.Hour)) || hq.limit != defaultLimit {
		t.Fatalf("wrong defaults: %+v", hq)
	}
}

func TestParseQueryValues(t *testing.T) {
	hq, err := parseQuery(map[string]string{
		"from":  "2026-12-17T16:00:00+02:00",
		"to":    "2026-12-17T15:00:00Z",
		"limit": "50",
	}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if hq.from.Hour() != 14 || hq.from.Location() != time.UTC || hq.limit != 50 {
		t.Fatalf("wrong values: %+v", hq)
	}
}

func TestParseQueryErrors(t *testing.T) {
	cases := []map[string]string{
		{"from": "yesterday"},
		{"to": "17.12.2026"},
		{"from": "2026-12-17T15:00:00Z", "to": "2026-12-17T14:00:00Z"},
		{"limit": "0"},
		{"limit": "5000"},
		{"limit": "abc"},
	}
	for _, q := range cases {
		if _, err := parseQuery(q, time.Now()); err == nil {
			t.Errorf("%v: expected error", q)
		}
	}
}
