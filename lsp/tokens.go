package lsp

import (
	"context"
	"strings"

	"go.lsp.dev/protocol"

	"github.com/orbit-online/agent-memos/ql"
	"github.com/orbit-online/agent-memos/txtar"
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
	kKV       // a key-value line, comment and blank lines included
	kHereBody // inside a here-document
	kHereEnd  // the line that ends one
	kFree     // free-form text of instructions
	kScript   // a line of a store/bin/NAME script
	kDocs     // a line of store/docs, comment and blank lines included
)

// line is what the scanner knows about one line of a document.
type line struct {
	text    string
	kind    lineKind
	entry   string // the entry the line is in
	section string // the entry's section: a store entry's name, or what follows SLUG/
	key     string // for kHereBody and kHereEnd, the key of the here-document
}

func keyValue(section string) bool {
	switch section {
	case "store/properties", "store/imports", "store/types", "store/values/static", "store/values/dynamic", "pragmas", "annotations":
		return true
	}
	return false
}

// scan classifies the lines of a document the way the decoder reads them.
func scan(text string) []line {
	var out []line
	var cur line
	word, key := "", ""
	for _, l := range strings.Split(text, "\n") {
		l = strings.TrimSuffix(l, "\r")
		if name, ok := txtar.MarkerName(l); ok {
			cur = line{kind: kMarker, entry: name, section: name}
			if slug, sec, ok := strings.Cut(name, "/"); ok && slug != "store" {
				cur.section = sec
			}
			word = ""
			out = append(out, line{text: l, kind: kMarker, entry: cur.entry, section: cur.section})
			continue
		}
		ln := line{text: l, entry: cur.entry, section: cur.section}
		switch {
		case cur.entry == "":
			ln.kind = kComment
		case word != "":
			ln.kind, ln.key = kHereBody, key
			if l == word {
				ln.kind, word = kHereEnd, ""
			}
		case keyValue(cur.section):
			ln.kind = kKV
			if k, v, ok := strings.Cut(l, "="); ok && !strings.HasPrefix(l, "#") &&
				strings.HasPrefix(v, "<<") && len(v) > 2 && !strings.ContainsAny(v[2:], " \t") &&
				txtar.Here(cur.entry, strings.TrimPrefix(k, `\`)) {
				word, key = v[2:], strings.TrimPrefix(k, `\`)
			}
		case cur.section == "store/docs":
			ln.kind = kDocs
		case strings.HasPrefix(cur.entry, "store/bin/"):
			ln.kind = kScript
		default:
			ln.kind = kFree
		}
		out = append(out, ln)
	}
	return out
}

type token struct{ line, start, end, typ int }

// filterTokens tokenizes a filter's text, broken or not, starting at byte
// off of its line.
func filterTokens(n int, v string, off int) []token {
	var out []token
	i := 0
	for i < len(v) {
		for i < len(v) && ql.IsWSP(v[i]) {
			i++
		}
		start := i
		for i < len(v) && ql.IsNameChar(v[i]) {
			i++
		}
		if i > start {
			out = append(out, token{n, off + start, off + i, tVariable})
		}
		start = i
		for i < len(v) && ql.IsOpChar(v[i]) {
			i++
		}
		if i > start {
			out = append(out, token{n, off + start, off + i, tOperator})
		}
		start = i
		for i < len(v) && !ql.IsWSP(v[i]) {
			if v[i] == '\\' {
				i += 2
				continue
			}
			if v[i] == '*' || v[i] == '?' {
				if i > start {
					out = append(out, token{n, off + start, off + i, tString})
				}
				out = append(out, token{n, off + i, off + i + 1, tRegexp})
				start = i + 1
			}
			i++
		}
		i = min(i, len(v))
		if i > start {
			out = append(out, token{n, off + start, off + i, tString})
		}
	}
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
		switch l.kind {
		case kComment:
			add(0, len(t), tComment)
		case kMarker:
			add(0, 2, tKeyword)
			i := strings.Index(t[3:], l.entry) + 3
			add(i, i+len(l.entry), tNamespace)
			add(len(t)-2, len(t), tKeyword)
		case kHereBody:
			add(0, len(t), tString)
		case kHereEnd:
			add(0, len(t), tKeyword)
		case kFree:
			for _, lk := range ql.FindLookups([]byte(t)) {
				add(lk.Span.Start, lk.Span.End, tMacro)
			}
		case kDocs:
			if strings.HasPrefix(t, "#") {
				add(0, len(t), tComment)
				continue
			}
			doc, start := docSplit(t)
			if k, v, ok := strings.Cut(t[:doc], "="); ok {
				add(start, len(k), tProperty)
				add(len(k), len(k)+1, tOperator)
				out = append(out, filterTokens(n, v, len(k)+1)...)
			} else {
				add(start, doc, tProperty)
			}
			add(doc, len(t), tComment)
		case kKV:
			if strings.HasPrefix(t, "#") {
				add(0, len(t), tComment)
				continue
			}
			k, v, ok := strings.Cut(t, "=")
			if !ok {
				continue
			}
			add(0, len(k), tProperty)
			add(len(k), len(k)+1, tOperator)
			off := len(k) + 1
			key := strings.TrimPrefix(k, `\`)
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

// docSplit returns where the attribute name or attribute of a store/docs
// line ends, at its first unescaped space or tab, and where it starts,
// after an escaping `\`.
func docSplit(t string) (end, start int) {
	if strings.HasPrefix(t, `\`) {
		start = 1
	}
	for end = start; end < len(t) && t[end] != ' ' && t[end] != '\t'; end++ {
		if t[end] == '\\' {
			end++
		}
	}
	return min(end, len(t)), start
}

func (s *Server) SemanticTokensFull(_ context.Context, p *protocol.SemanticTokensParams) (*protocol.SemanticTokens, error) {
	_, docs := s.analysis()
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
