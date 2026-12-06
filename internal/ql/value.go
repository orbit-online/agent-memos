// Package ql implements the memo query language (spec/memo.md, Query language).
package ql

import (
	"strings"

	"github.com/orbit-online/agent-memos/internal/parse"
)

func IsNameChar(b byte) bool {
	switch b {
	case '\t', '\n', ' ', '!', '*', ',', '<', '=', '>', '?', '[', '\\', ']', '`', '{', '}':
		return false
	}
	return true
}

func IsOpChar(b byte) bool { return b == '!' || b == '=' || b == '<' || b == '>' }

func IsWSP(b byte) bool { return b == ' ' || b == '\t' }

func isReserved(b byte) bool {
	switch b {
	case ' ', '\t', '\n', '=', '!', '<', '>', '\\', ',', '{', '}', '*', '?', '[', ']':
		return true
	}
	return false
}

var nameP = parse.Bytes(KName, IsNameChar)
var opP = parse.Bytes(KOp, IsOpChar)

const (
	KName parse.Kind = "name"
	KOp   parse.Kind = "operator"
)

func IsName(s string) bool {
	_, ok := parse.Within(func(s *parse.State) int { return s.End }, nameP)(&parse.State{Src: s, End: len(s)})
	return ok
}

// Item is a value with escapes consumed.
type Item struct {
	Bytes   string
	Special []bool // nil when no byte is special
}

func Lit(s string) Item { return Item{Bytes: s} }

func (it Item) IsGlob() bool {
	for _, s := range it.Special {
		if s {
			return true
		}
	}
	return false
}

func (it Item) special(i int) bool { return it.Special != nil && it.Special[i] }

func (it Item) Same(o Item) bool {
	if it.Bytes != o.Bytes {
		return false
	}
	for i := range len(it.Bytes) {
		if it.special(i) != o.special(i) {
			return false
		}
	}
	return true
}

func (it Item) Escape(extra func(byte) bool) string {
	var b strings.Builder
	for i := range len(it.Bytes) {
		c := it.Bytes[i]
		if !it.special(i) && (isReserved(c) || (extra != nil && extra(c))) {
			b.WriteByte('\\')
		}
		b.WriteByte(c)
	}
	return b.String()
}

func (it Item) String() string { return it.Escape(func(b byte) bool { return b == '`' }) }

// Value has one item unless it is a set.
type Value struct {
	Set   bool
	Items []Item
}

// Same ignores Set: a non-set reads as a set of one member.
func (v Value) Same(o Value) bool {
	return subset(v.Items, o.Items) && subset(o.Items, v.Items)
}

func subset(a, b []Item) bool {
outer:
	for _, x := range a {
		for _, y := range b {
			if x.Same(y) {
				continue outer
			}
		}
		return false
	}
	return true
}

func (v Value) String() string {
	if !v.Set {
		return v.Items[0].String()
	}
	parts := make([]string, len(v.Items))
	for i, it := range v.Items {
		parts[i] = it.String()
	}
	return "{" + strings.Join(parts, ",") + "}"
}
