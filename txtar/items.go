package txtar

import (
	"errors"
	"strings"

	"github.com/orbit-online/agent-memos/internal/parse"
)

// Pair is the key and value of a key-value line or here-document.
type Pair struct{ Key, Value string }

// Doc is a line of store/docs: its subject, the attribute name or
// attribute as written, and its documentation.
type Doc struct{ Subject, Text string }

// pairOf reads a key-value line or a terminated here-document.
func pairOf(n *parse.Node) (Pair, bool) {
	switch {
	case n.Diag != nil:
		return Pair{}, false
	case n.Kind == KKV:
		return Pair{text(n.Kid(KKey)), text(n.Kid(KValue))}, true
	case n.Kind == KHere:
		var body []string
		for _, b := range n.Kids[1 : len(n.Kids)-1] {
			body = append(body, unescapeMarker(LineText(b)))
		}
		return Pair{text(n.Kids[0].Kid(KKey)), strings.Join(body, "\n")}, true
	}
	return Pair{}, false
}

// docOf reads a docs line whose text after the subject is empty or
// documentation, as store/docs 3 has it.
func docOf(n *parse.Node) (Doc, bool) {
	if n.Kind != KDoc {
		return Doc{}, false
	}
	d := Doc{Subject: text(n.Kid(KSubject))}
	if rest := text(n.Kid(KChars)); rest != "" {
		after, ok := strings.CutPrefix(strings.TrimLeft(rest, " \t"), "#")
		d.Text = strings.TrimLeft(after, " \t")
		if !ok || after != "" && d.Text == after || strings.Contains(d.Text, "\r") {
			return Doc{}, false
		}
	}
	return d, d.Subject != ""
}

// Pairs returns the key-value lines and here-documents of an entry that
// read, in order. Broken lines are left out.
func Pairs(entry *parse.Node) []Pair {
	var out []Pair
	for _, n := range entry.Kids[1:] {
		if p, ok := pairOf(n); ok {
			out = append(out, p)
		}
	}
	return out
}

// Docs returns the lines of a store/docs entry that read, in order.
func Docs(entry *parse.Node) []Doc {
	var out []Doc
	for _, n := range entry.Kids[1:] {
		if d, ok := docOf(n); ok {
			out = append(out, d)
		}
	}
	return out
}

// SetPairs makes the key-value lines that read in the entry of root at
// root.Kids[i] the pairs ps, in order. Lines that stay keep their bytes,
// and so do comments, blank lines and broken lines: a line is set
// (SetValue) where it keeps its key, otherwise removed (RemoveLine) or
// inserted (InsertValue) before the next line that stays, or before an
// unterminated here-document at the end.
func SetPairs(root *parse.Node, i int, ps []Pair) (*parse.Node, error) {
	return setItems(root, i, ps, pairOf, func(root, entry, before *parse.Node, p Pair) (*parse.Node, error) {
		return InsertValue(root, entry, before, p.Key, p.Value)
	}, func(root, n *parse.Node, p Pair) (*parse.Node, error) { return SetValue(root, n, p.Value) },
		func(a, b Pair) bool { return a.Key == b.Key })
}

// SetDocs is SetPairs for the lines of a store/docs entry. A line that
// changes is removed and inserted.
func SetDocs(root *parse.Node, i int, ds []Doc) (*parse.Node, error) {
	return setItems(root, i, ds, docOf, func(root, entry, before *parse.Node, d Doc) (*parse.Node, error) {
		return InsertDoc(root, entry, before, d.Subject, d.Text)
	}, nil, func(Doc, Doc) bool { return false })
}

// setItems aligns the items of an entry with want by a longest common
// subsequence and edits the lines between the items that stay, from the
// last such gap to the first, so the children of the entry before a gap
// keep their indexes.
func setItems[T comparable](root *parse.Node, i int, want []T, read func(*parse.Node) (T, bool),
	ins func(root, entry, before *parse.Node, it T) (*parse.Node, error),
	set func(root, n *parse.Node, it T) (*parse.Node, error), sameKey func(a, b T) bool) (*parse.Node, error) {
	if i < 0 || i >= len(root.Kids) || root.Kids[i].Kind != KEntry {
		return nil, errors.New("Not an entry of the file")
	}
	entry := root.Kids[i]
	var at []int // indexes in entry.Kids of the items
	var have []T
	for k, n := range entry.Kids {
		if it, ok := read(n); ok && k > 0 {
			at, have = append(at, k), append(have, it)
		}
	}
	// lcs[a][b] is the length of a longest common subsequence of
	// have[a:] and want[b:].
	lcs := make([][]int, len(have)+1)
	for a := range lcs {
		lcs[a] = make([]int, len(want)+1)
	}
	for a := len(have) - 1; a >= 0; a-- {
		for b := len(want) - 1; b >= 0; b-- {
			if have[a] == want[b] {
				lcs[a][b] = lcs[a+1][b+1] + 1
			} else {
				lcs[a][b] = max(lcs[a+1][b], lcs[a][b+1])
			}
		}
	}
	type gap struct {
		old  []int // indexes in entry.Kids
		add  []T
		next int // index in entry.Kids of the line that stays after the gap, len(Kids) for the end
	}
	var gaps []gap
	g := gap{}
	a, b := 0, 0
	for a < len(have) || b < len(want) {
		switch {
		case a < len(have) && b < len(want) && have[a] == want[b]:
			g.next = at[a]
			gaps = append(gaps, g)
			g = gap{}
			a, b = a+1, b+1
		case b == len(want) || a < len(have) && lcs[a+1][b] >= lcs[a][b+1]:
			g.old = append(g.old, at[a])
			a++
		default:
			g.add = append(g.add, want[b])
			b++
		}
	}
	g.next = len(entry.Kids)
	if last := entry.Kids[len(entry.Kids)-1]; last.Kind == KHere && last.Diag != nil {
		g.next = len(entry.Kids) - 1
	}
	gaps = append(gaps, g)
	node := func(r *parse.Node, k int) *parse.Node {
		if e := r.Kids[i]; k < len(e.Kids) {
			return e.Kids[k]
		}
		return nil
	}
	var err error
	for j := len(gaps) - 1; j >= 0; j-- {
		g := gaps[j]
		// Set the lines that keep their keys, up to the first that
		// doesn't; remove the rest and insert the new ones before next.
		same := 0
		for set != nil && same < len(g.old) && same < len(g.add) {
			old, _ := read(entry.Kids[g.old[same]])
			if !sameKey(old, g.add[same]) {
				break
			}
			same++
		}
		for k, it := range g.add[same:] {
			if root, err = ins(root, root.Kids[i], node(root, g.next+k), it); err != nil {
				return nil, err
			}
		}
		for k := len(g.old) - 1; k >= same; k-- {
			if root, err = RemoveLine(root, node(root, g.old[k])); err != nil {
				return nil, err
			}
		}
		for k := same - 1; k >= 0; k-- {
			if root, err = set(root, node(root, g.old[k]), g.add[k]); err != nil {
				return nil, err
			}
		}
	}
	return root, nil
}
