package ql

import (
	"github.com/orbit-online/agent-memos/internal/parse"
)

type LookupKind uint8

const (
	List LookupKind = iota
	Get
)

type Lookup struct {
	Kind LookupKind
	Arg  string // the attribute name of list:N, the written notification of get:N
	Span parse.Span
}

func FindLookups(src []byte) []Lookup {
	var out []Lookup
	for _, n := range TextTree(src).Kids {
		if n.Kind != KLookup {
			continue
		}
		l := Lookup{Kind: List, Arg: text(n.Kid(KName)), Span: n.Span}
		if n.Kid(KKeyword).Text == "get" {
			l.Kind, l.Arg = Get, text(n.Kid(KNotification))
		}
		out = append(out, l)
	}
	return out
}
