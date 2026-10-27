// Package parse holds the syntax trees and parser combinators shared by
// the memo parsers. A parse never fails: it turns any input into a
// lossless tree, every byte of the input in a token, and marks the parts
// it couldn't read with a diagnostic. A pass over the tree applies the
// spec. Lines maps byte offsets to lines and columns, so diagnostics and
// editors can point at the source.
package parse

import (
	"sort"
	"strings"
)

// Span is a half-open byte range [Start, End) in a source.
type Span struct{ Start, End int }

// Diag is a diagnostic about the bytes in Span.
type Diag struct {
	Span Span
	Msg  string
}

// Kind is what a node is. Each language names its own; Error is bytes no
// rule could read.
type Kind string

const Error Kind = "error"

// Node is a node of a syntax tree: a token, which has no children and
// holds the bytes of its span, or an inner node, whose children cover
// its span in order. A broken node carries a diagnostic.
type Node struct {
	Kind Kind
	Span Span
	Text string // a token's bytes
	Kids []*Node
	Diag *Diag
}

// String prints the tree: the bytes of its tokens, in order.
func (n *Node) String() string {
	var b strings.Builder
	n.Walk(func(n *Node) bool {
		b.WriteString(n.Text)
		return true
	})
	return b.String()
}

// Walk calls f on n and its descendants in order; a false from f skips
// the children of that node.
func (n *Node) Walk(f func(*Node) bool) {
	if f(n) {
		for _, k := range n.Kids {
			k.Walk(f)
		}
	}
}

// Diags returns the diagnostics in the tree, in order.
func (n *Node) Diags() []Diag {
	var out []Diag
	n.Walk(func(n *Node) bool {
		if n.Diag != nil {
			out = append(out, *n.Diag)
		}
		return true
	})
	return out
}

// Kid returns the first child of kind k, nil when there is none.
func (n *Node) Kid(k Kind) *Node {
	for _, c := range n.Kids {
		if c.Kind == k {
			return c
		}
	}
	return nil
}

// State is a source and a position in it. Parsers read no further than
// End.
type State struct {
	Src      string
	Pos, End int
}

// Rest is the input left before End.
func (s *State) Rest() string { return s.Src[s.Pos:s.End] }

// Parser reads a prefix of the input at s.Pos into a node; a nil node
// with true means it read nothing worth a node. On failure it leaves
// s.Pos where it found it. A node of kind "" is a fragment: the
// combinators splice its children into the node they build.
type Parser func(s *State) (*Node, bool)

// Unread is the diagnostic of the bytes a parse leaves.
const Unread = "unexpected input"

// Parse reads src with p, which should never fail. Bytes it leaves are
// an error node at the end of the tree with the diagnostic Unread, so
// the tree prints as src whatever p does.
func Parse(p Parser, src string) *Node {
	s := &State{Src: src, End: len(src)}
	n, ok := p(s)
	if !ok || n == nil {
		n, s.Pos = &Node{Kind: Error}, 0
	}
	if s.Pos < len(src) {
		rest := &Node{Kind: Error, Span: Span{s.Pos, len(src)}, Text: src[s.Pos:]}
		rest.Diag = &Diag{Span: rest.Span, Msg: Unread}
		n.Kids = append(n.Kids, rest)
		n.Span.End = len(src)
	}
	return n
}

// Token reads the bytes scan accepts at the start of the input, at
// least one, as a token of kind k. scan never sees an empty input.
func Token(k Kind, scan func(rest string) int) Parser {
	return func(s *State) (*Node, bool) {
		if s.Pos == s.End {
			return nil, false
		}
		n := min(scan(s.Rest()), s.End-s.Pos)
		if n <= 0 {
			return nil, false
		}
		return s.token(k, s.Pos+n), true
	}
}

func (s *State) token(k Kind, end int) *Node {
	n := &Node{Kind: k, Span: Span{s.Pos, end}, Text: s.Src[s.Pos:end]}
	s.Pos = end
	return n
}

// Bytes reads a run of the bytes pred accepts, at least one.
func Bytes(k Kind, pred func(byte) bool) Parser {
	return Token(k, func(rest string) int {
		i := 0
		for i < len(rest) && pred(rest[i]) {
			i++
		}
		return i
	})
}

// Lit reads the bytes of lit.
func Lit(k Kind, lit string) Parser {
	return Token(k, func(rest string) int {
		if strings.HasPrefix(rest, lit) {
			return len(lit)
		}
		return 0
	})
}

// EOF succeeds at the end of the input, reading nothing.
func EOF(s *State) (*Node, bool) { return nil, s.Pos == s.End }

// add appends n to kids, splicing a fragment.
func add(kids []*Node, n *Node) []*Node {
	switch {
	case n == nil:
		return kids
	case n.Kind == "":
		return append(kids, n.Kids...)
	}
	return append(kids, n)
}

func (s *State) inner(k Kind, start int, kids []*Node) *Node {
	return &Node{Kind: k, Span: Span{start, s.Pos}, Kids: kids}
}

// Seq applies ps in order into a node of kind k; all must match.
func Seq(k Kind, ps ...Parser) Parser {
	return func(s *State) (*Node, bool) {
		start := s.Pos
		var kids []*Node
		for _, p := range ps {
			n, ok := p(s)
			if !ok {
				s.Pos = start
				return nil, false
			}
			kids = add(kids, n)
		}
		return s.inner(k, start, kids), true
	}
}

// Alt returns the first of ps that matches.
func Alt(ps ...Parser) Parser {
	return func(s *State) (*Node, bool) {
		for _, p := range ps {
			if n, ok := p(s); ok {
				return n, true
			}
		}
		return nil, false
	}
}

// Many applies p as often as it matches, zero times included, into a
// node of kind k. A match that reads nothing is kept once, and ends the
// run.
func Many(k Kind, p Parser) Parser {
	return func(s *State) (*Node, bool) {
		start := s.Pos
		var kids []*Node
		for {
			at := s.Pos
			n, ok := p(s)
			if !ok {
				break
			}
			kids = add(kids, n)
			if s.Pos == at {
				break
			}
		}
		return s.inner(k, start, kids), true
	}
}

// Opt always succeeds, with p's node or none.
func Opt(p Parser) Parser {
	return func(s *State) (*Node, bool) {
		n, _ := p(s)
		return n, true
	}
}

// Not succeeds, reading nothing, where p doesn't match.
func Not(p Parser) Parser {
	return func(s *State) (*Node, bool) {
		start := s.Pos
		if _, ok := p(s); ok {
			s.Pos = start
			return nil, false
		}
		return nil, true
	}
}

// Then applies p, then the parser next makes of p's node, into a
// fragment; both must match.
func Then(p Parser, next func(*Node) Parser) Parser {
	return func(s *State) (*Node, bool) {
		start := s.Pos
		n, ok := p(s)
		if !ok {
			return nil, false
		}
		m, ok := next(n)(s)
		if !ok {
			s.Pos = start
			return nil, false
		}
		return s.inner("", start, add(add(nil, n), m)), true
	}
}

// Within applies p to the input up to the offset end returns, never past
// the current end; p must read all of it. An end before the position
// fails.
func Within(end func(s *State) int, p Parser) Parser {
	return func(s *State) (*Node, bool) {
		start, outer, e := s.Pos, s.End, end(s)
		if e < s.Pos {
			return nil, false
		}
		s.End = min(e, outer)
		n, ok := p(s)
		ok = ok && s.Pos == s.End
		s.End = outer
		if !ok {
			s.Pos = start
			return nil, false
		}
		return n, true
	}
}

// Fail never matches.
func Fail(*State) (*Node, bool) { return nil, false }

// Broken applies p, which reads what can't be read otherwise, into an
// error node with the diagnostic msg; it reads nothing when p fails. It
// always succeeds: this is how a parser recovers.
func Broken(msg string, p Parser) Parser {
	return func(s *State) (*Node, bool) {
		start := s.Pos
		n, _ := p(s)
		e := s.inner(Error, start, add(nil, n))
		e.Diag = &Diag{Span: e.Span, Msg: msg}
		return e, true
	}
}

// Check applies p and gives its node the diagnostic diag returns, if
// any: the node read, but is broken.
func Check(p Parser, diag func(*Node) *Diag) Parser {
	return func(s *State) (*Node, bool) {
		n, ok := p(s)
		if ok && n != nil {
			if d := diag(n); d != nil {
				n.Diag = d
			}
		}
		return n, ok
	}
}

// Valid applies p and fails where its node is broken.
func Valid(p Parser) Parser {
	return func(s *State) (*Node, bool) {
		start := s.Pos
		n, ok := p(s)
		if ok && n != nil && len(n.Diags()) > 0 {
			s.Pos = start
			return nil, false
		}
		return n, ok
	}
}

// Lines maps byte offsets of a source to 1-based lines and byte columns.
// A line ends at a line feed, a carriage return and line feed, or, with
// lone carriage returns as line ends, a carriage return.
type Lines struct {
	src    string
	starts []int
}

// NewLines indexes the lines of src; cr makes a lone carriage return end
// a line too.
func NewLines(src string, cr bool) Lines {
	ls := Lines{src, []int{0}}
	for i := 0; i < len(src); i++ {
		if src[i] == '\n' || cr && src[i] == '\r' && (i+1 == len(src) || src[i+1] != '\n') {
			ls.starts = append(ls.starts, i+1)
		}
	}
	return ls
}

// Len is the number of lines: one more than the line ends.
func (ls Lines) Len() int { return len(ls.starts) }

// Pos returns the 1-based line and byte column of offset.
func (ls Lines) Pos(offset int) (line, col int) {
	i := sort.Search(len(ls.starts), func(i int) bool { return ls.starts[i] > offset }) - 1
	return i + 1, offset - ls.starts[i] + 1
}

// Line returns where the 1-based line starts and where its text ends:
// before its line end, and before a carriage return that ends the
// source.
func (ls Lines) Line(line int) (start, end int) {
	start, end = ls.starts[line-1], len(ls.src)
	if line < len(ls.starts) {
		end = ls.starts[line] - 1
	}
	if end > start && ls.src[end-1] == '\r' && (end == len(ls.src) || ls.src[end] == '\n') {
		end--
	}
	return start, end
}
