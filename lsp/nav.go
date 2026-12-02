package lsp

import (
	"context"
	"slices"
	"strings"

	"go.lsp.dev/protocol"

	"github.com/orbit-online/agent-memos/internal/parse"
	"github.com/orbit-online/agent-memos/ql"
	"github.com/orbit-online/agent-memos/store"
	"github.com/orbit-online/agent-memos/transport"
	"github.com/orbit-online/agent-memos/txtar"
)

// attr is the attribute name the cursor is on, in a filter, a docs line,
// a type, a static value or a lookup, and the values of it the cursor is
// on: none on the name, every member of a set on its braces.
type attr struct {
	name  string
	items []ql.Item
}

// rel is where node n starts and ends in the cursor's line.
func (c at) rel(n *parse.Node) (start, end int) {
	return n.Span.Start - c.l.node.Span.Start, n.Span.End - c.l.node.Span.Start
}

func (c at) attr() (attr, bool) {
	switch n := c.l.node; {
	case c.l.kind == kKV && n.Kind == txtar.KKV && n.Diag == nil:
		key := n.Kid(txtar.KKey).Text
		_, eq := c.rel(n.Kid(txtar.KEquals))
		var v string
		if val := n.Kid(txtar.KValue); val != nil {
			v = val.Text
		}
		typed := c.l.section == "store/types" || c.l.section == "store/values/static"
		switch {
		case c.l.section == "pragmas" && key == "filter" && c.b >= eq:
			return inFilter(v, c.b-eq)
		case typed && c.b < eq:
			return attr{name: key}, true
		case c.l.section == "store/values/static":
			return attr{key, []ql.Item{ql.Lit(v)}}, true
		}
	case n.Kind == txtar.KDoc:
		subj := n.Kid(txtar.KSubject)
		if subj == nil {
			break
		}
		start, end := c.rel(subj)
		switch {
		case c.b < start || c.b > end:
		case !strings.Contains(subj.Text, "="):
			return attr{name: subj.Text}, true
		default:
			return inFilter(subj.Text, c.b-start)
		}
	case c.l.kind == kFree:
		if lk, ok := c.lookup(); ok {
			return inLookup(lk, c.b)
		}
	}
	return attr{}, false
}

// inFilter is the attribute at byte b of filter text v. A value has
// items only where its constraint reads.
func inFilter(v string, b int) (attr, bool) {
	for _, n := range ql.FilterTree([]byte(v)).Kids {
		name := n.Kid(ql.KName)
		if n.Kind != ql.KConstraint || b < n.Span.Start || b > n.Span.End || name == nil {
			continue
		}
		// The cursor is on the name up to its end, then on the operator.
		end := name.Span.End + 1
		if op := n.Kid(ql.KOp); op != nil {
			end = max(end, op.Span.End)
		}
		val := n.Kid(ql.KValue)
		if b < end {
			return attr{name: name.Text}, true
		}
		if n.Diag != nil || val == nil || val.Diag != nil {
			return attr{}, false
		}
		var all, at []ql.Item
		val.Walk(func(it *parse.Node) bool {
			if it.Kind != ql.KItem {
				return true
			}
			if it.Diag == nil {
				all = append(all, ql.ItemOf(it))
				if b >= it.Span.Start && b <= it.Span.End && at == nil {
					at = all[len(all)-1:]
				}
			}
			return false
		})
		if at == nil {
			at = all
		}
		return attr{name.Text, at}, len(at) > 0
	}
	return attr{}, false
}

// lookup is the lookup the cursor is in.
func (c at) lookup() (ql.Lookup, bool) {
	for _, lk := range ql.FindLookups([]byte(c.l.text)) {
		if c.b >= lk.Span.Start && c.b < lk.Span.End {
			return lk, true
		}
	}
	return ql.Lookup{}, false
}

// inLookup is the attribute at byte b of a line, in its lookup lk.
func inLookup(lk ql.Lookup, b int) (attr, bool) {
	if lk.Kind == ql.List {
		start := lk.Span.Start + len("`memo:list:")
		if lk.Arg != "" && b >= start && b <= start+len(lk.Arg) {
			return attr{name: lk.Arg}, true
		}
		return attr{}, false
	}
	b -= lk.Span.Start + len("`memo:get:")
	for _, n := range ql.NotificationTree([]byte(lk.Arg)).Kids {
		name := n.Kid(ql.KName)
		if n.Kind != ql.KAttr || b < n.Span.Start || b > n.Span.End || name == nil {
			continue
		}
		if val := n.Kid(ql.KValue); val != nil && b > name.Span.End {
			return attr{name.Text, []ql.Item{ql.ItemOf(val)}}, true
		}
		return attr{name: name.Text}, true
	}
	return attr{}, false
}

// covered returns the memos whose filters cover the notification of a
// `memo:get:N` lookup, in store order.
func (s *Server) covered(set *store.Set, written string) []*store.Entry {
	env := set.Env(s.svc.Env)
	n := env.Read([]byte(written), s.svc.Inject(set, false), nil).Notification
	var out []*store.Entry
	for _, e := range set.Memos {
		if slices.ContainsFunc(e.Memo.Filters, func(f ql.Filter) bool { return env.Compile(f).Covers(n) }) {
			out = append(out, e)
		}
	}
	return out
}

// typings returns where the stores type name, the last claimant first.
func typings(set *store.Set, name string, add func(*store.Store, store.Loc)) {
	for _, st := range slices.Backward(set.Stores) {
		for _, ty := range st.Types {
			if ty.Name == name {
				add(st, ty.Loc)
			}
		}
	}
}

// Definition goes from a memo reference to its memo and from its alias to
// the import, from an import to the store, from an attribute name to
// where the stores type it, from a value to where they document it, the
// last store first, and from a `memo:get:N` lookup to the memos it
// covers.
func (s *Server) Definition(_ context.Context, p *protocol.DefinitionParams) (protocol.DefinitionResult, error) {
	c, ok := s.at(p.TextDocument.URI, p.Position)
	if !ok {
		return nil, nil
	}
	set := c.a.set
	out := protocol.LocationSlice{}
	add := s.locations(&out)
	switch r, isRef := c.ref(); {
	case isRef && c.a.self != nil:
		key, _, _ := strings.Cut(c.l.text, "=")
		if r.Alias != "" && c.b <= len(key)+1+len(r.Alias) {
			for _, im := range slices.Backward(c.a.self.Imports) {
				if im.Alias == r.Alias {
					add(c.a.self, im.Loc)
					break
				}
			}
		} else if e := set.Resolve(c.a.self, r); e != nil {
			add(e.Store, e.Memo.Loc)
		}
	case c.l.kind == kKV && c.l.section == "store/imports":
		if _, name, ok := strings.Cut(c.l.text, "="); ok {
			for _, st := range set.Stores {
				if st.Name == name {
					add(st, st.Loc)
				}
			}
		}
	default:
		if a, ok := c.attr(); ok && a.items == nil {
			typings(set, a.name, add)
		} else if ok {
			for _, st := range slices.Backward(set.Stores) {
				for _, d := range st.ValueDocs {
					if d.Name == a.name && slices.ContainsFunc(d.Value.Items, func(it ql.Item) bool { return slices.ContainsFunc(a.items, it.Same) }) {
						add(st, d.Loc)
					}
				}
			}
		}
		if lk, ok := c.lookup(); ok && lk.Kind == ql.Get && len(out) == 0 {
			for _, e := range s.covered(set, lk.Arg) {
				add(e.Store, e.Memo.Loc)
			}
		}
	}
	if len(out) == 0 {
		return nil, nil
	}
	return out, nil
}

// locations returns a function that adds the line of a location in a
// store to out. A store memo ships has no file to go to.
func (s *Server) locations(out *protocol.LocationSlice) func(*store.Store, store.Loc) {
	a, docs := s.analysis()
	return func(st *store.Store, l store.Loc) {
		if l.Line == 0 || strings.HasPrefix(st.Source, transport.Embed) {
			return
		}
		r := s.positions(string(a.Sources[st])).rangeOf(store.Loc{Line: l.Line})
		*out = append(*out, protocol.Location{URI: uriOf(docs, st.Source), Range: r})
	}
}

// References returns, for an attribute name, every filter in the loaded
// stores that constrains it, at the name, in store order; with the
// declaration, where the stores type it too.
func (s *Server) References(_ context.Context, p *protocol.ReferenceParams) ([]protocol.Location, error) {
	out := protocol.LocationSlice{}
	c, ok := s.at(p.TextDocument.URI, p.Position)
	if !ok {
		return out, nil
	}
	a, ok := c.attr()
	if !ok || a.items != nil {
		return out, nil
	}
	an, docs := s.analysis()
	if p.Context.IncludeDeclaration {
		typings(an.Set, a.name, s.locations(&out))
	}
	for _, st := range an.Set.Stores {
		if strings.HasPrefix(st.Source, transport.Embed) {
			continue
		}
		text := string(an.Sources[st])
		m := s.positions(text)
		for n, l := range scan(text) {
			if l.kind != kKV || l.section != "pragmas" || l.node.Kind != txtar.KKV || nodeText(l.node.Kid(txtar.KKey)) != "filter" {
				continue
			}
			val := l.node.Kid(txtar.KValue)
			if val == nil {
				continue
			}
			off := val.Span.Start - l.node.Span.Start
			for _, k := range ql.FilterTree([]byte(val.Text)).Kids {
				if name := k.Kid(ql.KName); k.Kind == ql.KConstraint && name != nil && name.Text == a.name {
					r := protocol.Range{Start: m.pos(n, off+name.Span.Start), End: m.pos(n, off+name.Span.End)}
					out = append(out, protocol.Location{URI: uriOf(docs, st.Source), Range: r})
				}
			}
		}
	}
	return out, nil
}
