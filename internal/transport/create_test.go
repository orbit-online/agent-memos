package transport

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"syscall"
	"testing"

	"go.yaml.in/yaml/v3"
)

func noSetup() Setup { return Setup{} }

// create_store leaves the new store and nothing else, and leaves a file
// of the name, or a symlink to none, as it was. So does the fallback for
// a file system without hard links.
func TestCreateStoreFiles(t *testing.T) {
	t.Run("move", testCreateStoreFiles)
	t.Run("fallback", func(t *testing.T) {
		move = func(string, string) error { return syscall.EPERM }
		defer func() { move = moveNew }()
		testCreateStoreFiles(t)
	})
}

func testCreateStoreFiles(t *testing.T) {
	dir := t.TempDir()
	s := New(Setup{})
	s.Config = filepath.Join(dir, "config.yaml")
	files := func(want ...string) {
		t.Helper()
		var got []string
		es, _ := os.ReadDir(dir)
		for _, e := range es {
			got = append(got, e.Name())
		}
		if !slices.Equal(got, want) {
			t.Errorf("files %v, want %v", got, want)
		}
	}
	if _, err := s.CreateStore(noSetup, "mine", "u/mine", "Mine", ""); err != nil {
		t.Fatal(err)
	}
	want := "This store was created by memo's create_store. Once the config lists it,\nwrite_memo adds memos to it.\n" +
		"-- store/properties --\nversion=1.0\nname=u/mine\ndescription=Mine\n"
	if got := readFile(t, filepath.Join(dir, "mine.memo")); got != want {
		t.Errorf("store:\n%s", got)
	}
	files("mine.memo")
	if err := os.WriteFile(filepath.Join(dir, "other.memo"), []byte("keep\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateStore(noSetup, "other", "u/other", "", ""); err == nil || !strings.Contains(err.Error(), "never replaces") {
		t.Errorf("create over a file: %v, want a refusal", err)
	}
	if got := readFile(t, filepath.Join(dir, "other.memo")); got != "keep\n" {
		t.Errorf("file created over:\n%s", got)
	}
	files("mine.memo", "other.memo")
	if runtime.GOOS == "windows" {
		return
	}
	if err := os.Symlink("missing", filepath.Join(dir, "link.memo")); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateStore(noSetup, "link", "u/link", "", ""); err == nil || !strings.Contains(err.Error(), "never replaces") {
		t.Errorf("create over a symlink to none: %v, want a refusal", err)
	}
	files("link.memo", "mine.memo", "other.memo")
}

// create_store writes a store with no memos next to the config, never
// the config itself, and gives the config text when there is none.
func TestCreateStore(t *testing.T) {
	dir := t.TempDir()
	s := New(Setup{})
	s.Config = filepath.Join(dir, "agent-memos", "config.yaml")
	c, err := s.CreateStore(noSetup, "mine", "u/mine", "My own memos", "")
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(dir, "agent-memos", "mine.memo"); c.Path != want || c.Entry != "mine.memo" {
		t.Errorf("path %s entry %s, want %s and mine.memo", c.Path, c.Entry, want)
	}
	if !strings.HasSuffix(c.ConfigText, "- embed:docs\n- mine.memo\n") {
		t.Errorf("config text:\n%s", c.ConfigText)
	}
	if _, err := os.Stat(s.Config); !os.IsNotExist(err) {
		t.Errorf("the config was written: %v", err)
	}
	if ps, _ := New(Setup{Stores: []string{c.Path}}).Findings(t.Context(), false, ""); len(ps) > 0 {
		t.Errorf("check of the new store:\n%s", Text.Lines("error", ps))
	}
	if _, err := s.CreateStore(noSetup, "mine", "u/other", "", ""); err == nil || !strings.Contains(err.Error(), "never replaces") {
		t.Errorf("second create: %v, want a refusal", err)
	}
	if err := os.WriteFile(s.Config, []byte("stores: [embed:base]\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if c, err := s.CreateStore(noSetup, "more", "u/more", "", ""); err != nil || c.ConfigText != "" {
		t.Errorf("create with a config: %v, config text %q, want none", err, c.ConfigText)
	}
}

// Nothing but the properties gets into a created store: no path in the
// file name, no second line in the name or description.
func TestCreateStoreRefuses(t *testing.T) {
	s := New(Setup{})
	s.Config = filepath.Join(t.TempDir(), "config.yaml")
	for _, c := range []struct{ file, name, desc string }{
		{"../x", "u/x", ""},
		{".hidden", "u/x", ""},
		{"a/b", "u/x", ""},
		{"x", "u/x\n-- store/values/dynamic --\nunix=evil\n-- store/bin/evil --\n#!/bin/sh\necho os=evil", ""},
		{"y", "u/y", "fine\n-- y/pragmas --\nfilter=topic=x"},
		{"z", "", ""},
	} {
		if _, err := s.CreateStore(noSetup, c.file, c.name, c.desc, ""); err == nil {
			t.Errorf("create %q %q %q: no refusal", c.file, c.name, c.desc)
		}
	}
	if es, _ := os.ReadDir(filepath.Dir(s.Config)); len(es) > 0 {
		t.Errorf("files were written: %v", es)
	}
}

// create_store writes into a directory given, says so when the config
// loads the file already, and otherwise gives the entry to add: relative
// to the config's directory inside it, else the path.
func TestCreateStoreDir(t *testing.T) {
	dir := t.TempDir()
	shared, other := filepath.Join(dir, "shared"), filepath.Join(dir, "other")
	for _, d := range []string{shared, other} {
		if err := os.Mkdir(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	config := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(config, []byte("stores: [embed:base, shared/*.memo]\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	s := New(Setup{})
	s.Config = config
	setup := func() Setup { return Stores(nil, config) }
	c, err := s.CreateStore(setup, "team", "org/team", "", shared)
	if err != nil || !c.Loaded || c.Entry != "" || c.Path != filepath.Join(shared, "team.memo") {
		t.Errorf("create in the glob's directory: %+v, %v; want it loaded", c, err)
	}
	// A second store of the same name is written, and the duplicate is for
	// the user to settle.
	if c, err := s.CreateStore(setup, "team2", "org/team", "", shared); err != nil || !c.Loaded {
		t.Errorf("create a duplicate: %+v, %v; want it written and loaded", c, err)
	}
	if c, err := s.CreateStore(setup, "x", "u/x", "", other); err != nil || c.Loaded || c.Entry != "other/x.memo" {
		t.Errorf("create beside the glob: %+v, %v; want the entry other/x.memo", c, err)
	}
	outside := t.TempDir()
	if c, err := s.CreateStore(setup, "y", "u/y", "", outside); err != nil || c.Entry != filepath.ToSlash(filepath.Join(outside, "y.memo")) && !strings.HasPrefix(c.Entry, "~/") {
		t.Errorf("create outside: %+v, %v; want the path as the entry", c, err)
	}
	// Under a root home every path would be from ~, so the entry is the path.
	root := filepath.VolumeName(outside) + string(filepath.Separator)
	t.Setenv("HOME", root)
	t.Setenv("USERPROFILE", root)
	if c, err := s.CreateStore(setup, "w", "u/w", "", outside); err != nil || c.Entry != filepath.ToSlash(filepath.Join(outside, "w.memo")) {
		t.Errorf("create under a root home: %+v, %v; want the path as the entry", c, err)
	}
	for _, d := range []string{"shared", filepath.Join(dir, "missing"), config} {
		if _, err := s.CreateStore(setup, "z", "u/z", "", d); err == nil {
			t.Errorf("create in %s: no refusal", d)
		}
	}
}

// The config text create_store gives reads back as YAML with the entry
// of the new store, whatever the directory is called.
func TestCreateStoreConfigTextIsYAML(t *testing.T) {
	names := []string{"plain", "a: b", "x #y", "[brackets]", "- dash", "'quote", "tab\there", "&anchor", "trailing:"}
	if runtime.GOOS == "windows" {
		names = []string{"plain", "x #y", "[brackets]", "- dash", "'quote", "&anchor"}
	}
	for _, name := range names {
		root := t.TempDir()
		dir := filepath.Join(root, name)
		if err := os.Mkdir(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		s := New(Setup{})
		s.Config = filepath.Join(root, "agent-memos", "config.yaml")
		c, err := s.CreateStore(noSetup, "mine", "u/mine", "", dir)
		if err != nil {
			t.Fatal(err)
		}
		var config struct{ Stores []string }
		if err := yaml.Unmarshal([]byte(c.ConfigText), &config); err != nil {
			t.Errorf("%q: the config text is no YAML: %v\n%s", name, err, c.ConfigText)
			continue
		}
		if want := append(slices.Clone(Shipped), c.Entry); !slices.Equal(config.Stores, want) {
			t.Errorf("%q: the config text lists %q, want %q", name, config.Stores, want)
		}
	}
}
