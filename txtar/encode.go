package txtar

import (
	"strings"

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
	kv("memo", s.Memo.String())
	kv("output", s.Output.String())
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
	if len(s.Facets) > 0 {
		entry("facets")
		for _, d := range s.Facets {
			kv(d.Name, d.Text)
		}
	}
	if len(s.Terms) > 0 {
		entry("terms")
		for _, d := range s.Terms {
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
