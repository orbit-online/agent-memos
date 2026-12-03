package txtar

import (
	"maps"
	"slices"
	"strings"
	"unicode"

	"github.com/orbit-online/agent-memos/ql"
	"github.com/orbit-online/agent-memos/store"
)

// Encode writes a store as a txtar file. Instructions are written as the
// block an implementation prints for them; a store with no txtar form
// (Writable) is written as well as it can be.
func Encode(s *store.Store) []byte {
	var b strings.Builder
	line := func(l string) { b.WriteString(lineOf(l)) }
	free := func(text string) { b.WriteString(freeText(text)) }
	section := ""
	kv := func(key, value string) { b.WriteString(kvText(section, key, value)) }
	open := func(name string) { b.WriteString("-- " + name + " --\n"); section = name }
	ext := func(ps []store.Property) {
		for _, p := range ps {
			kv(p.Key, p.Value)
		}
	}
	open("store/properties")
	kv("version", s.Version.String())
	if s.Name != "" {
		kv("name", s.Name)
	}
	if s.Description != "" {
		kv("description", s.Description)
	}
	ext(s.Ext)
	if len(s.Imports) > 0 {
		open("store/imports")
		for _, im := range s.Imports {
			if deducedAlias(im.Name) == im.Alias {
				kv("import", im.Name)
			} else {
				kv(im.Alias, im.Name)
			}
		}
	}
	if len(s.Types) > 0 {
		open("store/types")
		for _, t := range s.Types {
			kv(t.Name, t.Type)
		}
	}
	if len(s.NameDocs)+len(s.ValueDocs) > 0 {
		open("store/docs")
		for _, d := range append(append([]store.Documentation(nil), s.NameDocs...), s.ValueDocs...) {
			l := d.Name
			if d.Value != nil {
				l += "=" + d.Value.String()
			}
			if d.Text != "" {
				l += " # " + d.Text
			}
			line(escape(l))
		}
	}
	if len(s.Static) > 0 {
		open("store/values/static")
		for _, a := range s.Static {
			kv(a.Name, a.Value)
		}
	}
	if len(s.Injectors) > 0 {
		open("store/values/dynamic")
		for _, name := range store.InjectorNames {
			if inj, ok := s.Injectors[name]; ok {
				words := make([]string, len(inj.Argv))
				for i, w := range inj.Argv {
					words[i] = escapeWord(w)
				}
				kv(name, strings.Join(words, " "))
			}
		}
	}
	for _, name := range slices.Sorted(maps.Keys(s.Programs)) {
		open("store/bin/" + name)
		free(strings.TrimSuffix(s.Programs[name], "\n"))
	}
	for _, m := range s.Memos {
		if len(m.Filters)+len(m.Before)+len(m.After)+len(m.Ext) > 0 || m.Disabled {
			open(m.Slug + "/pragmas")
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
		if len(m.Rationale)+len(m.Provenance) > 0 {
			open(m.Slug + "/annotations")
			for _, r := range m.Rationale {
				kv("rationale", r)
			}
			for _, p := range m.Provenance {
				kv("provenance", p)
			}
		}
		open(m.Slug + "/instructions")
		free(m.Instructions)
	}
	return []byte(b.String())
}

// lineOf ends a line with a line feed, and one whose text ends in a
// carriage return with CRLF, so reading keeps the text's own.
func lineOf(l string) string {
	if strings.HasSuffix(l, "\r") {
		return l + "\r\n"
	}
	return l + "\n"
}

// escape prefixes a `\` to a line that would start a comment, an escape
// or a marker line.
func escape(l string) string {
	if _, marker := MarkerName(l); marker || strings.HasPrefix(l, `\`) || strings.HasPrefix(l, "#") {
		return `\` + l
	}
	return l
}

// freeText writes the lines of a free-form entry that FreeForm reads as
// text, when freeForm(text).
func freeText(text string) string {
	var b strings.Builder
	if text != "" {
		for _, l := range strings.Split(text, "\n") {
			b.WriteString(lineOf(escapeMarker(l)))
		}
	}
	return b.String()
}

// kvText writes the key-value line, or here-document, of the entry named
// section that KeyValue reads as key and value: a here-document where
// the key may open one and the value spans lines or starts with <<.
func kvText(section, key, value string) string {
	if !Here(section, key) || !strings.Contains(value, "\n") && !strings.HasPrefix(value, "<<") {
		if escape(key+"="+value) != key+"="+value {
			key = `\` + key
		}
		return lineOf(key + "=" + value)
	}
	if escape(key+"=") != key+"=" {
		key = `\` + key
	}
	word := "EOF"
	for strings.Contains("\n"+value+"\n", "\n"+word+"\n") {
		word += "_"
	}
	b := lineOf(key + "=<<" + word)
	for _, l := range strings.Split(value, "\n") {
		b += lineOf(escapeMarker(l))
	}
	return b + lineOf(word)
}

// escapeWord writes an injector word (store/values/dynamic 2): a space
// or tab, and a `\` that would escape what follows it, gets a `\`.
func escapeWord(w string) string {
	var b strings.Builder
	for i := 0; i < len(w); i++ {
		c := w[i]
		if c == ' ' || c == '\t' || c == '\\' && (i+1 == len(w) || strings.IndexByte(" \t\\", w[i+1]) >= 0) {
			b.WriteByte('\\')
		}
		b.WriteByte(c)
	}
	return b.String()
}

// freeForm reports whether text reads back as itself from a free-form
// entry: "", or no leading or trailing blank line.
func freeForm(text string) bool {
	lines := strings.Split(text, "\n")
	return text == "" || !store.Blank(lines[0]) && !store.Blank(lines[len(lines)-1])
}

// Writable returns why a store has no txtar form, or "" when it has one.
func Writable(s *store.Store) string {
	// Values of keys that can't hold a here-document, by what they are.
	var plain [][2]string
	switch {
	case s.Name == "":
		return "the store has no name"
	case strings.Contains(s.Name, "\r"):
		return "the name contains a carriage return"
	}
	plain = append(plain, [2]string{"name", s.Name})
	exts := slices.Clone(s.Ext)
	for _, m := range s.Memos {
		exts = append(exts, m.Ext...)
	}
	for _, p := range exts {
		if !strings.HasPrefix(p.Key, "@") || strings.ContainsAny(p.Key, "=\r\n") {
			return "extension property " + p.Key + " has no txtar form"
		}
	}
	// key reports why an attribute name can't be a key: `@` keys are
	// extension properties, and a key holds no carriage return.
	key := func(what, name string) string {
		if !ql.IsName(name) || strings.HasPrefix(name, "@") || strings.Contains(name, "\r") {
			return what + " of " + name + " has no txtar form"
		}
		return ""
	}
	aliases := map[string]bool{}
	for _, im := range s.Imports {
		switch {
		case im.Name == "" || strings.Contains(im.Name, "\r"):
			return "import " + im.Alias + " has a broken store name"
		case im.Alias == "" || strings.ContainsAny(im.Alias, "=\r\n") || strings.HasPrefix(im.Alias, "@") || aliases[im.Alias]:
			return "import alias " + im.Alias + " has no txtar form"
		case im.Alias == "import" && deducedAlias(im.Name) != "import":
			return "import alias import names an import with another deduced alias"
		}
		aliases[im.Alias] = true
		plain = append(plain, [2]string{"import " + im.Alias, im.Name})
	}
	typed := map[string]bool{}
	for _, t := range s.Types {
		if why := key("type", t.Name); why != "" {
			return why
		}
		if typed[t.Name] {
			return t.Name + " is typed twice"
		}
		typed[t.Name] = true
		plain = append(plain, [2]string{"type of " + t.Name, t.Type})
	}
	documented := map[string]bool{}
	var values []ql.Constraint
	for _, d := range append(append([]store.Documentation(nil), s.NameDocs...), s.ValueDocs...) {
		switch {
		case !ql.IsName(d.Name):
			return "documentation of " + d.Name + " has no txtar form"
		case strings.ContainsAny(d.Text, "\n\r") || strings.TrimLeft(d.Text, " \t") != d.Text:
			return "documentation of " + d.Name + " starts with white space or spans lines"
		case d.Value == nil && documented[d.Name]:
			return d.Name + " is documented twice"
		case d.Value == nil:
			documented[d.Name] = true
			continue
		}
		for _, it := range d.Value.Items {
			one := ql.Constraint{Name: d.Name, Value: ql.Value{Items: []ql.Item{it}}}
			if slices.ContainsFunc(values, one.Same) {
				return one.String() + " is documented twice"
			}
			values = append(values, one)
		}
		plain = append(plain, [2]string{"documented value of " + d.Name, d.Value.String()})
	}
	for _, a := range s.Static {
		if why := key("static value", a.Name); why != "" {
			return why
		}
		plain = append(plain, [2]string{"static value of " + a.Name, a.Value})
	}
	for name, inj := range s.Injectors {
		if !slices.Contains(store.InjectorNames, name) {
			return "injector " + name + " has no txtar form"
		}
		if len(inj.Argv) == 0 || slices.ContainsFunc(inj.Argv, func(w string) bool { return w == "" || strings.Contains(w, "\n") }) {
			return "injector " + name + " has an empty word or one that spans lines"
		}
	}
	for name, text := range s.Programs {
		if name == "" || name == "." || name == ".." || strings.Contains(name, "/") || strings.HasPrefix(name, "@") ||
			strings.ContainsAny(name, "\n") || strings.TrimRightFunc(name, unicode.IsSpace) != name {
			return "program name " + name + " has no txtar form"
		}
		if t, ok := strings.CutSuffix(text, "\n"); !ok || !freeForm(t) {
			return "program " + name + " doesn't read back from a free-form entry"
		}
	}
	for _, m := range s.Memos {
		switch {
		case m.Slug == "store" || m.Slug == "." || m.Slug == ".." || strings.HasPrefix(m.Slug, "@") || strings.ContainsAny(m.Slug, "/\r\n"):
			return "slug " + m.Slug + " has no txtar form"
		case strings.TrimFunc(m.Slug, unicode.IsSpace) != m.Slug:
			return "slug " + m.Slug + " starts or ends with white space"
		case strings.Contains(m.Instructions, "\r\n") || !freeForm(m.Instructions):
			return m.Slug + " instructions differ from their block"
		}
		for _, f := range m.Filters {
			plain = append(plain, [2]string{m.Slug + " filter", f.String()})
		}
		for _, r := range append(append([]store.Ref(nil), m.Before...), m.After...) {
			if p, ok := parseRef(r.String()); !ok || p.Alias != r.Alias || p.Slug != r.Slug {
				return m.Slug + " reference " + r.String() + " has no txtar form"
			}
		}
	}
	for _, p := range plain {
		if strings.Contains(p[1], "\n") {
			return p[0] + " spans lines"
		}
	}
	return ""
}
