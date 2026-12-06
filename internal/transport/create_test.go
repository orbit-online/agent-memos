package transport

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func noSetup() Setup { return Setup{} }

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
