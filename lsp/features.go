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
	"github.com/orbit-online/agent-memos/txtar"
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
	"annotations":          {"rationale", "provenance"},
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

// Hover shows the memo a reference resolves to; an attribute name's
// type and merged documentation; a value's merged documentation;
// elsewhere in a lookup, its answer; and the docs of a section marker, a
// key of a section the encoding defines and the problems under the
// cursor.
func (s *Server) Hover(_ context.Context, p *protocol.HoverParams) (*protocol.Hover, error) {
	c, ok := s.at(p.TextDocument.URI, p.Position)
	if !ok {
		return nil, nil
	}
	var text []string
	if h := s.hover(c); h != "" {
		text = append(text, h)
	}
	text = append(text, s.diagnosticDocs(p.TextDocument.URI, p.Position)...)
	if len(text) == 0 {
		return nil, nil
	}
	return markdown(strings.Join(text, "\n\n")), nil
}

func (s *Server) hover(c at) string {
	if r, ok := c.ref(); ok && c.a.self != nil {
		e := c.a.set.Resolve(c.a.self, r)
		if e == nil {
			return "`" + r.String() + "` resolves to no memo"
		}
		return fmt.Sprintf("**%s** in %s\n\n%s", e.Memo.Slug, e.Store.Label(), fence(e.Memo.Instructions))
	}
	if c.l.kind == kMarker {
		section := c.l.section
		if strings.HasPrefix(c.l.entry, "store/bin/") {
			section = "store/bin/NAME"
		}
		if d, ok := sectionDocs[section]; ok {
			return "**`" + section + "`**\n\n" + d
		}
	}
	if key, _, _ := strings.Cut(c.l.text, "="); c.l.kind == kKV && c.b <= len(key) {
		if d, ok := keyDocs[[2]string{c.l.section, key}]; ok {
			return "**`" + key + "`** in `" + c.l.section + "`\n\n" + d
		}
	}
	if a, ok := c.attr(); ok && a.items == nil {
		text := fmt.Sprintf("`%s`: %s", a.name, c.a.set.Types(a.name))
		for _, d := range c.a.nameDocs(a.name) {
			text += "\n\n" + d
		}
		return text
	} else if ok {
		var text []string
		for _, it := range a.items {
			for _, d := range c.a.valueDocs(a.name, it) {
				text = append(text, "`"+a.name+"="+it.String()+"`: "+d)
			}
		}
		if len(text) > 0 {
			return strings.Join(text, "\n\n")
		}
	}
	if lk, ok := c.lookup(); ok {
		inj := s.svc.Inject(c.a.set, false)
		env := c.a.set.Env(s.svc.Env)
		call := output.Call{Set: c.a.set, Env: env}
		if lk.Kind == ql.Get {
			call.Read = env.Read([]byte(lk.Arg), inj, nil)
			return fence(string(output.Get(call)))
		}
		call.Read = env.Read(nil, inj, nil)
		return fence(string(output.List(call, lk.Arg)))
	}
	return ""
}

// diagnosticDocs returns the docs of the problems and likely mistakes whose
// diagnostics cover pos.
func (s *Server) diagnosticDocs(u uri.URI, pos protocol.Position) []string {
	a, docs := s.analysis()
	m := s.positions(docs[u])
	before := func(p, q protocol.Position) bool {
		return p.Line < q.Line || p.Line == q.Line && p.Character <= q.Character
	}
	var out []string
	for _, pr := range slices.Concat(a.Problems, a.Warnings) {
		d, ok := problemDocs[pr.Name]
		if !ok || pr.Source != path(u) || !pr.Located() {
			continue
		}
		if r := m.rangeOf(pr.Loc); before(r.Start, pos) && before(pos, r.End) {
			if d = "**`" + pr.Name + "`**\n\n" + d; !slices.Contains(out, d) {
				out = append(out, d)
			}
		}
	}
	return out
}

// CodeAction offers, for each lint warning among the diagnostics, to
// ignore it on its line, in its memo or in the file, as each applies.
func (s *Server) CodeAction(_ context.Context, p *protocol.CodeActionParams) ([]protocol.CommandOrCodeAction, error) {
	a, docs := s.analysis()
	out := []protocol.CommandOrCodeAction{}
	text, ok := docs[p.TextDocument.URI]
	if !ok {
		return out, nil
	}
	m, source := s.positions(text), path(p.TextDocument.URI)
	quickFix := protocol.CodeActionKindQuickFix
	for _, d := range p.Context.Diagnostics {
		code, _ := d.Code.(protocol.String)
		i := slices.IndexFunc(a.Warnings, func(w store.Problem) bool {
			return w.Source == source && w.Name == string(code) && m.rangeOf(w.Loc) == d.Range
		})
		if d.Severity != protocol.DiagnosticSeverityWarning || i < 0 {
			continue
		}
		w := a.Warnings[i]
		for _, sc := range []struct{ scope, where string }{
			{txtar.IgnoreLine, "on this line"}, {txtar.IgnoreMemo, "in this memo"}, {txtar.IgnoreFile, "in this file"},
		} {
			if w.Name == txtar.PUnusedIgnore && sc.scope != txtar.IgnoreFile {
				continue
			}
			to, err := txtar.AddIgnore([]byte(text), sc.scope, w.Name, w.Line)
			if err != nil {
				continue
			}
			out = append(out, &protocol.CodeAction{
				Title:       "Ignore " + w.Name + " " + sc.where,
				Kind:        &quickFix,
				Diagnostics: []protocol.Diagnostic{d},
				Edit:        &protocol.WorkspaceEdit{Changes: map[uri.URI][]protocol.TextEdit{p.TextDocument.URI: {m.edit(string(to))}}},
			})
		}
	}
	return out, nil
}

// edit is the edit that turns the document into to, replacing whole
// txtar lines.
func (m positions) edit(to string) protocol.TextEdit {
	from, p, q := m.text, 0, 0
	for p < len(from) && p < len(to) && from[p] == to[p] {
		p++
	}
	p = strings.LastIndexByte(from[:p], '\n') + 1
	for q < len(from)-p && q < len(to)-p && from[len(from)-1-q] == to[len(to)-1-q] {
		q++
	}
	for q > 0 && q < len(from) && from[len(from)-q-1] != '\n' {
		q--
	}
	// A client position, since a carriage return that ends the document
	// ends a client line but no txtar line.
	at := func(off int) protocol.Position {
		l, c := m.client.Pos(off)
		cs, ce := m.client.Line(l)
		return protocol.Position{Line: uint32(l - 1), Character: m.s.char(m.text[cs:ce], c-1)}
	}
	return protocol.TextEdit{Range: protocol.Range{Start: at(p), End: at(len(from) - q)}, NewText: to[p : len(to)-q]}
}
