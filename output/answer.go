package output

import (
	"slices"
	"strings"

	"github.com/orbit-online/agent-memos/ql"
	"github.com/orbit-online/agent-memos/store"
)

// Call is everything an answer depends on.
type Call struct {
	Set  *store.Set
	Env  ql.Env
	Read ql.Call // the call's notification, read
	// Transmits reports whether the transport can transmit a byte; nil
	// means every byte.
	Transmits func(byte) bool
}

// Problem names this package adds.
const (
	PTransport = "transport"
	PInjected  = "injected"
	PHome      = "home"
	POverlaps  = "overlaps"
)

type answer struct {
	c      Call
	broken []string
	lines  []string
}

func (a *answer) transmits(s string) bool {
	if a.c.Transmits == nil {
		return true
	}
	for i := range len(s) {
		if !a.c.Transmits(s[i]) {
			return false
		}
	}
	return true
}

func (a *answer) problem(name, detail string) {
	a.broken = append(a.broken, "BROKEN: "+name+": "+oneLine(detail))
}

func oneLine(s string) string { return strings.ReplaceAll(s, "\n", `\n`) }

// bytes lays the answer out: report lines or OK, then, after an empty
// line, the rest.
func (a *answer) bytes() []byte {
	var head []string
	for _, m := range a.c.Read.Malformed {
		head = append(head, "MALFORMED: "+m.ReasonText()+": "+oneLine(m.Written))
	}
	slices.Sort(a.broken)
	head = append(head, slices.Compact(a.broken)...)
	if len(head) == 0 {
		head = []string{"OK"}
	}
	if len(a.lines) > 0 {
		head = append(append(head, ""), a.lines...)
	}
	return []byte(strings.Join(head, "\n") + "\n")
}

func newAnswer(c Call) *answer {
	a := &answer{c: c}
	for _, p := range c.Set.Problems {
		a.problem(p.Name, p.Detail())
	}
	for _, at := range c.Read.Injected {
		a.problem(PInjected, strings.TrimPrefix(at.Store+" "+at.Raw(), " "))
	}
	home := c.Read.Home
	if !c.Env.HomeOK() {
		for _, e := range c.Set.Memos {
			home = home || slices.ContainsFunc(e.Memo.Filters, c.Env.UsesTilde)
		}
	}
	if home {
		a.problem(PHome, "the home directory "+c.Env.Home+" can't expand ~")
	}
	return a
}

// normalize is Layout 2: carriage returns before line feeds removed,
// leading and trailing blank lines removed, the final line feed removed.
func normalize(text string) string {
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	blank := func(l string) bool { return strings.Trim(l, " \t") == "" }
	for len(lines) > 0 && blank(lines[0]) {
		lines = lines[1:]
	}
	for len(lines) > 0 && blank(lines[len(lines)-1]) {
		lines = lines[:len(lines)-1]
	}
	return strings.Join(lines, "\n")
}

// Get answers `memo:get:N`.
func Get(c Call) []byte {
	a := newAnswer(c)
	var blocks []*block
	var scopes []Scope
	for _, e := range c.Set.Memos {
		var covering []ql.Filter
		for _, f := range e.Memo.Filters {
			if c.Env.Compile(f).Covers(c.Read.Notification) {
				covering = append(covering, f)
			}
		}
		if len(covering) == 0 {
			continue
		}
		s := scopeOf(covering, c.Read.InjectedNames)
		text := normalize(e.Memo.Instructions)
		if !a.transmits(text) || !a.transmits(s.String()) {
			a.problem(PTransport, e.Store.Label()+" "+e.Memo.Slug+": can't transmit the block")
			continue
		}
		blocks = append(blocks, &block{e: e, text: text})
		scopes = append(scopes, s)
	}
	for i, s := range share(scopes) {
		blocks[i].scope = s
	}
	gs := groups(blocks)
	written := map[int]string{}
	prev := -1
	for i, b := range order(c.Set, blocks, gs) {
		if i > 0 {
			a.lines = append(a.lines, "")
		}
		if b.group != prev {
			if _, ok := written[b.group]; !ok {
				written[b.group] = b.scope.String() // as the first in the output spells it
			}
			a.lines = append(a.lines, "SCOPE: "+written[b.group])
			prev = b.group
		}
		a.lines = append(a.lines, b.text)
	}
	return a.bytes()
}

// listed returns the listed filters of the present memos, in store order
// and filter order: those that overlap the notification of the call's
// injected attributes. A filter for which that can't be decided is left
// out, with the problem `overlaps`.
func (a *answer) listed() []ql.Filter {
	c := a.c
	var inj []ql.Attr
	for _, at := range c.Read.Notification.Attrs() {
		if c.Read.InjectedNames[at.Name] {
			inj = append(inj, at)
		}
	}
	n := ql.NewNotification(inj...)
	var out []ql.Filter
	for _, e := range c.Set.Memos {
		for _, f := range e.Memo.Filters {
			ok, decided := c.Env.Compile(f).Overlaps(n)
			if !decided {
				a.problem(POverlaps, e.Store.Label()+" "+e.Memo.Slug+": can't decide whether filter "+f.String()+" overlaps")
			}
			if ok {
				out = append(out, f)
			}
		}
	}
	return out
}

func escapeListed(b byte) bool { return b == '`' || b == '#' }

// line writes a listing line with its tags and definitions (Listings 4
// and 6), leaving out what the transport can't transmit (Transport 2).
func (a *answer) line(text string, tags []string, defs []string) {
	if !a.transmits(text) {
		a.problem(PTransport, "can't transmit the listing line "+text)
		return
	}
	var kept []string
	for _, d := range defs {
		switch {
		case slices.Contains(kept, d):
		case !a.transmits(d):
			a.problem(PTransport, "can't transmit a definition of "+text)
		default:
			kept = append(kept, d)
		}
	}
	for i, d := range kept {
		if strings.HasPrefix(d, "[") {
			kept[i] = `\` + d
		}
	}
	l := text
	if len(tags) > 0 || len(kept) > 0 {
		l += " # "
		if len(tags) > 0 {
			l += "[" + strings.Join(tags, " ") + "]"
			if len(kept) > 0 {
				l += " "
			}
		}
		if len(kept) > 0 {
			l += kept[0]
		}
	}
	a.lines = append(a.lines, l)
	for _, d := range kept[min(1, len(kept)):] {
		a.lines = append(a.lines, strings.Repeat(" ", len(text)+1)+"# "+d)
	}
}

func (a *answer) nameLine(name string) {
	var tags, defs []string
	if t := a.c.Env.TypeOf(name); t != ql.String {
		tags = append(tags, "type="+t.String())
	}
	if !strings.HasPrefix(name, "@") {
		for _, s := range a.c.Set.Stores {
			for _, d := range s.Facets {
				if d.Name == name {
					defs = append(defs, d.Text)
				}
			}
		}
	}
	a.line(name, tags, defs)
}

// List answers `memo:list` (name "") and `memo:list:N`.
func List(c Call, name string) []byte {
	a := newAnswer(c)
	fs := a.listed()
	if name == "" {
		var names []string
		for _, f := range fs {
			for _, k := range f.Constraints {
				if !c.Read.InjectedNames[k.Name] && !slices.Contains(names, k.Name) {
					names = append(names, k.Name)
				}
			}
		}
		for _, n := range names {
			a.nameLine(n)
		}
		return a.bytes()
	}
	a.nameLine(name)
	var items []ql.Item
	for _, f := range fs {
		for _, k := range f.Constraints {
			if k.Name != name {
				continue
			}
			for _, it := range k.Value.Items {
				if !slices.ContainsFunc(items, it.Same) {
					items = append(items, it)
				}
			}
		}
	}
	for _, it := range items {
		var tags, defs []string
		if it.IsGlob() {
			tags = append(tags, "matching=glob")
		}
		if !strings.HasPrefix(name, "@") {
			for _, s := range c.Set.Stores {
				for _, d := range s.Terms {
					if d.Name == name && slices.ContainsFunc(d.Value.Items, it.Same) {
						defs = append(defs, d.Text)
					}
				}
			}
		}
		a.line(name+"="+it.Escape(escapeListed), tags, defs)
	}
	return a.bytes()
}
