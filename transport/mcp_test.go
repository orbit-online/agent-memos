package transport

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestMCP(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a.memo")
	store := "-- store/properties --\nversion=1.0\nname=a.memo\n-- go/pragmas --\nfilter=topic=go activity=coding\n-- go/instructions --\nWrap errors.\n"
	if err := os.WriteFile(path, []byte(store), 0o644); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	st, ct := mcp.NewInMemoryTransports()
	server := NewMCP(New([]string{path}, nil))
	if _, err := server.Connect(ctx, st, nil); err != nil {
		t.Fatal(err)
	}
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test"}, nil).Connect(ctx, ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer cs.Close()
	if got := cs.InitializeResult().Instructions; !strings.Contains(got, "topic=memo") {
		t.Errorf("instructions %q, want them to start on topic=memo", got)
	}
	for _, c := range []struct {
		tool string
		args map[string]any
		want string
	}{
		{"get", map[string]any{"notification": "topic=go activity=coding"}, "OK\n\nSCOPE: topic=go activity=coding\nWrap errors.\n"},
		{"get", map[string]any{"notification": "topic==go"}, "MALFORMED: syntax: topic==go\n"},
		{"list", map[string]any{}, "OK\n\ntopic\nactivity\n"},
		{"list", map[string]any{"name": "topic"}, "OK\n\ntopic\ntopic=go\n"},
	} {
		res, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: c.tool, Arguments: c.args})
		if err != nil {
			t.Fatal(err)
		}
		if got := res.Content[0].(*mcp.TextContent).Text; got != c.want {
			t.Errorf("%s %v: %q, want %q", c.tool, c.args, got, c.want)
		}
	}
}

// The list tool's name is an attribute name; any other is a tool error.
func TestMCPListName(t *testing.T) {
	ctx := context.Background()
	st, ct := mcp.NewInMemoryTransports()
	if _, err := NewMCP(New([]string{filepath.Join(t.TempDir(), "a.memo")}, nil)).Connect(ctx, st, nil); err != nil {
		t.Fatal(err)
	}
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test"}, nil).Connect(ctx, ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer cs.Close()
	for _, name := range []string{"a=b", "n x", "a*", "`a`"} {
		res, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "list", Arguments: map[string]any{"name": name}})
		if err != nil {
			t.Fatal(err)
		}
		if !res.IsError {
			t.Errorf("list %q: %q, want a tool error", name, res.Content[0].(*mcp.TextContent).Text)
		}
	}
}

// An MCP call's injectors see the transport mcp and, from protocol
// version 2026-07-28 on, the call's _meta.
func TestMCPInjectorEnvironment(t *testing.T) {
	path := injectorStore(t)
	ctx := context.Background()
	st, ct := mcp.NewInMemoryTransports()
	if _, err := NewMCP(New([]string{path}, nil)).Connect(ctx, st, nil); err != nil {
		t.Fatal(err)
	}
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test"}, nil).Connect(ctx, ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer cs.Close()
	for _, c := range []struct {
		meta mcp.Meta
		want []string
	}{
		{nil, []string{"MCP."}},
		{mcp.Meta{"k": "v"}, []string{"MCP.", "Meta."}},
	} {
		res, err := cs.CallTool(ctx, &mcp.CallToolParams{Meta: c.meta, Name: "get", Arguments: map[string]any{"notification": ""}})
		if err != nil {
			t.Fatal(err)
		}
		got := res.Content[0].(*mcp.TextContent).Text
		for _, m := range []string{"CLI.", "MCP.", "Meta."} {
			if strings.Contains(got, m) != slices.Contains(c.want, m) {
				t.Errorf("meta %v: %q, want the memos %v", c.meta, got, c.want)
			}
		}
	}
}
