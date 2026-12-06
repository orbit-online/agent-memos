package lsp

import (
	"context"
	"strings"

	"go.lsp.dev/protocol"

	"github.com/orbit-online/agent-memos/internal/parse"
	"github.com/orbit-online/agent-memos/internal/ql"
	"github.com/orbit-online/agent-memos/internal/txtar"
)

var tokenTypes = []string{"namespace", "property", "operator", "string", "variable", "regexp", "comment", "keyword", "macro", "enumMember"}

const (
	tNamespace = iota
	tProperty
	tOperator
	tString
	tVariable
	tRegexp
	tComment
	tKeyword
	tMacro
	tEnum
)

type lineKind uint8

const (
	kComment lineKind = iota // before the first marker
	kMarker
	kKV // a key-value line, comment and blank lines included
	kHereBody
	kHereEnd
	kFree // a line of a free-form entry: instructions or one the encoding doesn't define
	kScript
	kDocs // a line of store/docs, comment and blank lines included
)

type line struct {
	text    string
	kind    lineKind
	entry   string
	section string // the entry's section: a store entry's name, or what follows SLUG/
	node    *parse.Node
}

// scan adds the empty line an editor shows after a final line feed.
func scan(text string) []line {
	var out []line
	last := line{kind: kComment}
	for _, top := range txtar.Parse([]byte(text)).Kids {
		var entry, section string
		if top.Kind == txtar.KEntry {
			entry = top.Kids[0].Kid(txtar.KName).Text
			section = entry
			if slug, sec, ok := strings.Cut(entry, "/"); ok && slug != "store" {
				section = sec
			}
		}
		last = line{entry: entry, section: section, kind: contentKind(entry)}
		if top.Kind == txtar.KComment {
			last.kind = kComment
		}
		for _, n := range txtar.LineNodes(top) {
			l := last
			l.text, l.node = txtar.LineText(n), n
			switch n.Kind {
			case txtar.KMarker:
				l.kind = kMarker
			case txtar.KBody:
				l.kind = kHereBody
			case txtar.KClose:
				l.kind = kHereEnd
			}
			out = append(out, l)
		}
		// A here-document that isn't closed runs to the end.
		if k := top.Kids; len(k) > 0 && k[len(k)-1].Kind == txtar.KHere && k[len(k)-1].Diag != nil {
			last.kind = kHereBody
		}
	}
	if text == "" || strings.HasSuffix(text, "\n") {
		last.node = &parse.Node{Kind: txtar.KBlank, Span: parse.Span{Start: len(text), End: len(text)}}
		out = append(out, last)
	}
	return out
}

func contentKind(entry string) lineKind {
	switch {
	case txtar.SectionOf(entry) == txtar.KeyValueSection:
		return kKV
	case txtar.SectionOf(entry) == txtar.DocsSection:
		return kDocs
	case strings.HasPrefix(entry, "store/bin/"):
		return kScript
	}
	return kFree
}

type token struct{ line, start, end, typ int }

// filterTokens also tokenizes a broken filter. off is where v starts in
// line n.
func filterTokens(n int, v string, off int) []token {
	var out []token
	strStart := -1
	flush := func(end int) {
		if strStart >= 0 && end > strStart {
			out = append(out, token{n, off + strStart, off + end, tString})
		}
		strStart = -1
	}
	ql.FilterTree([]byte(v)).Walk(func(t *parse.Node) bool {
		if len(t.Kids) > 0 {
			if t.Kind == ql.KConstraint {
				flush(t.Span.Start)
			}
			return true
		}
		switch t.Kind {
		case ql.KName:
			out = append(out, token{n, off + t.Span.Start, off + t.Span.End, tVariable})
		case ql.KOp:
			out = append(out, token{n, off + t.Span.Start, off + t.Span.End, tOperator})
		case ql.KGlob:
			flush(t.Span.Start)
			out = append(out, token{n, off + t.Span.Start, off + t.Span.End, tRegexp})
		case ql.KSpace, parse.Error:
			flush(t.Span.Start)
		default:
			if strStart < 0 {
				strStart = t.Span.Start
			}
		}
		return false
	})
	flush(len(v))
	return out
}

func tokens(text string) []token {
	var out []token
	for n, l := range scan(text) {
		t := l.text
		add := func(start, end, typ int) {
			if end > start {
				out = append(out, token{n, start, end, typ})
			}
		}
		at := func(k parse.Kind) int {
			if p := l.node.Kid(k); p != nil {
				return p.Span.Start - l.node.Span.Start
			}
			return len(t)
		}
		end := func(k parse.Kind) int {
			if p := l.node.Kid(k); p != nil {
				return p.Span.End - l.node.Span.Start
			}
			return len(t)
		}
		switch {
		case l.kind == kComment || l.node.Kind == txtar.KHash:
			add(0, len(t), tComment)
		case l.kind == kMarker:
			add(0, 2, tKeyword)
			add(at(txtar.KName), end(txtar.KName), tNamespace)
			add(len(t)-2, len(t), tKeyword)
		case l.kind == kHereBody:
			add(0, len(t), tString)
		case l.kind == kHereEnd:
			add(0, len(t), tKeyword)
		case l.kind == kFree:
			for _, lk := range ql.FindLookups([]byte(t)) {
				add(lk.Span.Start, lk.Span.End, tMacro)
			}
		case l.node.Kind == txtar.KBlank && l.kind == kDocs:
			add(0, len(t), tComment)
		case l.node.Kind == txtar.KDoc:
			start, doc := 0, at(txtar.KChars)
			if l.node.Kid(txtar.KEscape) != nil {
				start = 1
			}
			if k, v, ok := strings.Cut(t[:doc], "="); ok {
				add(start, len(k), tProperty)
				add(len(k), len(k)+1, tOperator)
				out = append(out, filterTokens(n, v, len(k)+1)...)
			} else {
				add(start, doc, tProperty)
			}
			add(doc, len(t), tComment)
		case l.node.Kind == txtar.KKV:
			eq := at(txtar.KEquals)
			add(0, eq, tProperty)
			add(eq, eq+1, tOperator)
			off, v, key := eq+1, t[eq+1:], nodeText(l.node.Kid(txtar.KKey))
			switch {
			case strings.HasPrefix(v, "<<"):
				add(off, len(t), tKeyword)
			case l.section == "pragmas" && key == "filter":
				out = append(out, filterTokens(n, v, off)...)
			case l.section == "pragmas" && (key == "before" || key == "after" || key == "state"),
				l.section == "store/properties" && key == "version", l.section == "store/types":
				add(off, len(t), tEnum)
			default:
				add(off, len(t), tString)
			}
		}
	}
	return out
}

func nodeText(n *parse.Node) string {
	if n == nil {
		return ""
	}
	return n.String()
}

func (s *Server) SemanticTokensFull(_ context.Context, p *protocol.SemanticTokensParams) (*protocol.SemanticTokens, error) {
	_, docs := s.analysis(p.TextDocument.URI)
	text := docs[p.TextDocument.URI]
	m := s.positions(text)
	var data []uint32
	prevLine, prevStart := uint32(0), uint32(0)
	for _, t := range tokens(text) {
		// A token is on one client line: split it where a lone carriage
		// return ends one.
		for b := t.start; b < t.end; {
			_, _, segEnd, _ := m.segment(t.line, b)
			start, end := m.pos(t.line, b), m.pos(t.line, min(segEnd, t.end))
			b = segEnd + 1
			if end.Character == start.Character {
				continue
			}
			if start.Line != prevLine {
				prevStart = 0
			}
			data = append(data, start.Line-prevLine, start.Character-prevStart, end.Character-start.Character, uint32(t.typ), 0)
			prevLine, prevStart = start.Line, start.Character
		}
	}
	return &protocol.SemanticTokens{Data: data}, nil
}
