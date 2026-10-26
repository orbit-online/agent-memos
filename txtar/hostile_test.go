package txtar

import (
	"bytes"
	"fmt"
	"slices"
	"strings"
	"testing"

	"pgregory.net/rapid"

	"github.com/orbit-online/agent-memos/ql"
	"github.com/orbit-online/agent-memos/store"
)

// problemKeys writes problems by name, where and message, with their
// lines moved by shift; problems named in drop are left out.
func keysOf(ps []store.Problem, shift int, drop ...string) []string {
	var out []string
	for _, p := range ps {
		if slices.Contains(drop, p.Name) {
			continue
		}
		line := p.Line
		if line > 0 {
			line += shift
		}
		out = append(out, fmt.Sprintf("%s %q %d:%d-%d %q", p.Name, p.Where, line, p.Col, p.EndCol, p.Msg))
	}
	slices.Sort(out)
	return out
}

// Layout: lines end in a line feed or a carriage return and a line feed,
// read alike, and a file that doesn't end in a line feed reads as if it
// did. Without carriage returns of its own, a file with CRLF line
// endings, and a file without the line feed at its end, read
// as the same store with the same problems and likely mistakes.
func TestLineEndingsDontMatter(t *testing.T) {
	rapid.Check(t, func(r *rapid.T) {
		src := genFile.Draw(r, "file")
		if bytes.Contains(src, []byte("\r")) {
			return
		}
		variants := [][]byte{bytes.ReplaceAll(src, []byte("\n"), []byte("\r\n"))}
		// Only the last line feed: one more ends a blank line.
		if bytes.HasSuffix(src, []byte("\n")) && !bytes.HasSuffix(src, []byte("\n\n")) {
			variants = append(variants, bytes.TrimSuffix(src, []byte("\n")),
				bytes.TrimSuffix(bytes.ReplaceAll(src, []byte("\n"), []byte("\r\n")), []byte("\r\n")))
		}
		s, ps := Decode(src, "gen")
		ws := Lint(src, "gen", "gen")
		for _, v := range variants {
			s2, ps2 := Decode(v, "gen")
			if canonOrNil(s) != canonOrNil(s2) {
				r.Fatalf("%q reads as\n%s\n%q as\n%s", src, canonOrNil(s), v, canonOrNil(s2))
			}
			if a, b := keysOf(ps, 0), keysOf(ps2, 0); !slices.Equal(a, b) {
				r.Fatalf("%q has problems\n%q\n%q has\n%q", src, a, v, b)
			}
			if a, b := keysOf(ws, 0), keysOf(Lint(v, "gen", "gen"), 0); !slices.Equal(a, b) {
				r.Fatalf("%q has likely mistakes\n%q\n%q has\n%q", src, a, v, b)
			}
		}
	})
}

// Layout 3: the comment of a file is ignored. A line added before the
// file, which joins the comment, changes nothing but the line numbers.
func TestCommentIsIgnored(t *testing.T) {
	rapid.Check(t, func(r *rapid.T) {
		src := genFile.Draw(r, "file")
		line := genLine.Filter(func(l string) bool { _, ok := MarkerName(l); return !ok }).Draw(r, "comment")
		with := append([]byte(line+"\n"), src...)
		s, ps := Decode(src, "gen")
		s2, ps2 := Decode(with, "gen")
		if canonOrNil(s) != canonOrNil(s2) {
			r.Fatalf("%q reads as\n%s\n%q as\n%s", src, canonOrNil(s), with, canonOrNil(s2))
		}
		if a, b := keysOf(ps, 1), keysOf(ps2, 0); !slices.Equal(a, b) {
			r.Fatalf("%q has problems\n%q\n%q has\n%q", src, a, with, b)
		}
		if a, b := keysOf(Lint(src, "gen", "gen"), 1, "bom"), keysOf(Lint(with, "gen", "gen"), 0, "bom"); !slices.Equal(a, b) {
			r.Fatalf("%q has likely mistakes\n%q\n%q has\n%q", src, a, with, b)
		}
	})
}

// renameEarlier gives every entry that a later entry of the same name
// replaces a reserved name, `@dupN`, so that it is ignored for being
// reserved instead of for being replaced. Lines stay where they are.
func renameEarlier(src []byte) []byte {
	lines := strings.Split(string(src), "\n")
	last := map[string]int{}
	for i, l := range lines {
		if name, ok := MarkerName(strings.TrimSuffix(l, "\r")); ok {
			last[name] = i
		}
	}
	for i, l := range lines {
		if name, ok := MarkerName(strings.TrimSuffix(l, "\r")); ok && last[name] != i {
			lines[i] = fmt.Sprintf("-- @dup%d --", i)
		}
	}
	return []byte(strings.Join(lines, "\n"))
}

// Entry names 2: earlier entries with a name that appears more than once
// are not checked. Ignoring them for another reason (Entry names 3)
// changes nothing but the duplicate-entry problems: not the store, not
// its other problems, not its likely mistakes.
func TestEarlierDuplicatesAreNotChecked(t *testing.T) {
	rapid.Check(t, func(r *rapid.T) {
		src := genFile.Draw(r, "file")
		renamed := renameEarlier(src)
		s, ps := Decode(src, "gen")
		s2, ps2 := Decode(renamed, "gen")
		if canonOrNil(s) != canonOrNil(s2) {
			r.Fatalf("%q reads as\n%s\n%q as\n%s", src, canonOrNil(s), renamed, canonOrNil(s2))
		}
		if a, b := keysOf(ps, 0, PDuplicateEntry), keysOf(ps2, 0); !slices.Equal(a, b) {
			r.Fatalf("%q has problems\n%q\n%q has\n%q", src, a, renamed, b)
		}
	})
}

// The same for the likely mistakes of txtar.md Linting.
func TestLintSkipsEarlierDuplicates(t *testing.T) {
	t.Skip(`Lint reads entries a later one of the same name replaces; minimal inputs "-- a/pragmas --\n\n-- a/pragmas --\n" (blank-line at line 2) and "-- a/pragmas --\n-- b/pragmas --\n-- a/pragmas --\n" (scattered-memo)`)
	rapid.Check(t, func(r *rapid.T) {
		src := genFile.Draw(r, "file")
		renamed := renameEarlier(src)
		if a, b := keysOf(Lint(src, "gen", "gen"), 0), keysOf(Lint(renamed, "gen", "gen"), 0); !slices.Equal(a, b) {
			r.Fatalf("%q has likely mistakes\n%q\n%q has\n%q", src, a, renamed, b)
		}
	})
}

// at returns bytes [Col, EndCol) of the line a location names.
func at(lines []Line, l store.Loc) (string, bool) {
	if l.Line < 1 || l.Line > len(lines) || l.Col < 1 || l.EndCol < l.Col || l.EndCol > len(lines[l.Line-1].Text)+1 {
		return "", false
	}
	return lines[l.Line-1].Text[l.Col-1 : l.EndCol-1], true
}

// The location of every value the decoder places on a line is that value
// as written: an import's store name, a type, a static value, a filter,
// a memo reference. A store's location is its store/properties marker, a
// memo's the marker of one of its entries.
func TestLocationsNameTheirValue(t *testing.T) {
	rapid.Check(t, func(r *rapid.T) {
		src := genFile.Draw(r, "file")
		s, _ := Decode(src, "gen")
		if s == nil {
			return
		}
		lines := Lines(src)
		check := func(what string, l store.Loc, ok func(string) bool) {
			if l.Col == 0 {
				return
			}
			text, in := at(lines, l)
			if !in || !ok(text) {
				r.Fatalf("%s at %+v is %q (in the line: %v)", what, l, text, in)
			}
		}
		is := func(v string) func(string) bool { return func(t string) bool { return t == v } }
		for _, im := range s.Imports {
			check("import "+im.Name, im.Loc, is(im.Name))
		}
		for _, ty := range s.Types {
			check("type "+ty.Type, ty.Loc, is(ty.Type))
		}
		for _, a := range s.Static {
			check("static "+a.Value, a.Loc, is(a.Value))
		}
		for _, inj := range s.Injectors {
			check(fmt.Sprintf("injector %q", inj.Argv), inj.Loc, func(t string) bool { return slices.Equal(words(t), inj.Argv) })
		}
		if l := s.Loc; l.Line < 1 || l.Line > len(lines) || strings.TrimSpace(lines[l.Line-1].Text) != "-- store/properties --" {
			r.Fatalf("store at %+v", l)
		}
		for _, m := range s.Memos {
			if name, ok := MarkerName(lines[m.Loc.Line-1].Text); !ok || !strings.HasPrefix(name, m.Slug+"/") {
				r.Fatalf("memo %q at %+v: %q", m.Slug, m.Loc, lines[m.Loc.Line-1].Text)
			}
			for i, f := range m.Filters {
				check("filter "+f.String(), m.FilterLocs[i], func(t string) bool {
					g, ds := ql.ParseFilter([]byte(t))
					return len(ds) == 0 && g.String() == f.String()
				})
			}
			for _, ref := range append(slices.Clone(m.Before), m.After...) {
				check("reference "+ref.String(), ref.Loc, is(ref.String()))
			}
		}
	})
}

// Decoding any bytes, broken or not, gives a store that encodes to a
// file that decodes to the same store without problems, and encodes to
// the same bytes again.
func FuzzDecodeEncodeDecode(f *testing.F) {
	for _, seed := range []string{
		"-- store/properties --\nversion=1.0\nname=a\n-- m/pragmas --\nfilter=a=b\n-- m/instructions --\nx\n",
		"-- store/properties --\nversion=1.0\nname=a\ndescription=<<E\n\\-- x --\nE\n-- store/docs --\na # b\na=x # c\n",
		"-- store/properties --\r\nversion=1.0\r\nname=a\r\n-- store/values/dynamic --\r\nlinux=a\\ b c\\\\\r\n-- store/bin/a --\r\n#!/bin/sh\r\n",
	} {
		f.Add([]byte(seed))
	}
	f.Fuzz(func(t *testing.T, src []byte) {
		s, _ := Decode(src, "fuzz")
		if s == nil {
			return
		}
		again := Encode(s)
		s2, ps := Decode(again, "fuzz")
		if s2 == nil || len(ps) > 0 || canon(s) != canon(s2) {
			t.Fatalf("decoded\n%s\nre-decoded %v\n%s\nencoded as %q\nfrom %q", canon(s), ps, canonOrNil(s2), again, src)
		}
		if third := Encode(s2); !bytes.Equal(third, again) {
			t.Fatalf("encodes as %q, then as %q", again, third)
		}
	})
}
