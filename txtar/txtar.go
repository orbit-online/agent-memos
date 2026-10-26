// Package txtar is the txtar encoding of memo stores
// (spec/encodings/txtar.md). Decode never fails: it reads a whole store,
// broken or not, and reports every problem with its line.
package txtar

import (
	"bytes"
	"strings"
	"unicode/utf8"
)

// Line is a line of a file, without its line feed and without a carriage
// return before it. Num is 1-based.
type Line struct {
	Num  int
	Text string
}

// Entry is a marker line and the lines up to the next one.
type Entry struct {
	Name    string
	Line    int // the marker line
	Content []Line
}

// File is a txtar file split into its comment and entries.
type File struct {
	Comment []Line
	Entries []Entry
}

// Lines splits src into lines. A file that doesn't end in a line feed is
// read as if it did.
func Lines(src []byte) []Line {
	src = bytes.TrimSuffix(src, []byte("\n"))
	if len(src) == 0 {
		return nil
	}
	var out []Line
	for i, l := range bytes.Split(src, []byte("\n")) {
		out = append(out, Line{i + 1, string(bytes.TrimSuffix(l, []byte("\r")))})
	}
	return out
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
func Split(src []byte) File {
	var f File
	for _, l := range Lines(src) {
		if name, ok := MarkerName(l.Text); ok {
			f.Entries = append(f.Entries, Entry{Name: name, Line: l.Num})
		} else if len(f.Entries) == 0 {
			f.Comment = append(f.Comment, l)
		} else {
			e := &f.Entries[len(f.Entries)-1]
			e.Content = append(e.Content, l)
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

// KeyValue reads the key-value section of the entry named entry.
func KeyValue(entry string, lines []Line) []KV {
	var out []KV
	for i := 0; i < len(lines); i++ {
		l := lines[i]
		if blank(l.Text) || strings.HasPrefix(l.Text, "#") {
			continue
		}
		key, value, ok := strings.Cut(l.Text, "=")
		key = strings.TrimPrefix(key, `\`)
		kv := KV{Key: key, Value: value, Line: l.Num, Col: len(l.Text) - len(value) + 1}
		word, here := opens(value)
		switch {
		case !ok:
			kv.Err = "line has no ="
		case key == "":
			kv.Err = "empty key"
		case strings.Contains(key, "\r"):
			kv.Err = "key contains a carriage return"
		case here && Here(entry, key):
			kv.Here = true
			var body []string
			end := -1
			for j := i + 1; j < len(lines); j++ {
				if lines[j].Text == word {
					end = j
					break
				}
				body = append(body, unescapeMarker(lines[j].Text))
			}
			if end < 0 {
				kv.Err = "unterminated here-document " + word
				kv.Value = ""
				out = append(out, kv)
				return out
			}
			kv.Value = strings.Join(body, "\n")
			i = end
		}
		out = append(out, kv)
	}
	return out
}
