package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"

	"github.com/kondratjev/zepp-mcp-go/internal/zepp"
)

type Profile struct {
	AppToken string `json:"appToken,omitempty"`
	UserID   string `json:"userId,omitempty"`
	Region   string `json:"region,omitempty"`
	APIBase  string `json:"apiBase,omitempty"`
	Timezone string `json:"timezone,omitempty"`
}

type Config struct {
	Region   string             `json:"region"`
	Days     int                `json:"historyDays"`
	Profiles map[string]Profile `json:"profiles"`

	path string
	key  []byte
	mu   sync.Mutex
	raw  map[string]json.RawMessage
}

func Path() string {
	if p := strings.TrimSpace(os.Getenv("ZEPP_CONFIG")); p != "" {
		return p
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ".zepp-mcp/config.json"
	}
	return filepath.Join(home, ".zepp-mcp", "config.json")
}

func Load() (*Config, error) {
	path := Path()
	cfg := &Config{Region: zepp.DefaultRegion, Days: zepp.DefaultDays, path: path, raw: map[string]json.RawMessage{}, Profiles: map[string]Profile{}}
	key, err := configKey()
	if err != nil {
		return nil, err
	}
	cfg.key = key

	data, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("read config: %w", err)
	}
	if err == nil {
		if err := checkPermissions(path); err != nil {
			return nil, err
		}
		_ = json.Unmarshal(data, &cfg.raw)
		if err := json.Unmarshal(data, cfg); err != nil {
			return nil, fmt.Errorf("parse config: %w", err)
		}
	}
	if cfg.Region == "" {
		cfg.Region = zepp.DefaultRegion
	}
	if cfg.Days <= 0 {
		cfg.Days = zepp.DefaultDays
	}
	if cfg.Profiles == nil {
		cfg.Profiles = map[string]Profile{}
	}
	for name, profile := range cfg.Profiles {
		if profile.Region == "" {
			profile.Region = cfg.Region
		}
		if profile.Timezone == "" {
			profile.Timezone = "Local"
		}
		if err := openProfile(&profile, cfg.key); err != nil {
			return nil, fmt.Errorf("profile %q: %w", name, err)
		}
		cfg.Profiles[name] = profile
	}

	if v := os.Getenv("ZEPP_REGION"); v != "" {
		cfg.Region = v
	}
	if v := os.Getenv("ZEPP_HISTORY_DAYS"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			cfg.Days = n
		}
	}
	token := os.Getenv("ZEPP_APPTOKEN")
	if token == "" {
		return cfg, nil
	}
	p := cfg.Profiles["default"]
	p.AppToken = token
	if v := os.Getenv("ZEPP_USER_ID"); v != "" {
		p.UserID = v
	}
	if v := os.Getenv("ZEPP_API_BASE"); v != "" {
		p.APIBase = v
	}
	if v := os.Getenv("ZEPP_TIMEZONE"); v != "" {
		p.Timezone = v
	}
	if p.Region == "" {
		p.Region = cfg.Region
	}
	cfg.Profiles["default"] = p
	return cfg, nil
}

func (c *Config) Path() string { return c.path }

func (c *Config) GetProfile(name string) *Profile {
	c.mu.Lock()
	defer c.mu.Unlock()
	p, ok := c.Profiles[name]
	if !ok {
		return nil
	}
	copy := p
	return &copy
}

func (c *Config) PutProfile(name string, p Profile) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.Profiles == nil {
		c.Profiles = map[string]Profile{}
	}
	c.Profiles[name] = p
}

func (c *Config) DeleteProfile(name string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.Profiles, name)
}

func (c *Config) Save() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.raw == nil {
		c.raw = map[string]json.RawMessage{}
	}
	put := func(key string, v any) error {
		b, err := json.Marshal(v)
		if err != nil {
			return err
		}
		c.raw[key] = b
		return nil
	}
	if err := put("region", c.Region); err != nil {
		return err
	}
	if err := put("historyDays", c.Days); err != nil {
		return err
	}
	sealed := map[string]Profile{}
	for name, p := range c.Profiles {
		copy := p
		if err := sealProfile(&copy, c.key); err != nil {
			return err
		}
		sealed[name] = copy
	}
	if err := put("profiles", sealed); err != nil {
		return err
	}
	data, err := json.MarshalIndent(c.raw, "", "  ")
	if err != nil {
		return err
	}
	dir := filepath.Dir(c.path)
	_, statErr := os.Stat(dir)
	if errors.Is(statErr, os.ErrNotExist) {
		if err := os.MkdirAll(dir, 0700); err != nil {
			return err
		}
	} else if statErr != nil {
		return statErr
	} else if filepath.Base(dir) == ".zepp-mcp" {
		if err := os.Chmod(dir, 0700); err != nil && runtime.GOOS != "windows" {
			return err
		}
	} else if runtime.GOOS != "windows" {
		info, err := os.Stat(dir)
		if err != nil {
			return err
		}
		if info.Mode().Perm()&0022 != 0 {
			return fmt.Errorf("config directory %s must not be group/world writable", dir)
		}
	}
	tmp, err := os.CreateTemp(dir, ".config-*.tmp")
	if err != nil {
		return err
	}
	name := tmp.Name()
	defer os.Remove(name)
	if err := tmp.Chmod(0600); err != nil {
		tmp.Close()
		return err
	}
	if _, err := tmp.Write(append(data, '\n')); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(name, c.path)
}

func checkPermissions(path string) error {
	if runtime.GOOS == "windows" {
		return nil
	}
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	if info.Mode().Perm()&0077 != 0 {
		return fmt.Errorf("config %s permissions must be 0600", path)
	}
	dir, err := os.Stat(filepath.Dir(path))
	if err != nil {
		return err
	}
	if dir.Mode().Perm()&0022 != 0 {
		return fmt.Errorf("config directory %s must not be group/world writable", filepath.Dir(path))
	}
	return nil
}
