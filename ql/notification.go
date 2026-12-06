package ql

import (
	"slices"
	"strings"

	"github.com/orbit-online/agent-memos/internal/parse"
)

type Attr struct{ Name, Value string }

func (a Attr) String() string { return a.Name + "=" + Lit(a.Value).Escape(isBacktick) }

func isBacktick(b byte) bool { return b == '`' }

func (a Attr) Raw() string { return a.Name + "=" + a.Value }

type Injected struct {
	Attr
	Store string // a store label
	// Last is whether the store is the last claimant of the attribute
	// name (Merging stores 2).
	Last bool
	// Unscoped is whether it is a static value or its injector lists the
	// name on an unscoped line (Injectors 3).
	Unscoped bool
	Static   bool
	Dir      string // the store directory a relative static value leads from
	Source   string // where its store was found
	Where    string // the injector, "" for a static value
	// Entry, Line, Col and EndCol locate the static value or the
	// injector as store.Loc does.
	Entry             string
	Line, Col, EndCol int
}

// Notification is a set of attributes, kept in the order first given.
type Notification struct{ attrs []Attr }

func NewNotification(attrs ...Attr) Notification {
	var n Notification
	for _, a := range attrs {
		n.add(a)
	}
	return n
}

func (n *Notification) add(a Attr) {
	for _, b := range n.attrs {
		if a == b {
			return
		}
	}
	n.attrs = append(n.attrs, a)
}

func (n Notification) Attrs() []Attr { return n.attrs }

// Values is nil when n has no attribute with the name.
func (n Notification) Values(name string) []string {
	var vs []string
	for _, a := range n.attrs {
		if a.Name == name {
			vs = append(vs, a.Value)
		}
	}
	return vs
}

type Reason uint8

const (
	Transport Reason = iota
	Syntax
	TypeMismatch
)

type Malformed struct {
	Written string // the written attribute as passed, escapes included
	Name    string // the attribute name, "" when it can't be read
	Reason  Reason
	Type    Type // for TypeMismatch
}

// ReasonText is REASON as output Reports 2 writes it.
func (m Malformed) ReasonText() string {
	switch m.Reason {
	case Transport:
		return "transport"
	case Syntax:
		return "syntax"
	}
	return "type " + m.Type.String()
}

type Call struct {
	Notification Notification
	Malformed    []Malformed // malformed explicit attributes, in order, once each
	Injected     []Injected  // malformed injected attributes
	// Home are the attributes of the `home` problem, once each, an
	// explicit one without a Store.
	Home []Injected
	// RelativePath are the static values of the `relative-path` problem,
	// once each.
	RelativePath []Injected
	// InjectedNames are the attribute names whose attributes in the
	// notification are all injected.
	InjectedNames map[string]bool
	// UnscopedNames are those of InjectedNames whose attributes are all
	// unscoped, so a scope leaves their constraints out (Scope 1).
	UnscopedNames map[string]bool
}

// transmits nil means every byte. Attributes with an omitted name are
// left out without a report, since the problem `unknown-type` gives the
// cause; one that is malformed by transport or syntax still has one.
func (e Env) Read(written []byte, injected []Injected, transmits func(byte) bool) Call {
	call := Call{InjectedNames: map[string]bool{}, UnscopedNames: map[string]bool{}}
	scoped := map[string]bool{}
	var explicit []Attr
	replaced := map[string]bool{}
	seen := map[string]bool{}
	for _, n := range NotificationTree(written).Kids {
		if n.Kind != KAttr || n.Span.Start == n.Span.End {
			continue
		}
		var home bool
		a, m, ok := e.attr(n, transmits, &home)
		if home {
			call.Home = once(call.Home, Injected{Attr: a})
		}
		switch {
		case ok && e.omitted(a.Name):
			continue
		case ok:
			explicit = append(explicit, a)
			replaced[a.Name] = true
			continue
		case m.Name != "" && strings.HasPrefix(text(n.Kid(KOp)), "="):
			replaced[m.Name] = true // Merging stores 4
		}
		if m.Reason == TypeMismatch && e.omitted(m.Name) {
			continue
		}
		if !seen[m.Written] {
			seen[m.Written] = true
			call.Malformed = append(call.Malformed, m)
		}
	}
	for _, a := range injected {
		if e.omitted(a.Name) {
			continue
		}
		var home bool
		v, ok := e.typed(a.Name, a.Value, &home)
		if home {
			call.Home = once(call.Home, a)
		}
		if !ok && a.Static && e.TypeOf(a.Name) == Path && IsRelativePathForm(v) {
			// A relative static value leads from its store directory; one
			// that leads nowhere stays and satisfies no constraint.
			rel := v
			if v, ok = ResolvePath(a.Dir, rel); !ok {
				v, ok = rel, true
				call.RelativePath = once(call.RelativePath, a)
			}
		}
		if !ok {
			call.Injected = append(call.Injected, a)
			continue
		}
		if a.Last && !replaced[a.Name] {
			call.Notification.add(Attr{a.Name, v})
			call.InjectedNames[a.Name] = true
			scoped[a.Name] = scoped[a.Name] || !a.Unscoped
		}
	}
	for name := range call.InjectedNames {
		call.UnscopedNames[name] = !scoped[name]
	}
	for _, a := range explicit {
		call.Notification.add(a)
	}
	return call
}

func once(s []Injected, a Injected) []Injected {
	if slices.Contains(s, a) {
		return s
	}
	return append(s, a)
}

// Without a usable home directory the `~` stays, which sets home and
// satisfies no constraint.
func (e Env) typed(name, v string, home *bool) (string, bool) {
	t := e.TypeOf(name)
	if t == Path {
		v = ReadPath(v)
	}
	if t == Path && IsPathForm(v) && fromHome(v) {
		if !e.HomeOK() {
			*home = true
			return v, true
		}
		v = expandHome(e.Home, v)
	}
	return v, Fits(t, v)
}

func (e Env) attr(n *parse.Node, transmits func(byte) bool, home *bool) (Attr, Malformed, bool) {
	w := n.String()
	m := Malformed{Written: w, Name: text(n.Kid(KName))}
	if transmits != nil {
		for i := range len(w) {
			if !transmits(w[i]) {
				m.Reason = Transport
				return Attr{}, m, false
			}
		}
	}
	m.Reason = Syntax
	if len(n.Diags()) > 0 {
		return Attr{}, m, false
	}
	val, ok := e.typed(m.Name, unescape(n.Kid(KValue)).Bytes, home)
	if !ok {
		m.Reason, m.Type = TypeMismatch, e.TypeOf(m.Name)
		return Attr{}, m, false
	}
	return Attr{m.Name, val}, m, true
}

// isWChar reports the bytes a written value may have unescaped.
func isWChar(b byte) bool {
	switch b {
	case '\t', '\n', ' ', '*', ',', '?', '[', '\\', ']', '`', '{', '}':
		return false
	}
	return true
}
