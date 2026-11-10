package ql

import (
	"fmt"
	"strings"

	"pgregory.net/rapid"
)

// Generators built from the grammar, byte by byte. Each draws from a
// small alphabet often enough that names and values collide and filters
// match, and from the reserved bytes and any other byte too.

var (
	small    = rapid.SampledFrom([]byte("xy"))
	reserved = rapid.SampledFrom([]byte(" \t*?\\,{}[]=!<>`#~/.:@"))
	anyByte  = rapid.Byte().Filter(func(b byte) bool { return b != '\n' })
	valByte  = rapid.OneOf(small, small, small, reserved, anyByte)
)

// genName is an attribute name: one memo types, or any run of name bytes.
var genName = rapid.OneOf(
	rapid.SampledFrom([]string{"a", "b", "path", "date", "time", "stamp", "num", "ver", "capability.x"}),
	rapid.SampledFrom([]string{"a", "b", "path", "date", "time", "stamp", "num", "ver", "capability.x"}),
	rapid.Custom(func(r *rapid.T) string {
		n := rapid.IntRange(1, 4).Draw(r, "len")
		b := make([]byte, n)
		for i := range b {
			b[i] = rapid.OneOf(small, rapid.Byte().Filter(IsNameChar)).Filter(IsNameChar).Draw(r, "b")
		}
		return string(b)
	}),
)

func types(name string) Type {
	switch name {
	case "stamp":
		return DateTime
	case "num":
		return Number
	case "ver":
		return Version
	}
	return DefaultTypes(name)
}

var testEnv = NewEnv(types, "/home/u")

// genBytes draws n bytes; with globs, unescaped `*` and `?` may be special.
func genBytes(r *rapid.T, gen *rapid.Generator[byte], minLen, maxLen int, globs bool) Item {
	var b strings.Builder
	var special []bool
	for range rapid.IntRange(minLen, maxLen).Draw(r, "len") {
		c := gen.Draw(r, "c")
		b.WriteByte(c)
		special = append(special, globs && (c == '*' || c == '?') && rapid.Bool().Draw(r, "special"))
	}
	it := Item{Bytes: b.String(), Special: special}
	if !it.IsGlob() {
		it.Special = nil
	}
	return it
}

func appendItem(a, b Item) Item {
	out := Item{Bytes: a.Bytes + b.Bytes}
	if a.IsGlob() || b.IsGlob() {
		out.Special = append(append(make([]bool, 0, len(out.Bytes)), padded(a)...), padded(b)...)
	}
	return out
}

func padded(it Item) []bool {
	if it.Special == nil {
		return make([]bool, len(it.Bytes))
	}
	return it.Special
}

func star2(r *rapid.T, s string) Item {
	sp := make([]bool, len(s))
	for i := range s {
		sp[i] = s[i] == '*'
	}
	return Item{Bytes: s, Special: sp}
}

// genPath is a path value: a root, elements, and with globs `*`, `?`,
// `/**/` and a trailing `/**`.
func genPath(r *rapid.T, globs bool) Item {
	elemByte := rapid.OneOf(small, small, rapid.SampledFrom([]byte(".*?~ ")), anyByte).Filter(func(b byte) bool { return b != '/' })
	it := Lit(rapid.SampledFrom([]string{"/", "~"}).Draw(r, "root"))
	n := rapid.IntRange(0, 3).Draw(r, "elems")
	for i := range n {
		if i > 0 || it.Bytes == "~" {
			if globs && rapid.IntRange(0, 5).Draw(r, "deep") == 0 {
				it = appendItem(it, star2(r, "/**"))
			}
			it = appendItem(it, Lit("/"))
		}
		el := genBytes(r, elemByte, 1, 3, globs)
		if el.Bytes == "." || el.Bytes == ".." {
			el = Lit("x")
		}
		it = appendItem(it, el)
	}
	if globs && rapid.IntRange(0, 3).Draw(r, "tail") == 0 {
		if it.Bytes == "/" {
			it = star2(r, "/**")
		} else {
			it = appendItem(it, star2(r, "/**"))
		}
	}
	return it
}

func genTime(r *rapid.T) string {
	t := fmt.Sprintf("%02d:%02d:%02d", rapid.IntRange(0, 23).Draw(r, "h"), rapid.IntRange(0, 59).Draw(r, "m"), rapid.IntRange(0, 59).Draw(r, "s"))
	if rapid.Bool().Draw(r, "frac") {
		t += "." + fmt.Sprint(rapid.IntRange(0, 999).Draw(r, "f"))
	}
	return t
}

func genDate(r *rapid.T) string {
	return fmt.Sprintf("%04d-%02d-%02d", rapid.IntRange(2020, 2030).Draw(r, "y"), rapid.IntRange(1, 12).Draw(r, "mo"), rapid.IntRange(1, 31).Draw(r, "d"))
}

func genNumber(r *rapid.T) string {
	n := rapid.SampledFrom([]string{"", "-"}).Draw(r, "sign") + fmt.Sprint(rapid.IntRange(0, 12).Draw(r, "int"))
	if rapid.Bool().Draw(r, "frac") {
		n += "." + rapid.SampledFrom([]string{"0", "5", "50", "25", "05"}).Draw(r, "f")
	}
	return n
}

// genVersion draws a version from runs that compare in every way the
// order tells apart: zero-padded digits, prefixes, empty components.
func genVersion(r *rapid.T) string {
	part := func(sep string) string {
		cs := make([]string, rapid.IntRange(1, 3).Draw(r, "components"))
		for i := range cs {
			cs[i] = rapid.SampledFrom([]string{"0", "1", "01", "10", "2", "a", "rc", "rc1", "1a", "", "x-y"}).Draw(r, "component")
		}
		return strings.Join(cs, sep)
	}
	v := strings.ReplaceAll(part("."), "-", "")
	if rapid.Bool().Draw(r, "pre") {
		v += "-" + part(".")
	}
	if rapid.IntRange(0, 3).Draw(r, "build") == 0 {
		v += "+" + part(".")
	}
	return v
}

// genValue draws a value of type t: a glob when globs allows it.
func genValue(r *rapid.T, t Type, globs bool) Item {
	switch t {
	case Path:
		return genPath(r, globs)
	case Boolean:
		return Lit(rapid.SampledFrom([]string{"true", "false"}).Draw(r, "bool"))
	case FullDate:
		return Lit(genDate(r))
	case PartialTime:
		return Lit(genTime(r))
	case Number:
		return Lit(genNumber(r))
	case Version:
		// A written value is never empty; only a value source has one.
		return Lit(rapid.Custom(genVersion).Filter(func(v string) bool { return v != "" }).Draw(r, "version"))
	case DateTime:
		off := rapid.SampledFrom([]string{"Z", "+02:00", "-05:30"}).Draw(r, "off")
		return Lit(genDate(r) + "T" + genTime(r) + off)
	}
	return genBytes(r, valByte, 1, 5, globs)
}

var genConstraint = rapid.Custom(func(r *rapid.T) Constraint {
	name := genName.Draw(r, "name")
	t := types(name)
	ops := []Op{Eq, Ne}
	if t.Ordered() {
		ops = append(ops, Lt, Le, Gt, Ge)
	}
	c := Constraint{Name: name, Op: rapid.SampledFrom(ops).Draw(r, "op")}
	switch {
	case c.Op.Ordering():
		c.Value = Value{Items: []Item{genValue(r, t, false)}}
	case rapid.IntRange(0, 3).Draw(r, "set") == 0:
		c.Value = Value{Set: true}
		for range rapid.IntRange(0, 3).Draw(r, "members") {
			c.Value.Items = append(c.Value.Items, genValue(r, t, true))
		}
	default:
		c.Value = Value{Items: []Item{genValue(r, t, true)}}
	}
	return c
}).Filter(func(c Constraint) bool { return len(Check(Filter{Constraints: []Constraint{c}}, types)) == 0 })

var genFilter = rapid.Custom(func(r *rapid.T) Filter {
	return Filter{Constraints: rapid.SliceOfN(genConstraint, 1, 3).Draw(r, "constraints")}
})

// genAttr is a notification attribute with a value of its name's type.
var genAttr = rapid.Custom(func(r *rapid.T) Attr {
	name := genName.Draw(r, "name")
	v := genValue(r, types(name), false).Bytes
	if types(name) == Path && strings.HasPrefix(v, "~") {
		v = "/home/u" + v[1:]
	}
	return Attr{name, v}
}).Filter(func(a Attr) bool { return Fits(types(a.Name), a.Value) })

// genNear draws a notification near f: for some of its constraints an
// attribute made from one of the constraint's values, special bytes
// filled in at random, plus random attributes. Without it random
// notifications rarely meet a filter.
func genNear(r *rapid.T, f Filter) Notification {
	var as []Attr
	for _, c := range f.Constraints {
		if len(c.Value.Items) == 0 || !rapid.Bool().Draw(r, "near") {
			continue
		}
		it := rapid.SampledFrom(c.Value.Items).Draw(r, "item")
		var b []byte
		for i := range len(it.Bytes) {
			if !it.special(i) {
				b = append(b, it.Bytes[i])
				continue
			}
			for range rapid.IntRange(0, 2).Draw(r, "fill") {
				b = append(b, small.Draw(r, "b"))
			}
		}
		v := string(b)
		if types(c.Name) == Path && strings.HasPrefix(v, "~") {
			v = "/home/u" + v[1:]
		}
		if Fits(types(c.Name), v) {
			as = append(as, Attr{c.Name, v})
		}
	}
	as = append(as, rapid.SliceOfN(genAttr, 0, 2).Draw(r, "random")...)
	return NewNotification(as...)
}
