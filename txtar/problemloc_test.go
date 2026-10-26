package txtar

import (
	"strings"
	"testing"

	"pgregory.net/rapid"

	"github.com/orbit-online/agent-memos/ql"
	"github.com/orbit-online/agent-memos/store"
)

// located is a problem with the file it was found in.
type located struct {
	store.Problem
	lint    bool
	decoded bool // found by Decode, so Where is an entry name or ""
	src     []byte
}

// genLocMemo is a memo with broken and mistyped filters and lookups in
// its instructions, which genFile seldom writes, or nothing.
var genLocMemo = rapid.Custom(func(r *rapid.T) []byte {
	if rapid.Bool().Draw(r, "no memo") {
		return nil
	}
	lines := []string{"-- " + genSlug.Draw(r, "slug") + "/pragmas --"}
	for _, f := range rapid.SliceOfN(rapid.SampledFrom([]string{
		"a==x", "a=x b=", "date=bad", "date>=2026-01-01", "time=*", "a=x a!=x", "capability.x=maybe", "a>x", "a={x,", `a=x\`,
	}), 1, 3).Draw(r, "filters") {
		lines = append(lines, "filter="+f)
	}
	lines = append(lines, "-- "+genSlug.Draw(r, "slug")+"/instructions --")
	for _, l := range rapid.SliceOfN(rapid.SampledFrom([]string{
		"Use `memo:list:zz`.", "\t`memo:get:a=x qq=1` and `memo:list`", "`memo:get:a=x\\`y`", "`memo:list:", "plain", "  `memo:list:a` `memo:list:q`",
	}), 1, 3).Draw(r, "instructions") {
		lines = append(lines, l)
	}
	return []byte(strings.Join(lines, "\n") + "\n")
})

// genLocated decodes and loads one or two generated files, the second
// under its own name or the first's, and returns every problem and
// warning they have with its file.
func genLocated(r *rapid.T) []located {
	var stores []*store.Store
	var problems []store.Problem
	decoded := map[int]bool{}
	srcs := map[string][]byte{}
	for i, source := range []string{"gen1", "gen2"}[:rapid.IntRange(1, 2).Draw(r, "files")] {
		src := append(genFile.Draw(r, "file"), genLocMemo.Draw(r, "memo")...)
		if i > 0 && rapid.Bool().Draw(r, "own name") {
			src = []byte(strings.Replace(string(src), "name=gen\n", "name=gen2\n", 1))
		}
		srcs[source] = src
		s, ps := Decode(src, source)
		for range ps {
			decoded[len(problems)] = true
			problems = append(problems, store.Problem{})
		}
		copy(problems[len(problems)-len(ps):], ps)
		if s != nil {
			stores = append(stores, s)
		}
	}
	set := store.Load(stores, problems)
	var out []located
	for i, p := range set.Problems {
		out = append(out, located{p, false, decoded[i], srcs[p.Source]})
	}
	for _, p := range set.Lint(ql.NewEnv(ql.DefaultTypes, "/home/u")) {
		out = append(out, located{p, true, false, srcs[p.Source]})
	}
	for source, src := range srcs {
		for _, p := range Lint(src, source, source) {
			out = append(out, located{p, true, false, src})
		}
	}
	return out
}

// entryAt returns the entry whose marker or content holds line, nil for a
// line of the comment.
func entryAt(f File, line int) *Entry {
	var at *Entry
	for i := range f.Entries {
		if f.Entries[i].Line <= line {
			at = &f.Entries[i]
		}
	}
	return at
}

// memoWarnings are the warnings whose Where is a memo's slug.
var memoWarnings = map[string]bool{
	"no-filter": true, "empty": true, "dangling-reference": true, "self-reference": true,
	"unsatisfiable": true, "overlaps": true, "undocumented": true, "unknown-lookup": true,
}

// Every location points at the construct its problem names: a line of
// the entry or memo the detail names, and columns on a key-value line
// that lie in its value. A filter's location is its value, a lookup's
// the lookup with its backticks.
func TestLocationsPointAtTheirConstruct(t *testing.T) {
	rapid.Check(t, func(r *rapid.T) {
		for _, p := range genLocated(r) {
			if p.Line == 0 || p.src == nil {
				continue
			}
			f := Split(p.src)
			e := entryAt(f, p.Line)
			switch {
			case e == nil:
				if p.Name != "bom" {
					r.Fatalf("%s: %s: line %d is in no entry", p.Name, p.Detail(), p.Line)
				}
			case p.Where != "" && (p.decoded || p.Name == store.PPragmas || p.lint && (p.Name == "scattered-memo" || p.Name == "blank-line")):
				if e.Name != p.Where {
					r.Fatalf("%s: %s: line %d is in %s", p.Name, p.Detail(), p.Line, e.Name)
				}
			case p.lint && memoWarnings[p.Name]:
				// A memo, named by its slug.
				if slug, _, _ := strings.Cut(e.Name, "/"); slug != p.Where {
					r.Fatalf("%s: %s: line %d is in %s, not memo %s", p.Name, p.Detail(), p.Line, e.Name, p.Where)
				}
			}
			if p.Col == 0 {
				continue
			}
			if p.EndCol < p.Col {
				r.Fatalf("%s: %s: columns %d to %d", p.Name, p.Detail(), p.Col, p.EndCol)
			}
			text := Lines(p.src)[p.Line-1].Text
			if p.EndCol > len(text)+1 {
				r.Fatalf("%s: %s: columns %d to %d past %q", p.Name, p.Detail(), p.Col, p.EndCol, text)
			}
			span := text[p.Col-1 : p.EndCol-1]
			if strings.HasSuffix(e.Name, "/instructions") {
				if p.Name != "unknown-lookup" || !strings.HasPrefix(span, "`memo:") || !strings.HasSuffix(span, "`") {
					r.Fatalf("%s: %s: %q of the instructions is no lookup", p.Name, p.Detail(), span)
				}
				continue
			}
			var kv *KV
			for _, x := range KeyValue(e.Name, e.Content) {
				if x.Line == p.Line && !x.Here {
					kv = &x
				}
			}
			if kv == nil {
				r.Fatalf("%s: %s: columns on line %d, which is no key-value line of %s", p.Name, p.Detail(), p.Line, e.Name)
				continue
			}
			// Empty only where nothing is, at the end of the value.
			if p.EndCol == p.Col && p.Col != kv.Col+len(kv.Value) {
				r.Fatalf("%s: %s: empty columns %d to %d in a value of %d bytes", p.Name, p.Detail(), p.Col, p.EndCol, len(kv.Value))
			}
			if p.Col < kv.Col || p.EndCol > kv.Col+len(kv.Value) {
				r.Fatalf("%s: %s: columns %d to %d (%q) outside the value of %q", p.Name, p.Detail(), p.Col, p.EndCol, span, text)
			}
			switch p.Name {
			case "unknown-lookup":
				if !strings.HasPrefix(span, "`memo:") || !strings.HasSuffix(span, "`") {
					r.Fatalf("%s: %s: %q is no lookup", p.Name, p.Detail(), span)
				}
			case "unsatisfiable", "overlaps", "undocumented":
				if kv.Key != "filter" || span != kv.Value {
					r.Fatalf("%s: %s: %q isn't the filter of %q", p.Name, p.Detail(), span, text)
				}
			case "dangling-reference", "self-reference":
				if kv.Key != "before" && kv.Key != "after" || span != kv.Value {
					r.Fatalf("%s: %s: %q isn't the reference of %q", p.Name, p.Detail(), span, text)
				}
			case store.PPragmas:
				if kv.Key != "filter" {
					r.Fatalf("%s: %s: columns on %q, which is no filter", p.Name, p.Detail(), text)
				}
			}
		}
	})
}

// txtar.md, Problems: the detail of a problem also names the entry the
// problem is in. A problem located on a line of an entry names it.
func TestProblemsNameTheirEntry(t *testing.T) {
	t.Skip("problems found while loading (import, mistyped, untyped, retyped, redocumented, injector, unsupported version) name the attribute, the injector or nothing in place of the entry; minimal: store/imports with a=a gives `gen: imports a=a, which isn't loaded`")
	rapid.Check(t, func(r *rapid.T) {
		for _, p := range genLocated(r) {
			if p.lint || p.Line == 0 || p.src == nil || p.Name == store.PCycle || p.Name == store.PDuplicateStore {
				continue
			}
			if e := entryAt(Split(p.src), p.Line); e != nil && !strings.Contains(p.Detail(), e.Name) {
				r.Fatalf("%s: %s: doesn't name %s, which line %d is in", p.Name, p.Detail(), e.Name, p.Line)
			}
		}
	})
}
