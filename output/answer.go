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
	PRelative  = "relative-path"
	POverlaps  = "overlap-limit"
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
	for _, p := range append(slices.Clone(c.Set.Problems), CallProblems(c)...) {
		a.problem(p.Name, p.Detail())
	}
	return a
}

// CallProblems are the problems of a call beyond its stores': each
// malformed injected or static value (`injected`), and a `~` the home
// directory can't expand (`home`).
func CallProblems(c Call) []store.Problem {
	var ps []store.Problem
	for _, at := range c.Read.Injected {
		ps = append(ps, store.Problem{Name: PInjected, Msg: strings.TrimPrefix(at.Store+" "+at.Raw(), " ")})
	}
	home := c.Read.Home
	if !c.Env.HomeOK() {
		// Absent memos are checked for problems too (memo.md, Absent
		// memos), so every memo of a loaded store counts.
		for _, s := range c.Set.Stores {
			for _, m := range s.Memos {
				home = home || slices.ContainsFunc(m.Filters, c.Env.UsesTilde)
			}
		}
	}
	if home {
		ps = append(ps, store.Problem{Name: PHome, Msg: "the home directory " + c.Env.Home + " can't expand ~"})
	}
	relative := c.Read.RelativePath
	for _, s := range c.Set.Stores {
		for _, m := range s.Memos {
			relative = relative || slices.ContainsFunc(m.Filters, c.Env.LeadsNowhere)
		}
	}
	if relative {
		ps = append(ps, store.Problem{Name: PRelative, Msg: "a relative path leads from no store directory or above /"})
	}
	return ps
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
	_, b := Answer(c)
	return b
}

// Block is a memo's instructions in a get answer, in answer order: the
// memo, the scope line it prints under and its text as printed.
type Block struct {
	Entry *store.Entry
	Scope string
	Text  string
}

// Answer answers `memo:get:N` like Get, and returns the answer's blocks.
func Answer(c Call) ([]Block, []byte) {
	a := newAnswer(c)
	var out []Block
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
		out = append(out, Block{Entry: b.e, Scope: b.scope.String(), Text: b.text})
	}
	return out, a.bytes()
}

// listed returns the listed filters of the present memos, in store order
// and filter order: those that overlap the notification of the call's
// injected attributes. A filter for which that can't be decided is left
// out, with the problem `overlap-limit`.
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

// line writes a listing line with its tags and documentation (Listings 4
// and 5), leaving out what the transport can't transmit (Transport 2).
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
	if d, ok := a.c.Set.NameDoc(name); ok && !strings.HasPrefix(name, "@") {
		doc = d.Text
	}
	a.line(name, tags, doc)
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
		if d, ok := c.Set.ValueDoc(name, it); ok && !strings.HasPrefix(name, "@") {
			doc = d.Text
		}
		a.line(name+"="+it.Escape(escapeListed), tags, doc)
	}
	return a.bytes()
}
