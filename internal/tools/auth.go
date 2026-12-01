package tools

import (
	"context"

	"github.com/kondratjev/zepp-mcp-go/internal/api"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func registerAuth(s *api.Server) {
	mcp.AddTool(s.MCP(), &mcp.Tool{Name: "check_auth_status", Description: "Read-only. Report the saved Zepp apptoken, profile, region and cache state without network access.", Annotations: readOnly()}, func(ctx context.Context, _ *mcp.CallToolRequest, _ emptyInput) (*mcp.CallToolResult, any, error) {
		return api.ToolResult(s.AuthStatus(ctx))
	})
	mcp.AddTool(s.MCP(), &mcp.Tool{Name: "setup_credentials", Description: "Save a Zepp apptoken and validate it. The apptoken comes from the apptoken cookie on user.huami.com.", Annotations: writeNonIdempotent()}, func(ctx context.Context, _ *mcp.CallToolRequest, in api.SetupInput) (*mcp.CallToolResult, any, error) {
		p, err := s.Setup(ctx, in)
		if err != nil {
			return api.ErrorResult("setup_failed", err.Error(), "Copy the apptoken cookie from https://user.huami.com/privacy2/index.html after signing in.")
		}
		return api.ToolResult(map[string]any{"profile": profileName(ctx, in.Profile), "user_id": p.UserID, "region": p.Region, "timezone": p.Timezone, "config_path": s.ConfigPath()})
	})
	mcp.AddTool(s.MCP(), &mcp.Tool{Name: "get_profile", Description: "Read-only. Return the Zepp user id, region, timezone and available data counts.", Annotations: readOnly()}, func(ctx context.Context, _ *mcp.CallToolRequest, _ emptyInput) (*mcp.CallToolResult, any, error) {
		snap, err := s.Snapshot(ctx, false)
		if err != nil {
			return snapshotError(err)
		}
		return api.ToolResult(map[string]any{"user_id": snap.UserID, "region": profileRegion(s), "days": snap.Days, "fetched_at": snap.FetchedAt, "counts": counts(snap)})
	})
}

func registerDevices(s *api.Server) {
	mcp.AddTool(s.MCP(), &mcp.Tool{Name: "list_devices", Description: "Read-only. Bound Zepp devices with model, firmware, serial and active state. Device auth keys are never returned.", Annotations: readOnly()}, func(ctx context.Context, _ *mcp.CallToolRequest, _ emptyInput) (*mcp.CallToolResult, any, error) {
		rows, err := s.Devices(ctx)
		if err != nil {
			return api.ErrorResult("devices_failed", err.Error(), "The apptoken may be expired; run setup_credentials with a fresh token.")
		}
		return api.ToolResult(map[string]any{"devices": rows, "count": len(rows)})
	})
}

func profileName(ctx context.Context, explicit string) string {
	if explicit != "" {
		return explicit
	}
	if v := api.UserID(ctx); v != "" {
		return v
	}
	return "default"
}

func profileRegion(s *api.Server) string {
	return s.Region()
}
