package tools

import (
	"github.com/kondratjev/zepp-mcp-go/internal/api"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type emptyInput struct{}

func readOnly() *mcp.ToolAnnotations {
	return &mcp.ToolAnnotations{ReadOnlyHint: true, IdempotentHint: true}
}

func writeNonIdempotent() *mcp.ToolAnnotations {
	return &mcp.ToolAnnotations{ReadOnlyHint: false, IdempotentHint: false}
}

func RegisterAll(s *api.Server) {
	registerAuth(s)
	registerHealth(s)
	registerAnalytics(s)
}
