package lsp

import (
	"context"
	"strings"
	"testing"
	"unicode/utf8"

	"go.lsp.dev/protocol"
	"go.lsp.dev/uri"
	"pgregory.net/rapid"

	"github.com/orbit-online/agent-memos/ql"
	"github.com/orbit-online/agent-memos/transport"
)

// Documents built line by line from what a store has: markers of real
// sections and random ones, key-value lines with real keys and random
// ones, filters, references, here-documents, lookups, and random text,
// all over runes that are often small and special, sometimes anything.
var (
	smallRune   = rapid.SampledFrom([]rune("ab"))
	specialRune = rapid.SampledFrom([]rune("-=#\\<@/ .\t{}*?,`:!~  é😀"))
	anyRune     = rapid.Rune().Filter(func(r rune) bool { return r != '\n' && r != '\r' })
	textRune    = rapid.OneOf(smallRune, smallRune, specialRune, specialRune, anyRune)
	genText     = rapid.StringOfN(textRune, 0, 8, -1)
)

var genDocLine = rapid.OneOf(
	rapid.Custom(func(r *rapid.T) string {
		name := rapid.OneOf(
			rapid.SampledFrom([]string{"store", "imports", "facets", "terms"}),
			rapid.Custom(func(r *rapid.T) string {
				return genText.Draw(r, "slug") + "/" + rapid.SampledFrom([]string{"pragmas", "annotations", "instructions", "x"}).Draw(r, "section")
			}),
			genText,
		).Draw(r, "name")
		return "-- " + name + " --"
	}),
	rapid.Custom(func(r *rapid.T) string {
		key := rapid.OneOf(rapid.SampledFrom([]string{"filter", "before", "after", "state", "format", "memo", "output", "name", "import", "rationale", "topic", "#c", `\#k`}), genText).Draw(r, "key")
		return key + rapid.SampledFrom([]string{"=", "=", ""}).Draw(r, "eq") + genText.Draw(r, "value")
	}),
	rapid.Custom(func(r *rapid.T) string { return "k=<<" + rapid.SampledFrom([]string{"E", "EOF"}).Draw(r, "w") }),
	rapid.SampledFrom([]string{"E", "EOF", ""}),
	rapid.Custom(func(r *rapid.T) string {
		return genText.Draw(r, "a") + "`memo:" + rapid.SampledFrom([]string{"get:", "list", "list:", ""}).Draw(r, "k") + genText.Draw(r, "b") + "`" + genText.Draw(r, "c")
	}),
	genText,
)

var genDoc = rapid.Custom(func(r *rapid.T) string {
	return strings.Join(rapid.SliceOfN(genDocLine, 0, 12).Draw(r, "lines"), "\n")
})

func TestTokensOnRandomDocuments(t *testing.T) {
	rapid.Check(t, func(r *rapid.T) {
		doc := genDoc.Draw(r, "doc")
		lines := strings.Split(doc, "\n")
		prev := token{line: -1}
		for _, tk := range tokens(doc) {
			if tk.line >= len(lines) || tk.start < 0 || tk.start >= tk.end || tk.end > len(lines[tk.line]) {
				r.Fatalf("token %+v outside its line %q", tk, lines[min(tk.line, len(lines)-1)])
			}
			if tk.line < prev.line || tk.line == prev.line && tk.start < prev.end {
				r.Fatalf("token %+v overlaps or precedes %+v", tk, prev)
			}
			prev = tk
		}
	})
}

// Positions convert to the client's unit and back, at every rune
// boundary, in both encodings.
func TestPositionsRoundTrip(t *testing.T) {
	rapid.Check(t, func(r *rapid.T) {
		line := genText.Draw(r, "line")
		for _, enc := range []bool{false, true} {
			s := &Server{}
			s.utf8.Store(enc)
			for b := 0; b <= len(line); b++ {
				if b < len(line) && !utf8.RuneStart(line[b]) {
					continue
				}
				if got := s.byteOf(line, s.char(line, b)); got != b {
					r.Fatalf("utf8=%v: byte %d of %q goes to %d and back to %d", enc, b, line, s.char(line, b), got)
				}
			}
		}
	})
}

// Every feature answers at every position of any document without
// panicking, and edits stay inside the document.
func TestFeaturesAnywhere(t *testing.T) {
	rapid.Check(t, func(r *rapid.T) {
		doc := genDoc.Draw(r, "doc")
		s := &Server{svc: transport.Service{Env: ql.NewEnv(ql.DefaultTypes, "/home/u")}, docs: map[uri.URI]string{}, exited: make(chan struct{})}
		s.utf8.Store(rapid.Bool().Draw(r, "utf8"))
		u := uri.File("/doc.memo")
		s.set(u, &doc)
		ctx := context.Background()
		if _, err := s.SemanticTokensFull(ctx, &protocol.SemanticTokensParams{TextDocument: protocol.TextDocumentIdentifier{URI: u}}); err != nil {
			r.Fatal(err)
		}
		lines := strings.Split(doc, "\n")
		n := rapid.IntRange(0, len(lines)).Draw(r, "line")
		var c uint32
		if n < len(lines) {
			c = s.char(lines[n], rapid.IntRange(0, len(lines[n])).Draw(r, "byte"))
		}
		tdp := protocol.TextDocumentPositionParams{TextDocument: protocol.TextDocumentIdentifier{URI: u}, Position: protocol.Position{Line: uint32(n), Character: c}}
		res, err := s.Completion(ctx, &protocol.CompletionParams{TextDocumentPositionParams: tdp})
		if err != nil {
			r.Fatal(err)
		}
		for _, it := range res.(*protocol.CompletionList).Items {
			e := it.TextEdit.(*protocol.TextEdit).Range
			if int(e.Start.Line) != n || e.Start.Character > e.End.Character || int(e.End.Character) > len(lines[n])*2 {
				r.Fatalf("edit %+v outside line %d %q", e, n, lines[n])
			}
		}
		if _, err := s.Hover(ctx, &protocol.HoverParams{TextDocumentPositionParams: tdp}); err != nil {
			r.Fatal(err)
		}
		if _, err := s.Definition(ctx, &protocol.DefinitionParams{TextDocumentPositionParams: tdp}); err != nil {
			r.Fatal(err)
		}
		if _, err := s.References(ctx, &protocol.ReferenceParams{TextDocumentPositionParams: tdp, Context: protocol.ReferenceContext{IncludeDeclaration: true}}); err != nil {
			r.Fatal(err)
		}
		syms, err := s.DocumentSymbol(ctx, &protocol.DocumentSymbolParams{TextDocument: tdp.TextDocument})
		if err != nil {
			r.Fatal(err)
		}
		checkSymbols(r, syms.(protocol.DocumentSymbolSlice), protocol.Range{End: protocol.Position{Line: uint32(len(lines))}})
	})
}

// checkSymbols checks that each symbol has a name, lies in its parent's
// range and selects a part of its own.
func checkSymbols(r *rapid.T, syms []protocol.DocumentSymbol, parent protocol.Range) {
	in := func(p protocol.Position, rg protocol.Range) bool {
		return (p.Line > rg.Start.Line || p.Line == rg.Start.Line && p.Character >= rg.Start.Character) &&
			(p.Line < rg.End.Line || p.Line == rg.End.Line && p.Character <= rg.End.Character)
	}
	for _, s := range syms {
		if strings.TrimSpace(s.Name) == "" || !in(s.Range.Start, parent) || !in(s.Range.End, parent) ||
			!in(s.SelectionRange.Start, s.Range) || !in(s.SelectionRange.End, s.Range) {
			r.Fatalf("symbol %+v outside %+v", s, parent)
		}
		checkSymbols(r, s.Children, s.Range)
	}
}
