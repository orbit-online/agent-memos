package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"go.lsp.dev/jsonrpc2"
	"go.lsp.dev/protocol"
	"go.lsp.dev/uri"
	"pgregory.net/rapid"

	"github.com/orbit-online/agent-memos/internal/gen"
	"github.com/orbit-online/agent-memos/ql"
	"github.com/orbit-online/agent-memos/store"
	"github.com/orbit-online/agent-memos/txtar"
)

// lookup is a generated call: a lookup as an instruction writes it, and
// the same call as the CLI's command and arguments, which is also the
// MCP tool's name, and the tool's arguments.
type lookup struct {
	text string
	args []string
	in   map[string]any
}

// Calls all three transports carry: UTF-8, which MCP and an editor's
// document need, and without NUL, which no command-line argument holds.
// The text must read back as the one lookup.
var genLookup = rapid.Custom(func(r *rapid.T) lookup {
	if rapid.Bool().Draw(r, "get") {
		var ws []string
		for _, a := range gen.Notification.Draw(r, "n").Attrs() {
			ws = append(ws, a.String())
		}
		w := strings.Join(ws, " ")
		return lookup{"`memo:get:" + w + "`", []string{"get", "--", w}, map[string]any{"notification": w}}
	}
	if rapid.Bool().Draw(r, "named") {
		name := gen.Name.Draw(r, "name")
		return lookup{"`memo:list:" + name + "`", []string{"list", "--", name}, map[string]any{"name": name}}
	}
	return lookup{"`memo:list`", []string{"list"}, map[string]any{}}
}).Filter(func(l lookup) bool {
	ls := ql.FindLookups([]byte(l.text))
	return len(ls) == 1 && ls[0].Span.End == len(l.text) && carried(l.text)
})

func carried(s string) bool { return utf8.ValidString(s) && !strings.ContainsAny(s, "\x00") }

// genStores draws two stores of memos m0, m1, ... with filters from
// gen.Constraint and before references within their store, cycles
// included.
func genStores(r *rapid.T, paths []string) []*store.Store {
	var out []*store.Store
	i := 0
	for _, p := range paths {
		s := &store.Store{Source: p, Version: store.Versions[0]}
		n := rapid.IntRange(0, 3).Draw(r, "memos")
		for j := range n {
			m := &store.Memo{Slug: fmt.Sprintf("m%d", i+j), Instructions: fmt.Sprintf("M%d", i+j)}
			for range rapid.IntRange(0, 2).Draw(r, "filters") {
				f := ql.Filter{Constraints: rapid.SliceOfN(gen.Constraint, 1, 2).Draw(r, "constraints")}
				if g, ds := ql.ParseFilter([]byte(f.String())); len(ds) == 0 && len(ql.Check(g, ql.DefaultTypes)) == 0 && carried(f.String()) {
					m.Filters = append(m.Filters, g)
				}
			}
			if rapid.IntRange(0, 3).Draw(r, "before") == 0 {
				m.Before = append(m.Before, store.Ref{Slug: fmt.Sprintf("m%d", i+rapid.IntRange(0, n-1).Draw(r, "ref"))})
			}
			s.Memos = append(s.Memos, m)
		}
		i += n
		out = append(out, s)
	}
	return out
}

// lspClient takes the server's diagnostics and drops them.
type lspClient struct{ protocol.UnimplementedClient }

func (lspClient) PublishDiagnostics(context.Context, *protocol.PublishDiagnosticsParams) error {
	return nil
}

// pipes is a child's stdout and stdin as one stream.
type pipes struct {
	io.ReadCloser
	in io.WriteCloser
}

func (p pipes) Write(b []byte) (int, error) { return p.in.Write(b) }

func (p pipes) Close() error { p.in.Close(); return p.ReadCloser.Close() }

// The CLI (memo get, memo list), the MCP tools (memo mcp) and a hover on
// the lookup in an open document (memo lsp) give the same answer for a
// call on the same stores. What is compared is the answer's bytes: the
// CLI's stdout, the text of the tool result's one content item, and the
// hover's markdown without the code fence around it. Exit codes, MCP
// result flags and hover ranges are framing and not compared. The lookup
// that the hover needs sits in a memo of the last store without filters,
// which covers no notification, and every transport reads that store.
func TestTransportsAgree(t *testing.T) {
	bin := build(t)
	dir := t.TempDir()
	paths := []string{filepath.Join(dir, "a.memo"), filepath.Join(dir, "b.memo")}
	var flags []string
	for _, p := range paths {
		flags = append(flags, "--store="+p)
		if err := os.WriteFile(p, nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// date and time are injected from the clock, which no generated
	// filter or call names.
	env := append(os.Environ(), "HOME=/home/u", "XDG_CONFIG_HOME="+filepath.Join(dir, "config"))
	command := func(cmd string, args ...string) *exec.Cmd {
		c := exec.Command(bin, append(append([]string{cmd}, flags...), args...)...)
		c.Env = env
		return c
	}
	ctx := context.Background()

	mc, err := mcp.NewClient(&mcp.Implementation{Name: "test"}, nil).Connect(ctx, &mcp.CommandTransport{Command: command("mcp")}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer mc.Close()

	lsp := command("lsp")
	in, err := lsp.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	out, err := lsp.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := lsp.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { in.Close(); lsp.Wait() }()
	_, conn, ls := protocol.NewClient(ctx, lspClient{}, jsonrpc2.NewStream(pipes{out, in}))
	defer conn.Close()
	if _, err := ls.Initialize(ctx, &protocol.InitializeParams{}); err != nil {
		t.Fatal(err)
	}
	doc := uri.File(paths[len(paths)-1])
	version := int32(0)

	rapid.Check(t, func(r *rapid.T) {
		stores := genStores(r, paths)
		l := genLookup.Draw(r, "lookup")
		last := stores[len(stores)-1]
		last.Memos = append(last.Memos, &store.Memo{Slug: "lookup", Instructions: l.text})
		var srcs []string
		for i, s := range stores {
			src := txtar.Encode(s)
			srcs = append(srcs, string(src))
			if err := os.WriteFile(paths[i], src, 0o644); err != nil {
				r.Fatal(err)
			}
		}
		text := srcs[len(srcs)-1]
		n := slices.Index(strings.Split(text, "\n"), l.text)
		if n < 0 {
			r.Fatalf("no line %q in\n%s", l.text, text)
		}
		// The client's line: a lone carriage return, as in a filter's
		// value, ends a line too (LSP 3.17, Text Documents).
		before := strings.Join(strings.Split(text, "\n")[:n], "\n")
		line := n + strings.Count(before, "\r") - strings.Count(before, "\r\n")

		cliOut, err := command(l.args[0], l.args[1:]...).Output()
		var exit *exec.ExitError
		if err != nil && !errors.As(err, &exit) {
			r.Fatal(err)
		}
		cli := string(cliOut)

		res, err := mc.CallTool(ctx, &mcp.CallToolParams{Name: l.args[0], Arguments: l.in})
		if err != nil {
			r.Fatal(err)
		}
		mcpText := res.Content[0].(*mcp.TextContent).Text

		version++
		if version == 1 {
			err = ls.DidOpen(ctx, &protocol.DidOpenTextDocumentParams{TextDocument: protocol.TextDocumentItem{URI: doc, Version: version, Text: text}})
		} else {
			err = ls.DidChange(ctx, &protocol.DidChangeTextDocumentParams{
				TextDocument:   protocol.VersionedTextDocumentIdentifier{TextDocumentIdentifier: protocol.TextDocumentIdentifier{URI: doc}, Version: version},
				ContentChanges: []protocol.TextDocumentContentChangeEvent{&protocol.TextDocumentContentChangeWholeDocument{Text: text}},
			})
		}
		if err != nil {
			r.Fatal(err)
		}
		h, err := ls.Hover(ctx, &protocol.HoverParams{TextDocumentPositionParams: protocol.TextDocumentPositionParams{
			TextDocument: protocol.TextDocumentIdentifier{URI: doc}, Position: protocol.Position{Line: uint32(line), Character: 1}}})
		if err != nil || h == nil {
			r.Fatalf("hover: %v %v", h, err)
		}
		hover := strings.TrimSuffix(strings.TrimPrefix(h.Contents.(*protocol.MarkupContent).Value, "```\n"), "```")

		if cli != mcpText || cli != hover {
			r.Fatalf("%s\nCLI:\n%s\nMCP:\n%s\nLSP:\n%s\nstores:\n%s", l.text, cli, mcpText, hover, strings.Join(srcs, "\n"))
		}
	})
}
