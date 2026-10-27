package txtar

import (
	"errors"
	"slices"
	"strconv"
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

// Entries and lines are inserted and removed whole: what is inserted is
// a complete marker line, key-value line, here-document or docs line,
// written as Encode writes it, at a line boundary, so it reads as
// itself, and no other line reads otherwise.

// EntryName reports whether name is an entry name a marker line writes
// as itself (Layout 1, Entry names 1): no element empty, `.` or `..`,
// no line end, no white space at either end.
func EntryName(name string) bool {
	if n, ok := MarkerName("-- " + name + " --"); !ok || n != name || strings.ContainsAny(name, "\r\n") {
		return false
	}
	for _, el := range strings.Split(name, "/") {
		if el == "" || el == "." || el == ".." {
			return false
		}
	}
	return true
}

// InsertEntry inserts an empty entry named name before the entry before,
// or at the end of the file when before is nil.
func InsertEntry(root, before *parse.Node, name string) (*parse.Node, error) {
	if !EntryName(name) {
		return nil, errors.New("Not an entry name: " + strconv.Quote(name))
	}
	if before != nil && (before.Kind != KEntry || !slices.Contains(root.Kids, before)) {
		return nil, errors.New("Not an entry of the file")
	}
	return insert(root, before, "-- "+name+" --\n"), nil
}

// RemoveEntry removes an entry, its marker line and content.
func RemoveEntry(root, entry *parse.Node) (*parse.Node, error) {
	if entry.Kind != KEntry || !slices.Contains(root.Kids, entry) {
		return nil, errors.New("Not an entry of the file")
	}
	return replace(root, entry.Span, ""), nil
}

// InsertValue inserts a key-value line, or a here-document where key
// may open one, before the line before of a key-value entry, or at the
// end of the entry when before is nil. An unterminated here-document
// runs to the end of its entry, so nothing is inserted after one.
func InsertValue(root, entry, before *parse.Node, key, value string) (*parse.Node, error) {
	name, err := lineEntry(root, entry, before, KeyValueSection)
	if err != nil {
		return nil, err
	}
	switch {
	case key == "" || strings.ContainsAny(key, "=\r\n"):
		return nil, errors.New("A key is not empty and has no =, carriage return or line feed: " + strconv.Quote(key))
	case strings.Contains(value, "\n") && !Here(name, key):
		return nil, errors.New("The value of " + key + " can't span lines")
	}
	return insertLine(root, entry, before, kvText(name, key, value))
}

// InsertDoc inserts a line of store/docs before the line before, or at
// the end of the entry when before is nil: subject, the attribute name
// or attribute as written, then ` # ` and text unless text is empty.
func InsertDoc(root, entry, before *parse.Node, subject, doc string) (*parse.Node, error) {
	if _, err := lineEntry(root, entry, before, DocsSection); err != nil {
		return nil, err
	}
	if !docSubject(subject) {
		return nil, errors.New("A documented subject is not empty, has no line end and escapes every space and tab: " + strconv.Quote(subject))
	}
	if strings.ContainsAny(doc, "\r\n") || strings.TrimLeft(doc, " \t") != doc {
		return nil, errors.New("Documentation has no line end and starts with no space or tab: " + strconv.Quote(doc))
	}
	l := subject
	if doc != "" {
		l += " # " + doc
	}
	return insertLine(root, entry, before, lineOf(escape(l)))
}

// InsertComment inserts the comment line text before the line before
// of a key-value or docs entry, or at the end of the entry when before
// is nil. With a nil entry, it goes at the end of the file's comment.
func InsertComment(root, entry, before *parse.Node, text string) (*parse.Node, error) {
	if !commentText(text) {
		return nil, errors.New("A comment line starts with # and has no line end: " + strconv.Quote(text))
	}
	if entry == nil {
		i := slices.IndexFunc(root.Kids, func(n *parse.Node) bool { return n.Kind == KEntry })
		if i < 0 {
			return insert(root, nil, lineOf(text)), nil
		}
		return insert(root, root.Kids[i], lineOf(text)), nil
	}
	if entry.Kind != KEntry {
		return nil, errors.New("Not an entry of the file")
	}
	name := entry.Kids[0].Kid(KName).Text
	sec := SectionOf(name)
	if sec == FreeFormSection {
		return nil, errors.New("Entry " + name + " has no comment lines")
	}
	if _, err := lineEntry(root, entry, before, sec); err != nil {
		return nil, err
	}
	return insertLine(root, entry, before, lineOf(text))
}

// SetComment sets the text of a comment line, a `#` line of an entry or
// a line of the file's comment. The line keeps its line end.
func SetComment(root, n *parse.Node, text string) (*parse.Node, error) {
	inEntry := n.Kind == KHash && slices.ContainsFunc(root.Kids, func(e *parse.Node) bool {
		return e.Kind == KEntry && slices.Contains(e.Kids[1:], n)
	})
	inComment := n.Kind == KText && len(root.Kids) > 0 && root.Kids[0].Kind == KComment && slices.Contains(root.Kids[0].Kids, n)
	if !inEntry && !inComment {
		return nil, errors.New("Not a comment line")
	}
	if !commentText(text) {
		return nil, errors.New("A comment line starts with # and has no line end: " + strconv.Quote(text))
	}
	return replace(root, parse.Span{Start: n.Span.Start, End: n.Span.Start + len(LineText(n))}, text), nil
}

// commentText reports whether text reads back as a comment line in a
// key-value or docs entry and in the file's comment.
func commentText(text string) bool {
	return strings.HasPrefix(text, "#") && !strings.ContainsAny(text, "\r\n")
}

// RemoveLine removes a line of an entry's content, a here-document
// whole.
func RemoveLine(root, n *parse.Node) (*parse.Node, error) {
	for _, e := range root.Kids {
		if e.Kind == KEntry && slices.Contains(e.Kids[1:], n) {
			return replace(root, n.Span, ""), nil
		}
	}
	return nil, errors.New("Not a line of an entry's content")
}

// docSubject reports whether s reads back as the subject of a docs line
// followed by a space: every space and tab escaped, no `\` escaping
// what follows it, no line end.
func docSubject(s string) bool {
	if s == "" || strings.ContainsAny(s, "\r\n") {
		return false
	}
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case ' ', '\t':
			return false
		case '\\':
			if i++; i == len(s) {
				return false
			}
		}
	}
	return true
}

// lineEntry checks that a line can go before the line before of entry,
// a direct child of root of the section sec, and returns its name.
func lineEntry(root, entry, before *parse.Node, sec Section) (string, error) {
	if entry.Kind != KEntry || !slices.Contains(root.Kids, entry) {
		return "", errors.New("Not an entry of the file")
	}
	name := entry.Kids[0].Kid(KName).Text
	if SectionOf(name) != sec {
		return "", errors.New("Entry " + name + " has no lines of that kind")
	}
	if before != nil && !slices.Contains(entry.Kids[1:], before) {
		return "", errors.New("Not a line of entry " + name)
	}
	if last := entry.Kids[len(entry.Kids)-1]; before == nil && last.Kind == KHere && last.Diag != nil {
		return "", errors.New("Entry " + name + " ends in an unterminated here-document")
	}
	return name, nil
}

func insertLine(root, entry, before *parse.Node, text string) (*parse.Node, error) {
	if before == nil {
		// The end of the entry is the start of the next one, or the
		// end of the file.
		if i := slices.Index(root.Kids, entry); i+1 < len(root.Kids) {
			before = root.Kids[i+1]
		}
	}
	return insert(root, before, text), nil
}

// insert inserts text before the node before, or at the end of the
// file, after a line feed that ends its last line.
func insert(root, before *parse.Node, text string) *parse.Node {
	src := root.String()
	if before == nil {
		if src != "" && !strings.HasSuffix(src, "\n") {
			src += "\n"
		}
		return Parse([]byte(src + text))
	}
	return Parse([]byte(src[:before.Span.Start] + text + src[before.Span.Start:]))
}

// MoveEntries moves entries, in their order, before the entry before,
// or to the end of the file when before is nil. Each keeps its bytes,
// and a line feed that ends the file's last line is added where an
// entry needs it to end before a marker line.
func MoveEntries(root *parse.Node, entries []*parse.Node, before *parse.Node) (*parse.Node, error) {
	var moved strings.Builder
	for _, e := range entries {
		if e.Kind != KEntry || !slices.Contains(root.Kids, e) || e == before {
			return nil, errors.New("Not an entry of the file to move")
		}
		moved.WriteString(e.String())
		if !strings.HasSuffix(e.String(), "\n") {
			moved.WriteString("\n")
		}
	}
	if before != nil && (before.Kind != KEntry || !slices.Contains(root.Kids, before)) {
		return nil, errors.New("Not an entry of the file")
	}
	var b strings.Builder
	for _, k := range root.Kids {
		if k == before {
			b.WriteString(moved.String())
		}
		if !slices.Contains(entries, k) {
			b.WriteString(k.String())
		}
	}
	if before == nil {
		if b.Len() > 0 && !strings.HasSuffix(b.String(), "\n") {
			b.WriteString("\n")
		}
		b.WriteString(moved.String())
	}
	return Parse([]byte(b.String())), nil
}
