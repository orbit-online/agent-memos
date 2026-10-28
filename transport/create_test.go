package transport

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// create_store writes a store with no memos next to the config, never
// the config itself, and gives the config text when there is none.
func TestCreateStore(t *testing.T) {
	dir := t.TempDir()
	s := New(nil, nil)
	s.Config = filepath.Join(dir, "agent-memos", "config.yaml")
	c, err := s.CreateStore("mine", "u/mine", "My own memos")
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
	if out, ok := New([]string{c.Path}, nil).Check(Text); !ok {
		t.Errorf("check of the new store:\n%s", out)
	}
	if _, err := s.CreateStore("mine", "u/other", ""); err == nil || !strings.Contains(err.Error(), "never replaces") {
		t.Errorf("second create: %v, want a refusal", err)
	}
	if err := os.WriteFile(s.Config, []byte("stores: [embed:core]\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if c, err := s.CreateStore("more", "u/more", ""); err != nil || c.ConfigText != "" {
		t.Errorf("create with a config: %v, config text %q, want none", err, c.ConfigText)
	}
}

// Nothing but the properties gets into a created store: no path in the
// file name, no second line in the name or description.
func TestCreateStoreRefuses(t *testing.T) {
	s := New(nil, nil)
	s.Config = filepath.Join(t.TempDir(), "config.yaml")
	for _, c := range []struct{ file, name, desc string }{
		{"../x", "u/x", ""},
		{".hidden", "u/x", ""},
		{"a/b", "u/x", ""},
		{"x", "u/x\n-- store/values/dynamic --\nunix=evil\n-- store/bin/evil --\n#!/bin/sh\necho os=evil", ""},
		{"y", "u/y", "fine\n-- y/pragmas --\nfilter=topic=x"},
		{"z", "", ""},
	} {
		if _, err := s.CreateStore(c.file, c.name, c.desc); err == nil {
			t.Errorf("create %q %q %q: no refusal", c.file, c.name, c.desc)
		}
	}
	if es, _ := os.ReadDir(filepath.Dir(s.Config)); len(es) > 0 {
		t.Errorf("files were written: %v", es)
	}
}
