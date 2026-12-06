package ql

import (
	"strings"

	"github.com/orbit-online/agent-memos/internal/parse"
)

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

func (o Op) Ordering() bool { return o >= Lt }

func lookupOp(s string) (Op, bool) {
	for i, t := range opText {
		if t == s {
			return Op(i), true
		}
	}
	return 0, false
}

type Constraint struct {
	Name  string
	Op    Op
	Value Value
	Span  parse.Span
	// Text is the constraint as written in the filter, "" when it wasn't
	// read from one.
	Text string
}

func (c Constraint) String() string { return c.Name + c.Op.String() + c.Value.String() }

func (c Constraint) Written() string {
	if c.Text != "" {
		return c.Text
	}
	return c.String()
}

func (c Constraint) Same(o Constraint) bool {
	return c.Name == o.Name && c.Op == o.Op && c.Value.Same(o.Value)
}

type Filter struct {
	Constraints []Constraint
	// Dir is the store directory that relative path values lead from, ""
	// when the store has none.
	Dir string
}

func (f Filter) String() string {
	parts := make([]string, len(f.Constraints))
	for i, c := range f.Constraints {
		parts[i] = c.String()
	}
	return strings.Join(parts, " ")
}

// ParseFilter checks syntax only; Check checks values against their types.
func ParseFilter(src []byte) (Filter, []parse.Diag) {
	t := FilterTree(src)
	var f Filter
	for _, n := range t.Kids {
		if n.Kind == KConstraint && len(n.Diags()) == 0 {
			f.Constraints = append(f.Constraints, constraintOf(n))
		}
	}
	return f, t.Diags()
}

// constraintOf needs a constraint node without diagnostics.
func constraintOf(n *parse.Node) Constraint {
	c := Constraint{Name: n.Kid(KName).Text, Span: n.Span, Text: n.String()}
	c.Op, _ = lookupOp(n.Kid(KOp).Text)
	v := n.Kid(KValue)
	if set := v.Kid(KSet); set != nil {
		c.Value.Set = true
		v = set
	}
	for _, it := range v.Kids {
		if it.Kind == KItem {
			c.Value.Items = append(c.Value.Items, unescape(it))
		}
	}
	return c
}
