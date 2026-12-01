package tools

import (
	"context"
	"sort"
	"strings"

	"github.com/kondratjev/zepp-mcp-go/internal/api"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type rawInput struct {
	Collection string `json:"collection"`
	Limit      int    `json:"limit,omitempty"`
	Offset     int    `json:"offset,omitempty"`
}

func registerRaw(s *api.Server) {
	mcp.AddTool(s.MCP(), &mcp.Tool{Name: "get_raw_collection", Description: "Read-only. Redacted raw Zepp payloads for band, heart_rate, workouts or body.", Annotations: readOnly()}, func(ctx context.Context, _ *mcp.CallToolRequest, in rawInput) (*mcp.CallToolResult, any, error) {
		snap, err := s.Snapshot(ctx, false)
		if err != nil {
			return snapshotError(err)
		}
		value, ok := snap.Raw[in.Collection]
		if !ok {
			keys := make([]string, 0, len(snap.Raw))
			for k := range snap.Raw {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			return api.ErrorResult("unknown_collection", "unknown collection "+in.Collection, "Use one of: "+strings.Join(keys, ", "))
		}
		arr, isArray := value.([]any)
		if !isArray {
			return api.ToolResult(map[string]any{"collection": in.Collection, "data": value})
		}
		limit := in.Limit
		if limit <= 0 {
			limit = 50
		}
		if limit > 1000 {
			limit = 1000
		}
		offset := in.Offset
		if offset < 0 {
			offset = 0
		}
		start := offset
		if start > len(arr) {
			start = len(arr)
		}
		end := start + limit
		if end > len(arr) {
			end = len(arr)
		}
		return api.ToolResult(map[string]any{"collection": in.Collection, "rows": arr[start:end], "count": end - start, "total": len(arr)})
	})
}
