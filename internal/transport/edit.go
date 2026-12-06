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
	"github.com/orbit-online/agent-memos/internal/store"
	"github.com/orbit-online/agent-memos/internal/txtar"
)

var StoreSections = []struct{ Field, Entry string }{
	{"properties", "store/properties"}, {"imports", "store/imports"}, {"types", "store/types"},
	{"docs", "store/docs"}, {"static", "store/values/static"},
}

func Locked(name string) bool {
	return name == "store/values/dynamic" || strings.HasPrefix(name, "store/bin/")
}

var memoSections = []string{"pragmas", "annotations", "instructions"}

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

type DocItem struct {
	Subject string `json:"subject" jsonschema:"an attribute name, or an attribute with its value in filter notation: topic, or topic=release\\ notes"`
	Text    string `json:"text,omitempty" jsonschema:"the documentation"`
}

type MemoEdit struct {
	Slug                  string
	Pragmas               []Item
	Annotations           []Item
	Instructions          string
	BeforeMemo, AfterMemo string
}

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

var ErrChanged = errors.New("The store file changed since it was read; show it again and redo the edit")

func Hash(src []byte) string {
	h := sha256.Sum256(src)
	return hex.EncodeToString(h[:])
}

func storeText(path string) ([]byte, error) {
	if name, ok := strings.CutPrefix(path, Embed); ok {
		return agentmemos.Store(name)
	}
	return os.ReadFile(path)
}

func (s Service) storePath(arg string) (string, error) {
	if slices.Contains(s.Stores, arg) {
		return arg, nil
	}
	var paths []string
	for _, p := range s.Stores {
		src, err := storeText(p)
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

// The entry in use (txtar.md, Entry names 2).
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

func (s Service) Show(arg, slug string) (Shown, error) {
	path, err := s.storePath(arg)
	if err != nil {
		return Shown{}, err
	}
	src, err := storeText(path)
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
	for _, p := range s.withAll().Analyze(nil).Problems {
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

// In memo order (txtar.md, Memo order).
func memoSlugs(f txtar.File) []string {
	last := map[string]int{}
	for i, e := range f.Entries {
		last[e.Name] = i
	}
	var out, rest []string
	for i, e := range f.Entries {
		slug, sec, ok := strings.Cut(e.Name, "/")
		if !ok || last[e.Name] != i || !slices.Contains(memoSections, sec) || CheckSlug(slug) != nil || slices.Contains(rest, slug) {
			continue
		}
		if sec == "instructions" {
			out = append(out, slug)
		} else if _, has := last[slug+"/instructions"]; !has {
			rest = append(rest, slug)
		}
	}
	return append(out, rest...)
}

// editMu serialises edits, so two edits of a file in one process don't
// both read it before either writes it; lockStore does so across
// processes.
var editMu sync.Mutex

// Test hooks: rename replaces the store file, beforeRename runs just
// before it.
var (
	rename       = os.Rename
	beforeRename = func(string) {}
)

func (s Service) edit(arg, hash string, f func(root *parse.Node) (*parse.Node, error)) (string, error) {
	editMu.Lock()
	defer editMu.Unlock()
	path, err := s.storePath(arg)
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
	// Checked before the lock opens the file, and again once it is held.
	info, err := os.Stat(real)
	if err != nil {
		return "", fmt.Errorf("Can't read %s: %s", path, cause(err))
	}
	if !info.Mode().IsRegular() {
		return "", fmt.Errorf("%s isn't a regular file", path)
	}
	lock, err := lockStore(path, real)
	if err != nil {
		return "", err
	}
	defer lock.unlock()
	info, src, err := lock.read()
	if err != nil {
		return "", fmt.Errorf("Can't read %s: %s", path, cause(err))
	}
	if !info.Mode().IsRegular() {
		return "", fmt.Errorf("%s isn't a regular file", path)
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
	if err := replaceFile(real, info, was, out); err != nil {
		return "", err
	}
	return Hash(out), nil
}

// A last entry gets the line feed an insertion after it adds, so the
// insertion compares as no change.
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

// The setters never change a locked entry; this guards the code that
// picks the entries they edit.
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

// info is the file as read, whose permissions the new file gets.
func replaceFile(path string, info fs.FileInfo, was string, data []byte) (err error) {
	// The rename needs only a writable directory, so it would replace a
	// file the user made read-only.
	f, err := os.OpenFile(path, os.O_WRONLY, 0)
	if errors.Is(err, fs.ErrPermission) {
		return fmt.Errorf("Can't write %s: the file is read-only", path)
	} else if err != nil {
		return fmt.Errorf("Can't write %s: %s", path, cause(err))
	}
	f.Close()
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
		err = tmp.Chmod(info.Mode().Perm())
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
	// A copy with the same bytes renamed over the file would let another
	// edit lock the copy while this one goes on.
	now, err := os.Stat(path)
	if err != nil {
		return fmt.Errorf("Can't read %s: %s", path, cause(err))
	}
	if Hash(cur) != was || !os.SameFile(info, now) {
		return ErrChanged
	}
	if err = rename(tmp.Name(), path); err != nil {
		return fmt.Errorf("Can't replace %s: %s", path, cause(err))
	}
	return nil
}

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

func memoEntries(root *parse.Node, slug string) []int {
	var out []int
	for i, e := range root.Kids {
		if s, sec, ok := strings.Cut(entryName(e), "/"); ok && s == slug && slices.Contains(memoSections, sec) {
			out = append(out, i)
		}
	}
	return out
}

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

// txtar.md, Memo order.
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
	if root, err = txtar.SetContent(root, root.Kids[lastEntry(root, name)], store.TrimBlank(m.Instructions)); err != nil {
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
