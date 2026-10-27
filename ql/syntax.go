package ql

import (
	"strings"

	"github.com/orbit-online/agent-memos/internal/parse"
)

// Syntax tree kinds. A filter and a written notification are their
// constraints or attributes, the bytes between spaces and tabs that no
// `\` escapes; text is its lookups and the bytes between them.
const (
	KFilter       parse.Kind = "filter"
	KConstraint   parse.Kind = "constraint"
	KNotification parse.Kind = "notification"
	KAttr         parse.Kind = "attribute"
	KValue        parse.Kind = "value"
	KSet          parse.Kind = "set"
	KItem         parse.Kind = "item" // a value that isn't a set, or a set's member
	KText         parse.Kind = "text"
	KLookup       parse.Kind = "lookup"
	// Tokens, besides KName and KOp.
	KSpace   parse.Kind = "space"
	KChars   parse.Kind = "chars"
	KEscape  parse.Kind = "escape" // `\` and the byte it escapes
	KGlob    parse.Kind = "glob"
	KPunct   parse.Kind = "punct" // braces and commas, `memo:, : and backticks
	KKeyword parse.Kind = "keyword"
)

// FilterTree reads a filter into its syntax tree; it prints back as src.
func FilterTree(src []byte) *parse.Node { return parse.Parse(filterP, string(src)) }

// NotificationTree reads a written notification into its syntax tree.
func NotificationTree(src []byte) *parse.Node { return parse.Parse(notificationP, string(src)) }

// TextTree reads text, an instruction, into its syntax tree: the
// lookups in it and the text around them.
func TextTree(src []byte) *parse.Node { return parse.Parse(textP, string(src)) }

var (
	space   = parse.Bytes(KSpace, IsWSP)
	filterP = parse.Alt(
		parse.Seq(KFilter, parse.EOF, parse.Broken("empty filter", parse.Fail)),
		parse.Seq(KFilter, constraint, parse.Many("", parse.Seq("", space, constraint))))
	constraint    = parse.Within(tokenEnd, constraintBody)
	notificationP = parse.Seq(KNotification, attr, parse.Many("", parse.Seq("", space, attr)))
	attr          = parse.Within(tokenEnd, attrBody)
	textP         = parse.Many(KText, parse.Alt(lookupP, parse.Token(KChars, func(r string) int {
		if i := strings.Index(r[1:], "`memo:"); i >= 0 {
			return i + 1
		}
		return len(r)
	})))
	lookupP = parse.Seq(KLookup, parse.Lit(KPunct, "`memo:"), parse.Within(lookupEnd, parse.Alt(
		parse.Seq("", parse.Lit(KKeyword, "list"), parse.Opt(parse.Seq("", parse.Lit(KPunct, ":"), nameP)), parse.EOF),
		parse.Seq("", parse.Lit(KKeyword, "get"), parse.Lit(KPunct, ":"), noFinalWSP, parse.Valid(notificationP)))),
		parse.Lit(KPunct, "`"))

	glob  = parse.Token(KGlob, func(r string) int { return b2i(r[0] == '*' || r[0] == '?') })
	chars = parse.Bytes(KChars, func(b byte) bool { return !strings.ContainsRune("\\*?{},[]\n", rune(b)) })
	// escape is `\` and the byte it escapes, broken at the end of a
	// value or before a line feed.
	escape = parse.Check(rawEscape, func(n *parse.Node) *parse.Diag {
		switch {
		case n.Text == `\`:
			return &parse.Diag{Span: n.Span, Msg: "backslash at end of value"}
		case n.Text[1] == '\n':
			return &parse.Diag{Span: n.Span, Msg: "escaped line feed"}
		}
		return nil
	})
	rawEscape = parse.Token(KEscape, func(r string) int { return b2i(r[0] == '\\') * min(2, len(r)) })
	// raw reads the bytes of a value no rule reads further, for the
	// globs in them.
	raw    = parse.Seq(KValue, parse.Many("", parse.Alt(rawEscape, glob, parse.Bytes(KChars, func(b byte) bool { return b != '\\' && b != '*' && b != '?' }))))
	valueP = parse.Alt(
		parse.Seq(KValue, parse.EOF, parse.Broken("empty value", parse.Fail)),
		parse.Seq(KValue, parse.Seq(KSet, parse.Lit(KPunct, "{"), parse.Alt(
			parse.Seq("", parse.Lit(KPunct, "}"), parse.EOF),
			parse.Seq("", member, parse.Many("", parse.Seq("", parse.Lit(KPunct, ","), member)), parse.Lit(KPunct, "}"), parse.EOF)))),
		parse.Seq(KValue, parse.Check(parse.Seq(KSet, parse.Lit(KPunct, "{"), raw), func(n *parse.Node) *parse.Diag {
			return &parse.Diag{Span: parse.Span{Start: n.Span.Start, End: n.Span.Start + 1}, Msg: "unclosed set"}
		})),
		parse.Seq(KValue, parse.Seq(KItem, parse.Many("", parse.Alt(escape, glob, unescaped(",{}"), chars)))))
	// member is a set's member: a `}` is its own only before the end.
	member = parse.Check(parse.Seq(KItem, parse.Many("", parse.Alt(escape, glob, unescaped("{"),
		parse.Seq("", parse.Not(parse.Seq("", parse.Lit(KPunct, "}"), parse.EOF)), unescaped("}")), chars))),
		func(n *parse.Node) *parse.Diag {
			if n.Span.Start == n.Span.End {
				return &parse.Diag{Span: n.Span, Msg: "empty set member"}
			}
			return nil
		})
	// wvalue is a written attribute's value.
	wvalue = parse.Seq(KValue, parse.Many("", parse.Alt(escape, parse.Bytes(KChars, isWChar),
		parse.Check(parse.Token(KPunct, func(string) int { return 1 }), func(n *parse.Node) *parse.Diag {
			return &parse.Diag{Span: n.Span, Msg: "unescaped " + quote(n.Text[0])}
		}))))
)

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

// unescaped reads one of the bytes in set, or `[`, `]` or a line feed,
// which a value can't have unescaped.
func unescaped(set string) parse.Parser {
	return parse.Check(parse.Token(KPunct, func(r string) int { return b2i(strings.IndexByte(set+"[]\n", r[0]) >= 0) }),
		func(n *parse.Node) *parse.Diag {
			return &parse.Diag{Span: n.Span, Msg: "unescaped " + quote(n.Text[0])}
		})
}

func quote(c byte) string {
	if c == '\n' {
		return "line feed"
	}
	return "`" + string(c) + "`"
}

// tokenEnd is where the constraint or attribute at s.Pos ends: at the
// first space or tab no `\` escapes.
func tokenEnd(s *parse.State) int {
	r := s.Rest()
	i := 0
	for i < len(r) && !IsWSP(r[i]) {
		if r[i] == '\\' {
			i++
		}
		i++
	}
	return s.Pos + min(i, len(r))
}

// lookupEnd is where a lookup's body ends: at the first backtick no `\`
// escapes; there is none without one.
func lookupEnd(s *parse.State) int {
	r := s.Rest()
	for i := 0; i < len(r); i++ {
		switch r[i] {
		case '\\':
			i++
		case '`':
			return s.Pos + i
		}
	}
	return -1
}

// noFinalWSP fails where the input ends in a space or tab, escaped or
// not. The written rule allows an escaped one; lookups have never read
// one, and keep not to.
func noFinalWSP(s *parse.State) (*parse.Node, bool) {
	return nil, s.End == s.Pos || !IsWSP(s.Src[s.End-1])
}

// head reads a constraint's or attribute's name and operator into kids;
// an empty one is broken.
func head(k parse.Kind, s *parse.State) (n *parse.Node, name, op *parse.Node) {
	n = &parse.Node{Kind: k, Span: parse.Span{Start: s.Pos, End: s.End}}
	if s.Pos == s.End {
		n.Diag = &parse.Diag{Span: n.Span, Msg: "leading or trailing white space"}
		return n, nil, nil
	}
	name, _ = nameP(s)
	op, _ = opP(s)
	for _, c := range []*parse.Node{name, op} {
		if c != nil {
			n.Kids = append(n.Kids, c)
		}
	}
	if name == nil {
		n.Diag = &parse.Diag{Span: n.Span, Msg: "missing attribute name"}
	}
	return n, name, op
}

func constraintBody(s *parse.State) (*parse.Node, bool) {
	n, name, op := head(KConstraint, s)
	if s.Pos == s.End && name == nil && op == nil {
		return n, true
	}
	opStart := n.Span.Start
	if name != nil {
		opStart = name.Span.End
	}
	_, known := lookupOp(text(op))
	switch {
	case n.Diag != nil:
	case op == nil:
		n.Diag = &parse.Diag{Span: parse.Span{Start: opStart, End: opStart + 1}, Msg: "missing operator"}
	case !known:
		n.Diag = &parse.Diag{Span: op.Span, Msg: "unknown operator " + op.Text}
	}
	v := valueP
	if n.Diag != nil {
		v = raw
	}
	val, _ := v(s)
	n.Kids = append(n.Kids, val)
	return n, true
}

func attrBody(s *parse.State) (*parse.Node, bool) {
	n, name, op := head(KAttr, s)
	if s.Pos == s.End && name == nil && op == nil {
		return n, true
	}
	val, _ := wvalue(s)
	n.Kids = append(n.Kids, val)
	switch {
	case n.Diag != nil:
	case text(op) != "=":
		n.Diag = &parse.Diag{Span: n.Span, Msg: "the operator isn't ="}
	case val.Span.Start == val.Span.End:
		n.Diag = &parse.Diag{Span: val.Span, Msg: "empty value"}
	}
	return n, true
}

func text(n *parse.Node) string {
	if n == nil {
		return ""
	}
	return n.String()
}

// unescape returns the bytes of a value's tokens with escapes consumed,
// and which of them are special glob bytes.
func unescape(n *parse.Node) Item {
	var b strings.Builder
	var special []bool
	glob := false
	n.Walk(func(t *parse.Node) bool {
		switch {
		case len(t.Kids) > 0:
			return true
		case t.Kind == KEscape:
			b.WriteString(t.Text[1:])
			special = append(special, false)
		default:
			b.WriteString(t.Text)
			for range len(t.Text) {
				special = append(special, t.Kind == KGlob)
			}
			glob = glob || t.Kind == KGlob
		}
		return false
	})
	if !glob {
		special = nil
	}
	return Item{Bytes: b.String(), Special: special}
}
