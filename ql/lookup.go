package ql

import (
	"bytes"

	"github.com/orbit-online/agent-memos/internal/parse"
)

// LookupKind is the kind of a lookup.
type LookupKind uint8

const (
	List LookupKind = iota // `memo:list` or `memo:list:N`
	Get                    // `memo:get:N`
)

// Lookup is a lookup found in an instruction.
type Lookup struct {
	Kind LookupKind
	Arg  string // the attribute name of list:N, the written notification of get:N
	Span parse.Span
}

// FindLookups returns the lookups in an instruction: the text that matches
// the lookup rule, delimited by backticks.
func FindLookups(text []byte) []Lookup {
	var out []Lookup
	for i := 0; i < len(text); {
		j := bytes.Index(text[i:], []byte("`memo:"))
		if j < 0 {
			break
		}
		start := i + j
		end := -1
		for k := start + 6; k < len(text); k++ {
			if text[k] == '\\' {
				k++
			} else if text[k] == '`' {
				end = k + 1
				break
			}
		}
		if end < 0 {
			break
		}
		if l, ok := readLookup(text[start+6 : end-1]); ok {
			l.Span = parse.Span{Start: start, End: end}
			out = append(out, l)
			i = end
		} else {
			i = start + 1
		}
	}
	return out
}

func readLookup(body []byte) (Lookup, bool) {
	switch {
	case string(body) == "list":
		return Lookup{Kind: List}, true
	case bytes.HasPrefix(body, []byte("list:")):
		n := body[5:]
		if _, end, ok := parse.Run(nameP, n); ok && end == len(n) {
			return Lookup{Kind: List, Arg: string(n)}, true
		}
	case bytes.HasPrefix(body, []byte("get:")):
		w := body[4:]
		if isWritten(w) {
			return Lookup{Kind: Get, Arg: string(w)}, true
		}
	}
	return Lookup{}, false
}

// isWritten reports whether w matches the written rule.
func isWritten(w []byte) bool {
	if len(w) == 0 || IsWSP(w[0]) || IsWSP(w[len(w)-1]) {
		return false
	}
	var home bool
	e := Env{Types: func(string) Type { return String }}
	for _, sp := range splitWSP(w) {
		if _, _, ok := e.readAttr(w[sp.Start:sp.End], nil, &home); !ok {
			return false
		}
	}
	return true
}
