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
