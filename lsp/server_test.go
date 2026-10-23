package lsp

import (
	"context"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"go.lsp.dev/jsonrpc2"
	"go.lsp.dev/protocol"
	"go.lsp.dev/uri"

	"github.com/orbit-online/agent-memos/ql"
	"github.com/orbit-online/agent-memos/transport"
)

type testClient struct {
	protocol.UnimplementedClient
	mu    sync.Mutex
	diags map[uri.URI][]protocol.Diagnostic
	got   chan struct{}
}

func (c *testClient) PublishDiagnostics(_ context.Context, p *protocol.PublishDiagnosticsParams) error {
	c.mu.Lock()
	c.diags[p.URI] = p.Diagnostics
	c.mu.Unlock()
	select {
	case c.got <- struct{}{}:
	default:
	}
	return nil
}

const team = `-- store --
format=1.0
memo=1.0
output=1.0
name=team.memo
-- facets --
topic=What the work is about
-- terms --
topic=go Go, the language
-- style/pragmas --
filter=topic=go
-- style/instructions --
Use gofmt.
`

// The document under edit: a broken filter (line 9), a reference to the
// team store, a lookup.
const doc = `-- store --
format=1.0
memo=1.0
output=1.0
-- imports --
import=team.memo
-- errors/pragmas --
filter=topic=go
filter=topic<>x
after=team/style
-- errors/instructions --
Wrap errors. See ` + "`memo:get:topic=go`" + `.
`

func setup(t *testing.T) (protocol.Server, *testClient, uri.URI, string) {
	dir := t.TempDir()
	teamPath := filepath.Join(dir, "team.memo")
	docPath := filepath.Join(dir, "doc.memo")
	if err := os.WriteFile(teamPath, []byte(team), 0o644); err != nil {
		t.Fatal(err)
	}
	svc := transport.Service{Stores: []string{teamPath}, Env: ql.NewEnv(ql.DefaultTypes, "/home/u")}
	a, b := net.Pipe()
	ctx := context.Background()
	go Serve(ctx, svc, a)
	c := &testClient{diags: map[uri.URI][]protocol.Diagnostic{}, got: make(chan struct{}, 1)}
	_, conn, server := protocol.NewClient(ctx, c, jsonrpc2.NewStream(b))
	t.Cleanup(func() { conn.Close() })
	if _, err := server.Initialize(ctx, &protocol.InitializeParams{}); err != nil {
		t.Fatal(err)
	}
	u := uri.File(docPath)
	if err := server.DidOpen(ctx, &protocol.DidOpenTextDocumentParams{TextDocument: protocol.TextDocumentItem{URI: u, Text: doc}}); err != nil {
		t.Fatal(err)
	}
	return server, c, u, teamPath
}

func TestDiagnostics(t *testing.T) {
	_, c, u, _ := setup(t)
	deadline := time.After(5 * time.Second)
	for {
		c.mu.Lock()
		ds, ok := c.diags[u]
		c.mu.Unlock()
		if ok {
			var got []string
			for _, d := range ds {
				got = append(got, string(d.Code.(protocol.String)))
				if d.Code == protocol.String("pragmas") {
					if d.Range.Start.Line != 8 || d.Range.Start.Character != 12 || d.Range.End.Character != 14 {
						t.Errorf("pragmas range %+v, want line 8, characters 12 to 14", d.Range)
					}
				}
			}
			if !strings.Contains(strings.Join(got, " "), "pragmas") {
				t.Errorf("diagnostics %v, want a pragmas problem", got)
			}
			return
		}
		select {
		case <-c.got:
		case <-deadline:
			t.Fatal("no diagnostics")
		}
	}
}

func TestFeatures(t *testing.T) {
	server, _, u, teamPath := setup(t)
	ctx := context.Background()
	tdp := func(line, char uint32) protocol.TextDocumentPositionParams {
		return protocol.TextDocumentPositionParams{TextDocument: protocol.TextDocumentIdentifier{URI: u}, Position: protocol.Position{Line: line, Character: char}}
	}
	labels := func(line, char uint32) []string {
		res, err := server.Completion(ctx, &protocol.CompletionParams{TextDocumentPositionParams: tdp(line, char)})
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, it := range res.(*protocol.CompletionList).Items {
			out = append(out, it.Label)
		}
		return out
	}
	// filter=topic=| completes topic's values.
	if got := labels(7, 13); !strings.Contains(strings.Join(got, " "), "go") {
		t.Errorf("values %v, want go", got)
	}
	// filter=| completes attribute names.
	if got := labels(7, 7); !strings.Contains(strings.Join(got, " "), "topic") {
		t.Errorf("names %v, want topic", got)
	}
	// after=| completes references into the imported store.
	if got := labels(9, 6); !strings.Contains(strings.Join(got, " "), "team/style") {
		t.Errorf("refs %v, want team/style", got)
	}
	hover := func(line, char uint32) string {
		h, err := server.Hover(ctx, &protocol.HoverParams{TextDocumentPositionParams: tdp(line, char)})
		if err != nil || h == nil {
			t.Fatalf("hover %d:%d: %v %v", line, char, h, err)
		}
		return h.Contents.(*protocol.MarkupContent).Value
	}
	if got := hover(7, 8); !strings.Contains(got, "What the work is about") {
		t.Errorf("hover on topic: %q", got)
	}
	if got := hover(7, 14); !strings.Contains(got, "Go, the language") {
		t.Errorf("hover on go: %q", got)
	}
	if got := hover(9, 8); !strings.Contains(got, "Use gofmt.") {
		t.Errorf("hover on team/style: %q", got)
	}
	if got := hover(11, 22); !strings.Contains(got, "SCOPE: topic=go") || !strings.Contains(got, "Use gofmt.") {
		t.Errorf("hover on the lookup: %q", got)
	}
	def, err := server.Definition(ctx, &protocol.DefinitionParams{TextDocumentPositionParams: tdp(9, 8)})
	if err != nil {
		t.Fatal(err)
	}
	if l := def.(*protocol.Location); l.URI != uri.File(teamPath) || l.Range.Start.Line != 9 {
		t.Errorf("definition %+v, want %s line 9", l, teamPath)
	}
	toks, err := server.SemanticTokensFull(ctx, &protocol.SemanticTokensParams{TextDocument: protocol.TextDocumentIdentifier{URI: u}})
	if err != nil {
		t.Fatal(err)
	}
	if len(toks.Data) == 0 || len(toks.Data)%5 != 0 {
		t.Errorf("%d semantic token integers", len(toks.Data))
	}
}

// Tokens on one line never overlap, and stay inside the line.
func TestTokensInOrder(t *testing.T) {
	lines := strings.Split(doc, "\n")
	prev := token{line: -1}
	for _, tk := range tokens(doc) {
		if tk.end > len(lines[tk.line]) || tk.start >= tk.end {
			t.Errorf("token %+v outside %q", tk, lines[tk.line])
		}
		if tk.line == prev.line && tk.start < prev.end {
			t.Errorf("token %+v overlaps %+v", tk, prev)
		}
		prev = tk
	}
}
