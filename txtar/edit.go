package txtar

import (
	"errors"
	"slices"
	"strings"

	"github.com/orbit-online/agent-memos/internal/parse"
)

// Edits set the text a node of a tree carries. They write it the way
// Encode does, escaped so that it reads back as itself and nothing else
// in the file changes, and return the tree of the edited file. Text
// that has no such form is an error.

// SetContent sets the text of a free-form entry of the tree root, as
// FreeForm reads it.
func SetContent(root, entry *parse.Node, text string) (*parse.Node, error) {
	if entry.Kind != KEntry || SectionOf(entry.Kids[0].Kid(KName).Text) != FreeFormSection {
		return nil, errors.New("Not a free-form entry")
	}
	if !freeForm(text) {
		return nil, errors.New("Text starting or ending with a blank line doesn't read back from a free-form entry")
	}
	// The marker line keeps its line end, but needs a line feed: a lone
	// carriage return ends only a file's last line.
	m, eol := entry.Kids[0], "\n"
	if e := m.Kid(KEOL); e != nil && e.Text == "\r\n" {
		eol = e.Text
	}
	return replace(root, entry.Span, LineText(m)+eol+freeText(text)), nil
}

// SetValue sets the value of a key-value line or here-document of the
// tree root, as KeyValue reads it: on a line of its own, or in a
// here-document where its key may open one.
func SetValue(root, n *parse.Node, value string) (*parse.Node, error) {
	var entry string
	for _, e := range root.Kids {
		if e.Kind == KEntry && slices.Contains(e.Kids[1:], n) {
			entry = e.Kids[0].Kid(KName).Text
		}
	}
	kv := n
	if n.Kind == KHere {
		kv = n.Kids[0]
	}
	if kv.Kind != KKV || kv.Diag != nil || SectionOf(entry) != KeyValueSection {
		return nil, errors.New("Not a key-value line")
	}
	key := text(kv.Kid(KKey))
	if strings.Contains(value, "\n") && !Here(entry, key) {
		return nil, errors.New("The value of " + key + " can't span lines")
	}
	return replace(root, n.Span, kvText(entry, key, value)), nil
}

func replace(root *parse.Node, span parse.Span, text string) *parse.Node {
	src := root.String()
	return Parse([]byte(src[:span.Start] + text + src[span.End:]))
}
