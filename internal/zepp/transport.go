package zepp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"time"
)

const (
	weightAPI = "https://api-mifit.zepp.com"
	userAgent = "zepp-mcp-go"
)

var Regions = map[string]string{
	"global": "https://api-mifit.huami.com",
	"eu":     "https://api-mifit-de2.zepp.com",
	"us":     "https://api-mifit-us2.zepp.com",
}

type Credentials struct {
	AppToken  string
	Region    string
	APIBase   string
	WeightAPI string
	UserID    string
	Timezone  string
}

type Client struct {
	creds Credentials
	http  *http.Client
	loc   *time.Location
}

type APIError struct {
	Status  int
	Message string
}

func (e *APIError) Error() string {
	if e.Status != 0 {
		return fmt.Sprintf("zepp API HTTP %d: %s", e.Status, e.Message)
	}
	return "zepp API: " + e.Message
}

func NewClient(c Credentials) *Client {
	if c.Region == "" {
		c.Region = DefaultRegion
	}
	if c.APIBase == "" {
		c.APIBase = Regions[c.Region]
	}
	if c.WeightAPI == "" {
		c.WeightAPI = os.Getenv("ZEPP_WEIGHT_API")
	}
	if c.WeightAPI == "" {
		c.WeightAPI = weightAPI
	}
	loc := time.Local
	if c.Timezone != "" && c.Timezone != "Local" {
		if l, err := time.LoadLocation(c.Timezone); err == nil {
			loc = l
		}
	}
	return &Client{
		creds: c,
		http:  &http.Client{Timeout: 30 * time.Second},
		loc:   loc,
	}
}

func responseItems(out map[string]any) []map[string]any {
	v, _ := out["items"].([]any)
	if len(v) == 0 {
		v, _ = out["data"].([]any)
	}
	rows := make([]map[string]any, 0, len(v))
	for _, raw := range v {
		if m, ok := raw.(map[string]any); ok {
			rows = append(rows, m)
		}
	}
	return rows
}

func (c *Client) getJSON(ctx context.Context, rawURL string, out any) error {
	return c.getJSONWithHeaders(ctx, rawURL, out, nil)
}

func (c *Client) getJSONWithHeaders(ctx context.Context, rawURL string, out any, headers map[string]string) error {
	var last error
	for attempt := 0; attempt < 3; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(time.Duration(attempt) * 500 * time.Millisecond):
			}
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
		if err != nil {
			return fmt.Errorf("zepp: build request")
		}
		req.Header.Set("apptoken", c.creds.AppToken)
		if headers == nil {
			req.Header.Set("appPlatform", "web")
			req.Header.Set("appname", "com.xiaomi.hm.health")
		}
		for k, v := range headers {
			req.Header.Set(k, v)
		}
		req.Header.Set("User-Agent", userAgent)
		resp, err := c.http.Do(req)
		if err != nil {
			last = sanitizeError(err)
			continue
		}
		body, readErr := io.ReadAll(resp.Body)
		resp.Body.Close()
		if readErr != nil {
			last = errors.New("zepp: read response")
			continue
		}
		if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
			return &APIError{Status: resp.StatusCode, Message: "apptoken rejected or expired"}
		}
		if resp.StatusCode >= 500 {
			last = &APIError{Status: resp.StatusCode, Message: "server error"}
			continue
		}
		if err := json.Unmarshal(body, out); err != nil {
			return &APIError{Status: resp.StatusCode, Message: "invalid JSON response"}
		}
		return nil
	}
	return last
}

func sanitizeError(err error) error {
	var ue *url.Error
	if errors.As(err, &ue) {
		return fmt.Errorf("zepp request failed: %v", ue.Err)
	}
	return errors.New("zepp request failed")
}
