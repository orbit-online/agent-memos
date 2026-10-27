package transport

import (
	"context"
	"encoding/json"
	"runtime/debug"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type getInput struct {
	Notification string `json:"notification" jsonschema:"N of the lookup memo:get:N, as written, e.g. topic=memos activity=coding"`
}

type listInput struct {
	Name string `json:"name,omitempty" jsonschema:"N of the lookup memo:list:N; leave it out for memo:list"`
}

func text(b []byte) *mcp.CallToolResult {
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: string(b)}}}
}

// mcpCall is svc for one call through MCP: its injectors see the call's
// `_meta` from protocol version 2026-07-28 on.
func mcpCall(svc Service, req *mcp.CallToolRequest) Service {
	svc.Caller.Transport = "mcp"
	if req == nil || req.Params == nil || req.Params.GetMeta() == nil || req.ProtocolVersion() < "2026-07-28" {
		return svc
	}
	if b, err := json.Marshal(req.Params.GetMeta()); err == nil {
		svc.Caller.MCPMeta = string(b)
	}
	return svc
}

// NewMCP returns an MCP server with the tools get and list over svc. It
// loads the stores on every call, so edits show up without a restart.
// JSON strings carry only UTF-8, which txtar stores and the calls they
// arrive in already are, so no byte of an answer is changed.
func NewMCP(svc Service) *mcp.Server {
	version := "devel"
	if bi, ok := debug.ReadBuildInfo(); ok {
		version = bi.Main.Version
	}
	s := mcp.NewServer(&mcp.Implementation{Name: "memo", Version: version}, nil)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "get",
		Description: "Carries out the lookup `memo:get:N`: the instructions that cover the notification N.",
	}, func(_ context.Context, req *mcp.CallToolRequest, in getInput) (*mcp.CallToolResult, any, error) {
		return text(mcpCall(svc, req).Get([]byte(in.Notification))), nil, nil
	})
	mcp.AddTool(s, &mcp.Tool{
		Name:        "list",
		Description: "Carries out the lookup `memo:list` (no name) or `memo:list:N`: the attribute names to pass, or the values of N.",
	}, func(_ context.Context, req *mcp.CallToolRequest, in listInput) (*mcp.CallToolResult, any, error) {
		if err := CheckName(in.Name); err != nil {
			return nil, nil, err
		}
		return text(mcpCall(svc, req).List(in.Name)), nil, nil
	})
	return s
}

// ServeMCP serves NewMCP over stdio until the client disconnects.
func ServeMCP(ctx context.Context, svc Service) error {
	return NewMCP(svc).Run(ctx, &mcp.StdioTransport{})
}
