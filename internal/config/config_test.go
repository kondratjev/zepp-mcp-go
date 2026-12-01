package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSaveLoadAndEncrypt(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	t.Setenv("ZEPP_CONFIG", path)
	t.Setenv("ZEPP_CONFIG_KEY", "test-key")

	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Region != "global" || cfg.Days != 2200 {
		t.Fatalf("defaults = %+v", cfg)
	}
	cfg.PutProfile("default", Profile{AppToken: "token-123", UserID: "777", Region: "eu", Timezone: "UTC"})
	if err := cfg.Save(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "token-123") {
		t.Fatal("token stored in plaintext")
	}
	info, _ := os.Stat(path)
	if info.Mode().Perm() != 0600 {
		t.Fatalf("mode = %o", info.Mode().Perm())
	}

	loaded, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	p := loaded.GetProfile("default")
	if p == nil || p.AppToken != "token-123" || p.UserID != "777" {
		t.Fatalf("profile = %+v", p)
	}
}

func TestEncryptedConfigRequiresKey(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	t.Setenv("ZEPP_CONFIG", path)
	t.Setenv("ZEPP_CONFIG_KEY", "key")
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	cfg.PutProfile("default", Profile{AppToken: "secret"})
	if err := cfg.Save(); err != nil {
		t.Fatal(err)
	}
	t.Setenv("ZEPP_CONFIG_KEY", "")
	if _, err := Load(); err == nil {
		t.Fatal("expected missing-key error")
	}
}

func TestRejectsWritableConfigDirectory(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	t.Setenv("ZEPP_CONFIG", path)
	if err := os.WriteFile(path, []byte(`{"region":"global"}`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0777); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(); err == nil {
		t.Fatal("expected writable directory error")
	}
}

func TestUnknownTopLevelKeyPreserved(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	t.Setenv("ZEPP_CONFIG", path)
	if err := os.WriteFile(path, []byte(`{"region":"us","custom":{"x":1}}`), 0600); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if err := cfg.Save(); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(path)
	var raw map[string]any
	if err := json.Unmarshal(data, &raw); err != nil {
		t.Fatal(err)
	}
	if raw["custom"] == nil {
		t.Fatal("custom key lost")
	}
}

func TestDeleteProfile(t *testing.T) {
	t.Setenv("ZEPP_CONFIG", filepath.Join(t.TempDir(), "config.json"))
	t.Setenv("ZEPP_CONFIG_KEY", "test-key")
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	cfg.PutProfile("work", Profile{AppToken: "token-work", UserID: "1"})
	cfg.PutProfile("default", Profile{AppToken: "token-default", UserID: "2"})
	if err := cfg.Save(); err != nil {
		t.Fatal(err)
	}
	cfg.DeleteProfile("work")
	if cfg.GetProfile("work") != nil || cfg.GetProfile("default") == nil {
		t.Fatalf("profiles after delete = %+v", cfg.Profiles)
	}
	if err := cfg.Save(); err != nil {
		t.Fatal(err)
	}
	loaded, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if loaded.GetProfile("work") != nil || loaded.GetProfile("default") == nil {
		t.Fatalf("reloaded profiles = %+v", loaded.Profiles)
	}
}

func TestProfileCopiesAreIsolated(t *testing.T) {
	t.Setenv("ZEPP_CONFIG", filepath.Join(t.TempDir(), "config.json"))
	t.Setenv("ZEPP_CONFIG_KEY", "test-key")
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	cfg.PutProfile("alice", Profile{AppToken: "token-a", UserID: "1"})
	cfg.PutProfile("bob", Profile{AppToken: "token-b", UserID: "2"})
	got := cfg.GetProfile("alice")
	got.UserID = "mutated"
	got.AppToken = "mutated"
	if cfg.GetProfile("alice").UserID != "1" || cfg.GetProfile("alice").AppToken != "token-a" {
		t.Fatal("GetProfile returned a live reference")
	}
	if cfg.GetProfile("bob").UserID != "2" {
		t.Fatal("profiles are not isolated")
	}
	if cfg.GetProfile("missing") != nil {
		t.Fatal("missing profile should be nil")
	}
}

func TestEnvOverrides(t *testing.T) {
	tests := []struct {
		name      string
		days      string
		wantDays  int
		wantToken string
	}{
		{name: "apptoken and region", days: "30", wantDays: 30, wantToken: "env-token"},
		{name: "invalid days ignored", days: "nope", wantDays: 2200, wantToken: "env-token"},
		{name: "zero days ignored", days: "0", wantDays: 2200, wantToken: "env-token"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("ZEPP_CONFIG", filepath.Join(t.TempDir(), "config.json"))
			t.Setenv("ZEPP_CONFIG_KEY", "test-key")
			t.Setenv("ZEPP_APPTOKEN", "env-token")
			t.Setenv("ZEPP_USER_ID", "999")
			t.Setenv("ZEPP_REGION", "eu")
			t.Setenv("ZEPP_HISTORY_DAYS", tt.days)
			t.Setenv("ZEPP_TIMEZONE", "Asia/Tokyo")
			t.Setenv("ZEPP_API_BASE", "https://api.example")
			cfg, err := Load()
			if err != nil {
				t.Fatal(err)
			}
			if cfg.Region != "eu" || cfg.Days != tt.wantDays {
				t.Fatalf("config = %+v", cfg)
			}
			p := cfg.GetProfile("default")
			if p == nil || p.AppToken != tt.wantToken || p.UserID != "999" || p.Region != "eu" || p.Timezone != "Asia/Tokyo" || p.APIBase != "https://api.example" {
				t.Fatalf("profile = %+v", p)
			}
		})
	}
}

func TestLoadRejectsMalformedConfig(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte("{not json"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("ZEPP_CONFIG", path)
	t.Setenv("ZEPP_APPTOKEN", "")
	if _, err := Load(); err == nil || !strings.Contains(err.Error(), "parse config") {
		t.Fatalf("Load() error = %v", err)
	}
}
