package transport

import (
	"context"
	"os"
	"path/filepath"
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
