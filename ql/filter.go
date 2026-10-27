package ql

import (
	"strings"

	"github.com/orbit-online/agent-memos/internal/parse"
)

// Op is a constraint's operator.
type Op uint8

const (
	Eq Op = iota
	Ne
	Lt
	Le
	Gt
	Ge
)

var opText = [...]string{Eq: "=", Ne: "!=", Lt: "<", Le: "<=", Gt: ">", Ge: ">="}

func (o Op) String() string { return opText[o] }

// Ordering reports whether o is one of <, <=, >, >=.
func (o Op) Ordering() bool { return o >= Lt }

func lookupOp(s string) (Op, bool) {
	for i, t := range opText {
		if t == s {
			return Op(i), true
		}
	}
	return 0, false
}

// Constraint is NAME OP VALUE.
type Constraint struct {
	Name  string
	Op    Op
	Value Value
	Span  parse.Span
	// Text is the constraint's bytes as written in the filter, "" for a
	// constraint that wasn't read from one.
	Text string
}

func (c Constraint) String() string { return c.Name + c.Op.String() + c.Value.String() }

// Written is the constraint as written in its filter, or, for one that
// wasn't read from a filter, as String writes it.
func (c Constraint) Written() string {
	if c.Text != "" {
		return c.Text
	}
	return c.String()
}

// Same reports whether two constraints are the same: same attribute name,
// same operator, values that read the same.
func (c Constraint) Same(o Constraint) bool {
	return c.Name == o.Name && c.Op == o.Op && c.Value.Same(o.Value)
}

// Filter is a list of constraints, ANDed.
type Filter struct {
	Constraints []Constraint
}

func (f Filter) String() string {
	parts := make([]string, len(f.Constraints))
	for i, c := range f.Constraints {
		parts[i] = c.String()
	}
	return strings.Join(parts, " ")
}

// splitWSP splits src at runs of unescaped spaces and tabs. An escape
// covers the next byte, whatever it is.
func splitWSP(src []byte) []parse.Span {
	var spans []parse.Span
	start, i := 0, 0
	for i < len(src) {
		switch {
		case src[i] == '\\':
			i += 2
		case IsWSP(src[i]):
			spans = append(spans, parse.Span{Start: start, End: i})
			for i < len(src) && IsWSP(src[i]) {
				i++
			}
			start = i
		default:
			i++
		}
	}
	return append(spans, parse.Span{Start: start, End: min(i, len(src))})
}

// ParseFilter reads a filter. It checks syntax only; Check checks values
// against their types. Diagnostics carry spans into src. A filter with
// any diagnostic is a problem.
func ParseFilter(src []byte) (Filter, []parse.Diag) {
	var f Filter
	var diags []parse.Diag
	if len(src) == 0 {
		return f, []parse.Diag{{Msg: "empty filter"}}
	}
	for _, sp := range splitWSP(src) {
		c, ds := parseConstraint(src, sp)
		diags = append(diags, ds...)
		if len(ds) == 0 {
			f.Constraints = append(f.Constraints, c)
		}
	}
	return f, diags
}

func parseConstraint(src []byte, sp parse.Span) (Constraint, []parse.Diag) {
	tok := src[sp.Start:sp.End]
	c := Constraint{Span: sp, Text: string(tok)}
	if len(tok) == 0 {
		return c, []parse.Diag{{Span: sp, Msg: "leading or trailing white space"}}
	}
	s := &parse.State{Src: string(tok), End: len(tok)}
	name, ok := nameP(s)
	if !ok {
		return c, []parse.Diag{{Span: sp, Msg: "missing attribute name"}}
	}
	c.Name = name.Text
	opStart := s.Pos
	op, ok := opP(s)
	if !ok {
		return c, []parse.Diag{{Span: at(sp, opStart, opStart+1), Msg: "missing operator"}}
	}
	if c.Op, ok = lookupOp(op.Text); !ok {
		return c, []parse.Diag{{Span: at(sp, opStart, s.Pos), Msg: "unknown operator " + op.Text}}
	}
	v, ds := parseValue(tok[s.Pos:])
	for i := range ds {
		ds[i].Span = at(sp, s.Pos+ds[i].Span.Start, s.Pos+ds[i].Span.End)
	}
	c.Value = v
	return c, ds
}

func at(base parse.Span, start, end int) parse.Span {
	return parse.Span{Start: base.Start + start, End: base.Start + end}
}

// parseValue reads a value: a set, or a single item. The bytes of an
// operator never reach it as its first byte.
func parseValue(src []byte) (Value, []parse.Diag) {
	if len(src) == 0 {
		return Value{}, []parse.Diag{{Msg: "empty value"}}
	}
	if src[0] != '{' {
		it, ds := parseItem(src, 0, len(src))
		return Value{Items: []Item{it}}, ds
	}
	v := Value{Set: true}
	end := len(src) - 1
	if end == 0 || src[end] != '}' || (end > 0 && escaped(src, end)) {
		return v, []parse.Diag{{Span: parse.Span{Start: 0, End: 1}, Msg: "unclosed set"}}
	}
	if end == 1 {
		return v, nil
	}
	var diags []parse.Diag
	start := 1
	for i := 1; i <= end; i++ {
		if src[i] == '\\' {
			i++
			continue
		}
		if src[i] == ',' || i == end {
			it, ds := parseItem(src, start, i)
			diags = append(diags, ds...)
			v.Items = append(v.Items, it)
			start = i + 1
		}
	}
	return v, diags
}

// escaped reports whether src[i] is preceded by an odd run of backslashes.
func escaped(src []byte, i int) bool {
	n := 0
	for j := i - 1; j >= 0 && src[j] == '\\'; j-- {
		n++
	}
	return n%2 == 1
}

// parseItem reads src[start:end] as one item: escapes consumed, glob bytes
// marked special. A set's commas and braces never reach it.
func parseItem(src []byte, start, end int) (Item, []parse.Diag) {
	var diags []parse.Diag
	if start == end {
		return Item{}, []parse.Diag{{Span: parse.Span{Start: start, End: end}, Msg: "empty set member"}}
	}
	var b strings.Builder
	var special []bool
	mark := func(s bool) {
		if s && special == nil {
			special = make([]bool, b.Len()-1)
		}
		if special != nil {
			special = append(special, s)
		}
	}
	for i := start; i < end; i++ {
		c := src[i]
		sp := parse.Span{Start: i, End: i + 1}
		switch c {
		case '\\':
			if i+1 == end {
				diags = append(diags, parse.Diag{Span: sp, Msg: "backslash at end of value"})
				continue
			}
			i++
			if src[i] == '\n' {
				diags = append(diags, parse.Diag{Span: parse.Span{Start: i - 1, End: i + 1}, Msg: "escaped line feed"})
			}
			b.WriteByte(src[i])
			mark(false)
		case '*', '?':
			b.WriteByte(c)
			mark(true)
		case '{', '}', ',', '[', ']', '\n':
			diags = append(diags, parse.Diag{Span: sp, Msg: "unescaped " + quote(c)})
			b.WriteByte(c)
			mark(false)
		default:
			b.WriteByte(c)
			mark(false)
		}
	}
	return Item{Bytes: b.String(), Special: special}, diags
}

func quote(c byte) string {
	if c == '\n' {
		return "line feed"
	}
	return "`" + string(c) + "`"
}
