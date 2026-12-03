package gen

import (
	"strings"

	"pgregory.net/rapid"

	"github.com/orbit-online/agent-memos/ql"
)

// Generators of txtar store files, built rune by rune: often from a small
// alphabet, so lines collide with markers, keys and here-document words,
// and from the bytes txtar gives a meaning and any other rune too.
var (
	smallRune   = rapid.SampledFrom([]rune("ab"))
	specialRune = rapid.SampledFrom([]rune("-=#\\<@/ .\t{}*\u00a0\u2003"))
	anyRune     = rapid.Rune().Filter(func(r rune) bool { return r != '\n' && r != '\r' })
	TextRune    = rapid.OneOf(smallRune, smallRune, specialRune, specialRune, anyRune)
	word        = rapid.StringOfN(rapid.OneOf(smallRune, anyRune.Filter(func(r rune) bool { return r != ' ' && r != '\t' })), 1, 3, -1)
)

var marker = rapid.Custom(func(r *rapid.T) string {
	return "-- " + rapid.StringOfN(TextRune, 0, 6, -1).Draw(r, "name") + " --"
})

// Line is a random line: a marker, an escaped marker, a key-value line,
// the start of a here-document, or text.
var Line = rapid.OneOf(
	marker,
	rapid.Custom(func(r *rapid.T) string {
		return strings.Repeat(`\`, rapid.IntRange(1, 3).Draw(r, "n")) + marker.Draw(r, "marker")
	}),
	rapid.Custom(func(r *rapid.T) string {
		return rapid.StringOfN(TextRune, 0, 4, -1).Draw(r, "key") + "=" + rapid.StringOfN(TextRune, 0, 6, -1).Draw(r, "value")
	}),
	rapid.Custom(func(r *rapid.T) string { return "k=<<" + word.Draw(r, "word") }),
	word,
	rapid.StringOfN(TextRune, 0, 10, -1),
)

var OneLine = rapid.StringOfN(TextRune, 1, 6, -1)

// Slug is a slug with a txtar form: no /, not . or .., no white space at
// either end, not starting with @, not store.
var Slug = rapid.StringOfN(TextRune, 1, 4, -1).Filter(func(s string) bool {
	return !strings.Contains(s, "/") && s != "." && s != ".." && strings.TrimSpace(s) == s && !strings.HasPrefix(s, "@") && s != "store"
})

// Key is an attribute name that can be a key.
var Key = rapid.StringOfN(rapid.OneOf(smallRune, specialRune, anyRune).Filter(func(c rune) bool {
	return c >= 0x80 || ql.IsNameChar(byte(c)) && c != '@'
}), 1, 3, -1)

// FilterText writes a filter of random constraints and values.
var FilterText = rapid.Custom(func(r *rapid.T) string {
	var cs []string
	for range rapid.IntRange(1, 3).Draw(r, "constraints") {
		name := rapid.StringOfN(rapid.OneOf(smallRune, anyRune).Filter(func(c rune) bool {
			return c < 0x80 && ql.IsNameChar(byte(c)) || c >= 0x80
		}), 1, 3, -1).Draw(r, "name")
		op := rapid.SampledFrom([]string{"=", "!="}).Draw(r, "op")
		val := ql.Lit(rapid.StringOfN(TextRune, 1, 4, -1).Draw(r, "value")).String()
		cs = append(cs, name+op+val)
	}
	return strings.Join(cs, " ")
}).Filter(func(f string) bool {
	fl, ds := ql.ParseFilter([]byte(f))
	return len(ds) == 0 && len(ql.Check(fl, ql.DefaultTypes)) == 0
})

// FileLine is a line of a store file, or a few lines of one: real
// sections and keys mixed with random ones.
var FileLine = rapid.OneOf(
	Line,
	rapid.Custom(func(r *rapid.T) string {
		sec := rapid.SampledFrom([]string{"pragmas", "annotations", "instructions"}).Draw(r, "section")
		return "-- " + Slug.Draw(r, "slug") + "/" + sec + " --"
	}),
	rapid.Custom(func(r *rapid.T) string {
		return "-- store/" + rapid.SampledFrom([]string{"properties", "imports", "types", "docs", "values/static", "values/dynamic", "bin/x"}).Draw(r, "section") + " --"
	}),
	rapid.Custom(func(r *rapid.T) string { return "filter=" + FilterText.Draw(r, "f") }),
	// A whole pragmas section, so filters and references land in one.
	rapid.Custom(func(r *rapid.T) string {
		slug := Slug.Draw(r, "slug")
		block := []string{"-- " + slug + "/pragmas --"}
		for range rapid.IntRange(1, 3).Draw(r, "pragmas") {
			switch rapid.IntRange(0, 3).Draw(r, "kind") {
			case 0, 1:
				block = append(block, "filter="+FilterText.Draw(r, "f"))
			case 2:
				block = append(block, rapid.SampledFrom([]string{"before=", "after="}).Draw(r, "k")+Slug.Draw(r, "ref"))
			default:
				block = append(block, Line.Draw(r, "line"))
			}
		}
		return strings.Join(append(block, "-- "+slug+"/instructions --", OneLine.Draw(r, "text")), "\n")
	}),
	rapid.Custom(func(r *rapid.T) string {
		k := rapid.SampledFrom([]string{"before", "after", "state", "rationale", "provenance", "import", "name", "description", "topic", "@x", "linux", "default"}).Draw(r, "key")
		return k + "=" + OneLine.Draw(r, "v")
	}),
	rapid.Custom(func(r *rapid.T) string {
		return rapid.SampledFrom([]string{"rationale", "provenance", "description", "@x"}).Draw(r, "key") + "=<<" + word.Draw(r, "word")
	}),
	rapid.Custom(func(r *rapid.T) string {
		doc := ""
		if rapid.Bool().Draw(r, "doc") {
			doc = rapid.SampledFrom([]string{" # ", "\t#", " #\t"}).Draw(r, "sep") + OneLine.Draw(r, "doc")
		}
		return Key.Draw(r, "name") + rapid.SampledFrom([]string{"", "=a", "={a,b}", "=a\\ b", "=*"}).Draw(r, "value") + doc
	}),
)

// File is a store file, usually with a valid store section, whose lines
// are FileLines: broken more often than not.
var File = rapid.Custom(func(r *rapid.T) []byte {
	var lines []string
	if rapid.IntRange(0, 4).Draw(r, "header") > 0 {
		lines = append(lines, "-- store/properties --", "version=1.0", "name=gen")
	}
	lines = append(lines, rapid.SliceOfN(FileLine, 0, 14).Draw(r, "lines")...)
	return []byte(strings.Join(lines, "\n") + "\n")
})
