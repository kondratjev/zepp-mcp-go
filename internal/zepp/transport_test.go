package zepp

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestAPIError(t *testing.T) {
	tests := []struct {
		name string
		err  *APIError
		want string
	}{
		{name: "status", err: &APIError{Status: 401, Message: "denied"}, want: "zepp API HTTP 401: denied"},
		{name: "message only", err: &APIError{Message: "bad payload"}, want: "zepp API: bad payload"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.err.Error(); got != tt.want {
				t.Fatalf("Error() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestNewClientDefaults(t *testing.T) {
	t.Setenv("ZEPP_WEIGHT_API", "https://weight.example")
	c := NewClient(Credentials{AppToken: "token", Timezone: "UTC"})
	if c.creds.Region != DefaultRegion || c.creds.APIBase != Regions[DefaultRegion] {
		t.Fatalf("defaults = %+v", c.creds)
	}
	if c.creds.WeightAPI != "https://weight.example" || c.loc != time.UTC {
		t.Fatalf("env/location = %+v / %v", c.creds, c.loc)
	}
	override := NewClient(Credentials{Region: "eu", APIBase: "https://api.example", WeightAPI: "https://w.example", Timezone: "Not/AZone"})
	if override.creds.APIBase != "https://api.example" || override.creds.WeightAPI != "https://w.example" || override.loc != time.Local {
		t.Fatalf("overrides = %+v / %v", override.creds, override.loc)
	}
}

func TestResponseItems(t *testing.T) {
	rows := responseItems(map[string]any{
		"items": []any{map[string]any{"a": 1.0}, "skip"},
		"data":  []any{map[string]any{"b": 2.0}},
	})
	if len(rows) != 1 || rows[0]["a"] != 1.0 {
		t.Fatalf("items precedence = %v", rows)
	}
	fallback := responseItems(map[string]any{"data": []any{map[string]any{"b": 2.0}}})
	if len(fallback) != 1 || fallback[0]["b"] != 2.0 {
		t.Fatalf("data fallback = %v", fallback)
	}
	if got := responseItems(nil); got == nil || len(got) != 0 {
		t.Fatalf("empty = %v", got)
	}
}

func TestSanitizeError(t *testing.T) {
	inner := errors.New("dial tcp: connection refused")
	wrapped := sanitizeError(&url.Error{Op: "Get", URL: "https://secret.example/path?apptoken=token-1", Err: inner})
	if strings.Contains(wrapped.Error(), "token-1") || strings.Contains(wrapped.Error(), "secret.example") {
		t.Fatalf("sanitized error leaked request details: %v", wrapped)
	}
	if !strings.Contains(wrapped.Error(), "connection refused") {
		t.Fatalf("sanitized error = %v", wrapped)
	}
	plain := sanitizeError(inner)
	if plain.Error() != "zepp request failed" {
		t.Fatalf("plain sanitized error = %v", plain)
	}
}

func TestGetJSONRejectsInvalidPayload(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("apptoken") != "token-1" || r.Header.Get("User-Agent") != userAgent {
			t.Errorf("headers = %v", r.Header)
		}
		_, _ = w.Write([]byte("not json"))
	}))
	defer srv.Close()
	c := NewClient(Credentials{AppToken: "token-1", APIBase: srv.URL})
	var out map[string]any
	err := c.getJSON(context.Background(), srv.URL, &out)
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.Message != "invalid JSON response" || apiErr.Status != http.StatusOK {
		t.Fatalf("getJSON() error = %v", err)
	}
	if strings.Contains(err.Error(), "token-1") {
		t.Fatalf("error leaked token: %v", err)
	}
}

func TestGetJSONParsesData(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"ok": true}})
	}))
	defer srv.Close()
	c := NewClient(Credentials{AppToken: "token-1", APIBase: srv.URL})
	var out map[string]any
	if err := c.getJSON(context.Background(), srv.URL, &out); err != nil {
		t.Fatal(err)
	}
	data, _ := out["data"].(map[string]any)
	if data["ok"] != true {
		t.Fatalf("out = %v", out)
	}
}
