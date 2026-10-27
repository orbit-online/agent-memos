package ql

import (
	"strings"

	"github.com/orbit-online/agent-memos/internal/parse"
)

// Attr is a notification attribute: a name and a concrete value.
type Attr struct{ Name, Value string }

func (a Attr) String() string { return a.Name + "=" + Lit(a.Value).Escape(isBacktick) }

func isBacktick(b byte) bool { return b == '`' }

// Raw is the raw form of the attribute: name, `=` and the value's bytes.
func (a Attr) Raw() string { return a.Name + "=" + a.Value }

// Injected is an attribute a store injects.
type Injected struct {
	Attr
	Store string // the label of the store that injected it
	// Last is whether the store is the last claimant of the attribute
	// name (memo.md, Merging stores 2): only then is the attribute part
	// of the notification.
	Last bool
}

// Notification is a set of attributes, kept in the order first given.
type Notification struct{ attrs []Attr }

// NewNotification returns the notification of attrs, each counted once.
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

// Attrs returns the attributes.
func (n Notification) Attrs() []Attr { return n.attrs }

// Values returns the values of name, nil when n has none.
func (n Notification) Values(name string) []string {
	var vs []string
	for _, a := range n.attrs {
		if a.Name == name {
			vs = append(vs, a.Value)
		}
	}
	return vs
}

// Reason says why an attribute is malformed.
type Reason uint8

const (
	Transport Reason = iota
	Syntax
	TypeMismatch
	UnknownType // the type of the attribute name is omitted
	// Home: a `path` value starting with `~` and no usable home
	// directory. Read omits such an attribute without reporting it: the
	// problem `home` gives the cause.
	Home
)

// Malformed is a malformed attribute.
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
	case UnknownType:
		return "unknown-type"
	}
	return "type " + m.Type.String()
}

// Call is what a call's notification reads to.
type Call struct {
	Notification Notification
	Malformed    []Malformed // malformed explicit attributes, in order, once each
	Injected     []Injected  // malformed injected attributes
	Home         bool        // the `home` problem
	// InjectedNames are the attribute names whose attributes in the
	// notification are all injected.
	InjectedNames map[string]bool
}

// Read reads the written notification of a call and merges the injected
// attributes into it. transmits reports which bytes the call's transport
// can transmit; nil means all. Attributes with an omitted name are left
// out: injected ones silently, explicit ones as malformed. An explicit
// `~` path without a home directory is left out silently, and still
// replaces the injected attributes of its name.
func (e Env) Read(written []byte, injected []Injected, transmits func(byte) bool) Call {
	call := Call{InjectedNames: map[string]bool{}}
	var explicit []Attr
	replaced := map[string]bool{}
	seen := map[string]bool{}
	for _, n := range NotificationTree(written).Kids {
		if n.Kind != KAttr || n.Span.Start == n.Span.End {
			continue
		}
		a, m, ok := e.attr(n, transmits, &call.Home)
		switch {
		case ok && e.omitted(a.Name):
			m = Malformed{Written: m.Written, Name: a.Name, Reason: UnknownType}
		case ok:
			explicit = append(explicit, a)
			replaced[a.Name] = true
			continue
		case m.Reason == Home:
			replaced[m.Name] = true
			continue
		case m.Name != "" && strings.HasPrefix(text(n.Kid(KOp)), "="):
			replaced[m.Name] = true // Merging stores 4
		}
		if m.Reason == TypeMismatch && e.omitted(m.Name) {
			m.Reason = UnknownType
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
		v, ok := e.typed(a.Name, a.Value, &call.Home)
		if !ok {
			call.Injected = append(call.Injected, a)
			continue
		}
		if a.Last && !replaced[a.Name] {
			call.Notification.add(Attr{a.Name, v})
			call.InjectedNames[a.Name] = true
		}
	}
	for _, a := range explicit {
		call.Notification.add(a)
	}
	return call
}

// typed checks v against the type of name and expands a path's `~`.
func (e Env) typed(name, v string, home *bool) (string, bool) {
	t := e.TypeOf(name)
	if t == Path && IsPathForm(v) && strings.HasPrefix(v, "~") {
		if !e.HomeOK() {
			*home = true
			return "", false
		}
		v = e.Home + v[1:]
	}
	return v, Fits(t, v)
}

// readAttr reads a written attribute.
func (e Env) readAttr(w []byte, transmits func(byte) bool, home *bool) (Attr, Malformed, bool) {
	return e.attr(parse.Parse(attr, string(w)), transmits, home)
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
	var noHome bool
	val, ok := e.typed(m.Name, unescape(n.Kid(KValue)).Bytes, &noHome)
	*home = *home || noHome
	switch {
	case noHome:
		m.Reason = Home
		return Attr{}, m, false
	case !ok:
		m.Reason, m.Type = TypeMismatch, e.TypeOf(m.Name)
		return Attr{}, m, false
	}
	return Attr{m.Name, val}, m, true
}

// isWChar: any byte but HTAB LF SP * , ? [ \ ] ` { }.
func isWChar(b byte) bool {
	switch b {
	case '\t', '\n', ' ', '*', ',', '?', '[', '\\', ']', '`', '{', '}':
		return false
	}
	return true
}
