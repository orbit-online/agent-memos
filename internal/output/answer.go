package output

import (
	"slices"
	"strings"

	"github.com/orbit-online/agent-memos/internal/ql"
	"github.com/orbit-online/agent-memos/internal/store"
)

type Call struct {
	Set       *store.Set
	Env       ql.Env
	Read      ql.Call
	Transmits func(string) bool // nil means every string
}

const (
	PTransport = "transport"
	PInjected  = "injected"
	PHome      = "home"
	PRelative  = "relative-path"
	POverlaps  = "overlap-limit"
)

type answer struct {
	c      Call
	broken []string
	lines  []string
}

func (a *answer) transmits(s string) bool {
	return a.c.Transmits == nil || a.c.Transmits(s)
}

func (a *answer) problem(name, detail string) {
	line := "BROKEN: " + name + ": " + oneLine(detail)
	if !a.transmits(line) {
		// Only MCP refuses strings, and its JSON would send each byte that
		// isn't valid UTF-8 as U+FFFD. Replacing them here sorts the line
		// as sent (Reports 4).
		line = string([]rune(line))
	}
	a.broken = append(a.broken, line)
}

func oneLine(s string) string { return strings.ReplaceAll(s, "\n", `\n`) }

func (a *answer) bytes() []byte {
	var head []string
	for _, m := range a.c.Read.Malformed {
		head = append(head, "MALFORMED: "+m.ReasonText()+": "+oneLine(m.Written))
	}
	slices.Sort(a.broken)
	head = append(head, a.broken...)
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
	for _, p := range Problems(c) {
		a.problem(p.Name, p.Detail())
	}
	return a
}

// Problems are those of the set followed by those of reading the call.
func Problems(c Call) []store.Problem {
	ps := slices.Clone(c.Set.Problems)
	for _, at := range c.Read.Injected {
		ps = append(ps, store.Problem{Name: PInjected, Source: at.Source, Store: at.Store, Where: at.Where, Loc: locOf(at),
			Msg: at.Raw() + " doesn't fit the type " + c.Env.TypeOf(at.Name).String()})
	}
	var badHome string
	if !c.Env.HomeOK() {
		badHome = "no home directory"
		if c.Env.FoundHome != "" {
			badHome = "the home directory " + c.Env.FoundHome + " can't be read as a path"
		}
	}
	for _, at := range c.Read.Home {
		ps = append(ps, store.Problem{Name: PHome, Source: at.Source, Store: at.Store, Where: at.Where, Loc: locOf(at),
			Msg: subject(at) + " can't expand ~: " + badHome})
	}
	for _, at := range c.Read.RelativePath {
		ps = append(ps, store.Problem{Name: PRelative, Source: at.Source, Store: at.Store, Loc: locOf(at),
			Msg: subject(at) + " leads nowhere: " + nowhere(at.Dir)})
	}
	// Absent memos are checked for problems too (Absent memos).
	for _, s := range c.Set.Stores {
		for _, m := range s.Memos {
			for i, f := range m.Filters {
				p := store.Problem{Source: s.Source, Store: s.Label(), Where: m.PragmasWhere, Loc: m.FilterLocs[i]}
				if badHome != "" && c.Env.UsesTilde(f) {
					p.Name, p.Msg = PHome, "filter "+f.String()+" can't expand ~: "+badHome
					ps = append(ps, p)
				}
				if c.Env.LeadsNowhere(f) {
					p.Name, p.Msg = PRelative, "filter "+f.String()+" leads nowhere: "+nowhere(s.Dir)
					ps = append(ps, p)
				}
			}
		}
	}
	return ps
}

func locOf(at ql.Injected) store.Loc {
	return store.Loc{Entry: at.Entry, Line: at.Line, Col: at.Col, EndCol: at.EndCol}
}

func subject(at ql.Injected) string {
	switch {
	case at.Static:
		return "static value " + at.Raw()
	case at.Store != "":
		return "injected value " + at.Raw()
	}
	return "attribute " + at.Raw()
}

func nowhere(dir string) string {
	if dir == "" {
		return "its store has no store directory"
	}
	return "a .. goes above the root"
}

// normalize is Layout 2.
func normalize(text string) string {
	return store.TrimBlank(strings.ReplaceAll(text, "\r\n", "\n"))
}

func Get(c Call) []byte {
	a := newAnswer(c)
	var blocks []*block
	var scopes []Scope
	for _, e := range c.Set.Memos {
		var covering []ql.Filter
		for _, f := range e.Memo.Filters {
			if c.Env.Compile(f).Covers(c.Read.Notification) {
				covering = append(covering, c.Env.Resolve(f))
			}
		}
		if len(covering) == 0 {
			continue
		}
		s := scopeOf(covering, c.Read.UnscopedNames)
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
	prev := -1
	for i, b := range order(c.Set, blocks, gs) {
		if i > 0 {
			a.lines = append(a.lines, "")
		}
		if b.group != prev {
			a.lines = append(a.lines, "SCOPE: "+b.scope.String())
			prev = b.group
		}
		a.lines = append(a.lines, b.text)
	}
	return a.bytes()
}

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
				out = append(out, c.Env.Resolve(f))
			}
		}
	}
	return out
}

func escapeListed(b byte) bool { return b == '`' || b == '#' }

// line follows Listings 4 and 5 and Transport 2.
func (a *answer) line(text string, tags []string, doc string) {
	if !a.transmits(text) {
		a.problem(PTransport, "can't transmit the listing line "+text)
		return
	}
	if !a.transmits(doc) {
		a.problem(PTransport, "can't transmit the documentation of "+text)
		doc = ""
	}
	if strings.HasPrefix(doc, "[") || strings.HasPrefix(doc, `\`) {
		doc = `\` + doc
	}
	l := text
	if len(tags) > 0 || doc != "" {
		l += " # "
		if len(tags) > 0 {
			l += "[" + strings.Join(tags, " ") + "]"
			if doc != "" {
				l += " "
			}
		}
		l += doc
	}
	a.lines = append(a.lines, l)
}

func (a *answer) nameLine(name string) {
	var tags []string
	if t := a.c.Env.TypeOf(name); t != ql.String {
		tags = append(tags, "type="+t.String())
	}
	var doc string
	if d, ok := a.c.Set.NameDoc(name); ok {
		doc = d.Text
	}
	a.line(name, tags, doc)
}

// List answers `memo:list` for the name "" and `memo:list:N` otherwise.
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
	if c.Env.Omitted != nil && c.Env.Omitted(name) {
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
		var tags []string
		if it.IsGlob() {
			tags = append(tags, "matching=glob")
		}
		var doc string
		if d, ok := c.Set.ValueDoc(name, it); ok {
			doc = d.Text
		}
		a.line(name+"="+it.Escape(escapeListed), tags, doc)
	}
	return a.bytes()
}
