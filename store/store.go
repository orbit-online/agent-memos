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

// Versions are the versions this implementation supports.
var Versions = []Version{{1, 0}}

// Loc is where a part of a store is in its source, as its encoding
// numbers it: a 1-based line, and the 1-based byte columns [Col, EndCol)
// in that line. Col 0 is the whole line, Line 0 no line at all. Entry
// names the part of the source the line is in, as the encoding names it
// (txtar.md, Problems: its entry), "" when the encoding has none or
// the problem's Where already names it.
type Loc struct {
	Entry             string
	Line, Col, EndCol int
}

// Store is a store as the model defines it.
type Store struct {
	Source      string // where the store was found, to name it while its name is missing or broken
	Dir         string // the store directory, that relative path values lead from; "" when it has none
	Loc         Loc    // of the store's own properties
	Name        string // "" when missing or broken, which omits the store
	Description string
	Version     Version
	Imports     []Import
	Types       []Typing
	NameDocs    []Documentation // documentation of attribute names
	ValueDocs   []Documentation // documentation of values
	Static      []Static
	Injectors   map[string]Injector // by injector name
	Programs    map[string]string   // by program name, the text of each
	Memos       []*Memo             // in store order
	Ext         []Property          // extension properties
}

// Label names the store in problem details: by its name, or for a
// store with a missing or broken name by its source.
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

// Typing is a type a store assigns an attribute name. Type is the text
// of the type as written, so an unknown type still claims the name.
type Typing struct {
	Name, Type string
	Loc        Loc
}

// Documentation is one line of prose for an attribute name, or for a
// value of one.
type Documentation struct {
	Name  string
	Value *ql.Value // nil for documentation of the attribute name
	Text  string
	Loc   Loc
}

type Static struct {
	ql.Attr
	Loc Loc
}

// Injector is a program and its arguments.
type Injector struct {
	Argv []string
	Loc  Loc
}

// The injector names, from most to least specific.
var InjectorNames = []string{"linux", "darwin", "windows", "unix", "default"}

// Property is an extension property: an `@` key and its value.
type Property struct{ Key, Value string }

// Memo is a memo with its pragmas, annotations and instructions.
type Memo struct {
	Slug       string
	Loc        Loc // of the memo's first entry
	Filters    []ql.Filter
	FilterLocs []Loc // one per filter
	// PragmasWhere names the memo's pragmas in problem details, as the
	// encoding names them.
	PragmasWhere string
	Before       []Ref
	After        []Ref
	Disabled     bool
	Rationale    []string
	Provenance   []string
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
	PVersion        = "version"
	PStore          = "store"
	PDuplicateStore = "duplicate-store"
	PPragmas        = "pragmas"
	PProperty       = "property"
	PImport         = "import"
	PUnknownType    = "unknown-type"
	PUntyped        = "untyped"
	PRetyped        = "retyped"
	PRedocumented   = "redocumented"
	PInjector       = "injector"
	PCycle          = "cycle"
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

// Located reports whether the problem is on a line of its source. Its
// detail shows the line exactly then, as a report's location does.
func (p Problem) Located() bool { return p.Source != "" && p.Line > 0 }

// Detail names the store, then the entry and where in it, then what is
// wrong. The line follows the entry, else Where, else the store.
func (p Problem) Detail() string {
	var parts []string
	line := ""
	if p.Located() {
		line = ":" + strconv.Itoa(p.Line)
	}
	at := func(s string) {
		parts = append(parts, s+line)
		line = ""
	}
	if p.Entry != "" {
		at(p.Entry)
	}
	if p.Where != "" {
		at(p.Where)
	}
	if p.Store != "" {
		parts = append([]string{p.Store + line}, parts...)
	} else if line != "" {
		parts = append([]string{p.Source + line}, parts...)
	}
	d := strings.Join(parts, " ")
	if p.Msg != "" && d != "" {
		return d + ": " + p.Msg
	}
	return d + p.Msg
}

// Blank reports whether l is a blank line (spec/memo.md, Store
// terminology).
func Blank(l string) bool { return strings.Trim(l, " \t") == "" }

// TrimBlank drops the leading and trailing blank lines of text. It splits
// at line feeds alone, so a carriage return stays part of its line.
func TrimBlank(text string) string {
	lines := strings.Split(text, "\n")
	for len(lines) > 0 && Blank(lines[0]) {
		lines = lines[1:]
	}
	for len(lines) > 0 && Blank(lines[len(lines)-1]) {
		lines = lines[:len(lines)-1]
	}
	return strings.Join(lines, "\n")
}
