// Package ql implements the memo query language (spec/memo.md, Query language):
// filters, notifications, types, globs, covers, overlaps and lookups.
package ql

import (
	"strings"

	"github.com/orbit-online/agent-memos/internal/parse"
)

// IsNameChar reports whether b may appear in an attribute name: any byte
// but HTAB LF SP ! * , < = > ? [ \ ] ` { }.
func IsNameChar(b byte) bool {
	switch b {
	case '\t', '\n', ' ', '!', '*', ',', '<', '=', '>', '?', '[', '\\', ']', '`', '{', '}':
		return false
	}
	return true
}

// IsOpChar reports whether b is one of the bytes that form operators.
func IsOpChar(b byte) bool { return b == '!' || b == '=' || b == '<' || b == '>' }

// IsWSP reports whether b separates constraints and written attributes.
func IsWSP(b byte) bool { return b == ' ' || b == '\t' }

// isReserved reports the bytes the notation uses, plus [ and ].
func isReserved(b byte) bool {
	switch b {
	case ' ', '\t', '\n', '=', '!', '<', '>', '\\', ',', '{', '}', '*', '?', '[', ']':
		return true
	}
	return false
}

var nameP = parse.Bytes(KName, IsNameChar)
var opP = parse.Bytes(KOp, IsOpChar)

// Syntax tree kinds of the query language.
const (
	KName parse.Kind = "name"
	KOp   parse.Kind = "operator"
)

// IsName reports whether s is an attribute name.
func IsName(s string) bool {
	_, ok := parse.Within(func(s *parse.State) int { return s.End }, nameP)(&parse.State{Src: s, End: len(s)})
	return ok
}

// Item is a value as read: its bytes, with escapes consumed, and which of
// them are special glob bytes.
type Item struct {
	Bytes   string
	Special []bool // nil when no byte is special
}

// Lit returns an item whose bytes are all literal.
func Lit(s string) Item { return Item{Bytes: s} }

// IsGlob reports whether the item has a special byte.
func (it Item) IsGlob() bool {
	for _, s := range it.Special {
		if s {
			return true
		}
	}
	return false
}

func (it Item) special(i int) bool { return it.Special != nil && it.Special[i] }

// Same reports whether two items read the same.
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

// Escape writes the item in the notation: special bytes as they are, and
// every literal reserved byte, and every byte extra accepts, escaped.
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

// String writes the item as in a filter.
func (it Item) String() string { return it.Escape(func(b byte) bool { return b == '`' }) }

// Value is a constraint's value: a set, or a single item.
type Value struct {
	Set   bool
	Items []Item
}

// Same reports whether two values read the same: a non-set is read as a
// set of one member.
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

// String writes the value as in a filter.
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
