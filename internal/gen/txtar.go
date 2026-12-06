package gen

import (
	"strings"

	"pgregory.net/rapid"

	"github.com/orbit-online/agent-memos/internal/ql"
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

var Slug = rapid.StringOfN(TextRune, 1, 4, -1).Filter(func(s string) bool {
	return !strings.Contains(s, "/") && s != "." && s != ".." && strings.TrimSpace(s) == s && !strings.HasPrefix(s, "@") && s != "store"
})

var Key = rapid.StringOfN(rapid.OneOf(smallRune, specialRune, anyRune).Filter(func(c rune) bool {
	return c >= 0x80 || ql.IsNameChar(byte(c)) && c != '@'
}), 1, 3, -1)

// attrName and value collide often, so filters, types, documentation,
// static values and lookups name the same attributes.
var (
	attrName = rapid.OneOf(rapid.SampledFrom([]string{"a", "b"}), rapid.StringOfN(rapid.OneOf(smallRune, anyRune).Filter(func(c rune) bool {
		return c < 0x80 && ql.IsNameChar(byte(c)) || c >= 0x80
	}), 1, 3, -1))
	value = rapid.OneOf(rapid.SampledFrom([]string{"a", "b"}), rapid.StringOfN(TextRune, 1, 4, -1))
	// written is a value in filter notation, sometimes a set of two.
	written = rapid.Custom(func(r *rapid.T) string {
		v := ql.Lit(value.Draw(r, "v")).String()
		if rapid.IntRange(0, 3).Draw(r, "set") == 0 {
			v = "{" + v + "," + ql.Lit(value.Draw(r, "w")).String() + "}"
		}
		return v
	})
)

// StoreName is the name of a store and of an import, so the stores of a
// set import each other.
var StoreName = rapid.SampledFrom([]string{"s0.memo", "s1.memo", "s2.memo"})

var FilterText = rapid.Custom(func(r *rapid.T) string {
	var cs []string
	for range rapid.IntRange(1, 3).Draw(r, "constraints") {
		name := attrName.Draw(r, "name")
		op := rapid.SampledFrom([]string{"=", "!="}).Draw(r, "op")
		val := written.Draw(r, "value")
		cs = append(cs, name+op+val)
	}
	return strings.Join(cs, " ")
}).Filter(func(f string) bool {
	fl, ds := ql.ParseFilter([]byte(f))
	return len(ds) == 0 && len(ql.Check(fl, ql.DefaultTypes)) == 0
})

// storeSection is a store section, mostly one whose lines fit it. The
// sections that give names types, documentation and static values, and
// imports, come twice as often as the others.
var storeSection = rapid.Custom(func(r *rapid.T) string {
	sec := rapid.SampledFrom([]string{"imports", "types", "docs", "values/static", "imports", "types", "docs", "values/static", "properties", "values/dynamic", "bin/x"}).Draw(r, "section")
	block := []string{"-- store/" + sec + " --"}
	// A static value counts only for a name its store types.
	var types []string
	for range rapid.IntRange(1, 4).Draw(r, "lines") {
		l := Line.Draw(r, "line")
		if rapid.IntRange(0, 3).Draw(r, "fits") > 0 {
			switch sec {
			case "imports":
				l = rapid.SampledFrom([]string{"import", "x", "@x"}).Draw(r, "key") + "=" + StoreName.Draw(r, "store")
			case "types":
				l = attrName.Draw(r, "name") + "=" + rapid.OneOf(rapid.Just("string"), rapid.Custom(func(r *rapid.T) string {
					return ql.Type(rapid.IntRange(int(ql.String), int(ql.DateTime)).Draw(r, "t")).String()
				})).Draw(r, "type")
			case "docs":
				name := attrName.Draw(r, "name")
				l = name
				if rapid.IntRange(0, 3).Draw(r, "value") > 0 {
					l += "=" + written.Draw(r, "v")
					// Often a second value of the name, so documentation
					// tells values apart.
					if rapid.Bool().Draw(r, "other") {
						l += " # " + OneLine.Draw(r, "doc") + "\n" + name + "=" + written.Draw(r, "v")
					}
				}
				l += " # " + OneLine.Draw(r, "doc")
			case "values/static":
				name := attrName.Draw(r, "name")
				l = name + "=" + value.Draw(r, "v")
				if rapid.IntRange(0, 3).Draw(r, "typed") > 0 {
					types = append(types, name+"=string")
				}
			}
		}
		block = append(block, l)
	}
	if len(types) > 0 {
		block = append(append([]string{"-- store/types --"}, types...), block...)
	}
	return strings.Join(block, "\n")
})

var lookup = rapid.Custom(func(r *rapid.T) string {
	if rapid.IntRange(0, 3).Draw(r, "list") == 0 {
		return "`memo:list:" + attrName.Draw(r, "name") + "`"
	}
	var as []string
	for range rapid.IntRange(1, 2).Draw(r, "attrs") {
		as = append(as, attrName.Draw(r, "name")+"="+value.Draw(r, "value"))
	}
	return "See `memo:get:" + strings.Join(as, " ") + "`."
})

// memoSlug names memos and the memos references go to, the same ones
// often, also across stores.
var memoSlug = rapid.OneOf(rapid.SampledFrom([]string{"m", "n"}), rapid.SampledFrom([]string{"m", "n"}), Slug)

// memo is a whole pragmas section and instructions, so filters and
// references land in one and lookups in instructions.
var memo = rapid.Custom(func(r *rapid.T) string {
	slug := memoSlug.Draw(r, "slug")
	var imports []string
	block := []string{"-- " + slug + "/pragmas --"}
	for range rapid.IntRange(1, 3).Draw(r, "pragmas") {
		switch rapid.IntRange(0, 4).Draw(r, "kind") {
		case 0, 1:
			block = append(block, "filter="+FilterText.Draw(r, "f"))
		case 2, 3:
			// Mostly qualified with the alias of an import of a StoreName,
			// mostly one the memo brings along.
			ref := memoSlug.Draw(r, "ref")
			if rapid.IntRange(0, 2).Draw(r, "qualified") > 0 {
				ref = rapid.SampledFrom([]string{"m", "n"}).Draw(r, "slug")
				name := StoreName.Draw(r, "store")
				alias := strings.TrimSuffix(name, ".memo")
				if rapid.IntRange(0, 3).Draw(r, "imported") > 0 {
					imports = append(imports, "import="+name)
				} else {
					alias = rapid.SampledFrom([]string{alias, "x"}).Draw(r, "alias")
				}
				ref = alias + "/" + ref
			}
			block = append(block, rapid.SampledFrom([]string{"before=", "after="}).Draw(r, "k")+ref)
		default:
			block = append(block, Line.Draw(r, "line"))
		}
	}
	if len(imports) > 0 {
		block = append(append([]string{"-- store/imports --"}, imports...), block...)
	}
	return strings.Join(append(block, "-- "+slug+"/instructions --", rapid.OneOf(OneLine, lookup).Draw(r, "text")), "\n")
})

// FileLine is one line of a store file or, for a whole section, several.
var FileLine = rapid.OneOf(
	Line,
	rapid.Custom(func(r *rapid.T) string {
		sec := rapid.SampledFrom([]string{"pragmas", "annotations", "instructions"}).Draw(r, "section")
		return "-- " + Slug.Draw(r, "slug") + "/" + sec + " --"
	}),
	storeSection,
	storeSection,
	storeSection,
	rapid.Custom(func(r *rapid.T) string { return "filter=" + FilterText.Draw(r, "f") }),
	memo,
	memo,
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

// File is a store file, broken more often than not.
var File = rapid.Custom(func(r *rapid.T) []byte {
	var lines []string
	if rapid.IntRange(0, 4).Draw(r, "header") > 0 {
		lines = append(lines, "-- store/properties --", "version=1.0", "name=gen")
	}
	lines = append(lines, rapid.SliceOfN(FileLine, 0, 14).Draw(r, "lines")...)
	return []byte(strings.Join(lines, "\n") + "\n")
})
