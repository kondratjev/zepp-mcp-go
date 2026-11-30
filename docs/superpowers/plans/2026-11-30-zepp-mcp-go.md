# Zepp MCP Server (Go) — Implementation Plan

Spec: `docs/superpowers/specs/2026-11-30-zepp-mcp-go-design.md`

## Architecture

- `internal/zepp` — HTTP client, parsing, normalized models, analytics.
- `internal/config` — persistent profiles, env overrides, AES-GCM.
- `internal/api` — MCP server state, snapshot cache, redaction.
- `internal/tools` — 14 read-only tools.
- `cmd/zepp-mcp` — stdio/HTTP entrypoint.

## Task 1 — Module and client

Files: `go.mod`, `internal/zepp/types.go`, `client.go`, `parse.go`, `client_test.go`.

Interfaces:

```go
type Credentials struct { AppToken, Region, APIBase, UserID, Timezone string }
type Session struct { UserID, Region, APIBase string }
type Client struct { ... }
func NewClient(c Credentials) *Client
func (c *Client) Profile(ctx context.Context) (Profile, error)
func (c *Client) Sync(ctx context.Context, days int) (Snapshot, error)
```

Tests: fake server for band summary/detail, workouts, weight; token header; UID discovery; sleep/HR/body parsing.

Check: `go test ./internal/zepp` fails, implement, passes.

## Task 2 — Analytics

Files: `analytics.go`, `analytics_test.go`.

`FilterDailies`, `BuildTrend`, `ComparePeriods`; weekly buckets; inclusive dates; null slope with <2 points.

## Task 3 — Config

Files: `internal/config/config.go`, `seal.go`, test.

Defaults: region `global`, 2200 days, profile `default`. Env: `ZEPP_APPTOKEN`, `ZEPP_USER_ID`, `ZEPP_REGION`, `ZEPP_API_BASE`, `ZEPP_HISTORY_DAYS`, `ZEPP_TIMEZONE`, `ZEPP_CONFIG`, `ZEPP_CONFIG_KEY`, `ZEPP_CONFIG_KEY_FILE`.

Check: round-trip, modes, encryption, unknown keys preserved.

## Task 4 — API state and cache

Files: `internal/api/server.go`, test.

`New`, `NewWithConfig`, `Snapshot`, `Refresh`, `Setup`, `AuthStatus`, `WithUser`, `UserID`, `ToolResult`, `ErrorResult`, `Redact`. Five-minute cache. Setup validates token by calling Profile and persists UID.

## Task 5 — Tools

Files: `internal/tools/register.go`, `tools.go`, `tools_test.go`.

14 tools; all read-only except `setup_credentials`. Register in `RegisterAll`. In-memory MCP test checks names, annotations, setup, daily summary.

## Task 6 — Entrypoint

Files: `cmd/zepp-mcp/main.go`, `main_test.go`.

Stdio default, HTTP `PORT`, `/healthz`, `X-MCP-User`, 2m write timeout, 14-tool assertion.

## Task 7 — Docs and release

`README.md`, `.env.example`, `.gitignore`, `LICENSE`, `Dockerfile`, `Dockerfile.goreleaser`, `.goreleaser.yml`, `.dockerignore`, `.github/workflows/{ci,release}.yml`, `server.json`, `glama.json`, `docker-compose.yml`, `scripts/deploy.sh`.

## Task 8 — Verification

`gofmt -l .`, `go vet ./...`, `go test ./...`, `go test -race ./...`, `go build ./...`, Docker build, stdio/HTTP smoke.

## Review Focus

- Apptoken never appears in responses, logs or errors.
- Base64/dict/string summary variants parse.
- Minute HR offsets use local day start.
- Weekly trend excludes days without the metric.
- Date windows and pagination are inclusive and deterministic.
