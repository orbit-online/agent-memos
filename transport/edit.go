package transport

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"unicode"

	agentmemos "github.com/orbit-online/agent-memos"
	"github.com/orbit-online/agent-memos/internal/parse"
	"github.com/orbit-online/agent-memos/store"
	"github.com/orbit-online/agent-memos/txtar"
)

// Edits change the store files of a call, never an embedded store and
// never a new file. An edit may change anything in a store but its
// injectors and programs (store/values/dynamic, store/bin/NAME), since
// memo runs those: an agent that may edit memos can't make memo run
// code. Every edit goes through the txtar setters, which write text so
// that it forges no structure and keep every other byte of the file; it
// is refused when the store would have problems it didn't have, or the
// file changed since it was read, and written to a temporary file that
// replaces the store file.

// StoreSections are the store sections an edit may change, by the names
// the edits give them.
var StoreSections = []struct{ Field, Entry string }{
	{"properties", "store/properties"}, {"imports", "store/imports"}, {"types", "store/types"},
	{"docs", "store/docs"}, {"static", "store/values/static"},
}

// Locked reports whether no edit changes the entry named name.
func Locked(name string) bool {
	return name == "store/values/dynamic" || strings.HasPrefix(name, "store/bin/")
}

var memoSections = []string{"pragmas", "annotations", "instructions"}

// Shown is a store's sections an edit may change, or one of its memos,
// as written. Items are the lines that read; comments, blank lines and
// broken lines are left out, and edits keep them.
type Shown struct {
	Store    string   `json:"store" jsonschema:"the store as loaded: its path, or embed:NAME"`
	Name     string   `json:"name,omitempty" jsonschema:"the store's name"`
	Hash     string   `json:"hash" jsonschema:"SHA-256 of the file; pass it to an edit to refuse it when the file changed since"`
	Embedded bool     `json:"embedded,omitempty" jsonschema:"a store memo ships, which no edit changes"`
	Problems []string `json:"problems,omitempty" jsonschema:"the store's problems: NAME: DETAIL"`

	Properties []Item    `json:"properties,omitempty"`
	Imports    []Item    `json:"imports,omitempty"`
	Types      []Item    `json:"types,omitempty"`
	Docs       []DocItem `json:"docs,omitempty"`
	Static     []Item    `json:"static,omitempty"`
	Memos      []string  `json:"memos,omitempty" jsonschema:"the slugs of the store's memos, in memo order"`
	Locked     []string  `json:"locked,omitempty" jsonschema:"entries no edit changes: the injectors and programs"`

	Memo         string `json:"memo,omitempty" jsonschema:"the slug of the memo shown"`
	Pragmas      []Item `json:"pragmas,omitempty"`
	Annotations  []Item `json:"annotations,omitempty"`
	Instructions string `json:"instructions,omitempty"`
}

// Item is a key-value line, or a here-document.
type Item struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

// DocItem is a line of store/docs.
type DocItem struct {
	Subject string `json:"subject" jsonschema:"an attribute name, or an attribute with its value in filter notation: topic, or topic=release\\ notes"`
	Text    string `json:"text,omitempty" jsonschema:"the documentation"`
}

// MemoEdit is a memo as WriteMemo writes it. BeforeMemo or AfterMemo,
// when one isn't "", places it in memo order right before or after
// another memo of the store, moving its entries there.
type MemoEdit struct {
	Slug                  string
	Pragmas               []Item
	Annotations           []Item
	Instructions          string
	BeforeMemo, AfterMemo string
}

// StoreEdit is the store sections set_store sets; a nil section is left
// as it is, an empty one removed.
type StoreEdit struct {
	Properties, Imports, Types, Static *[]Item
	Docs                               *[]DocItem
}

func (e StoreEdit) pairs(field string) *[]Item {
	switch field {
	case "properties":
		return e.Properties
	case "imports":
		return e.Imports
	case "types":
		return e.Types
	case "static":
		return e.Static
	}
	return nil
}

// ErrChanged is the error of an edit of a file that changed since it
// was read.
var ErrChanged = errors.New("The store file changed since it was read; show it again and redo the edit")

// Hash is the hash Shown carries for a file.
func Hash(src []byte) string {
	h := sha256.Sum256(src)
	return hex.EncodeToString(h[:])
}

// source reads the store at path; an `embed:` name is read from the
// binary.
func source(path string) ([]byte, error) {
	if name, ok := strings.CutPrefix(path, Embed); ok {
		if src, ok := agentmemos.Store(name); ok {
			return src, nil
		}
		return nil, errors.New("memo ships no store " + name)
	}
	return os.ReadFile(path)
}

// resolve returns the store of the call that arg names: by its path as
// loaded, or by its name.
func (s Service) resolve(arg string) (string, error) {
	s = s.Current()
	if slices.Contains(s.Stores, arg) {
		return arg, nil
	}
	var paths []string
	for _, p := range s.Stores {
		src, err := source(p)
		if err != nil {
			continue
		}
		if st, _ := txtar.Decode(src, p); st != nil && st.Name == arg && !slices.Contains(paths, p) {
			paths = append(paths, p)
		}
	}
	switch len(paths) {
	case 0:
		return "", fmt.Errorf("No store of the call is %q: name one by its name or its path as loaded (%s)", arg, strings.Join(s.Stores, ", "))
	case 1:
		return paths[0], nil
	}
	return "", fmt.Errorf("Several stores are named %q; name one by its path: %s", arg, strings.Join(paths, ", "))
}

// lastEntry is the index in root.Kids of the entry named name that is
// in use, the last of that name, -1 when there is none.
func lastEntry(root *parse.Node, name string) int {
	for i := len(root.Kids) - 1; i >= 0; i-- {
		if e := root.Kids[i]; e.Kind == txtar.KEntry && e.Kids[0].Kid(txtar.KName).Text == name {
			return i
		}
	}
	return -1
}

func entryName(e *parse.Node) string {
	if e.Kind != txtar.KEntry {
		return ""
	}
	return e.Kids[0].Kid(txtar.KName).Text
}

func items(ps []txtar.Pair) []Item {
	var out []Item
	for _, p := range ps {
		out = append(out, Item{p.Key, p.Value})
	}
	return out
}

func pairs(its []Item) []txtar.Pair {
	out := []txtar.Pair{}
	for _, it := range its {
		out = append(out, txtar.Pair{Key: it.Key, Value: it.Value})
	}
	return out
}

// CheckSlug returns an error when slug can't name a memo of a txtar
// store, or would name a store section: a slug is an element of an
// entry name (txtar.md, Entry names), not `store`, not reserved for
// extensions, and without white space at either end.
func CheckSlug(slug string) error {
	switch {
	case slug == "store":
		return errors.New("The slug store names the store's own sections")
	case strings.HasPrefix(slug, "@"):
		return errors.New("A slug starting with @ is reserved for extensions")
	case strings.ContainsAny(slug, "/\r\n") || strings.TrimFunc(slug, unicode.IsSpace) != slug || !txtar.EntryName(slug+"/instructions"):
		return fmt.Errorf("%q isn't a slug: one or more bytes without /, line ends or white space at either end, not . or ..", slug)
	}
	return nil
}

// Show returns the sections of the store arg that an edit may change,
// or the memo slug of it when slug isn't "".
func (s Service) Show(arg, slug string) (Shown, error) {
	path, err := s.resolve(arg)
	if err != nil {
		return Shown{}, err
	}
	src, err := source(path)
	if err != nil {
		return Shown{}, fmt.Errorf("Can't read %s: %s", path, cause(err))
	}
	root := txtar.Parse(src)
	f := txtar.SplitTree(root, string(src))
	byNode := map[*parse.Node]txtar.Entry{}
	for _, e := range f.Entries {
		byNode[e.Node] = e
	}
	entry := func(name string) (txtar.Entry, bool) {
		if i := lastEntry(root, name); i >= 0 {
			return byNode[root.Kids[i]], true
		}
		return txtar.Entry{}, false
	}
	sh := Shown{Store: path, Hash: Hash(src), Embedded: strings.HasPrefix(path, Embed)}
	if st, _ := txtar.Decode(src, path); st != nil {
		sh.Name = st.Name
	}
	for _, p := range s.Analyze(nil).Problems {
		if p.Source == path {
			sh.Problems = append(sh.Problems, p.Name+": "+p.Detail())
		}
	}
	if slug != "" {
		if err := CheckSlug(slug); err != nil {
			return Shown{}, err
		}
		found := false
		sh.Memo = slug
		if e, ok := entry(slug + "/pragmas"); ok {
			sh.Pragmas, found = items(txtar.Pairs(e.Node)), true
		}
		if e, ok := entry(slug + "/annotations"); ok {
			sh.Annotations, found = items(txtar.Pairs(e.Node)), true
		}
		if e, ok := entry(slug + "/instructions"); ok {
			sh.Instructions, found = txtar.FreeForm(e.Content), true
		}
		if !found {
			return Shown{}, fmt.Errorf("Store %s has no memo %s", path, slug)
		}
		return sh, nil
	}
	for _, sec := range StoreSections {
		e, ok := entry(sec.Entry)
		switch {
		case !ok:
		case sec.Field == "docs":
			for _, d := range txtar.Docs(e.Node) {
				sh.Docs = append(sh.Docs, DocItem{d.Subject, d.Text})
			}
		default:
			*sh.fields(sec.Field) = items(txtar.Pairs(e.Node))
		}
	}
	sh.Memos = memoSlugs(f)
	for _, e := range f.Entries {
		if Locked(e.Name) && !slices.Contains(sh.Locked, e.Name) {
			sh.Locked = append(sh.Locked, e.Name)
		}
	}
	return sh, nil
}

func (sh *Shown) fields(field string) *[]Item {
	switch field {
	case "properties":
		return &sh.Properties
	case "imports":
		return &sh.Imports
	case "types":
		return &sh.Types
	}
	return &sh.Static
}

// memoSlugs are the slugs of a file's memos in memo order: by the
// instructions entries in use, then the memos without one by slug.
func memoSlugs(f txtar.File) []string {
	last := map[string]int{}
	for i, e := range f.Entries {
		last[e.Name] = i
	}
	var out, rest []string
	for i, e := range f.Entries {
		slug, sec, ok := strings.Cut(e.Name, "/")
		if !ok || !slices.Contains(memoSections, sec) || CheckSlug(slug) != nil || slices.Contains(out, slug) || slices.Contains(rest, slug) {
			continue
		}
		if sec == "instructions" && last[e.Name] == i {
			out = append(out, slug)
		} else if _, has := last[slug+"/instructions"]; !has {
			rest = append(rest, slug)
		}
	}
	slices.Sort(rest)
	return append(out, rest...)
}

// editMu serialises edits, so two edits of a file in one process don't
// both read it before either writes it.
var editMu sync.Mutex

// Test hooks: rename replaces the store file, beforeRename runs just
// before it.
var (
	rename       = os.Rename
	beforeRename = func(string) {}
)

// edit applies f to the tree of the store file arg names and writes the
// result, refusing it when the file's hash isn't hash (unless hash is
// ""), or when the stores would have problems they didn't have. It
// returns the hash of the file written.
func (s Service) edit(arg, hash string, f func(root *parse.Node) (*parse.Node, error)) (string, error) {
	editMu.Lock()
	defer editMu.Unlock()
	path, err := s.resolve(arg)
	if err != nil {
		return "", err
	}
	if strings.HasPrefix(path, Embed) {
		return "", fmt.Errorf("%s is a store memo ships, which no edit changes: memo dump %s writes a copy to name in the config instead", path, path)
	}
	real, err := filepath.EvalSymlinks(path)
	if err != nil {
		return "", fmt.Errorf("Can't read %s: %s", path, cause(err))
	}
	info, err := os.Stat(real)
	if err != nil {
		return "", fmt.Errorf("Can't read %s: %s", path, cause(err))
	}
	if !info.Mode().IsRegular() {
		return "", fmt.Errorf("%s isn't a regular file", path)
	}
	src, err := os.ReadFile(real)
	if err != nil {
		return "", fmt.Errorf("Can't read %s: %s", path, cause(err))
	}
	was := Hash(src)
	if hash != "" && hash != was {
		return "", ErrChanged
	}
	root, err := f(txtar.Parse(src))
	if err != nil {
		return "", err
	}
	out := []byte(root.String())
	if err := keepsLocked(src, out); err != nil {
		return "", err
	}
	if added := newProblems(s.editProblems(map[string][]byte{path: src}), s.editProblems(map[string][]byte{path: out})); len(added) > 0 {
		var b strings.Builder
		b.WriteString("The edit would add problems, so it isn't written:")
		for _, p := range added {
			b.WriteString("\n" + p.Name + ": " + p.Detail())
		}
		return "", errors.New(b.String())
	}
	if bytes.Equal(out, src) {
		return was, nil
	}
	if err := replaceFile(real, info.Mode().Perm(), was, out); err != nil {
		return "", err
	}
	return Hash(out), nil
}

// LockedEntries returns the entries no edit changes, each as its name
// and bytes, in order. A line feed that ends the file is added, as an
// insertion at the end adds it.
func LockedEntries(src []byte) []string {
	root := txtar.Parse(src)
	var out []string
	for i, e := range root.Kids {
		if name := entryName(e); Locked(name) {
			b := e.String()
			if i == len(root.Kids)-1 && !strings.HasSuffix(b, "\n") {
				b += "\n"
			}
			out = append(out, name+"\x00"+b)
		}
	}
	return out
}

// keepsLocked returns an error when out changes an entry no edit
// changes. The setters never do; this guards the code that picks the
// entries they edit.
func keepsLocked(src, out []byte) error {
	if !slices.Equal(LockedEntries(src), LockedEntries(out)) {
		return errors.New("The edit would change store/values/dynamic or store/bin/, which no edit changes")
	}
	return nil
}

// problemKey is a problem without its line and columns, which an edit
// moves, and without the store's label, which a new name changes.
func problemKey(p store.Problem) string {
	return strings.Join([]string{p.Name, p.Source, p.Where, p.Entry, p.Msg}, "\x00")
}

// newProblems returns the problems of after that before doesn't have,
// counting each problem as often as it appears.
func newProblems(before, after []store.Problem) []store.Problem {
	had := map[string]int{}
	for _, p := range before {
		had[problemKey(p)]++
	}
	var out []store.Problem
	for _, p := range after {
		if k := problemKey(p); had[k] > 0 {
			had[k]--
		} else {
			out = append(out, p)
		}
	}
	return out
}

// replaceFile writes data to a temporary file next to path with the mode
// perm and renames it over path, unless the hash of path is no longer
// `was`. A failure leaves path as it was.
func replaceFile(path string, perm fs.FileMode, was string, data []byte) (err error) {
	tmp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".*")
	if err != nil {
		return fmt.Errorf("Can't write next to %s: %s", path, cause(err))
	}
	defer func() {
		if err != nil {
			_ = os.Remove(tmp.Name())
		}
	}()
	_, err = tmp.Write(data)
	if err == nil {
		err = tmp.Chmod(perm)
	}
	if err == nil {
		err = tmp.Sync()
	}
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return fmt.Errorf("Can't write next to %s: %s", path, cause(err))
	}
	beforeRename(path)
	cur, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("Can't read %s: %s", path, cause(err))
	}
	if Hash(cur) != was {
		return ErrChanged
	}
	if err = rename(tmp.Name(), path); err != nil {
		return fmt.Errorf("Can't replace %s: %s", path, cause(err))
	}
	return nil
}

// trimBlank drops the leading and trailing blank lines of text, as a
// free-form section reads it (txtar.md, Free-form).
func trimBlank(text string) string {
	lines := strings.Split(text, "\n")
	blank := func(l string) bool { return strings.Trim(l, " \t") == "" }
	for len(lines) > 0 && blank(lines[0]) {
		lines = lines[1:]
	}
	for len(lines) > 0 && blank(lines[len(lines)-1]) {
		lines = lines[:len(lines)-1]
	}
	return strings.Join(lines, "\n")
}

// setSection sets the pairs or docs of the entry name in use, inserting
// the entry before the entry at index before(root) (len(root.Kids) for
// the end) when there is none. No items removes every entry of the name.
func setSection(root *parse.Node, name string, ps []txtar.Pair, ds []txtar.Doc, before func(*parse.Node) int) (*parse.Node, error) {
	if Locked(name) {
		return nil, errors.New(name + " is changed by no edit")
	}
	var err error
	if len(ps)+len(ds) == 0 {
		for i := lastEntry(root, name); i >= 0; i = lastEntry(root, name) {
			if root, err = txtar.RemoveEntry(root, root.Kids[i]); err != nil {
				return nil, err
			}
		}
		return root, nil
	}
	i := lastEntry(root, name)
	if i < 0 {
		var at *parse.Node
		if b := before(root); b < len(root.Kids) {
			at = root.Kids[b]
		}
		if root, err = txtar.InsertEntry(root, at, name); err != nil {
			return nil, err
		}
		i = lastEntry(root, name)
	}
	if txtar.SectionOf(name) == txtar.DocsSection {
		return txtar.SetDocs(root, i, ds)
	}
	return txtar.SetPairs(root, i, ps)
}

// afterStore is where a new store section goes: after the last store
// entry, else before the first entry.
func afterStore(root *parse.Node) int {
	at := -1
	for i, e := range root.Kids {
		if strings.HasPrefix(entryName(e), "store/") {
			at = i
		}
	}
	if at < 0 {
		for i, e := range root.Kids {
			if e.Kind == txtar.KEntry {
				return i
			}
		}
		return len(root.Kids)
	}
	return at + 1
}

// memoEntries are the indexes in root.Kids of the entries of the memo
// slug.
func memoEntries(root *parse.Node, slug string) []int {
	var out []int
	for i, e := range root.Kids {
		if s, sec, ok := strings.Cut(entryName(e), "/"); ok && s == slug && slices.Contains(memoSections, sec) {
			out = append(out, i)
		}
	}
	return out
}

// SetStore sets the store sections e names in the store file arg names.
func (s Service) SetStore(arg, hash string, e StoreEdit) (string, error) {
	return s.edit(arg, hash, func(root *parse.Node) (*parse.Node, error) {
		var err error
		for _, sec := range StoreSections {
			var ps []txtar.Pair
			var ds []txtar.Doc
			if sec.Field == "docs" {
				if e.Docs == nil {
					continue
				}
				for _, d := range *e.Docs {
					ds = append(ds, txtar.Doc{Subject: d.Subject, Text: d.Text})
				}
			} else if its := e.pairs(sec.Field); its != nil {
				ps = pairs(*its)
			} else {
				continue
			}
			if root, err = setSection(root, sec.Entry, ps, ds, afterStore); err != nil {
				return nil, fmt.Errorf("%s: %w", sec.Field, err)
			}
		}
		return root, nil
	})
}

// WriteMemo creates or replaces the memo m.Slug in the store file arg
// names. A new memo's entries go at the end of the file, so it is last
// in memo order; an existing memo's entries stay where they are. Either
// moves to m.BeforeMemo or m.AfterMemo when one is given.
func (s Service) WriteMemo(arg, hash string, m MemoEdit) (string, error) {
	if err := CheckSlug(m.Slug); err != nil {
		return "", err
	}
	target := m.BeforeMemo + m.AfterMemo
	switch {
	case m.BeforeMemo != "" && m.AfterMemo != "":
		return "", errors.New("A memo goes before another or after another, not both")
	case target == m.Slug:
		return "", errors.New("A memo can't be placed next to itself")
	case target != "":
		if err := CheckSlug(target); err != nil {
			return "", err
		}
	}
	return s.edit(arg, hash, func(root *parse.Node) (*parse.Node, error) {
		root, err := writeMemo(root, m)
		if err != nil || target == "" {
			return root, err
		}
		return placeMemo(root, m.Slug, target, m.AfterMemo != "")
	})
}

// placeMemo moves the entries of the memo slug, in their order, right
// before or right after the instructions entry of the memo target, which
// is its place in memo order (txtar.md, Memo order); a memo without one
// has no place to be next to.
func placeMemo(root *parse.Node, slug, target string, after bool) (*parse.Node, error) {
	at := lastEntry(root, target+"/instructions")
	if at < 0 {
		return nil, fmt.Errorf("The store has no memo %s with instructions to place %s next to", target, slug)
	}
	own := memoEntries(root, slug)
	var moving []*parse.Node
	for _, i := range own {
		moving = append(moving, root.Kids[i])
	}
	var before *parse.Node
	if !after {
		before = root.Kids[at]
	} else {
		for k := at + 1; k < len(root.Kids); k++ {
			if !slices.Contains(own, k) {
				before = root.Kids[k]
				break
			}
		}
	}
	return txtar.MoveEntries(root, moving, before)
}

// writeMemo sets the instructions, pragmas and annotations of m. A memo
// without an instructions entry gets one after its last entry.
func writeMemo(root *parse.Node, m MemoEdit) (*parse.Node, error) {
	var err error
	name := m.Slug + "/instructions"
	if lastEntry(root, name) < 0 {
		var at *parse.Node
		if es := memoEntries(root, m.Slug); len(es) > 0 && es[len(es)-1]+1 < len(root.Kids) {
			at = root.Kids[es[len(es)-1]+1]
		}
		if root, err = txtar.InsertEntry(root, at, name); err != nil {
			return nil, err
		}
	}
	if root, err = txtar.SetContent(root, root.Kids[lastEntry(root, name)], trimBlank(m.Instructions)); err != nil {
		return nil, fmt.Errorf("instructions: %w", err)
	}
	first := func(root *parse.Node) int { return memoEntries(root, m.Slug)[0] }
	if root, err = setSection(root, m.Slug+"/pragmas", pairs(m.Pragmas), nil, first); err != nil {
		return nil, fmt.Errorf("pragmas: %w", err)
	}
	instr := func(root *parse.Node) int { return lastEntry(root, name) }
	if root, err = setSection(root, m.Slug+"/annotations", pairs(m.Annotations), nil, instr); err != nil {
		return nil, fmt.Errorf("annotations: %w", err)
	}
	return root, nil
}

// DeleteMemo removes every entry of the memo slug from the store file
// arg names.
func (s Service) DeleteMemo(arg, hash, slug string) (string, error) {
	if err := CheckSlug(slug); err != nil {
		return "", err
	}
	return s.edit(arg, hash, func(root *parse.Node) (*parse.Node, error) {
		es := memoEntries(root, slug)
		if len(es) == 0 {
			return nil, fmt.Errorf("The store has no memo %s", slug)
		}
		var err error
		for _, i := range slices.Backward(es) {
			if root, err = txtar.RemoveEntry(root, root.Kids[i]); err != nil {
				return nil, err
			}
		}
		return root, nil
	})
}
