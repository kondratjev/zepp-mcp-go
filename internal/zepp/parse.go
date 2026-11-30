package zepp

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
)

func number(v any) float64 {
	switch x := v.(type) {
	case float64:
		if !math.IsNaN(x) && !math.IsInf(x, 0) {
			return x
		}
	case float32:
		return float64(x)
	case int:
		return float64(x)
	case int64:
		return float64(x)
	case json.Number:
		f, err := x.Float64()
		if err == nil && !math.IsNaN(f) && !math.IsInf(f, 0) {
			return f
		}
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(x), 64)
		if err == nil && !math.IsNaN(f) && !math.IsInf(f, 0) {
			return f
		}
	}
	return 0
}

func text(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case json.Number:
		return x.String()
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	}
	return ""
}

func integer(v any) int { return int(number(v)) }

func parseTime(v any) time.Time {
	switch x := v.(type) {
	case time.Time:
		return x
	case float64:
		return unixTime(x)
	case int64:
		return unixTime(float64(x))
	case json.Number:
		f, _ := x.Float64()
		return unixTime(f)
	case string:
		s := strings.TrimSpace(x)
		if f, err := strconv.ParseFloat(s, 64); err == nil {
			return unixTime(f)
		}
		for _, layout := range []string{time.RFC3339Nano, time.RFC3339, "2006-01-02 15:04:05", "2006-01-02"} {
			if t, err := time.Parse(layout, s); err == nil {
				return t.UTC()
			}
		}
	}
	return time.Time{}
}

func unixTime(f float64) time.Time {
	if f <= 0 {
		return time.Time{}
	}
	if f > 1e12 {
		f /= 1000
	}
	return time.Unix(int64(f), 0).UTC()
}

func decodeSummary(v any) map[string]any {
	switch x := v.(type) {
	case map[string]any:
		return x
	case string:
		if x == "" {
			return nil
		}
		if b, err := base64.StdEncoding.DecodeString(x); err == nil {
			var m map[string]any
			if json.Unmarshal(b, &m) == nil {
				return m
			}
		}
		var m map[string]any
		if json.Unmarshal([]byte(x), &m) == nil {
			return m
		}
		return parseKeyValues(x)
	}
	return nil
}

func parseKeyValues(s string) map[string]any {
	out := map[string]any{}
	for _, part := range strings.Fields(s) {
		k, v, ok := strings.Cut(part, "=")
		if !ok {
			continue
		}
		if nested := parseKeyValuesBracket(v); nested != nil {
			out[k] = nested
		} else if f, err := strconv.ParseFloat(v, 64); err == nil {
			out[k] = f
		} else {
			out[k] = v
		}
	}
	return out
}

func parseKeyValuesBracket(v string) map[string]any {
	v = strings.TrimPrefix(v, "{")
	v = strings.TrimSuffix(v, "}")
	if !strings.Contains(v, "=") {
		return nil
	}
	return parseKeyValues(v)
}

func dayMap(payload any) map[string]map[string]any {
	out := map[string]map[string]any{}
	switch x := payload.(type) {
	case []any:
		for _, item := range x {
			m, ok := item.(map[string]any)
			if !ok {
				continue
			}
			date := text(m["date_time"])
			if date == "" {
				date = text(m["date"])
			}
			if len(date) > 10 {
				date = date[:10]
			}
			if s := decodeSummary(m["summary"]); date != "" && s != nil {
				out[date] = s
			}
		}
	case map[string]any:
		for k, v := range x {
			if m, ok := v.(map[string]any); ok {
				out[k] = m
			}
		}
	}
	return out
}

func parseBandPayload(v any) any {
	switch x := v.(type) {
	case string:
		b, err := base64.StdEncoding.DecodeString(x)
		if err != nil {
			return nil
		}
		var out any
		if json.Unmarshal(b, &out) == nil {
			return out
		}
	case []any, map[string]any:
		return x
	}
	return nil
}

func dayStart(date string, loc *time.Location) time.Time {
	t, err := time.ParseInLocation("2006-01-02", date, loc)
	if err != nil {
		return time.Time{}
	}
	return t
}

func round1(v float64) float64 { return math.Round(v*10) / 10 }

func floatPtr(v float64, ok bool) *float64 {
	if !ok {
		return nil
	}
	f := round1(v)
	return &f
}

func nonZero(v float64) (float64, bool) { return v, v != 0 }

func fmtErr(kind string, err error) error { return fmt.Errorf("zepp %s: %w", kind, err) }
