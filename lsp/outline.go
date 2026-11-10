package lsp

import (
	"context"
	"strings"

	"go.lsp.dev/protocol"

	"github.com/orbit-online/agent-memos/txtar"
)

// DocumentSymbol outlines a document: its store sections and programs,
// and its memos by slug, each with its entries as children, in the order
// the document has them. A memo's range runs from its first entry to the
// end of its last.
func (s *Server) DocumentSymbol(_ context.Context, p *protocol.DocumentSymbolParams) (protocol.DocumentSymbolResult, error) {
	_, docs := s.analysis()
	text := docs[p.TextDocument.URI]
	m := s.positions(text)
	at := func(off int) protocol.Position {
		line, col := m.lines.Pos(off)
		return m.pos(line-1, col-1)
	}
	out := protocol.DocumentSymbolSlice{}
	memos := map[string]int{} // a memo's index in out
	for _, e := range txtar.Parse([]byte(text)).Kids {
		if e.Kind != txtar.KEntry {
			continue
		}
		name := e.Kids[0].Kid(txtar.KName)
		r := protocol.Range{Start: at(e.Span.Start), End: at(e.Span.End)}
		sym := protocol.DocumentSymbol{Name: name.Text, Kind: protocol.SymbolKindNamespace, Range: r,
			SelectionRange: protocol.Range{Start: at(name.Span.Start), End: at(name.Span.End)}}
		slug, sec, ok := strings.Cut(name.Text, "/")
		switch {
		case strings.HasPrefix(name.Text, "store/bin/"):
			sym.Kind = protocol.SymbolKindFunction
		case !ok || slug == "store" || slug == "" || sec == "":
		default:
			sym.Name, sym.Kind = sec, protocol.SymbolKindProperty
			if sec == "instructions" {
				sym.Kind = protocol.SymbolKindString
			}
			if i, ok := memos[slug]; ok {
				out[i].Children = append(out[i].Children, sym)
				out[i].Range.End = r.End
				continue
			}
			memos[slug] = len(out)
			sym = protocol.DocumentSymbol{Name: slug, Kind: protocol.SymbolKindModule, Range: r,
				SelectionRange: protocol.Range{Start: sym.SelectionRange.Start, End: at(name.Span.Start + len(slug))},
				Children:       []protocol.DocumentSymbol{sym}}
		}
		out = append(out, sym)
	}
	return out, nil
}
