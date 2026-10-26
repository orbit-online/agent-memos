package txtar

import (
	"strings"
	"unicode"

	"github.com/orbit-online/agent-memos/store"
)

// Encode writes a store as a txtar file. Instructions are written as the
// block an implementation prints for them; a slug with no txtar form
// (one starting with white space) is written as it is.
func Encode(s *store.Store) []byte {
	var b strings.Builder
	entry := func(name string) { b.WriteString("-- " + name + " --\n") }
	kv := func(key, value string) {
		heredoc := strings.Contains(value, "\n") || strings.HasPrefix(value, "<<")
		first := key + "="
		if !heredoc {
			first += value
		}
		// A key starting with \ loses it: that escapes keys that would
		// start a comment, an escape or a marker line.
		if _, marker := MarkerName(first); marker || strings.HasPrefix(key, `\`) || strings.HasPrefix(key, "#") {
			key = `\` + key
		}
		if !heredoc {
			b.WriteString(key + "=" + value + "\n")
			return
		}
		word := "EOF"
		for strings.Contains("\n"+value+"\n", "\n"+word+"\n") {
			word += "_"
		}
		b.WriteString(key + "=<<" + word + "\n")
		for _, l := range strings.Split(value, "\n") {
			b.WriteString(escapeMarker(l) + "\n")
		}
		b.WriteString(word + "\n")
	}
	ext := func(ps []store.Property) {
		for _, p := range ps {
			kv(p.Key, p.Value)
		}
	}
	entry("store")
	kv("format", "1.0")
	kv("memo", s.Version.String())
	kv("output", "1.0")
	if s.Name != "" {
		kv("name", s.Name)
	}
	if s.Description != "" {
		kv("description", s.Description)
	}
	ext(s.Ext)
	if len(s.Imports) > 0 {
		entry("imports")
		for _, im := range s.Imports {
			if deducedAlias(im.Name) == im.Alias {
				kv("import", im.Name)
			} else {
				kv(im.Alias, im.Name)
			}
		}
	}
	if len(s.NameDocs) > 0 {
		entry("facets")
		for _, d := range s.NameDocs {
			kv(d.Name, d.Text)
		}
	}
	if len(s.ValueDocs) > 0 {
		entry("terms")
		for _, d := range s.ValueDocs {
			v := d.Value.String()
			if d.Text != "" {
				v += " " + d.Text
			}
			kv(d.Name, v)
		}
	}
	for _, m := range s.Memos {
		if len(m.Filters)+len(m.Before)+len(m.After)+len(m.Ext) > 0 || m.Disabled {
			entry(m.Slug + "/pragmas")
			if m.Disabled {
				kv("state", "disabled")
			}
			for _, f := range m.Filters {
				kv("filter", f.String())
			}
			for _, r := range m.Before {
				kv("before", r.String())
			}
			for _, r := range m.After {
				kv("after", r.String())
			}
			ext(m.Ext)
		}
		if len(m.Rationale) > 0 {
			entry(m.Slug + "/annotations")
			for _, r := range m.Rationale {
				kv("rationale", r)
			}
		}
		entry(m.Slug + "/instructions")
		if m.Instructions != "" {
			for _, l := range strings.Split(m.Instructions, "\n") {
				b.WriteString(escapeMarker(l) + "\n")
			}
		}
	}
	return []byte(b.String())
}

// Writable returns why a store has no txtar form, or "" when it has one:
// a slug that starts with white space (Entry names 6), or a line of text
// ending in a carriage return, which reading drops.
func Writable(s *store.Store) string {
	cr := func(what, text string) string {
		for _, l := range strings.Split(text, "\n") {
			if strings.HasSuffix(l, "\r") {
				return what + " has a line ending in a carriage return"
			}
		}
		return ""
	}
	var texts [][2]string
	texts = append(texts, [2]string{"name", s.Name}, [2]string{"description", s.Description})
	for _, p := range s.Ext {
		texts = append(texts, [2]string{p.Key, p.Value})
	}
	for _, im := range s.Imports {
		texts = append(texts, [2]string{"import " + im.Alias, im.Name})
	}
	for _, d := range append(append([]store.Documentation(nil), s.NameDocs...), s.ValueDocs...) {
		texts = append(texts, [2]string{"documentation of " + d.Name, d.Text})
	}
	for _, m := range s.Memos {
		if strings.TrimLeftFunc(m.Slug, unicode.IsSpace) != m.Slug {
			return "slug " + m.Slug + " starts with white space"
		}
		texts = append(texts, [2]string{m.Slug + " instructions", m.Instructions})
		for _, r := range m.Rationale {
			texts = append(texts, [2]string{m.Slug + " rationale", r})
		}
		for _, f := range m.Filters {
			texts = append(texts, [2]string{m.Slug + " filter", f.String()})
		}
		for _, r := range append(append([]store.Ref(nil), m.Before...), m.After...) {
			texts = append(texts, [2]string{m.Slug + " reference", r.String()})
		}
		for _, p := range m.Ext {
			texts = append(texts, [2]string{m.Slug + " " + p.Key, p.Value})
		}
	}
	for _, t := range texts {
		if why := cr(t[0], t[1]); why != "" {
			return why
		}
	}
	return ""
}
