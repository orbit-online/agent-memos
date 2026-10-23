package parse

import (
	"strings"
	"testing"

	"pgregory.net/rapid"
)

var genSrc = rapid.SliceOfN(rapid.SampledFrom([]byte("ab\n")), 0, 12)

var isA = Byte(func(b byte) bool { return b == 'a' })

// A failed Seq leaves the position where it found it; a successful one
// consumes what its parsers did.
func TestSeqIsAtomic(t *testing.T) {
	rapid.Check(t, func(r *rapid.T) {
		src := genSrc.Draw(r, "src")
		ps := make([]Parser[[]byte], rapid.IntRange(1, 3).Draw(r, "n"))
		for i := range ps {
			ps[i] = Bytes(Lit(rapid.SampledFrom([]string{"a", "b", "ab"}).Draw(r, "lit")))
		}
		s := &State{Src: src, Pos: rapid.IntRange(0, len(src)).Draw(r, "pos")}
		start := s.Pos
		vs, ok := Seq(ps...)(s)
		if !ok && s.Pos != start {
			r.Fatalf("failed Seq moved from %d to %d", start, s.Pos)
		}
		if ok {
			n := 0
			for _, v := range vs {
				n += len(v)
			}
			if s.Pos != start+n {
				r.Fatalf("Seq consumed %d, its parsers %d", s.Pos-start, n)
			}
		}
	})
}

// Many always succeeds and consumes the longest run; Many1 fails only on
// an empty one; Opt always succeeds.
func TestRepetition(t *testing.T) {
	rapid.Check(t, func(r *rapid.T) {
		src := genSrc.Draw(r, "src")
		run := len(src) - len(strings.TrimLeft(string(src), "a"))
		vs, end, ok := Run(Many(isA), src)
		if !ok || end != run || len(vs) != run {
			r.Fatalf("Many on %q: %d of %d, ok %v", src, end, run, ok)
		}
		if _, _, ok := Run(Many1(isA), src); ok != (run > 0) {
			r.Fatalf("Many1 on %q: ok %v", src, ok)
		}
		if o, end, ok := Run(Opt(isA), src); !ok || o.OK != (run > 0) || end != min(run, 1) {
			r.Fatalf("Opt on %q: %+v at %d", src, o, end)
		}
	})
}

// Pos counts the line feeds before an offset, and the bytes since the
// last one.
func TestLinesPos(t *testing.T) {
	rapid.Check(t, func(r *rapid.T) {
		src := genSrc.Draw(r, "src")
		off := rapid.IntRange(0, len(src)).Draw(r, "off")
		line, col := NewLines(src).Pos(off)
		before := string(src[:off])
		if want := strings.Count(before, "\n") + 1; line != want {
			r.Fatalf("offset %d of %q: line %d, want %d", off, src, line, want)
		}
		if want := off - strings.LastIndex(before, "\n"); col != want {
			r.Fatalf("offset %d of %q: column %d, want %d", off, src, col, want)
		}
	})
}

func TestSpanned(t *testing.T) {
	v, end, ok := Run(Spanned(Bytes(Many1(isA))), []byte("aab"))
	if !ok || end != 2 || v.Span != (Span{0, 2}) || string(v.Value) != "aa" {
		t.Fatalf("%+v %d %v", v, end, ok)
	}
	if _, _, ok := Run(Alt(Lit("x"), Lit("aa")), []byte("aab")); !ok {
		t.Fatal("Alt didn't try its second parser")
	}
	if _, _, ok := Run(EOF, nil); !ok {
		t.Fatal("EOF on empty input")
	}
}
