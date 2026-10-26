package txtar

import (
	"maps"
	"slices"
	"strings"

	"github.com/orbit-online/agent-memos/internal/parse"
	"github.com/orbit-online/agent-memos/ql"
	"github.com/orbit-online/agent-memos/store"
)

// last tracks keys that don't repeat: the last line is used, earlier
// ones are a duplicate-property problem and aren't checked.
func (d *decoder) last(e *Entry, kvs []KV, repeats func(string) bool) []KV {
	lastAt := map[string]int{}
	for i, kv := range kvs {
		if kv.Err == "" && !repeats(kv.Key) {
			lastAt[kv.Key] = i
		}
	}
	var out []KV
	for i, kv := range kvs {
		if j, ok := lastAt[kv.Key]; ok && kv.Err == "" && j != i {
			d.problem(PDuplicateProperty, e.Name, kv.Line, kv.Key+" is stated more than once")
			continue
		}
		out = append(out, kv)
	}
	return out
}

func noRepeat(string) bool { return false }

func ext(kv KV) bool { return strings.HasPrefix(kv.Key, "@") }

func oneLine(s string) bool { return !strings.ContainsAny(s, "\n\r") }

// storeSection reads `store`; false means a version problem rejects the
// store.
func (d *decoder) storeSection(e *Entry) bool {
	var format, memo, output *KV
	for _, kv := range d.last(e, KeyValue(e.Content), noRepeat) {
		switch {
		case kv.Err != "" && (kv.Key == "format" || kv.Key == "memo" || kv.Key == "output"):
			d.problem(store.PVersion, e.Name, kv.Line, kv.Err)
			return false
		case kv.Err != "":
			d.problem(store.PStore, e.Name, kv.Line, kv.Err)
		case ext(kv):
			d.s.Ext = append(d.s.Ext, store.Property{Key: kv.Key, Value: kv.Value})
		case kv.Key == "format":
			format = &kv
		case kv.Key == "memo":
			memo = &kv
		case kv.Key == "output":
			output = &kv
		case kv.Key == "name":
			if kv.Value == "" || !oneLine(kv.Value) {
				d.problem(store.PStore, e.Name, kv.Line, "broken name")
			} else {
				d.s.Name = kv.Value
			}
		case kv.Key == "description":
			d.s.Description = kv.Value
		default:
			d.problem(store.PStore, e.Name, kv.Line, "unknown key "+kv.Key)
		}
	}
	version := func(key string, kv *KV) (store.Version, bool) {
		if kv == nil {
			d.problem(store.PVersion, e.Name, e.Line, "no "+key)
			return store.Version{}, false
		}
		v, ok := store.ParseVersion(kv.Value)
		if !ok {
			d.problem(store.PVersion, e.Name, kv.Line, "malformed "+key+" version "+kv.Value)
		}
		return v, ok
	}
	f, ok1 := version("format", format)
	m, ok2 := version("memo", memo)
	o, ok3 := version("output", output)
	if !ok1 || !ok2 || !ok3 {
		return false
	}
	if f.Major != FormatVersion.Major || f.Minor > FormatVersion.Minor {
		d.problem(store.PVersion, e.Name, format.Line, "unsupported format version "+f.String())
		return false
	}
	if o.Major != OutputVersion.Major || o.Minor > OutputVersion.Minor {
		d.problemAt(store.PVersion, "", d.s.Loc, "unsupported output version "+o.String())
		return false
	}
	d.s.Version = m
	return true
}

// deducedAlias is the last element of a store name, up to its first dot.
func deducedAlias(name string) string {
	el := name[strings.LastIndex(name, "/")+1:]
	if i := strings.IndexByte(el, '.'); i >= 0 {
		el = el[:i]
	}
	return el
}

func (d *decoder) imports(e *Entry) {
	type imp struct {
		store.Import
		line int
	}
	var ims []imp
	for _, kv := range KeyValue(e.Content) {
		alias := kv.Key
		switch {
		case kv.Err != "":
			d.problem(store.PProperty, e.Name, kv.Line, kv.Err)
			continue
		case kv.Value == "" || !oneLine(kv.Value):
			d.problem(store.PProperty, e.Name, kv.Line, "broken store name")
			continue
		case ext(kv):
			continue // an extension's import
		case kv.Key == "import":
			alias = deducedAlias(kv.Value)
			if alias == "" || strings.HasPrefix(alias, "@") {
				d.problem(store.PProperty, e.Name, kv.Line, "no alias can be deduced from "+kv.Value)
				continue
			}
		}
		ims = append(ims, imp{store.Import{Alias: alias, Name: kv.Value, Loc: valueLoc(kv)}, kv.Line})
	}
	lastAt := map[string]int{}
	for i, im := range ims {
		lastAt[im.Alias] = i
	}
	for i, im := range ims {
		if lastAt[im.Alias] != i {
			d.problem(PDuplicateProperty, e.Name, im.line, "alias "+im.Alias+" is imported more than once")
			continue
		}
		d.s.Imports = append(d.s.Imports, im.Import)
	}
}

func isName(s string) bool {
	_, end, ok := parse.Run(parse.Many1(parse.Byte(ql.IsNameChar)), []byte(s))
	return ok && end == len(s)
}

func (d *decoder) definitions(e *Entry, terms bool) {
	for _, kv := range KeyValue(e.Content) {
		bad := func(msg string) { d.problem(store.PProperty, e.Name, kv.Line, msg) }
		switch {
		case kv.Err != "":
			bad(kv.Err)
			continue
		case ext(kv):
			continue
		case !isName(kv.Key):
			bad("not an attribute name: " + kv.Key)
			continue
		case !oneLine(kv.Value):
			bad("definition spans lines")
			continue
		}
		def := store.Documentation{Name: kv.Key, Text: kv.Value, Loc: store.Loc{Line: kv.Line}}
		if terms {
			val, text := splitTerm(kv.Value)
			c, ds := ql.ParseFilter([]byte(kv.Key + "=" + val))
			if len(ds) > 0 || len(c.Constraints) != 1 {
				bad("broken value " + val)
				continue
			}
			def.Value, def.Text = &c.Constraints[0].Value, text
		}
		d.s.ValueDocs = appendIf(d.s.ValueDocs, def, terms)
		d.s.NameDocs = appendIf(d.s.NameDocs, def, !terms)
	}
}

func appendIf[T any](s []T, v T, ok bool) []T {
	if ok {
		return append(s, v)
	}
	return s
}

// splitTerm splits a terms value at its first unescaped space or tab.
func splitTerm(v string) (value, text string) {
	for i := 0; i < len(v); i++ {
		switch {
		case v[i] == '\\':
			i++
		case v[i] == ' ' || v[i] == '\t':
			return v[:i], strings.TrimLeft(v[i:], " \t")
		}
	}
	return v, ""
}

// parseRef reads a memo reference: the last `/` separates alias and slug.
func parseRef(s string) (store.Ref, bool) {
	i := strings.LastIndex(s, "/")
	r := store.Ref{Slug: s[i+1:]}
	if i >= 0 {
		r.Alias = s[:i]
	}
	return r, r.Slug != "" && (i < 0 || r.Alias != "") && oneLine(s)
}

func (d *decoder) memos(entries map[string]*Entry) {
	slugs := append([]string(nil), d.order...)
	seen := map[string]bool{}
	for _, s := range slugs {
		seen[s] = true
	}
	for _, name := range slices.Sorted(maps.Keys(entries)) {
		if slug, _, ok := strings.Cut(name, "/"); ok && !seen[slug] {
			seen[slug] = true
			slugs = append(slugs, slug)
		}
	}
	for _, slug := range slugs {
		m := &store.Memo{Slug: slug}
		for _, sec := range []string{"pragmas", "annotations", "instructions"} {
			if e, has := entries[slug+"/"+sec]; has && (m.Loc.Line == 0 || e.Line < m.Loc.Line) {
				m.Loc = store.Loc{Line: e.Line}
			}
		}
		ok := true
		if e, has := entries[slug+"/pragmas"]; has {
			ok = d.pragmas(e, m)
		}
		if e, has := entries[slug+"/annotations"]; has {
			d.annotations(e, m)
		}
		if e, has := entries[slug+"/instructions"]; has {
			m.Instructions = FreeForm(e.Content)
			for _, l := range e.Content {
				if !blank(l.Text) {
					m.InstructionsLine = l.Num
					break
				}
			}
		}
		if ok {
			d.s.Memos = append(d.s.Memos, m)
		}
	}
}

// pragmas reads a memo's pragmas; false means the memo is omitted.
func (d *decoder) pragmas(e *Entry, m *store.Memo) bool {
	m.PragmasWhere = e.Name
	ok := true
	bad := func(kv KV, msg string) {
		d.problem(store.PPragmas, e.Name, kv.Line, msg)
		ok = false
	}
	for _, kv := range d.last(e, KeyValue(e.Content), func(k string) bool { return k != "state" }) {
		switch {
		case kv.Err != "":
			bad(kv, kv.Err)
		case ext(kv):
			m.Ext = append(m.Ext, store.Property{Key: kv.Key, Value: kv.Value})
		case kv.Key == "filter":
			if !oneLine(kv.Value) {
				d.problem(store.PPragmas, e.Name, kv.Line, "filter spans lines")
				continue
			}
			f, ds := ql.ParseFilter([]byte(kv.Value))
			if len(ds) > 0 {
				// At least one byte wide, but never past the value.
				end := min(max(ds[0].Span.End, ds[0].Span.Start+1), len(kv.Value))
				loc := store.Loc{Line: kv.Line, Col: kv.Col + ds[0].Span.Start, EndCol: kv.Col + max(end, ds[0].Span.Start)}
				if kv.Here {
					loc = store.Loc{Line: kv.Line}
				}
				d.problemAt(store.PPragmas, e.Name, loc, "filter: "+store.DiagText(ds[0]))
				continue
			}
			m.Filters = append(m.Filters, f)
			m.FilterLocs = append(m.FilterLocs, valueLoc(kv))
		case kv.Key == "before" || kv.Key == "after":
			r, rok := parseRef(kv.Value)
			r.Loc = valueLoc(kv)
			if !rok {
				bad(kv, "broken memo reference "+kv.Value)
				continue
			}
			if kv.Key == "before" {
				m.Before = append(m.Before, r)
			} else {
				m.After = append(m.After, r)
			}
		case kv.Key == "state":
			switch kv.Value {
			case "enabled":
			case "disabled":
				m.Disabled = true
			default:
				bad(kv, "state is "+kv.Value)
			}
		default:
			bad(kv, "unknown pragma "+kv.Key)
		}
	}
	return ok
}

// valueLoc is the location of a key-value line's value: its columns on a
// line of its own, the line of its key for a here-document.
func valueLoc(kv KV) store.Loc {
	if kv.Here {
		return store.Loc{Line: kv.Line}
	}
	return store.Loc{Line: kv.Line, Col: kv.Col, EndCol: kv.Col + len(kv.Value)}
}

func (d *decoder) annotations(e *Entry, m *store.Memo) {
	for _, kv := range KeyValue(e.Content) {
		switch {
		case kv.Err != "":
			d.problem(store.PProperty, e.Name, kv.Line, kv.Err)
		case ext(kv):
			m.Ext = append(m.Ext, store.Property{Key: kv.Key, Value: kv.Value})
		case kv.Key == "rationale":
			m.Rationale = append(m.Rationale, kv.Value)
		default:
			d.problem(store.PProperty, e.Name, kv.Line, "unknown annotation "+kv.Key)
		}
	}
}
