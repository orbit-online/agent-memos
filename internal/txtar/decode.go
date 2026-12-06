package txtar

import (
	"maps"
	"slices"
	"strings"
	"unicode"

	"github.com/orbit-online/agent-memos/internal/store"
)

const (
	PUTF8              = "utf-8"
	PEntry             = "entry"
	PDuplicateEntry    = "duplicate-entry"
	PDuplicateProperty = "duplicate-property"
)

// storeSections are the sections whose first element is `store`, besides
// the programs `store/bin/NAME`.
var storeSections = map[string]bool{
	"store/properties": true, "store/imports": true, "store/types": true, "store/docs": true,
	"store/values/static": true, "store/values/dynamic": true,
}
var memoSections = map[string]bool{"pragmas": true, "annotations": true, "instructions": true}

type decoder struct {
	s          *store.Store
	problems   []store.Problem
	order      []string // slugs, in memo order
	versionLoc store.Loc
}

func (d *decoder) problem(name, where string, line int, msg string) {
	d.problemAt(name, where, store.Loc{Line: line}, msg)
}

func (d *decoder) problemAt(name, where string, loc store.Loc, msg string) {
	d.problems = append(d.problems, store.Problem{Name: name, Source: d.s.Source, Where: where, Loc: loc, Msg: msg})
}

// source names the store while it has no name. The store is nil when it is
// omitted as a whole.
func Decode(src []byte, source string) (*store.Store, []store.Problem) {
	d := &decoder{s: &store.Store{Source: source}}
	s := d.decode(src)
	for i := range d.problems {
		d.problems[i].Store = d.s.Label()
	}
	return s, d.problems
}

func (d *decoder) decode(src []byte) *store.Store {
	if !ValidUTF8(src) {
		d.problem(PUTF8, "", 0, "not UTF-8")
		return nil
	}
	entries := d.entries(Split(src))
	st, ok := entries["store/properties"]
	if !ok {
		d.problem(store.PVersion, "", 0, "no store/properties section")
		return nil
	}
	d.s.Loc = store.Loc{Entry: st.Name, Line: st.Line}
	named, versioned := d.properties(st)
	if versioned {
		// Versions 1 applies whatever the name.
		if p, ok := store.CheckVersion(d.s); !ok {
			p.Where, p.Loc = st.Name, d.versionLoc
			d.problems = append(d.problems, p)
			versioned = false
		}
	}
	if !named || !versioned {
		return nil
	}
	sections := []struct {
		name string
		read func(*Entry)
	}{
		{"store/imports", d.imports}, {"store/types", d.types}, {"store/docs", d.docs},
		{"store/values/static", d.static}, {"store/values/dynamic", d.dynamic},
	}
	for _, sec := range sections {
		if e, ok := entries[sec.name]; ok {
			sec.read(e)
		}
	}
	for _, name := range slices.Sorted(maps.Keys(entries)) {
		if prog, ok := strings.CutPrefix(name, "store/bin/"); ok {
			if d.s.Programs == nil {
				d.s.Programs = map[string]string{}
			}
			d.s.Programs[prog] = FreeForm(entries[name].Content) + "\n"
		}
	}
	d.memos(entries)
	return d.s
}

// MemoOf returns the slug of the memo whose properties an entry named
// SLUG/SECTION contains (Entry names 4), whether or not SECTION is one.
func MemoOf(name string) (string, bool) {
	slug, sec, ok := strings.Cut(name, "/")
	return slug, ok && slug != "store" && !strings.Contains(sec, "/") && !reserved(name)
}

// reserved reports whether an entry name has an element reserved for
// extensions (Entry names 3).
func reserved(name string) bool {
	for _, el := range strings.Split(name, "/") {
		if strings.HasPrefix(el, "@") {
			return true
		}
	}
	return false
}

// entries returns the last entry of each valid name and records memo order
// in d.order.
func (d *decoder) entries(f File) map[string]*Entry {
	byName := map[string]*Entry{}
	var names []string
	for i := range f.Entries {
		e := &f.Entries[i]
		if _, dup := byName[e.Name]; dup {
			d.problem(PDuplicateEntry, e.Name, e.Line, "entry appears more than once")
		} else {
			names = append(names, e.Name)
		}
		byName[e.Name] = e
	}
	out := map[string]*Entry{}
	for _, n := range names {
		e := byName[n]
		els := strings.Split(n, "/")
		if slices.ContainsFunc(els, func(el string) bool { return el == "" || el == "." || el == ".." }) {
			d.problem(PEntry, n, e.Line, "empty, . or .. element")
			continue
		}
		if reserved(n) {
			continue
		}
		switch {
		case storeSections[n]:
		case len(els) == 3 && els[0] == "store" && els[1] == "bin":
		case els[0] == "store":
			d.problem(PEntry, n, e.Line, "names no store section")
			continue
		case len(els) == 2 && memoSections[els[1]]:
			if strings.TrimFunc(els[0], unicode.IsSpace) != els[0] || strings.Contains(els[0], "\r") {
				d.problem(PEntry, n, e.Line, "slug starts or ends with white space or contains a carriage return")
				continue
			}
		default:
			d.problem(PEntry, n, e.Line, "names no section")
			continue
		}
		out[n] = e
	}
	// Memo order: the position of the instructions entry in use. Memos
	// without one follow, by their first entry in use.
	var rest []string
	for i := range f.Entries {
		e := &f.Entries[i]
		slug, sec, _ := strings.Cut(e.Name, "/")
		if out[e.Name] != e || !memoSections[sec] {
			continue
		}
		if sec == "instructions" {
			d.order = append(d.order, slug)
		} else if out[slug+"/instructions"] == nil && !slices.Contains(rest, slug) {
			rest = append(rest, slug)
		}
	}
	d.order = append(d.order, rest...)
	return out
}
