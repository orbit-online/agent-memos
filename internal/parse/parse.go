// Package parse holds small byte-level parser combinators shared by the
// memo parsers. Every parser works on bytes, records byte spans, and maps
// offsets to lines and columns, so diagnostics and editors can point at
// the source.
package parse

import "sort"

// Span is a half-open byte range [Start, End) in a source.
type Span struct{ Start, End int }

// Diag is a diagnostic about the bytes in Span.
type Diag struct {
	Span Span
	Msg  string
}

// State is a source and a position in it.
type State struct {
	Src []byte
	Pos int
}

// Parser consumes a prefix of the input at s.Pos. On failure it leaves
// s.Pos where it found it.
type Parser[T any] func(s *State) (T, bool)

// Run applies p to src from the start.
func Run[T any](p Parser[T], src []byte) (T, int, bool) {
	s := &State{Src: src}
	v, ok := p(s)
	return v, s.Pos, ok
}

// EOF succeeds at the end of the input.
func EOF(s *State) (struct{}, bool) { return struct{}{}, s.Pos == len(s.Src) }

// Byte matches one byte that pred accepts.
func Byte(pred func(byte) bool) Parser[byte] {
	return func(s *State) (byte, bool) {
		if s.Pos < len(s.Src) && pred(s.Src[s.Pos]) {
			s.Pos++
			return s.Src[s.Pos-1], true
		}
		return 0, false
	}
}

// Lit matches the bytes of lit.
func Lit(lit string) Parser[string] {
	return func(s *State) (string, bool) {
		if len(s.Src)-s.Pos >= len(lit) && string(s.Src[s.Pos:s.Pos+len(lit)]) == lit {
			s.Pos += len(lit)
			return lit, true
		}
		return "", false
	}
}

// Many applies p as often as it succeeds, zero times included.
func Many[T any](p Parser[T]) Parser[[]T] {
	return func(s *State) ([]T, bool) {
		var vs []T
		for {
			start := s.Pos
			v, ok := p(s)
			if !ok || s.Pos == start {
				s.Pos = start
				return vs, true
			}
			vs = append(vs, v)
		}
	}
}

// Many1 is Many that needs at least one match.
func Many1[T any](p Parser[T]) Parser[[]T] {
	m := Many(p)
	return func(s *State) ([]T, bool) {
		vs, _ := m(s)
		return vs, len(vs) > 0
	}
}

// Opt always succeeds; ok tells whether p matched.
func Opt[T any](p Parser[T]) Parser[Option[T]] {
	return func(s *State) (Option[T], bool) {
		v, ok := p(s)
		return Option[T]{v, ok}, true
	}
}

// Option is the result of Opt.
type Option[T any] struct {
	Value T
	OK    bool
}

// Alt tries each parser in turn and returns the first match.
func Alt[T any](ps ...Parser[T]) Parser[T] {
	return func(s *State) (T, bool) {
		for _, p := range ps {
			if v, ok := p(s); ok {
				return v, true
			}
		}
		var zero T
		return zero, false
	}
}

// Seq applies ps in order; all must match.
func Seq[T any](ps ...Parser[T]) Parser[[]T] {
	return func(s *State) ([]T, bool) {
		start := s.Pos
		vs := make([]T, 0, len(ps))
		for _, p := range ps {
			v, ok := p(s)
			if !ok {
				s.Pos = start
				return nil, false
			}
			vs = append(vs, v)
		}
		return vs, true
	}
}

// Map transforms the result of p.
func Map[T, U any](p Parser[T], f func(T) U) Parser[U] {
	return func(s *State) (U, bool) {
		v, ok := p(s)
		if !ok {
			var zero U
			return zero, false
		}
		return f(v), true
	}
}

// Bytes returns the bytes p consumed instead of its result.
func Bytes[T any](p Parser[T]) Parser[[]byte] {
	return func(s *State) ([]byte, bool) {
		start := s.Pos
		if _, ok := p(s); !ok {
			return nil, false
		}
		return s.Src[start:s.Pos], true
	}
}

// Spanned pairs the result of p with the span it consumed.
func Spanned[T any](p Parser[T]) Parser[At[T]] {
	return func(s *State) (At[T], bool) {
		start := s.Pos
		v, ok := p(s)
		return At[T]{v, Span{start, s.Pos}}, ok
	}
}

// At is a value with the span it was read from.
type At[T any] struct {
	Value T
	Span  Span
}

// Lines maps byte offsets of a source to 1-based lines and columns.
type Lines []int

// NewLines indexes the line starts of src.
func NewLines(src []byte) Lines {
	ls := Lines{0}
	for i, b := range src {
		if b == '\n' {
			ls = append(ls, i+1)
		}
	}
	return ls
}

// Pos returns the 1-based line and byte column of offset.
func (ls Lines) Pos(offset int) (line, col int) {
	i := sort.Search(len(ls), func(i int) bool { return ls[i] > offset }) - 1
	return i + 1, offset - ls[i] + 1
}
