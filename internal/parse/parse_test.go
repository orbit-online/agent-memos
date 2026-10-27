package parse

import (
	"strings"
	"testing"

	"pgregory.net/rapid"
)

var genSrc = rapid.StringOfN(rapid.SampledFrom([]rune("ab\r\n")), 0, 12, -1)

var as = Bytes("a", func(b byte) bool { return b == 'a' })

// A failed Seq leaves the position where it found it; a successful one
// reads what its parsers did, into one node whose children tile its span.
func TestSeqIsAtomic(t *testing.T) {
	rapid.Check(t, func(r *rapid.T) {
		src := genSrc.Draw(r, "src")
		ps := make([]Parser, rapid.IntRange(1, 3).Draw(r, "n"))
		for i := range ps {
			ps[i] = Lit("lit", rapid.SampledFrom([]string{"a", "b", "ab"}).Draw(r, "lit"))
		}
		s := &State{Src: src, Pos: rapid.IntRange(0, len(src)).Draw(r, "pos"), End: len(src)}
		start := s.Pos
		n, ok := Seq("seq", ps...)(s)
		if !ok && s.Pos != start {
			r.Fatalf("failed Seq moved from %d to %d", start, s.Pos)
		}
		if ok && (n.Span != Span{start, s.Pos} || n.String() != src[start:s.Pos] || len(n.Kids) != len(ps)) {
			r.Fatalf("Seq read %q into %+v", src[start:s.Pos], n)
		}
	})
}

// Many always succeeds and reads the longest run; Opt always succeeds;
// Not reads nothing.
func TestRepetition(t *testing.T) {
	rapid.Check(t, func(r *rapid.T) {
		src := genSrc.Draw(r, "src")
		run := len(src) - len(strings.TrimLeft(src, "a"))
		s := &State{Src: src, End: len(src)}
		if n, ok := Many("many", as)(s); !ok || s.Pos != run || n.String() != src[:run] {
			r.Fatalf("Many on %q: %d of %d, ok %v", src, s.Pos, run, ok)
		}
		s.Pos = 0
		if n, ok := Opt(as)(s); !ok || (n != nil) != (run > 0) || s.Pos != run {
			r.Fatalf("Opt on %q: %+v at %d", src, n, s.Pos)
		}
		s.Pos = 0
		if _, ok := Not(as)(s); ok != (run == 0) || s.Pos != 0 {
			r.Fatalf("Not on %q: %v at %d", src, ok, s.Pos)
		}
	})
}

// A grammar that recovers prints any input back: every byte is in a
// token, broken ones in error nodes.
func TestRecoveringGrammarRoundTrips(t *testing.T) {
	line := Then(Within(func(s *State) int {
		if i := strings.IndexByte(s.Rest(), '\n'); i >= 0 {
			return s.Pos + i
		}
		return s.End
	}, Alt(Seq("as", as, EOF), Broken("not a's", Opt(Token("text", func(r string) int { return len(r) }))))),
		func(*Node) Parser { return Opt(Lit("end", "\n")) })
	p := Many("file", Seq("line", Not(EOF), line))
	rapid.Check(t, func(r *rapid.T) {
		src := genSrc.Draw(r, "src")
		n := Parse(p, src)
		if n.String() != src || n.Kind != "file" {
			r.Fatalf("%q prints as %q, a %s", src, n.String(), n.Kind)
		}
		for _, d := range n.Diags() {
			if b := src[d.Span.Start:d.Span.End]; d.Msg != "not a's" || b != "" && strings.Trim(b, "a") == "" {
				r.Fatalf("%q: diagnostic %+v", src, d)
			}
		}
	})
}

// Pos counts the line ends before an offset, and the bytes since the
// last one; Line gives a line's text without its line end.
func TestLines(t *testing.T) {
	rapid.Check(t, func(r *rapid.T) {
		src := genSrc.Draw(r, "src")
		cr := rapid.Bool().Draw(r, "cr")
		split := strings.Split(src, "\n")
		if cr {
			split = strings.Split(strings.ReplaceAll(strings.ReplaceAll(src, "\r\n", "\n"), "\r", "\n"), "\n")
		}
		ls := NewLines(src, cr)
		if ls.Len() != len(split) {
			r.Fatalf("%q: %d lines, want %d", src, ls.Len(), len(split))
		}
		for i, want := range split {
			start, end := ls.Line(i + 1)
			got := src[start:end]
			if !cr {
				want = strings.TrimSuffix(want, "\r")
			}
			if got != want {
				r.Fatalf("%q line %d: %q, want %q", src, i+1, got, want)
			}
			if l, c := ls.Pos(start); l != i+1 || c != 1 {
				r.Fatalf("%q: offset %d at %d:%d", src, start, l, c)
			}
		}
	})
}
