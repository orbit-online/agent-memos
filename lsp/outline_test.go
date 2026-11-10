package lsp

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"go.lsp.dev/protocol"
	"go.lsp.dev/uri"

	"github.com/orbit-online/agent-memos/ql"
	"github.com/orbit-online/agent-memos/transport"
)

// newServer is a server over no stores but the open document text at u.
func newServer(u uri.URI, text string) *Server {
	s := &Server{svc: transport.Service{Env: ql.NewEnv(ql.DefaultTypes, "/home/u")}, docs: map[uri.URI]string{}, exited: make(chan struct{})}
	s.set(u, &text)
	return s
}

func outline(syms []protocol.DocumentSymbol) string {
	var out []string
	for _, s := range syms {
		r, sel := s.Range, s.SelectionRange
		t := fmt.Sprintf("%s %d %d:%d-%d:%d %d:%d-%d:%d", s.Name, s.Kind, r.Start.Line, r.Start.Character, r.End.Line, r.End.Character,
			sel.Start.Line, sel.Start.Character, sel.End.Line, sel.End.Character)
		if len(s.Children) > 0 {
			t += " {" + outline(s.Children) + "}"
		}
		out = append(out, t)
	}
	return strings.Join(out, "; ")
}

// The outline is the store sections and programs, and the memos with
// their entries, in document order; a memo whose entries aren't adjacent
// spans them all.
func TestOutline(t *testing.T) {
	text := `A comment.
-- store/properties --
version=1.0
name=o
-- a/pragmas --
filter=x=y
-- store/bin/s --
echo
-- a/instructions --
Do.
-- b/instructions --
Don't.
-- odd --
`
	u := uri.File("/o.memo")
	res, err := newServer(u, text).DocumentSymbol(context.Background(), &protocol.DocumentSymbolParams{TextDocument: protocol.TextDocumentIdentifier{URI: u}})
	if err != nil {
		t.Fatal(err)
	}
	want := "store/properties 3 1:0-4:0 1:3-1:19; " +
		"a 2 4:0-10:0 4:3-4:4 {pragmas 7 4:0-6:0 4:3-4:12; instructions 15 8:0-10:0 8:3-8:17}; " +
		"store/bin/s 12 6:0-8:0 6:3-6:14; " +
		"b 2 10:0-12:0 10:3-10:4 {instructions 15 10:0-12:0 10:3-10:17}; " +
		"odd 3 12:0-13:0 12:3-12:6"
	if got := outline(res.(protocol.DocumentSymbolSlice)); got != want {
		t.Errorf("outline\n%s\nwant\n%s", got, want)
	}
}
