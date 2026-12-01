package zepp

import (
	"encoding/base64"
	"encoding/json"
	"math"
	"reflect"
	"testing"
	"time"
)

func TestNumber(t *testing.T) {
	tests := []struct {
		name string
		in   any
		want float64
	}{
		{name: "float", in: 1.5, want: 1.5},
		{name: "float32", in: float32(2.5), want: 2.5},
		{name: "int", in: 3, want: 3},
		{name: "int64", in: int64(4), want: 4},
		{name: "json number", in: json.Number("5.5"), want: 5.5},
		{name: "numeric string", in: " 6.5 ", want: 6.5},
		{name: "invalid string", in: "nope"},
		{name: "empty string", in: ""},
		{name: "nil", in: nil},
		{name: "bool", in: true},
		{name: "NaN", in: math.NaN()},
		{name: "infinity", in: math.Inf(1)},
		{name: "invalid json number", in: json.Number("bad")},
		{name: "NaN string", in: "NaN"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := number(tt.in); got != tt.want {
				t.Fatalf("number(%v) = %v, want %v", tt.in, got, tt.want)
			}
		})
	}
}

func TestTextAndInteger(t *testing.T) {
	if got := text(json.Number("12.5")); got != "12.5" {
		t.Fatalf("text(json.Number) = %q", got)
	}
	if got := text(12.5); got != "12.5" {
		t.Fatalf("text(float64) = %q", got)
	}
	if got := text(12); got != "" {
		t.Fatalf("text(int) = %q, want empty", got)
	}
	if got := integer(12.9); got != 12 {
		t.Fatalf("integer(12.9) = %d", got)
	}
	if got := integer("7"); got != 7 {
		t.Fatalf("integer(\"7\") = %d", got)
	}
}

func TestParseTime(t *testing.T) {
	want := time.Date(2026, 11, 30, 10, 11, 12, 0, time.UTC)
	tests := []struct {
		name string
		in   any
		want time.Time
	}{
		{name: "time value", in: want, want: want},
		{name: "seconds", in: float64(want.Unix()), want: want},
		{name: "milliseconds", in: float64(want.UnixMilli()), want: want},
		{name: "int64 seconds", in: want.Unix(), want: want},
		{name: "json number", in: json.Number("1764497472"), want: time.Unix(1764497472, 0).UTC()},
		{name: "numeric string", in: "1764497472", want: time.Unix(1764497472, 0).UTC()},
		{name: "rfc3339", in: "2026-11-30T10:11:12Z", want: want},
		{name: "rfc3339 nano", in: "2026-11-30T10:11:12.5Z", want: want.Add(500 * time.Millisecond)},
		{name: "date time", in: "2026-11-30 10:11:12", want: want},
		{name: "date", in: "2026-11-30", want: time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC)},
		{name: "zero", in: float64(0)},
		{name: "negative", in: float64(-1)},
		{name: "empty", in: ""},
		{name: "invalid", in: "not-a-time"},
		{name: "nil", in: nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := parseTime(tt.in)
			if !got.Equal(tt.want) {
				t.Fatalf("parseTime(%v) = %v, want %v", tt.in, got, tt.want)
			}
		})
	}
}

func TestDecodeSummary(t *testing.T) {
	encoded := base64.StdEncoding.EncodeToString([]byte(`{"stp":{"ttl":100}}`))
	tests := []struct {
		name string
		in   any
		want map[string]any
		ok   bool
	}{
		{name: "map", in: map[string]any{"a": 1.0}, want: map[string]any{"a": 1.0}, ok: true},
		{name: "base64 json", in: encoded, want: map[string]any{"stp": map[string]any{"ttl": 100.0}}, ok: true},
		{name: "plain json", in: `{"b":2}`, want: map[string]any{"b": 2.0}, ok: true},
		{name: "key values", in: "ttl=100 dis=50.5 name=x", want: map[string]any{"ttl": 100.0, "dis": 50.5, "name": "x"}, ok: true},
		{name: "nested key values", in: "stp={ttl=100}", want: map[string]any{"stp": map[string]any{"ttl": 100.0}}, ok: true},
		{name: "empty", in: ""},
		{name: "invalid", in: "not json or key values"},
		{name: "nil", in: nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := decodeSummary(tt.in)
			if !tt.ok {
				if len(got) != 0 {
					t.Fatalf("decodeSummary() = %v, want empty", got)
				}
				return
			}
			if len(got) != len(tt.want) {
				t.Fatalf("decodeSummary() = %v, want %v", got, tt.want)
			}
			for key, want := range tt.want {
				switch want := want.(type) {
				case map[string]any:
					nested, _ := got[key].(map[string]any)
					for nestedKey, nestedWant := range want {
						if nested[nestedKey] != nestedWant {
							t.Fatalf("%s.%s = %v, want %v", key, nestedKey, nested[nestedKey], nestedWant)
						}
					}
				default:
					if got[key] != want {
						t.Fatalf("%s = %v, want %v", key, got[key], want)
					}
				}
			}
		})
	}
}

func TestParseKeyValuesSkipsTokensWithoutEquals(t *testing.T) {
	got := parseKeyValues("flag ttl=1 name=")
	if got["flag"] != nil || got["name"] != "" || got["ttl"] != 1.0 {
		t.Fatalf("parseKeyValues() = %v", got)
	}
}

func TestDayMap(t *testing.T) {
	summary, _ := json.Marshal(map[string]any{"stp": map[string]any{"ttl": 10}})
	tests := []struct {
		name string
		in   any
		want map[string]map[string]any
	}{
		{
			name: "array",
			in: []any{
				map[string]any{"date_time": "2026-11-30 10:00:00", "summary": base64.StdEncoding.EncodeToString(summary)},
				map[string]any{"date": "2026-11-29", "summary": map[string]any{"x": 1.0}},
				"not a map",
				map[string]any{"date_time": "2026-11-28", "summary": ""},
			},
			want: map[string]map[string]any{"2026-11-30": {"stp": map[string]any{"ttl": 10.0}}, "2026-11-29": {"x": 1.0}},
		},
		{
			name: "map",
			in:   map[string]any{"2026-11-30": map[string]any{"x": 1.0}, "bad": "value"},
			want: map[string]map[string]any{"2026-11-30": {"x": 1.0}},
		},
		{name: "nil", want: map[string]map[string]any{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := dayMap(tt.in)
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("dayMap() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestParseBandPayload(t *testing.T) {
	encoded := base64.StdEncoding.EncodeToString([]byte(`{"data":[{"uid":"777"}]}`))
	decoded := parseBandPayload(encoded)
	decodedMap, ok := decoded.(map[string]any)
	if !ok || decodedMap["data"] == nil {
		t.Fatalf("parseBandPayload(base64) = %v", decoded)
	}
	list := []any{map[string]any{"uid": "777"}}
	if got := parseBandPayload(list); got == nil {
		t.Fatal("parseBandPayload([]any) = nil")
	}
	if parseBandPayload("not-base64") != nil {
		t.Fatal("invalid base64 should be nil")
	}
	if parseBandPayload(42) != nil {
		t.Fatal("unsupported type should be nil")
	}
}

func TestDayStartAndRound1(t *testing.T) {
	loc := time.FixedZone("X", 2*60*60)
	got := dayStart("2026-11-30", loc)
	if got.Hour() != 0 || got.Location() != loc {
		t.Fatalf("dayStart() = %v", got)
	}
	if !dayStart("bad", loc).IsZero() {
		t.Fatal("invalid dayStart should be zero")
	}
	if round1(1.25) != 1.3 || round1(-1.25) != -1.3 {
		t.Fatalf("round1 = %v / %v", round1(1.25), round1(-1.25))
	}
}
