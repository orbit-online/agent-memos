package txtar

import (
	"strings"
	"unicode"

	"github.com/orbit-online/agent-memos/internal/parse"
)

// Syntax tree kinds. A file is its comment and its entries; the comment
// and the content of an entry are lines, each of a kind its section
// gives it, with its line end as a token of its own.
const (
	KFile    parse.Kind = "file"
	KComment parse.Kind = "comment" // the lines before the first marker
	KEntry   parse.Kind = "entry"   // a marker line and the lines up to the next one
	// Lines; a key-value line without `=` is a parse.Error line.
	KMarker parse.Kind = "marker"
	KBlank  parse.Kind = "blank" // a blank line of a key-value or docs section
	KHash   parse.Kind = "hash"  // a `#` comment line of a key-value or docs section
	KKV     parse.Kind = "key-value"
	KHere   parse.Kind = "here-document" // its key-value line, its body lines and the line that closes it
	KBody   parse.Kind = "body"
	KClose  parse.Kind = "close"
	KDoc    parse.Kind = "doc"  // a line of store/docs
	KText   parse.Kind = "text" // a line of free-form text, or of the comment
	// Tokens.
	KEOL     parse.Kind = "line-end"
	KChars   parse.Kind = "chars" // bytes with no part of their own
	KDash    parse.Kind = "dash"  // a marker's --
	KSpace   parse.Kind = "space"
	KName    parse.Kind = "name"   // a marker's entry name
	KEscape  parse.Kind = "escape" // the `\` before a key or a docs subject
	KKey     parse.Kind = "key"
	KEquals  parse.Kind = "equals"
	KValue   parse.Kind = "value"
	KSubject parse.Kind = "subject" // the attribute name or attribute a docs line documents
)

// Section is how an entry's lines read.
type Section uint8

const (
	FreeFormSection Section = iota
	KeyValueSection
	DocsSection
)

// SectionOf returns how the lines of the entry named name read.
func SectionOf(name string) Section {
	switch {
	case name == "store/docs":
		return DocsSection
	case storeSections[name]:
		return KeyValueSection
	}
	slug, sec, _ := strings.Cut(name, "/")
	if slug != "store" && (sec == "pragmas" || sec == "annotations") {
		return KeyValueSection
	}
	return FreeFormSection
}

// Parse reads a file into its syntax tree; it prints back as src.
func Parse(src []byte) *parse.Node { return parse.Parse(file, string(src)) }

var (
	file = parse.Seq(KFile,
		parse.Many(KComment, parse.Seq("", parse.Not(marker), parse.Not(parse.EOF), line(KText, rest))),
		parse.Many("", parse.Seq(KEntry, parse.Then(marker, func(m *parse.Node) parse.Parser {
			return parse.Many("", parse.Seq("", parse.Not(marker), parse.Not(parse.EOF), content(m.Kid(KName).Text)))
		}))))
	marker    = line(KMarker, markerText)
	rest      = parse.Opt(parse.Token(KChars, func(r string) int { return len(r) }))
	eol       = parse.Opt(parse.Alt(parse.Lit(KEOL, "\r\n"), parse.Lit(KEOL, "\n"), parse.Seq("", parse.Lit(KEOL, "\r"), parse.EOF)))
	blankLine = line(KBlank, parse.Opt(parse.Bytes(KSpace, func(b byte) bool { return b == ' ' || b == '\t' })))
	hashLine  = line(KHash, parse.Token(KChars, func(r string) int {
		if strings.HasPrefix(r, "#") {
			return len(r)
		}
		return 0
	}))
	kvLine = parse.Check(line(KKV, parse.Seq("",
		parse.Opt(parse.Lit(KEscape, `\`)), parse.Opt(parse.Bytes(KKey, func(b byte) bool { return b != '=' })),
		parse.Lit(KEquals, "="), parse.Opt(parse.Token(KValue, func(r string) int { return len(r) })))),
		func(n *parse.Node) *parse.Diag {
			switch key := text(n.Kid(KKey)); {
			case key == "":
				return &parse.Diag{Span: n.Span, Msg: "empty key"}
			case strings.Contains(key, "\r"):
				return &parse.Diag{Span: n.Span, Msg: "key contains a carriage return"}
			}
			return nil
		})
	noEquals = parse.Broken("line has no =", parse.Seq("", parse.Within(lineEnd, rest), eol))
	docLine  = line(KDoc, parse.Seq("", parse.Opt(parse.Lit(KEscape, `\`)), parse.Opt(parse.Token(KSubject, subject)), rest))
	docs     = parse.Alt(blankLine, hashLine, docLine)
)

// lineEnd is where the text of the line at s.Pos ends: before its line
// feed, and before a carriage return that ends the line.
func lineEnd(s *parse.State) int {
	end := s.End
	if i := strings.IndexByte(s.Rest(), '\n'); i >= 0 {
		end = s.Pos + i
	}
	if end > s.Pos && s.Src[end-1] == '\r' {
		end--
	}
	return end
}

// line reads a line whose text p reads, into a node of kind k.
func line(k parse.Kind, p parse.Parser) parse.Parser {
	return parse.Seq(k, parse.Within(lineEnd, parse.Seq("", p, parse.EOF)), eol)
}

func text(n *parse.Node) string {
	if n == nil {
		return ""
	}
	return n.String()
}

// markerText reads the text of a marker line.
func markerText(s *parse.State) (*parse.Node, bool) {
	l := s.Rest()
	name, ok := MarkerName(l)
	if !ok {
		return nil, false
	}
	start := 3 + len(l[3:len(l)-3]) - len(strings.TrimLeftFunc(l[3:len(l)-3], unicode.IsSpace))
	f, base := &parse.Node{Span: parse.Span{Start: s.Pos, End: s.End}}, s.Pos
	for _, t := range []struct {
		k   parse.Kind
		end int
	}{{KDash, 2}, {KSpace, start}, {KName, start + len(name)}, {KSpace, len(l) - 2}, {KDash, len(l)}} {
		end := base + t.end
		f.Kids = append(f.Kids, &parse.Node{Kind: t.k, Span: parse.Span{Start: s.Pos, End: end}, Text: s.Src[s.Pos:end]})
		s.Pos = end
	}
	return f, true
}

// subject is the length of a docs line's subject: up to its first space
// or tab that no `\` escapes.
func subject(t string) int {
	end := 0
	for end < len(t) && t[end] != ' ' && t[end] != '\t' {
		if t[end] == '\\' {
			end++
		}
		end++
	}
	return min(end, len(t))
}

// content reads a line of the entry named entry.
func content(entry string) parse.Parser {
	switch SectionOf(entry) {
	case KeyValueSection:
		return parse.Alt(blankLine, hashLine, here(entry), kvLine, noEquals)
	case DocsSection:
		return docs
	}
	return line(KText, rest)
}

// here reads a here-document: a key-value line that opens one, its body
// and the line that closes it. One that isn't closed runs to the end of
// the entry and is broken.
func here(entry string) parse.Parser {
	return parse.Check(parse.Seq(KHere, parse.Then(kvLine, func(n *parse.Node) parse.Parser {
		word, ok := opens(text(n.Kid(KValue)))
		if n.Diag != nil || !ok || !Here(entry, text(n.Kid(KKey))) {
			return parse.Fail
		}
		closing := line(KClose, parse.Lit(KChars, word))
		body := parse.Seq("", parse.Not(marker), parse.Not(closing), parse.Not(parse.EOF), line(KBody, rest))
		return parse.Seq("", parse.Many("", body), parse.Opt(closing))
	})), func(n *parse.Node) *parse.Diag {
		if n.Kids[len(n.Kids)-1].Kind != KClose {
			word, _ := opens(text(n.Kids[0].Kid(KValue)))
			return &parse.Diag{Span: n.Span, Msg: "unterminated here-document " + word}
		}
		return nil
	})
}
