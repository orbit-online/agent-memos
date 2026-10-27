package lsp

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"go.lsp.dev/protocol"
	"go.lsp.dev/uri"

	"github.com/orbit-online/agent-memos/output"
	"github.com/orbit-online/agent-memos/ql"
	"github.com/orbit-online/agent-memos/store"
)

// at is a cursor in a document, with what the stores say about it.
type at struct {
	s     *Server
	a     *analysisView
	lines []line
	l     line
	n     int    // txtar line
	b     int    // byte in the line
	pre   string // the line up to the cursor
	pos   positions
	// The client line the cursor is on starts and ends at these bytes
	// of the txtar line: a lone carriage return ends a client line.
	segStart, segEnd int
}

type analysisView struct {
	set  *store.Set
	self *store.Store // the document's store, nil when it didn't decode
}

func (s *Server) at(u uri.URI, pos protocol.Position) (at, bool) {
	a, docs := s.analysis()
	text, ok := docs[u]
	if !ok {
		return at{}, false
	}
	m := s.positions(text)
	n, b, ok := m.byteAt(pos)
	if !ok {
		return at{}, false
	}
	lines := scan(text)
	v := &analysisView{set: a.Set}
	for _, st := range a.Set.Stores {
		if st.Source == path(u) {
			v.self = st
		}
	}
	l := lines[n]
	_, segStart, segEnd, _ := m.segment(n, b)
	return at{s: s, a: v, lines: lines, l: l, n: n, b: b, pre: l.text[:b], pos: m, segStart: segStart, segEnd: segEnd}, true
}

// names returns every attribute name a loaded filter constrains or a
// loaded store types, documents or injects as a static value, in store
// order.
func (v *analysisView) names() []string {
	var out []string
	add := func(n string) {
		if !slices.Contains(out, n) {
			out = append(out, n)
		}
	}
	for _, st := range v.set.Stores {
		for _, m := range st.Memos {
			for _, f := range m.Filters {
				for _, c := range f.Constraints {
					add(c.Name)
				}
			}
		}
		for _, ty := range st.Types {
			add(ty.Name)
		}
		for _, d := range st.NameDocs {
			add(d.Name)
		}
		for _, a := range st.Static {
			add(a.Name)
		}
	}
	return out
}

// values returns the values of name that loaded filters use or loaded
// stores document or inject as static values.
func (v *analysisView) values(name string) []ql.Item {
	var out []ql.Item
	add := func(it ql.Item) {
		if !slices.ContainsFunc(out, it.Same) {
			out = append(out, it)
		}
	}
	for _, st := range v.set.Stores {
		for _, m := range st.Memos {
			for _, f := range m.Filters {
				for _, c := range f.Constraints {
					if c.Name == name {
						for _, it := range c.Value.Items {
							add(it)
						}
					}
				}
			}
		}
	}
	for _, d := range v.set.ValueDocs(name) {
		add(d.Value.Items[0])
	}
	for _, st := range v.set.Stores {
		for _, a := range st.Static {
			if a.Name == name {
				add(ql.Lit(a.Value))
			}
		}
	}
	return out
}

func (v *analysisView) nameDocs(name string) []string {
	if d, ok := v.set.NameDoc(name); ok {
		return []string{d.Text}
	}
	return nil
}

func (v *analysisView) valueDocs(name string, it ql.Item) []string {
	if d, ok := v.set.ValueDoc(name, it); ok {
		return []string{d.Text}
	}
	return nil
}

// segment returns the start of the constraint the cursor is in, within a
// filter value: after the last unescaped space or tab before it.
func segment(v string) int {
	start := 0
	for i := 0; i < len(v); i++ {
		switch {
		case v[i] == '\\':
			i++
		case ql.IsWSP(v[i]):
			start = i + 1
		}
	}
	return min(start, len(v))
}

// nameOp splits a constraint's text into its name, its operator and the
// rest.
func nameOp(c string) (name, op, rest string) {
	i := 0
	for i < len(c) && ql.IsNameChar(c[i]) {
		i++
	}
	j := i
	for j < len(c) && ql.IsOpChar(c[j]) {
		j++
	}
	return c[:i], c[i:j], c[j:]
}

func (c at) edit(start int, label string, kind protocol.CompletionItemKind, detail string) protocol.CompletionItem {
	item := protocol.CompletionItem{
		Label: label,
		Kind:  kind,
		TextEdit: &protocol.TextEdit{
			Range:   protocol.Range{Start: c.pos.pos(c.n, max(start, c.segStart)), End: c.pos.pos(c.n, c.b)},
			NewText: label,
		},
	}
	if detail != "" {
		item.Documentation = protocol.String(detail)
	}
	return item
}

func (s *Server) Completion(_ context.Context, p *protocol.CompletionParams) (protocol.CompletionResult, error) {
	c, ok := s.at(p.TextDocument.URI, p.Position)
	if !ok {
		return &protocol.CompletionList{Items: []protocol.CompletionItem{}}, nil
	}
	return &protocol.CompletionList{Items: c.complete()}, nil
}

var sectionKeys = map[string][]string{
	"store/properties":     {"version", "name", "description"},
	"store/imports":        {"import"},
	"store/values/dynamic": store.InjectorNames,
	"pragmas":              {"filter", "before", "after", "state"},
	"annotations":          {"rationale"},
}

func (c at) complete() []protocol.CompletionItem {
	var out []protocol.CompletionItem
	switch {
	case c.pre == "--" || strings.HasPrefix(c.pre, "-- ") && c.l.kind != kHereBody:
		have := map[string]bool{}
		var slugs []string
		for _, l := range c.lines {
			if l.kind == kMarker {
				have[l.entry] = true
				if slug, _, ok := strings.Cut(l.entry, "/"); ok && slug != "store" && !slices.Contains(slugs, slug) {
					slugs = append(slugs, slug)
				}
			}
		}
		names := []string{"store/properties", "store/imports", "store/types", "store/docs", "store/values/static", "store/values/dynamic"}
		for _, slug := range slugs {
			names = append(names, slug+"/pragmas", slug+"/annotations", slug+"/instructions")
		}
		for _, n := range names {
			if !have[n] {
				item := c.edit(0, "-- "+n+" --", protocol.CompletionItemKindModule, "")
				item.TextEdit.(*protocol.TextEdit).Range.End = c.pos.pos(c.n, c.segEnd)
				out = append(out, item)
			}
		}
	case c.l.kind == kDocs && !strings.ContainsAny(c.pre, " \t"):
		key, _, value := strings.Cut(c.pre, "=")
		if value {
			for _, it := range c.a.values(key) {
				out = append(out, c.edit(len(key)+1, it.String(), protocol.CompletionItemKindValue, ""))
			}
			break
		}
		for _, k := range c.a.names() {
			out = append(out, c.edit(0, k, protocol.CompletionItemKindProperty, strings.Join(c.a.nameDocs(k), "\n")))
		}
	case c.l.kind == kKV && !strings.Contains(c.pre, "="):
		keys := sectionKeys[c.l.section]
		if c.l.section == "store/types" || c.l.section == "store/values/static" {
			keys = c.a.names()
		}
		for _, k := range keys {
			out = append(out, c.edit(0, k+"=", protocol.CompletionItemKindProperty, strings.Join(c.a.nameDocs(k), "\n")))
		}
	case c.l.kind == kKV:
		key, v, _ := strings.Cut(c.pre, "=")
		off := len(key) + 1
		switch {
		case c.l.section == "pragmas" && key == "filter":
			out = c.completeConstraint(off, v, false)
		case c.l.section == "store/values/static":
			for _, it := range c.a.values(key) {
				out = append(out, c.edit(off, it.Bytes, protocol.CompletionItemKindValue, ""))
			}
		case c.l.section == "store/types":
			for t := ql.String; t <= ql.DateTime; t++ {
				out = append(out, c.edit(off, t.String(), protocol.CompletionItemKindEnumMember, ""))
			}
		case c.l.section == "pragmas" && (key == "before" || key == "after"):
			out = c.completeRefs(off)
		case c.l.section == "pragmas" && key == "state":
			for _, v := range []string{"enabled", "disabled"} {
				out = append(out, c.edit(off, v, protocol.CompletionItemKindEnumMember, ""))
			}
		case c.l.section == "store/properties" && key == "version":
			for _, v := range store.Versions {
				out = append(out, c.edit(off, v.String(), protocol.CompletionItemKindEnumMember, ""))
			}
		}
	case c.l.kind == kFree:
		i := strings.LastIndex(c.pre, "`memo:")
		if i < 0 || strings.Contains(c.pre[i+1:], "`") {
			break
		}
		body := c.pre[i+6:]
		switch {
		case strings.HasPrefix(body, "list:"):
			for _, n := range c.a.names() {
				out = append(out, c.edit(i+11, n, protocol.CompletionItemKindVariable, strings.Join(c.a.nameDocs(n), "\n")))
			}
		case strings.HasPrefix(body, "get:"):
			out = c.completeConstraint(i+10, body[4:], true)
		default:
			for _, k := range []string{"get:", "list", "list:"} {
				out = append(out, c.edit(i+6, k, protocol.CompletionItemKindKeyword, ""))
			}
		}
	}
	if out == nil {
		out = []protocol.CompletionItem{}
	}
	return out
}

// completeConstraint completes the constraint at the end of v, which
// starts at byte off: an attribute name, or a value after its operator.
// written means a written notification: values are literal, the operator
// is `=`.
func (c at) completeConstraint(off int, v string, written bool) []protocol.CompletionItem {
	var out []protocol.CompletionItem
	seg := segment(v)
	name, op, _ := nameOp(v[seg:])
	if op == "" {
		for _, n := range c.a.names() {
			out = append(out, c.edit(off+seg, n, protocol.CompletionItemKindVariable, strings.Join(c.a.nameDocs(n), "\n")))
		}
		return out
	}
	for _, it := range c.a.values(name) {
		if written && it.IsGlob() {
			continue
		}
		text := it.String()
		out = append(out, c.edit(off+seg+len(name)+len(op), text, protocol.CompletionItemKindValue, strings.Join(c.a.valueDocs(name, it), "\n")))
	}
	return out
}

func (c at) completeRefs(off int) []protocol.CompletionItem {
	var out []protocol.CompletionItem
	self := c.a.self
	if self == nil {
		return out
	}
	for _, m := range self.Memos {
		out = append(out, c.edit(off, m.Slug, protocol.CompletionItemKindReference, ""))
	}
	for _, im := range self.Imports {
		for _, st := range c.a.set.Stores {
			if st.Name != im.Name {
				continue
			}
			for _, m := range st.Memos {
				out = append(out, c.edit(off, im.Alias+"/"+m.Slug, protocol.CompletionItemKindReference, ""))
			}
		}
	}
	return out
}

// ref returns the memo reference of a before or after line.
func (c at) ref() (store.Ref, bool) {
	key, v, ok := strings.Cut(c.l.text, "=")
	if c.l.kind != kKV || c.l.section != "pragmas" || !ok || (key != "before" && key != "after") || c.b <= len(key) {
		return store.Ref{}, false
	}
	i := strings.LastIndex(v, "/")
	r := store.Ref{Slug: v[i+1:]}
	if i >= 0 {
		r.Alias = v[:i]
	}
	return r, true
}

func markdown(text string) *protocol.Hover {
	return &protocol.Hover{Contents: &protocol.MarkupContent{Kind: protocol.MarkupKindMarkdown, Value: text}}
}

func fence(text string) string { return "```\n" + strings.TrimSuffix(text, "\n") + "\n```" }

func (s *Server) Hover(_ context.Context, p *protocol.HoverParams) (*protocol.Hover, error) {
	c, ok := s.at(p.TextDocument.URI, p.Position)
	if !ok {
		return nil, nil
	}
	if r, ok := c.ref(); ok && c.a.self != nil {
		e := c.a.set.Resolve(c.a.self, r)
		if e == nil {
			return markdown("`" + r.String() + "` resolves to no memo"), nil
		}
		return markdown(fmt.Sprintf("**%s** in %s\n\n%s", e.Memo.Slug, e.Store.Label(), fence(e.Memo.Instructions))), nil
	}
	if c.l.kind == kKV && c.l.section == "pragmas" && strings.HasPrefix(c.l.text, "filter=") && c.b >= 7 {
		return c.hoverConstraint(7), nil
	}
	if c.l.kind == kFree {
		for _, lk := range ql.FindLookups([]byte(c.l.text)) {
			if c.b < lk.Span.Start || c.b >= lk.Span.End {
				continue
			}
			inj := s.svc.Inject(c.a.set, false)
			env := c.a.set.Env(s.svc.Env)
			call := output.Call{Set: c.a.set, Env: env}
			if lk.Kind == ql.Get {
				call.Read = env.Read([]byte(lk.Arg), inj, nil)
				return markdown(fence(string(output.Get(call)))), nil
			}
			call.Read = env.Read(nil, inj, nil)
			return markdown(fence(string(output.List(call, lk.Arg)))), nil
		}
	}
	return nil, nil
}

// hoverConstraint describes the attribute name or value under the cursor
// in a filter that starts at byte off.
func (c at) hoverConstraint(off int) *protocol.Hover {
	v := c.l.text[off:]
	rel := c.b - off
	// The constraint around the cursor.
	start := segment(v[:rel])
	end := start
	for end < len(v) && !ql.IsWSP(v[end]) {
		if v[end] == '\\' {
			end++
		}
		end++
	}
	name, op, val := nameOp(v[start:min(end, len(v))])
	if name == "" {
		return nil
	}
	if rel < start+len(name)+len(op) || val == "" {
		text := fmt.Sprintf("`%s`: %s", name, c.a.set.Types(name))
		for _, d := range c.a.nameDocs(name) {
			text += "\n\n" + d
		}
		return markdown(text)
	}
	f, ds := ql.ParseFilter([]byte(name + "=" + val))
	if len(ds) > 0 || len(f.Constraints) != 1 {
		return nil
	}
	var text []string
	for _, it := range f.Constraints[0].Value.Items {
		for _, d := range c.a.valueDocs(name, it) {
			text = append(text, "`"+name+"="+it.String()+"`: "+d)
		}
	}
	if len(text) == 0 {
		return nil
	}
	return markdown(strings.Join(text, "\n\n"))
}

func (s *Server) Definition(_ context.Context, p *protocol.DefinitionParams) (protocol.DefinitionResult, error) {
	c, ok := s.at(p.TextDocument.URI, p.Position)
	if !ok || c.a.self == nil {
		return nil, nil
	}
	a, docs := s.analysis()
	loc := func(st *store.Store, l store.Loc) protocol.DefinitionResult {
		p := s.positions(string(a.Sources[st])).pos(max(l.Line-1, 0), 0)
		return &protocol.Location{URI: uriOf(docs, st.Source), Range: protocol.Range{Start: p, End: p}}
	}
	if r, ok := c.ref(); ok {
		if e := c.a.set.Resolve(c.a.self, r); e != nil {
			return loc(e.Store, e.Memo.Loc), nil
		}
		return nil, nil
	}
	if c.l.kind == kKV && c.l.section == "store/imports" {
		if _, name, ok := strings.Cut(c.l.text, "="); ok {
			for _, st := range c.a.set.Stores {
				if st.Name == name {
					return loc(st, st.Loc), nil
				}
			}
		}
	}
	return nil, nil
}
