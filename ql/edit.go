package ql

import (
	"errors"
	"slices"
	"strings"

	"github.com/orbit-online/agent-memos/internal/parse"
)

// Edits set the text a node of a tree carries, escaped so that it reads
// back as itself and nothing else in the tree changes, and return the
// tree of the edited input. Text that has no such form is an error.

// SetValue sets the value of a constraint of the filter tree root.
func SetValue(root, c *parse.Node, v Value) (*parse.Node, error) {
	if c.Kind != KConstraint || c.Diag != nil || !slices.Contains(root.Kids, c) {
		return nil, errors.New("Not a constraint with a name and an operator")
	}
	switch {
	case !v.Set && len(v.Items) != 1:
		return nil, errors.New("A value that isn't a set has one item")
	case slices.ContainsFunc(v.Items, func(it Item) bool { return it.Bytes == "" || strings.Contains(it.Bytes, "\n") }):
		return nil, errors.New("An item is empty or has a line feed")
	}
	return FilterTree(edit(root, c.Span, c.Kid(KName).Text+c.Kid(KOp).Text+v.String())), nil
}

// SetAttrValue sets the value of an attribute of the written
// notification tree root.
func SetAttrValue(root, a *parse.Node, value string) (*parse.Node, error) {
	if a.Kind != KAttr || a.Kid(KName) == nil || text(a.Kid(KOp)) != "=" || !slices.Contains(root.Kids, a) {
		return nil, errors.New("Not an attribute with a name and =")
	}
	if value == "" || strings.Contains(value, "\n") {
		return nil, errors.New("A written value is not empty and has no line feed")
	}
	return NotificationTree(edit(root, a.Span, Attr{a.Kid(KName).Text, value}.String())), nil
}

// SetText sets text between the lookups of the text tree root. The
// notation has no escape for text that reads as a lookup: text that
// would add or change one is an error.
func SetText(root, n *parse.Node, text string) (*parse.Node, error) {
	if n.Kind != KChars || !slices.Contains(root.Kids, n) {
		return nil, errors.New("Not text between lookups")
	}
	t := TextTree(edit(root, n.Span, text))
	var before, after []string
	for _, k := range root.Kids {
		if k.Kind == KLookup {
			before = append(before, k.String())
		}
	}
	in := false // a lookup takes bytes of the text
	for _, k := range t.Kids {
		if k.Kind == KLookup {
			after = append(after, k.String())
			in = in || k.Span.End > n.Span.Start && k.Span.Start < n.Span.Start+len(text)
		}
	}
	if in || !slices.Equal(before, after) {
		return nil, errors.New("The text reads as a lookup, or changes one")
	}
	return t, nil
}

func edit(root *parse.Node, span parse.Span, text string) []byte {
	src := root.String()
	return []byte(src[:span.Start] + text + src[span.End:])
}
