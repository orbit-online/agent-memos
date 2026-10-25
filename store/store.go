// Package store is the memo store model (spec/memo.md, Store model) and
// the versions rules (spec/memo.md, Versions): what a store contains,
// whatever encoding it is stored in, and the checks across loaded stores.
package store

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/orbit-online/agent-memos/ql"
)

// Version is MAJOR.MINOR.
type Version struct{ Major, Minor int }

func (v Version) String() string { return fmt.Sprintf("%d.%d", v.Major, v.Minor) }

// ParseVersion reads MAJOR.MINOR: two decimal numbers without leading
// zeros.
func ParseVersion(s string) (Version, bool) {
	maj, min, ok := strings.Cut(s, ".")
	num := func(p string) (int, bool) {
		if p == "" || (len(p) > 1 && p[0] == '0') || strings.TrimLeft(p, "0123456789") != "" {
			return 0, false
		}
		n, err := strconv.Atoi(p)
		return n, err == nil
	}
	a, ok1 := num(maj)
	b, ok2 := num(min)
	return Version{a, b}, ok && ok1 && ok2
}

// The versions this implementation implements.
var (
	MemoVersion   = Version{1, 0}
	OutputVersion = Version{1, 0}
)

// Loc is where a part of a store is in its source, as its encoding
// numbers it: a 1-based line, and the 1-based byte columns [Col, EndCol)
// in that line. Col 0 is the whole line, Line 0 no line at all.
type Loc struct{ Line, Col, EndCol int }

// Store is a store as the model defines it.
type Store struct {
	Source      string // where the store was found, to name an unnamed store
	Loc         Loc    // of the store's own properties
	Name        string // "" when unnamed
	Description string
	Memo        Version
	Output      Version
	Imports     []Import
	Facets      []Definition // definitions of attribute names
	Terms       []Definition // definitions of values
	Memos       []*Memo      // in store order
	Ext         []Property   // extension properties
}

// Label names the store in problem details: by its name, or for an
// unnamed store by its source.
func (s *Store) Label() string {
	if s.Name != "" {
		return s.Name
	}
	return s.Source
}

// Import names another store by its name, under an alias.
type Import struct {
	Alias string
	Name  string
	Loc   Loc
}

// Definition is one line of prose for an attribute name, or for a value
// of one.
type Definition struct {
	Name  string
	Value *ql.Value // nil for a definition of the attribute name
	Text  string
	Loc   Loc
}

// Property is an extension property: an `@` key and its value.
type Property struct{ Key, Value string }

// Memo is a memo with its pragmas, annotations and instructions.
type Memo struct {
	Slug         string
	Loc          Loc // of the memo's first entry
	Filters      []ql.Filter
	FilterLocs   []Loc // one per filter
	Before       []Ref
	After        []Ref
	Disabled     bool
	Rationale    []string
	Instructions string
	// InstructionsLine is the line of the first line of Instructions, 0
	// when they are empty.
	InstructionsLine int
	Ext              []Property
}

// Absent reports whether the memo is absent from answers.
func (m *Memo) Absent() bool {
	return m.Disabled || strings.Trim(m.Instructions, " \t\n\r") == ""
}

// Ref is a memo reference: unqualified when Alias is "".
type Ref struct {
	Alias, Slug string
	Loc         Loc
}

func (r Ref) String() string {
	if r.Alias == "" {
		return r.Slug
	}
	return r.Alias + "/" + r.Slug
}

// Problem names.
const (
	PVersion           = "version"
	PStore             = "store"
	PDuplicateStore    = "duplicate-store"
	PPragmas           = "pragmas"
	PProperty          = "property"
	PDuplicateProperty = "duplicate-property"
	PImport            = "import"
	PCycle             = "cycle"
)

// Problem is a problem in a store, or a likely mistake a linter finds.
type Problem struct {
	Name   string
	Source string // where the store was found, "" when the problem has no store
	Store  string // the store's label
	Where  string // memo, property or entry, as the encoding names it
	Loc
	Msg string
}

// Detail names the store, then where in it, then what is wrong.
func (p Problem) Detail() string {
	var parts []string
	if p.Store != "" {
		parts = append(parts, p.Store)
	}
	if p.Where != "" {
		w := p.Where
		if p.Line > 0 {
			w += ":" + strconv.Itoa(p.Line)
		}
		parts = append(parts, w)
	}
	d := strings.Join(parts, " ")
	if p.Msg != "" && d != "" {
		return d + ": " + p.Msg
	}
	return d + p.Msg
}
