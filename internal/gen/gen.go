// Package gen holds the rapid generators that the tests of several
// packages share.
package gen

import (
	"pgregory.net/rapid"

	"github.com/orbit-online/agent-memos/ql"
)

// Scopes need constraints that collide to be narrower than each other,
// and answers need notifications that meet filters, so a name is often a
// or b, otherwise one or two of the bytes a, b, c, _, . and -. A value
// byte is often x or y, sometimes `*`, otherwise any byte but a line
// feed.
var (
	Name  = rapid.OneOf(rapid.SampledFrom([]string{"a", "b"}), rapid.StringOfN(rapid.RuneFrom([]rune("abc_.-")), 1, 2, -1))
	vByte = rapid.OneOf(rapid.SampledFrom([]byte("xy")), rapid.SampledFrom([]byte("xy*")), rapid.Byte().Filter(func(b byte) bool { return b != '\n' }))
)

func item(r *rapid.T) ql.Item {
	var b []byte
	var sp []bool
	for range rapid.IntRange(1, 3).Draw(r, "len") {
		c := vByte.Draw(r, "c")
		b = append(b, c)
		sp = append(sp, c == '*' && rapid.Bool().Draw(r, "special"))
	}
	it := ql.Item{Bytes: string(b), Special: sp}
	if !it.IsGlob() {
		it.Special = nil
	}
	return it
}

// Constraint is an = or != constraint on a Name, a set or a single value.
var Constraint = rapid.Custom(func(r *rapid.T) ql.Constraint {
	c := ql.Constraint{Name: Name.Draw(r, "name"), Op: rapid.SampledFrom([]ql.Op{ql.Eq, ql.Ne}).Draw(r, "op")}
	if rapid.IntRange(0, 2).Draw(r, "set") == 0 {
		c.Value = ql.Value{Set: true}
		for range rapid.IntRange(1, 3).Draw(r, "members") {
			c.Value.Items = append(c.Value.Items, item(r))
		}
	} else {
		c.Value = ql.Value{Items: []ql.Item{item(r)}}
	}
	return c
})

// Notification has up to three attributes over the same names and bytes.
var Notification = rapid.Custom(func(r *rapid.T) ql.Notification {
	var as []ql.Attr
	for range rapid.IntRange(0, 3).Draw(r, "n") {
		as = append(as, ql.Attr{Name: Name.Draw(r, "name"), Value: rapid.Custom(func(r *rapid.T) string {
			it := item(r)
			return it.Bytes
		}).Draw(r, "value")})
	}
	return ql.NewNotification(as...)
})
