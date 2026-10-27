// Package txtar is the txtar encoding of memo stores
// (spec/encodings/txtar.md). Parse reads any file into a lossless syntax
// tree; Decode is a pass over it that never fails: it reads a whole
// store, broken or not, and reports every problem with its line.
package txtar

import (
	"strings"
	"unicode/utf8"

	"github.com/orbit-online/agent-memos/internal/parse"
)

// Line is a line of a file, without its line feed and without a carriage
// return before it. Num is 1-based.
type Line struct {
	Num  int
	Text string
	Node *parse.Node
}

// Entry is a marker line and the lines up to the next one.
type Entry struct {
	Name    string
	Line    int // the marker line
	Content []Line
	Node    *parse.Node
	lines   parse.Lines
}

// File is a txtar file split into its comment and entries.
type File struct {
	Comment []Line
	Entries []Entry
}

// LineNodes returns the line nodes of a tree in order, those of
// here-documents included.
func LineNodes(n *parse.Node) []*parse.Node {
	var out []*parse.Node
	n.Walk(func(n *parse.Node) bool {
		switch n.Kind {
		case KFile, KComment, KEntry, KHere:
			return true
		}
		out = append(out, n)
		return false
	})
	return out
}

// LineText is the text of a line node, without its line end.
func LineText(n *parse.Node) string {
	if k := n.Kids; len(k) > 0 && k[len(k)-1].Kind == KEOL {
		return n.String()[:k[len(k)-1].Span.Start-n.Span.Start]
	}
	return n.String()
}

func lines(ns []*parse.Node, ls parse.Lines) []Line {
	var out []Line
	for _, n := range ns {
		l, _ := ls.Pos(n.Span.Start)
		out = append(out, Line{l, LineText(n), n})
	}
	return out
}

// Lines splits src into lines. A file that doesn't end in a line feed is
// read as if it did.
func Lines(src []byte) []Line {
	return lines(LineNodes(Parse(src)), parse.NewLines(string(src), false))
}

// MarkerName returns the entry name of a marker line.
func MarkerName(l string) (string, bool) {
	if !strings.HasPrefix(l, "-- ") || !strings.HasSuffix(l, " --") || len(l) < 6 {
		return "", false
	}
	name := strings.TrimSpace(l[3 : len(l)-3])
	return name, name != ""
}

// unescapeMarker removes one `\` from a line made of one or more `\` and
// then a marker line.
func unescapeMarker(l string) string {
	t := strings.TrimLeft(l, `\`)
	if len(t) < len(l) {
		if _, ok := MarkerName(t); ok {
			return l[1:]
		}
	}
	return l
}

// escapeMarker is the inverse of unescapeMarker.
func escapeMarker(l string) string {
	if _, ok := MarkerName(strings.TrimLeft(l, `\`)); ok {
		return `\` + l
	}
	return l
}

// Split splits a file into entries.
func Split(src []byte) File { return SplitTree(Parse(src), string(src)) }

// SplitTree splits the tree of src into entries.
func SplitTree(root *parse.Node, src string) File {
	var f File
	ls := parse.NewLines(src, false)
	for _, n := range root.Kids {
		switch n.Kind {
		case KComment:
			f.Comment = lines(LineNodes(n), ls)
		case KEntry:
			m := n.Kids[0]
			l, _ := ls.Pos(m.Span.Start)
			f.Entries = append(f.Entries, Entry{Name: m.Kid(KName).Text, Line: l, Content: lines(LineNodes(n)[1:], ls), Node: n, lines: ls})
		}
	}
	return f
}

// ValidUTF8 reports whether the file is UTF-8.
func ValidUTF8(src []byte) bool { return utf8.Valid(src) }

func blank(l string) bool { return strings.Trim(l, " \t") == "" }

// FreeForm reads a free-form section: leading and trailing blank lines
// trimmed, escaped marker lines unescaped.
func FreeForm(lines []Line) string {
	for len(lines) > 0 && blank(lines[0].Text) {
		lines = lines[1:]
	}
	for len(lines) > 0 && blank(lines[len(lines)-1].Text) {
		lines = lines[:len(lines)-1]
	}
	out := make([]string, len(lines))
	for i, l := range lines {
		out[i] = unescapeMarker(l.Text)
	}
	return strings.Join(out, "\n")
}

// KV is a key-value line, or a here-document.
type KV struct {
	Key   string
	Value string
	Line  int
	Col   int    // the 1-based byte column the value starts at
	Err   string // why the line is broken, "" when it isn't
	Here  bool
}

// Here reports whether key may open a here-document in the entry
// (Key-value 1): description in store/properties, rationale in
// annotations, and every `@` key.
func Here(entry, key string) bool {
	if strings.HasPrefix(key, "@") {
		return true
	}
	_, section, _ := strings.Cut(entry, "/")
	return entry == "store/properties" && key == "description" || section == "annotations" && key == "rationale"
}

// opens returns the WORD of a value that opens a here-document.
func opens(value string) (string, bool) {
	word, ok := strings.CutPrefix(value, "<<")
	return word, ok && word != "" && !strings.ContainsAny(word, " \t")
}

// KeyValue reads the key-value lines of an entry of a key-value section.
func KeyValue(e Entry) []KV {
	var out []KV
	for _, n := range e.Node.Kids[1:] {
		ln, _ := e.lines.Pos(n.Span.Start)
		start, _ := e.lines.Line(ln)
		kv := KV{Line: ln}
		switch n.Kind {
		case parse.Error:
			kv.Key = strings.TrimPrefix(LineText(n), `\`)
			kv.Col, kv.Err = len(LineText(n))+1, n.Diag.Msg
		case KKV:
			kv.Key, kv.Value = text(n.Kid(KKey)), text(n.Kid(KValue))
			kv.Col = n.Kid(KEquals).Span.End - start + 1
			if n.Diag != nil {
				kv.Err = n.Diag.Msg
			}
		case KHere:
			open := n.Kids[0]
			kv.Key, kv.Here = text(open.Kid(KKey)), true
			kv.Col = open.Kid(KEquals).Span.End - start + 1
			if n.Diag != nil {
				kv.Err = n.Diag.Msg
				break
			}
			var body []string
			for _, b := range n.Kids[1 : len(n.Kids)-1] {
				body = append(body, unescapeMarker(LineText(b)))
			}
			kv.Value = strings.Join(body, "\n")
		default:
			continue
		}
		out = append(out, kv)
	}
	return out
}
