package tools

import (
	"strings"
	"testing"
	"time"

	"github.com/kondratjev/zepp-mcp-go/internal/zepp"
)

func TestExportRows(t *testing.T) {
	day := time.Date(2026, 11, 30, 10, 0, 0, 0, time.UTC)
	snap := &zepp.Snapshot{
		Dailies:   []zepp.Daily{{Date: "2026-11-30", Steps: 100}, {Date: "2026-01-01", Steps: 1}},
		Sleep:     []zepp.Sleep{{Date: "2026-11-30", DurationMinutes: 420}, {Date: "2026-01-01", DurationMinutes: 1}},
		HeartRate: []zepp.HeartRate{{Date: "2026-11-30", Timestamp: day, BPM: 60}, {Date: "2026-01-01", Timestamp: day, BPM: 1}},
		Workouts:  []zepp.Workout{{ID: "w1", StartAt: day, DurationMin: 30}, {ID: "old", StartAt: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)}},
		Body:      []zepp.Body{{Date: "2026-11-30", WeightKg: 80}, {Date: "2026-01-01", WeightKg: 1}},
	}
	tests := []struct {
		dataset string
		key     string
		want    any
	}{
		{dataset: "daily", key: "steps", want: int64(100)},
		{dataset: "sleep", key: "duration_minutes", want: 420},
		{dataset: "heart_rate", key: "bpm", want: 60},
		{dataset: "workouts", key: "id", want: "w1"},
		{dataset: "body", key: "weight_kg", want: 80.0},
	}
	for _, tt := range tests {
		t.Run(tt.dataset, func(t *testing.T) {
			rows := exportRows(snap, tt.dataset, "2026-11-01", "2026-11-30", 0)
			if len(rows) != 1 {
				t.Fatalf("rows = %+v", rows)
			}
			if rows[0][tt.key] != tt.want {
				t.Fatalf("%s = %v, want %v", tt.key, rows[0][tt.key], tt.want)
			}
		})
	}
	limited := exportRows(snap, "daily", "2026-01-01", "2026-11-30", 1)
	if len(limited) != 1 || limited[0]["steps"] != int64(100) {
		t.Fatalf("limited rows = %+v", limited)
	}
	if rows := exportRows(snap, "unknown", "2026-01-01", "2026-11-30", 0); rows != nil {
		t.Fatalf("unknown dataset rows = %+v", rows)
	}
}

func TestCSVValue(t *testing.T) {
	ts := time.Date(2026, 11, 30, 10, 0, 0, 0, time.UTC)
	tests := []struct {
		name string
		in   any
		want string
	}{
		{name: "string", in: "hello", want: "hello"},
		{name: "time", in: ts, want: "2026-11-30T10:00:00Z"},
		{name: "float", in: 1.5, want: "1.5"},
		{name: "int", in: 2, want: "2"},
		{name: "int64", in: int64(3), want: "3"},
		{name: "bool", in: true, want: "true"},
		{name: "nil", in: nil, want: ""},
		{name: "json", in: map[string]any{"a": 1.0}, want: `{"a":1}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := csvValue(tt.in); got != tt.want {
				t.Fatalf("csvValue() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestToCSV(t *testing.T) {
	content, err := toCSV([]map[string]any{
		{"name": "a,b", "note": `say "hi"`, "count": 2},
		{"name": "line\nbreak", "note": "", "count": 3},
	})
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(content), "\n")
	if len(lines) < 4 {
		t.Fatalf("csv = %q", content)
	}
	if !strings.HasPrefix(content, "count,name,note\n") {
		t.Fatalf("headers not sorted: %q", content)
	}
	if !strings.Contains(content, `"a,b"`) || !strings.Contains(content, `"say ""hi"""`) {
		t.Fatalf("escaping = %q", content)
	}
	empty, err := toCSV(nil)
	if err != nil || empty != "" {
		t.Fatalf("empty csv = %q, err = %v", empty, err)
	}
}
