package txtar

import (
	"maps"
	"slices"
	"strings"

	"github.com/orbit-online/agent-memos/ql"
	"github.com/orbit-online/agent-memos/store"
)

// last tracks keys that don't repeat: the last line is used, earlier
// ones are a duplicate-property problem and aren't checked. `@` keys
// repeat, since no extension says otherwise. A line counts once its key
// reads, so a broken here-document still supersedes earlier lines.
func (d *decoder) last(e *Entry, kvs []KV, repeats func(string) bool) []KV {
	keyed := func(kv KV) bool { return kv.Err == "" || kv.Here }
	lastAt := map[string]int{}
	for i, kv := range kvs {
		if keyed(kv) && !ext(kv) && !repeats(kv.Key) {
			lastAt[kv.Key] = i
		}
	}
	var out []KV
	for i, kv := range kvs {
		if j, ok := lastAt[kv.Key]; ok && keyed(kv) && j != i {
			d.problem(PDuplicateProperty, e.Name, kv.Line, kv.Key+" is stated more than once")
			continue
		}
		out = append(out, kv)
	}
	return out
}

func noRepeat(string) bool { return false }
func repeat(string) bool   { return true }

func ext(kv KV) bool { return strings.HasPrefix(kv.Key, "@") }

func oneLine(s string) bool { return !strings.ContainsAny(s, "\n\r") }

// properties reads store/properties: named is false when the name is
// missing or broken, versioned when the version is missing or
// malformed. Either omits the store.
func (d *decoder) properties(e *Entry) (named, versioned bool) {
	var version *KV
	for _, kv := range d.last(e, KeyValue(*e), noRepeat) {
		switch {
		case kv.Err != "":
			d.problem(store.PStore, e.Name, kv.Line, kv.Err)
		case ext(kv):
			d.s.Ext = append(d.s.Ext, store.Property{Key: kv.Key, Value: kv.Value})
		case kv.Key == "version":
			version = &kv
		case kv.Key == "name":
			if kv.Value == "" || !oneLine(kv.Value) {
				d.problem(store.PStore, e.Name, kv.Line, "broken name")
			} else {
				d.s.Name, named = kv.Value, true
			}
		case kv.Key == "description":
			d.s.Description = kv.Value
		default:
			d.problem(store.PStore, e.Name, kv.Line, "unknown key "+kv.Key)
		}
	}
	if version == nil {
		d.problem(store.PVersion, e.Name, e.Line, "no version")
	} else if v, vok := store.ParseVersion(version.Value); !vok {
		d.problem(store.PVersion, e.Name, version.Line, "malformed version "+version.Value)
	} else {
		d.s.Version, versioned = v, true
		d.versionLoc = valueLoc(*version)
	}
	if !named {
		d.problem(store.PStore, e.Name, e.Line, "no name")
	}
	return named, versioned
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
	for _, kv := range KeyValue(*e) {
		alias := kv.Key
		switch {
		case kv.Err != "":
			d.problem(store.PProperty, e.Name, kv.Line, kv.Err)
			continue
		case ext(kv):
			d.s.Ext = append(d.s.Ext, store.Property{Key: kv.Key, Value: kv.Value})
			continue
		case kv.Value == "" || !oneLine(kv.Value):
			d.problem(store.PProperty, e.Name, kv.Line, "broken store name")
			continue
		case kv.Key == "import":
			alias = deducedAlias(kv.Value)
			if alias == "" || strings.HasPrefix(alias, "@") {
				d.problem(store.PProperty, e.Name, kv.Line, "no alias can be deduced from "+kv.Value)
				continue
			}
		}
		ims = append(ims, imp{store.Import{Alias: alias, Name: kv.Value, Loc: entryLoc(e, kv)}, kv.Line})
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

// attrs reads a key-value section keyed by attribute names, each line
// passed to add. `@` keys are extension properties.
func (d *decoder) attrs(e *Entry, repeats func(string) bool, add func(KV)) {
	for _, kv := range d.last(e, KeyValue(*e), repeats) {
		switch {
		case kv.Err != "":
			d.problem(store.PProperty, e.Name, kv.Line, kv.Err)
		case ext(kv):
			d.s.Ext = append(d.s.Ext, store.Property{Key: kv.Key, Value: kv.Value})
		case !ql.IsName(kv.Key):
			d.problem(store.PProperty, e.Name, kv.Line, "not an attribute name: "+kv.Key)
		default:
			add(kv)
		}
	}
}

// types reads store/types. A type that isn't one of the query language's
// is the store's to report (unknown-type), since it still claims the name.
func (d *decoder) types(e *Entry) {
	d.attrs(e, noRepeat, func(kv KV) {
		d.s.Types = append(d.s.Types, store.Typing{Name: kv.Key, Type: kv.Value, Loc: entryLoc(e, kv)})
	})
}

func (d *decoder) static(e *Entry) {
	d.attrs(e, repeat, func(kv KV) {
		d.s.Static = append(d.s.Static, store.Static{Attr: ql.Attr{Name: kv.Key, Value: kv.Value}, Loc: entryLoc(e, kv)})
	})
}

func (d *decoder) dynamic(e *Entry) {
	for _, kv := range d.last(e, KeyValue(*e), noRepeat) {
		bad := func(msg string) { d.problem(store.PProperty, e.Name, kv.Line, msg) }
		switch {
		case kv.Err != "":
			bad(kv.Err)
		case ext(kv):
			d.s.Ext = append(d.s.Ext, store.Property{Key: kv.Key, Value: kv.Value})
		case !slices.Contains(store.InjectorNames, kv.Key):
			bad("unknown injector " + kv.Key)
		default:
			argv := words(kv.Value)
			if len(argv) == 0 {
				bad("no program")
				continue
			}
			if d.s.Injectors == nil {
				d.s.Injectors = map[string]store.Injector{}
			}
			d.s.Injectors[kv.Key] = store.Injector{Argv: argv, Loc: entryLoc(e, kv)}
		}
	}
}

// words splits an injector's command line into words (store/values/dynamic
// 1-2): at unescaped spaces and tabs, with `\` before a space, a tab or
// another `\` removed.
func words(v string) []string {
	var out []string
	var w []byte
	in := false
	for i := 0; i < len(v); i++ {
		c := v[i]
		switch {
		case c == ' ' || c == '\t':
			if in {
				out, w, in = append(out, string(w)), nil, false
			}
			continue
		case c == '\\' && i+1 < len(v) && (v[i+1] == ' ' || v[i+1] == '\t' || v[i+1] == '\\'):
			i++
			c = v[i]
		}
		w, in = append(w, c), true
	}
	if in {
		out = append(out, string(w))
	}
	return out
}

// docs reads store/docs. Lines are read from the last, so a line that
// documents only what later ones do is a duplicate and isn't checked; a
// set keeps the members no later line documents.
func (d *decoder) docs(e *Entry) {
	var names []string
	var items []ql.Constraint // one per documented value, single items
	var nameDocs, valueDocs []store.Documentation
	for i := len(e.Content) - 1; i >= 0; i-- {
		l := e.Content[i]
		if l.Node.Kind != KDoc {
			continue
		}
		token, rest := text(l.Node.Kid(KSubject)), text(l.Node.Kid(KChars))
		if strings.HasPrefix(token, "@") {
			continue // an extension's (`store/docs` 5)
		}
		bad := func(msg string) { d.problem(store.PProperty, e.Name, l.Num, msg) }
		doc := store.Documentation{Name: token, Loc: store.Loc{Entry: e.Name, Line: l.Num}}
		var dup bool
		if name, val, isValue := strings.Cut(token, "="); isValue {
			f, ds := ql.ParseFilter([]byte(token))
			if len(ds) > 0 || len(f.Constraints) != 1 || f.Constraints[0].Op != ql.Eq {
				bad("broken value " + val)
				continue
			}
			c := f.Constraints[0]
			// A set is each of its members (memo.md, Documentation 2): a
			// line with a member a later line documents isn't used.
			var dups []ql.Item
			var these []ql.Constraint
			for _, it := range c.Value.Items {
				one := ql.Constraint{Name: name, Value: ql.Value{Items: []ql.Item{it}}}
				if slices.ContainsFunc(items, one.Same) {
					dups = append(dups, it)
				}
				these = append(these, one)
			}
			items = append(items, these...)
			if dup = len(dups) > 0; dup {
				d.problem(PDuplicateProperty, e.Name, l.Num, name+"="+ql.Value{Items: dups, Set: len(dups) > 1}.String()+" is documented more than once")
			}
			doc.Name, doc.Value = name, &c.Value
		} else if !ql.IsName(token) {
			bad("not an attribute name: " + token)
			continue
		} else {
			dup = slices.Contains(names, token)
			names = append(names, token)
		}
		if dup {
			if doc.Value == nil {
				d.problem(PDuplicateProperty, e.Name, l.Num, token+" is documented more than once")
			}
			continue
		}
		if rest != "" {
			after, ok := strings.CutPrefix(strings.TrimLeft(rest, " \t"), "#")
			doc.Text = strings.TrimLeft(after, " \t")
			switch {
			case !ok || after != "" && doc.Text == after:
				bad("text after " + token + " that isn't documentation")
				continue
			case !oneLine(doc.Text):
				bad("documentation contains a carriage return")
				continue
			}
		}
		if doc.Value == nil {
			nameDocs = append(nameDocs, doc)
		} else {
			valueDocs = append(valueDocs, doc)
		}
	}
	slices.Reverse(nameDocs)
	slices.Reverse(valueDocs)
	d.s.NameDocs = append(d.s.NameDocs, nameDocs...)
	d.s.ValueDocs = append(d.s.ValueDocs, valueDocs...)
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
		if slug, _, ok := strings.Cut(name, "/"); ok && slug != "store" && !seen[slug] {
			seen[slug] = true
			slugs = append(slugs, slug)
		}
	}
	for _, slug := range slugs {
		m := &store.Memo{Slug: slug}
		for _, sec := range []string{"pragmas", "annotations", "instructions"} {
			if e, has := entries[slug+"/"+sec]; has && (m.Loc.Line == 0 || e.Line < m.Loc.Line) {
				m.Loc = store.Loc{Entry: e.Name, Line: e.Line}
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
				if !store.Blank(l.Text) {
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
	for _, kv := range d.last(e, KeyValue(*e), func(k string) bool { return k != "state" }) {
		switch {
		case kv.Err != "":
			bad(kv, kv.Err)
		case ext(kv):
			m.Ext = append(m.Ext, store.Property{Key: kv.Key, Value: kv.Value})
		case kv.Key == "filter":
			f, ds := ql.ParseFilter([]byte(kv.Value))
			if len(ds) > 0 {
				// At least one byte wide, but never past the value.
				end := min(max(ds[0].Span.End, ds[0].Span.Start+1), len(kv.Value))
				loc := store.Loc{Line: kv.Line, Col: kv.Col + ds[0].Span.Start, EndCol: kv.Col + max(end, ds[0].Span.Start)}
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

// entryLoc is valueLoc naming the entry, for the parts of a store that
// problems found while loading point at (txtar.md, Problems).
func entryLoc(e *Entry, kv KV) store.Loc {
	l := valueLoc(kv)
	l.Entry = e.Name
	return l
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
	for _, kv := range KeyValue(*e) {
		switch {
		case kv.Err != "":
			d.problem(store.PProperty, e.Name, kv.Line, kv.Err)
		case ext(kv):
			m.Ext = append(m.Ext, store.Property{Key: kv.Key, Value: kv.Value})
		case kv.Key == "rationale":
			m.Rationale = append(m.Rationale, kv.Value)
		case kv.Key == "provenance":
			m.Provenance = append(m.Provenance, kv.Value)
		default:
			d.problem(store.PProperty, e.Name, kv.Line, "unknown annotation "+kv.Key)
		}
	}
}
