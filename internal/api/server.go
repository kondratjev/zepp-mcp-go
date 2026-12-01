package api

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/kondratjev/zepp-mcp-go/internal/config"
	"github.com/kondratjev/zepp-mcp-go/internal/zepp"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"golang.org/x/sync/singleflight"
)

const defaultCacheTTL = 5 * time.Minute

type SetupInput struct {
	AppToken string `json:"apptoken"`
	UserID   string `json:"user_id,omitempty"`
	Region   string `json:"region,omitempty"`
	Timezone string `json:"timezone,omitempty"`
	Profile  string `json:"profile,omitempty"`
}

type AuthStatus struct {
	Configured   bool   `json:"configured"`
	Profile      string `json:"profile"`
	Region       string `json:"region"`
	UserID       string `json:"user_id,omitempty"`
	TokenPresent bool   `json:"token_present"`
	ConfigPath   string `json:"config_path"`
	CacheAgeSecs int64  `json:"cache_age_seconds"`
	Message      string `json:"message,omitempty"`
}

type Server struct {
	mcp   *mcp.Server
	cfg   *config.Config
	cfgMu sync.Mutex

	statesMu sync.Mutex
	states   map[string]*accountState
	ttl      time.Duration
}

type accountState struct {
	mu        sync.Mutex
	snapshot  *zepp.Snapshot
	fetchedAt time.Time
	lastErr   error
	flight    singleflight.Group
}

type userKey struct{}

func WithUser(ctx context.Context, user string) context.Context {
	return context.WithValue(ctx, userKey{}, user)
}

func UserID(ctx context.Context) string {
	if v, ok := ctx.Value(userKey{}).(string); ok {
		return v
	}
	return ""
}

func New(s *mcp.Server) (*Server, error) {
	cfg, err := config.Load()
	if err != nil {
		return nil, err
	}
	return NewWithConfig(s, cfg), nil
}

func NewWithConfig(s *mcp.Server, cfg *config.Config) *Server {
	ttl := defaultCacheTTL
	if v := strings.TrimSpace(os.Getenv("ZEPP_CACHE_TTL")); v != "" {
		if d, err := time.ParseDuration(v); err == nil && d > 0 {
			ttl = d
		}
	}
	return &Server{mcp: s, cfg: cfg, states: map[string]*accountState{}, ttl: ttl}
}

func (s *Server) MCP() *mcp.Server   { return s.mcp }
func (s *Server) ConfigPath() string { return s.cfg.Path() }

func (s *Server) state(name string) *accountState {
	s.statesMu.Lock()
	defer s.statesMu.Unlock()
	st, ok := s.states[name]
	if !ok {
		st = &accountState{}
		s.states[name] = st
	}
	return st
}

func (s *Server) Snapshot(ctx context.Context, refresh bool) (*zepp.Snapshot, error) {
	name := profileName(ctx)
	st := s.state(name)
	if !refresh {
		st.mu.Lock()
		if st.snapshot == nil {
			if snap := s.loadSnapshot(name); snap != nil {
				st.snapshot = snap
				st.fetchedAt = snap.FetchedAt
			}
		}
		if st.snapshot != nil && time.Since(st.fetchedAt) < s.ttl {
			snap := st.snapshot
			st.mu.Unlock()
			return snap, nil
		}
		st.mu.Unlock()
	}
	ch := st.flight.DoChan("snapshot", func() (any, error) {
		return s.fetch(context.WithoutCancel(ctx), name)
	})
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case res := <-ch:
		if res.Err != nil {
			return nil, res.Err
		}
		return res.Val.(*zepp.Snapshot), nil
	}
}

func (s *Server) Refresh(ctx context.Context) (*zepp.Snapshot, error) {
	return s.Snapshot(ctx, true)
}

func (s *Server) fetch(ctx context.Context, name string) (*zepp.Snapshot, error) {
	s.cfgMu.Lock()
	region := s.cfg.Region
	days := s.cfg.Days
	s.cfgMu.Unlock()
	profile := s.cfg.GetProfile(name)
	if profile == nil || profile.AppToken == "" {
		return nil, fmt.Errorf("unknown profile %q: call setup_credentials", name)
	}
	client := zepp.NewClient(zepp.Credentials{AppToken: profile.AppToken, Region: profile.Region, APIBase: profile.APIBase, UserID: profile.UserID, Timezone: profile.Timezone})
	profileInfo, err := client.Profile(ctx)
	if err != nil {
		return nil, err
	}
	previous := s.previousSnapshot(name)
	if previous != nil && previous.UserID != "" && profileInfo.UserID != "" && previous.UserID != profileInfo.UserID {
		previous = nil
	}
	from := incrementalStart(previous, days)
	var snap zepp.Snapshot
	if !from.IsZero() {
		snap, err = client.SyncFrom(ctx, days, from)
		if err == nil {
			snap = zepp.MergeSnapshots(*previous, snap)
		}
	} else {
		snap, err = client.Sync(ctx, days)
	}
	if err != nil {
		return nil, err
	}
	profile.UserID = snap.UserID
	if profile.Region == "" {
		profile.Region = region
	}
	s.cfg.PutProfile(name, *profile)
	_ = s.cfg.Save()

	st := s.state(name)
	st.mu.Lock()
	st.snapshot = &snap
	st.fetchedAt = time.Now()
	st.lastErr = nil
	st.mu.Unlock()
	s.saveSnapshot(name, &snap)
	return &snap, nil
}

func (s *Server) previousSnapshot(name string) *zepp.Snapshot {
	st := s.state(name)
	st.mu.Lock()
	snap := st.snapshot
	st.mu.Unlock()
	if snap != nil {
		return snap
	}
	return s.loadSnapshot(name)
}

func incrementalStart(previous *zepp.Snapshot, days int) time.Time {
	if previous == nil || previous.FetchedAt.IsZero() || previous.Days < days {
		return time.Time{}
	}
	// Overlap two days so late sleep and workout writes are picked up.
	return previous.FetchedAt.AddDate(0, 0, -2)
}

func (s *Server) snapshotPath(name string) string {
	encoded := base64.RawURLEncoding.EncodeToString([]byte(name))
	return filepath.Join(filepath.Dir(s.cfg.Path()), "snapshots", encoded+".json")
}

func (s *Server) loadSnapshot(name string) *zepp.Snapshot {
	data, err := os.ReadFile(s.snapshotPath(name))
	if err != nil {
		return nil
	}
	var snap zepp.Snapshot
	if json.Unmarshal(data, &snap) != nil || snap.FetchedAt.IsZero() {
		return nil
	}
	if p := s.cfg.GetProfile(name); p != nil && p.UserID != "" && snap.UserID != "" && p.UserID != snap.UserID {
		return nil
	}
	return &snap
}

func (s *Server) saveSnapshot(name string, snap *zepp.Snapshot) {
	if p := s.cfg.GetProfile(name); p == nil || p.UserID != "" && snap.UserID != "" && p.UserID != snap.UserID {
		return
	}
	data, err := json.Marshal(snap)
	if err != nil {
		return
	}
	path := s.snapshotPath(name)
	dir := filepath.Dir(path)
	if os.MkdirAll(dir, 0o700) != nil {
		return
	}
	tmp, err := os.CreateTemp(dir, ".snapshot-*")
	if err != nil {
		return
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if tmp.Chmod(0o600) != nil {
		tmp.Close()
		return
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return
	}
	if tmp.Close() != nil {
		return
	}
	_ = os.Rename(tmpName, path)
}

func (s *Server) removeSnapshot(name string) {
	_ = os.Remove(s.snapshotPath(name))
}

func (s *Server) Region() string {
	s.cfgMu.Lock()
	defer s.cfgMu.Unlock()
	return s.cfg.Region
}

func (s *Server) clientFor(ctx context.Context) (*zepp.Client, error) {
	name := profileName(ctx)
	profile := s.cfg.GetProfile(name)
	if profile == nil || profile.AppToken == "" {
		return nil, fmt.Errorf("unknown profile %q: call setup_credentials", name)
	}
	return zepp.NewClient(zepp.Credentials{AppToken: profile.AppToken, Region: profile.Region, APIBase: profile.APIBase, UserID: profile.UserID, Timezone: profile.Timezone}), nil
}

func (s *Server) WorkoutDetail(ctx context.Context, trackID, source string) (map[string]any, error) {
	client, err := s.clientFor(ctx)
	if err != nil {
		return nil, err
	}
	return client.WorkoutDetail(ctx, trackID, source)
}

func (s *Server) Devices(ctx context.Context) ([]zepp.Device, error) {
	client, err := s.clientFor(ctx)
	if err != nil {
		return nil, err
	}
	return client.Devices(ctx)
}

func (s *Server) WorkoutTrack(ctx context.Context, trackID, source string) (zepp.WorkoutTrack, error) {
	var start time.Time
	if snap, err := s.Snapshot(ctx, false); err == nil {
		for _, w := range snap.Workouts {
			if w.ID != trackID {
				continue
			}
			if source == "" {
				source = w.Source
			}
			start = w.StartAt
			break
		}
	}
	client, err := s.clientFor(ctx)
	if err != nil {
		return zepp.WorkoutTrack{}, err
	}
	return client.WorkoutTrack(ctx, trackID, source, start)
}

func (s *Server) WorkoutAnalytics(ctx context.Context, trackID, source string, splitMeters float64) (zepp.WorkoutAnalytics, error) {
	var workout zepp.Workout
	if snap, err := s.Snapshot(ctx, false); err == nil {
		for _, w := range snap.Workouts {
			if w.ID == trackID {
				workout = w
				if source == "" {
					source = w.Source
				}
				break
			}
		}
	}
	detail, err := s.WorkoutDetail(ctx, trackID, source)
	if err != nil {
		return zepp.WorkoutAnalytics{}, err
	}
	if workout.ID == "" {
		workout = zepp.Workout{ID: trackID, Source: source}
	}
	return zepp.ParseWorkoutAnalytics(detail, workout, splitMeters)
}

func (s *Server) Stress(ctx context.Context, from, to string) ([]zepp.Stress, error) {
	client, err := s.clientFor(ctx)
	if err != nil {
		return nil, err
	}
	return client.Stress(ctx, from, to)
}

func (s *Server) TrainingLoad(ctx context.Context, from, to string) ([]zepp.TrainingLoad, error) {
	client, err := s.clientFor(ctx)
	if err != nil {
		return nil, err
	}
	return client.TrainingLoad(ctx, from, to)
}

func (s *Server) SportLoad(ctx context.Context, from, to string) ([]zepp.SportLoad, error) {
	client, err := s.clientFor(ctx)
	if err != nil {
		return nil, err
	}
	return client.SportLoad(ctx, from, to)
}

func (s *Server) SpO2(ctx context.Context, from, to string) ([]zepp.SpO2, error) {
	client, err := s.clientFor(ctx)
	if err != nil {
		return nil, err
	}
	return client.SpO2(ctx, from, to)
}

func (s *Server) PAI(ctx context.Context, from, to string) ([]zepp.PAI, error) {
	client, err := s.clientFor(ctx)
	if err != nil {
		return nil, err
	}
	return client.PAI(ctx, from, to)
}

func (s *Server) SkinTemperature(ctx context.Context, from, to string) ([]zepp.SkinTemperature, error) {
	client, err := s.clientFor(ctx)
	if err != nil {
		return nil, err
	}
	return client.SkinTemperature(ctx, from, to)
}

func (s *Server) Readiness(ctx context.Context, from, to string) ([]zepp.Readiness, error) {
	client, err := s.clientFor(ctx)
	if err != nil {
		return nil, err
	}
	return client.Readiness(ctx, from, to)
}

func (s *Server) HRV(ctx context.Context, from, to string) ([]zepp.HRVDay, error) {
	client, err := s.clientFor(ctx)
	if err != nil {
		return nil, err
	}
	return client.HRV(ctx, from, to)
}

func (s *Server) RespiratoryRate(ctx context.Context, from, to string) ([]zepp.RespiratoryDay, error) {
	client, err := s.clientFor(ctx)
	if err != nil {
		return nil, err
	}
	return client.RespiratoryRate(ctx, from, to)
}

func (s *Server) BodyCharge(ctx context.Context, from, to string) ([]zepp.BodyChargeDay, error) {
	client, err := s.clientFor(ctx)
	if err != nil {
		return nil, err
	}
	return client.BodyCharge(ctx, from, to)
}

func (s *Server) SleepBreathing(ctx context.Context, from, to string) ([]zepp.SleepBreathing, error) {
	client, err := s.clientFor(ctx)
	if err != nil {
		return nil, err
	}
	return client.SleepBreathing(ctx, from, to)
}

func (s *Server) DailyHealth(ctx context.Context, from, to string) ([]zepp.DailyHealth, error) {
	client, err := s.clientFor(ctx)
	if err != nil {
		return nil, err
	}
	return client.DailyHealth(ctx, from, to)
}

func (s *Server) HealthEvents(ctx context.Context, eventType, subType, from, to, version string, limit int) ([]map[string]any, error) {
	client, err := s.clientFor(ctx)
	if err != nil {
		return nil, err
	}
	return client.HealthEvents(ctx, eventType, subType, from, to, version, limit)
}

func (s *Server) VO2Max(ctx context.Context, from, to string) ([]map[string]any, error) {
	client, err := s.clientFor(ctx)
	if err != nil {
		return nil, err
	}
	return client.VO2Max(ctx, from, to)
}

func (s *Server) Setup(ctx context.Context, in SetupInput) (config.Profile, error) {
	token := strings.TrimSpace(in.AppToken)
	if token == "" {
		return config.Profile{}, errors.New("apptoken is required")
	}
	region := in.Region
	if region == "" {
		region = s.cfg.Region
	}
	if _, ok := zepp.Regions[region]; !ok {
		return config.Profile{}, fmt.Errorf("unsupported region %q (global, eu, us)", region)
	}
	name := in.Profile
	if name == "" {
		name = profileName(ctx)
	}
	if name == "" {
		name = "default"
	}
	timezone := in.Timezone
	if timezone == "" {
		timezone = "Local"
	}
	base := strings.TrimSpace(os.Getenv("ZEPP_API_BASE"))
	client := zepp.NewClient(zepp.Credentials{AppToken: token, Region: region, APIBase: base, UserID: strings.TrimSpace(in.UserID), Timezone: timezone})
	profileInfo, err := client.Profile(ctx)
	if err != nil {
		return config.Profile{}, err
	}
	p := config.Profile{AppToken: token, UserID: profileInfo.UserID, Region: region, APIBase: profileInfo.APIBase, Timezone: timezone}
	s.cfg.PutProfile(name, p)
	if err := s.cfg.Save(); err != nil {
		s.cfg.DeleteProfile(name)
		return config.Profile{}, err
	}
	st := s.state(name)
	st.mu.Lock()
	st.snapshot = nil
	st.fetchedAt = time.Time{}
	st.lastErr = nil
	st.mu.Unlock()
	s.removeSnapshot(name)
	return p, nil
}

func (s *Server) AuthStatus(ctx context.Context) AuthStatus {
	name := profileName(ctx)
	s.cfgMu.Lock()
	region := s.cfg.Region
	s.cfgMu.Unlock()
	status := AuthStatus{Profile: name, Region: region, ConfigPath: s.cfg.Path()}
	p := s.cfg.GetProfile(name)
	if p != nil {
		status.Configured = p.AppToken != ""
		status.TokenPresent = p.AppToken != ""
		status.UserID = p.UserID
		if p.Region != "" {
			status.Region = p.Region
		}
	}
	st := s.state(name)
	st.mu.Lock()
	if !st.fetchedAt.IsZero() {
		status.CacheAgeSecs = int64(time.Since(st.fetchedAt).Seconds())
	}
	if st.lastErr != nil {
		status.Message = st.lastErr.Error()
	}
	st.mu.Unlock()
	if status.Configured && status.Message == "" {
		status.Message = "apptoken saved; the first read syncs data"
	}
	return status
}

func profileName(ctx context.Context) string {
	if v := strings.TrimSpace(UserID(ctx)); v != "" {
		return v
	}
	return "default"
}

func ToolResult(data any) (*mcp.CallToolResult, any, error) {
	b, err := json.Marshal(Redact(data))
	if err != nil {
		return nil, nil, err
	}
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: string(b)}}}, nil, nil
}

func ErrorResult(code, message string, hint string) (*mcp.CallToolResult, any, error) {
	errObj := map[string]any{"code": code, "message": message}
	if hint != "" {
		errObj["hint"] = hint
	}
	payload := map[string]any{"error": errObj}
	res, _, err := ToolResult(payload)
	if res != nil {
		res.IsError = true
	}
	return res, nil, err
}

var secretKeys = map[string]bool{
	"apptoken": true, "app_token": true, "token": true, "authorization": true,
	"cookie": true, "set-cookie": true, "password": true,
}

func Redact(v any) any {
	b, err := json.Marshal(v)
	if err != nil {
		return v
	}
	var out any
	if json.Unmarshal(b, &out) != nil {
		return v
	}
	return redactJSON(out)
}

func redactJSON(v any) any {
	switch x := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(x))
		for k, val := range x {
			if secretKeys[strings.ToLower(k)] {
				continue
			}
			out[k] = redactJSON(val)
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i, val := range x {
			out[i] = redactJSON(val)
		}
		return out
	default:
		return v
	}
}
