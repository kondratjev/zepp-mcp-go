package main

import (
	"encoding/json"
	"net/http/httptest"
	"path/filepath"
	"testing"
)

func TestHealthz(t *testing.T) {
	rec := httptest.NewRecorder()
	healthz(rec, httptest.NewRequest("GET", "/healthz", nil))
	if rec.Code != 200 || rec.Header().Get("Content-Type") != "application/json" {
		t.Fatalf("response = %d %q", rec.Code, rec.Header().Get("Content-Type"))
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || body["status"] != "ok" {
		t.Fatalf("body = %q, err = %v", rec.Body.String(), err)
	}
}

func TestWriteJSON(t *testing.T) {
	rec := httptest.NewRecorder()
	writeJSON(rec, map[string]any{"count": 2})
	if rec.Header().Get("Content-Type") != "application/json" {
		t.Fatalf("content type = %q", rec.Header().Get("Content-Type"))
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || body["count"] != 2.0 {
		t.Fatalf("body = %q, err = %v", rec.Body.String(), err)
	}
}

func TestBuildServer(t *testing.T) {
	t.Setenv("ZEPP_CONFIG", filepath.Join(t.TempDir(), "config.json"))
	t.Setenv("ZEPP_APPTOKEN", "")
	s, err := buildServer()
	if err != nil {
		t.Fatal(err)
	}
	if s == nil || s.MCP() == nil {
		t.Fatalf("server = %+v", s)
	}
}

func TestBuildServerConfigError(t *testing.T) {
	t.Setenv("ZEPP_CONFIG", t.TempDir())
	if _, err := buildServer(); err == nil {
		t.Fatal("expected config error")
	}
}
