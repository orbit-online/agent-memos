package transport

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const editStore = "# A comment.\n-- store/properties --\nversion=1.0\nname=a.memo\n" +
	"-- store/types --\n# typed\ntopic=string\n" +
	"-- store/values/dynamic --\ndefault=x\n-- store/bin/x --\n#!/bin/sh\necho topic=go\n" +
	"-- go/pragmas --\n# Go work.\nfilter=topic=go\n\nafter=other\n-- go/instructions --\nWrap errors.\n" +
	"-- other/instructions --\nOther.\n"

func writeStore(t *testing.T, src string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "a.memo")
	if err := os.WriteFile(path, []byte(src), 0o640); err != nil {
		t.Fatal(err)
	}
	return path
}

// The edit tools check an edit to a memo the config excludes like any
// other: show reports its problems and an edit that breaks it is refused.
func TestEditExcludedMemo(t *testing.T) {
	path := writeStore(t, "-- store/properties --\nversion=1.0\nname=a.memo\n-- gone/pragmas --\nfilter=topic<>x\n-- gone/instructions --\nGone.\n")
	config := filepath.Join(filepath.Dir(path), "config.yaml")
	if err := os.WriteFile(config, []byte("stores:\n- store: a.memo\n  exclude: [gone]\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cs := mcpSession(t, New(Stores(nil, config)))
	if out, isErr := call(t, cs, "show", map[string]any{"store": path}); isErr || !strings.Contains(out, "gone/pragmas") {
		t.Errorf("show: %v %s, want the problem of gone", isErr, out)
	}
	args := map[string]any{"store": path, "memo": "gone", "pragmas": []any{map[string]any{"key": "filter", "value": "topic=x area<>y"}}, "instructions": "Gone."}
	if out, isErr := call(t, cs, "write_memo", args); !isErr || !strings.Contains(out, "would add problems") {
		t.Errorf("write_memo: %v %s, want it refused", isErr, out)
	}
	args["pragmas"] = []any{map[string]any{"key": "filter", "value": "topic=x"}}
	if out, isErr := call(t, cs, "write_memo", args); isErr || !strings.Contains(out, "undocumented") {
		t.Errorf("write_memo: %v %s, want it written with the lint finding it adds", isErr, out)
	}
}

func readFile(t interface {
	Helper()
	Fatal(...any)
}, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func mcpSession(t *testing.T, svc Service) *mcp.ClientSession {
	t.Helper()
	return mcpSetupSession(t, svc, func() Setup { return svc.Setup })
}

func mcpSetupSession(t *testing.T, svc Service, setup func() Setup) *mcp.ClientSession {
	t.Helper()
	ctx := context.Background()
	st, ct := mcp.NewInMemoryTransports()
	if _, err := NewMCP(svc, setup).Connect(ctx, st, nil); err != nil {
		t.Fatal(err)
	}
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test"}, nil).Connect(ctx, ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cs.Close() })
	return cs
}

// call calls a tool and returns its text and whether it is a tool error.
func call(t *testing.T, cs *mcp.ClientSession, tool string, args map[string]any) (string, bool) {
	t.Helper()
	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: tool, Arguments: args})
	if err != nil {
		t.Fatal(err)
	}
	return res.Content[0].(*mcp.TextContent).Text, res.IsError
}

// Memos without an instructions entry follow the others, by their first
// entry in use, as in the store.
func TestShowListsMemosWithoutInstructionsInFileOrder(t *testing.T) {
	path := writeStore(t, "-- store/properties --\nversion=1.0\nname=a.memo\n"+
		"-- a/pragmas --\n-- z/annotations --\n-- m/instructions --\nM.\n-- a/pragmas --\n-- z/pragmas --\n")
	sh, err := New(Setup{Stores: []string{path}}).Show(path, "")
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(sh.Memos, " "); got != "m z a" {
		t.Errorf("memos %s, want m z a", got)
	}
}

func TestMCPEdit(t *testing.T) {
	path := writeStore(t, editStore)
	cs := mcpSession(t, New(Setup{Stores: []string{path, Embed + "base"}}))
	out, isErr := call(t, cs, "show", map[string]any{"store": "a.memo"})
	if isErr {
		t.Fatal(out)
	}
	var sh Shown
	if err := json.Unmarshal([]byte(out), &sh); err != nil {
		t.Fatal(err)
	}
	if sh.Store != path || sh.Hash != Hash([]byte(editStore)) || strings.Join(sh.Memos, " ") != "go other" ||
		strings.Join(sh.Locked, " ") != "store/values/dynamic store/bin/x" || len(sh.Types) != 1 || sh.Types[0] != (Item{"topic", "string"}) {
		t.Fatalf("show: %s", out)
	}
	out, isErr = call(t, cs, "show", map[string]any{"store": path, "memo": "go"})
	if isErr || !strings.Contains(out, `"pragmas":[{"key":"filter","value":"topic=go"},{"key":"after","value":"other"}]`) || !strings.Contains(out, `"instructions":"Wrap errors."`) {
		t.Fatalf("show go: %s", out)
	}

	// A memo replaced keeps its comment and blank line and the lines
	// that stay; a new one goes last.
	if out, isErr = call(t, cs, "write_memo", map[string]any{"store": path, "memo": "go", "hash": sh.Hash,
		"pragmas":      []map[string]any{{"key": "filter", "value": "topic=go"}, {"key": "before", "value": "other"}},
		"annotations":  []map[string]any{{"key": "rationale", "value": "Two\nlines."}, {"key": "provenance", "value": "A review."}},
		"instructions": "Wrap errors.\n-- store/values/dynamic --\nlinux=sh\n"}); isErr {
		t.Fatal(out)
	}
	if out, isErr = call(t, cs, "write_memo", map[string]any{"store": path, "memo": "new", "instructions": "New."}); isErr {
		t.Fatal(out)
	}
	if out, isErr = call(t, cs, "set_store", map[string]any{"store": path,
		"docs": []map[string]any{{"subject": "topic", "text": "What it's about"}, {"subject": "topic=release\\ notes"}}}); isErr {
		t.Fatal(out)
	}
	if out, isErr = call(t, cs, "delete_memo", map[string]any{"store": path, "memo": "other"}); isErr {
		t.Fatal(out)
	}
	want := "# A comment.\n-- store/properties --\nversion=1.0\nname=a.memo\n" +
		"-- store/types --\n# typed\ntopic=string\n" +
		"-- store/values/dynamic --\ndefault=x\n-- store/bin/x --\n#!/bin/sh\necho topic=go\n" +
		"-- store/docs --\ntopic # What it's about\ntopic=release\\ notes\n" +
		"-- go/pragmas --\n# Go work.\nfilter=topic=go\n\nbefore=other\n" +
		"-- go/annotations --\nrationale=<<EOF\nTwo\nlines.\nEOF\nprovenance=A review.\n" +
		"-- go/instructions --\nWrap errors.\n\\-- store/values/dynamic --\nlinux=sh\n" +
		"-- new/instructions --\nNew.\n"
	if got := readFile(t, path); got != want {
		t.Errorf("file:\n%s\nwant:\n%s", got, want)
	}
	// Windows has no permission bits to keep.
	if fi, err := os.Stat(path); runtime.GOOS != "windows" && (err != nil || fi.Mode().Perm() != 0o640) {
		t.Errorf("mode %v %v, want 0640", fi.Mode(), err)
	}
	out, isErr = call(t, cs, "show", map[string]any{"store": Embed + "base"})
	if isErr || !strings.Contains(out, `"embedded":true`) || !strings.Contains(out, `"name":"memo/base"`) {
		t.Errorf("show embed:base: %s", out)
	}
	var w written
	out, _ = call(t, cs, "set_store", map[string]any{"store": path, "types": []map[string]any{{"key": "topic", "value": "string"}}})
	if err := json.Unmarshal([]byte(out), &w); err != nil || w.Hash != Hash([]byte(want)) {
		t.Errorf("an edit that changes nothing: %s, want the hash %s", out, Hash([]byte(want)))
	}
}

// Edits that are refused leave the file as it was.
func TestMCPEditRefused(t *testing.T) {
	path := writeStore(t, editStore)
	other := writeStore(t, editStore)
	cs := mcpSession(t, New(Setup{Stores: []string{path, Embed + "base"}}))
	for _, c := range []struct {
		why  string
		tool string
		args map[string]any
		want string
	}{
		{"embedded", "write_memo", map[string]any{"store": Embed + "base", "memo": "x", "instructions": "x"}, "memo ships"},
		{"embedded by name", "delete_memo", map[string]any{"store": "memo/base", "memo": "x"}, "memo ships"},
		{"unloaded path", "write_memo", map[string]any{"store": other, "memo": "x", "instructions": "x"}, "No store of the call"},
		{"unknown field dynamic", "set_store", map[string]any{"store": path, "dynamic": []map[string]any{{"key": "linux", "value": "sh"}}}, "dynamic"},
		{"store slug", "write_memo", map[string]any{"store": path, "memo": "store", "instructions": "x"}, "store's own sections"},
		{"slug with /", "write_memo", map[string]any{"store": path, "memo": "store/bin", "instructions": "x"}, "isn't a slug"},
		{"reserved slug", "write_memo", map[string]any{"store": path, "memo": "@x", "instructions": "x"}, "reserved"},
		{"new problem", "write_memo", map[string]any{"store": path, "memo": "go", "instructions": "x", "pragmas": []map[string]any{{"key": "filter", "value": "topic==go"}}}, "pragmas:"},
		{"unknown key", "set_store", map[string]any{"store": path, "properties": []map[string]any{{"key": "version", "value": "1.0"}, {"key": "name", "value": "a.memo"}, {"key": "store/values/dynamic", "value": "x"}}}, "unknown key"},
		{"no properties", "set_store", map[string]any{"store": path, "properties": []map[string]any{}}, "version"},
		{"multi-line value", "write_memo", map[string]any{"store": path, "memo": "go", "instructions": "x", "pragmas": []map[string]any{{"key": "after", "value": "a\nfilter=x=y"}}}, "can't span lines"},
		{"key with =", "set_store", map[string]any{"store": path, "static": []map[string]any{{"key": "a=b", "value": "x"}}}, "A key"},
		{"key with line feed", "set_store", map[string]any{"store": path, "static": []map[string]any{{"key": "a\n-- x/instructions --\nb", "value": "x"}}}, "A key"},
		{"docs subject with space", "set_store", map[string]any{"store": path, "docs": []map[string]any{{"subject": "a b"}}}, "subject"},
		{"docs text with line feed", "set_store", map[string]any{"store": path, "docs": []map[string]any{{"subject": "topic", "text": "a\n-- x --"}}}, "line end"},
		{"no such memo", "delete_memo", map[string]any{"store": path, "memo": "nope"}, "no memo"},
		{"stale hash", "delete_memo", map[string]any{"store": path, "memo": "go", "hash": Hash([]byte("x"))}, "changed since"},
	} {
		out, isErr := call(t, cs, c.tool, c.args)
		if !isErr || !strings.Contains(out, c.want) {
			t.Errorf("%s: %q (error %v), want an error with %q", c.why, out, isErr, c.want)
		}
		if got := readFile(t, path); got != editStore {
			t.Fatalf("%s changed the file:\n%s", c.why, got)
		}
	}
}

func TestKeepsLocked(t *testing.T) {
	want := []string{
		"store/values/dynamic\x00-- store/values/dynamic --\ndefault=x\n",
		"store/bin/x\x00-- store/bin/x --\n#!/bin/sh\necho topic=go\n",
	}
	if got := LockedEntries([]byte(editStore)); !slices.Equal(got, want) {
		t.Errorf("locked entries %q, want %q", got, want)
	}
	bin := "-- store/bin/x --\n#!/bin/sh\necho topic=go\n"
	dynamic := "-- store/values/dynamic --\ndefault=x\n"
	for _, c := range []struct {
		why     string
		src     string
		out     string
		refused bool
	}{
		{"other entries changed", editStore, strings.Replace(editStore, "Other.", "Changed.", 1) + "-- n/instructions --\nN.\n", false},
		{"entry added after a last program without a line feed", "-- store/bin/x --\necho", "-- store/bin/x --\necho\n-- n/instructions --\nN.\n", false},
		{"program body changed", editStore, strings.Replace(editStore, "echo topic=go", "echo topic=rm", 1), true},
		{"program added", editStore, strings.Replace(editStore, bin, bin+"-- store/bin/y --\necho\n", 1), true},
		{"program removed", editStore, strings.Replace(editStore, bin, "", 1), true},
		{"dynamic changed", editStore, strings.Replace(editStore, "default=x", "default=y", 1), true},
		{"locked entries reordered", editStore, strings.Replace(editStore, dynamic+bin, bin+dynamic, 1), true},
	} {
		err := keepsLocked([]byte(c.src), []byte(c.out))
		if c.refused != (err != nil) || err != nil && !strings.Contains(err.Error(), "store/values/dynamic or store/bin/") {
			t.Errorf("%s: %v, want refused %v", c.why, err, c.refused)
		}
	}
}

// A store file that is read-only is refused even in a writable directory,
// also through a symlink to it.
func TestEditReadOnly(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root writes a read-only file")
	}
	path := writeStore(t, editStore)
	if err := os.Chmod(path, 0o444); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(path, 0o644) })
	real, err := filepath.EvalSymlinks(path)
	if err != nil {
		t.Fatal(err)
	}
	stores := []string{path}
	if runtime.GOOS != "windows" {
		link := filepath.Join(t.TempDir(), "link.memo")
		if err := os.Symlink(path, link); err != nil {
			t.Fatal(err)
		}
		stores = append(stores, link)
	}
	for _, s := range stores {
		cs := mcpSession(t, New(Setup{Stores: []string{s}}))
		out, isErr := call(t, cs, "write_memo", map[string]any{"store": s, "memo": "n", "instructions": "N."})
		if !isErr || !strings.Contains(out, "Can't write "+real+": the file is read-only") {
			t.Errorf("%s: %q (error %v), want a refusal", s, out, isErr)
		}
		if fi, err := os.Stat(path); readFile(t, path) != editStore || err != nil || fi.Mode().Perm() != 0o444 {
			t.Fatalf("%s: the file changed: %v %v\n%s", s, fi.Mode(), err, readFile(t, path))
		}
	}
}

// A file that changes between reading it and replacing it is left as
// it changed, and so is one whose replacing fails; no temporary file
// stays behind.
func TestEditAtomic(t *testing.T) {
	path := writeStore(t, editStore)
	svc := New(Setup{Stores: []string{path}})
	changed := editStore + "-- z/instructions --\nZ.\n"
	beforeRename = func(p string) {
		if err := os.WriteFile(p, []byte(changed), 0o640); err != nil {
			t.Fatal(err)
		}
	}
	_, err := svc.WriteMemo(path, "", MemoEdit{Slug: "n", Instructions: "N."})
	beforeRename = func(string) {}
	if !errors.Is(err, ErrChanged) || readFile(t, path) != changed {
		t.Errorf("concurrent change: %v, file:\n%s", err, readFile(t, path))
	}
	rename = func(string, string) error { return errors.New("no") }
	_, err = svc.WriteMemo(path, "", MemoEdit{Slug: "n", Instructions: "N."})
	rename = os.Rename
	if err == nil || readFile(t, path) != changed {
		t.Errorf("failed rename: %v, file:\n%s", err, readFile(t, path))
	}
	if es, _ := os.ReadDir(filepath.Dir(path)); len(es) != 1 {
		t.Errorf("files left: %v", es)
	}
	if runtime.GOOS != "windows" {
		// A symlinked store is written where the link points.
		link := filepath.Join(t.TempDir(), "link.memo")
		if err := os.Symlink(path, link); err != nil {
			t.Fatal(err)
		}
		if _, err := New(Setup{Stores: []string{link}}).WriteMemo(link, "", MemoEdit{Slug: "n", Instructions: "N."}); err != nil {
			t.Fatal(err)
		}
		if fi, _ := os.Lstat(link); fi.Mode()&os.ModeSymlink == 0 || !strings.HasSuffix(readFile(t, path), "-- n/instructions --\nN.\n") {
			t.Errorf("symlink replaced, or its target not written:\n%s", readFile(t, path))
		}
	}
}

// Memo order is the order of the instructions entries: a new memo goes
// last or next to the memo named, a replaced one keeps its place and
// its entries theirs, and a position moves an existing one.
func TestWriteMemoPosition(t *testing.T) {
	const src = "-- store/properties --\nversion=1.0\nname=a.memo\n" +
		"-- a/instructions --\nA.\n-- b/pragmas --\nfilter=topic=b\n-- b/instructions --\nB.\n" +
		"-- p/pragmas --\nfilter=topic=p\n-- c/instructions --\nC.\n-- a/pragmas --\nfilter=topic=a"
	for _, c := range []struct {
		why           string
		m             MemoEdit
		order, errHas string
	}{
		{"new, no position", MemoEdit{Slug: "n", Instructions: "N."}, "a b c n p", ""},
		{"new before the first", MemoEdit{Slug: "n", Instructions: "N.", BeforeMemo: "a"}, "n a b c p", ""},
		{"new before one", MemoEdit{Slug: "n", Instructions: "N.", BeforeMemo: "b"}, "a n b c p", ""},
		{"new after one", MemoEdit{Slug: "n", Instructions: "N.", AfterMemo: "b"}, "a b n c p", ""},
		{"new after the last", MemoEdit{Slug: "n", Instructions: "N.", AfterMemo: "c"}, "a b c n p", ""},
		{"replaced in place", MemoEdit{Slug: "b", Instructions: "B2.", Pragmas: []Item{{"filter", "topic=b"}}}, "a b c p", ""},
		{"moved before", MemoEdit{Slug: "c", Instructions: "C.", BeforeMemo: "a"}, "c a b p", ""},
		{"moved after", MemoEdit{Slug: "a", Instructions: "A.", AfterMemo: "c"}, "b c a p", ""},
		{"moved with its pragmas", MemoEdit{Slug: "b", Instructions: "B.", Pragmas: []Item{{"filter", "topic=b"}}, AfterMemo: "c"}, "a c b p", ""},
		{"after one whose pragmas come later", MemoEdit{Slug: "n", Instructions: "N.", AfterMemo: "a"}, "a n b c p", ""},
		{"before one whose pragmas come later", MemoEdit{Slug: "n", Instructions: "N.", BeforeMemo: "b"}, "a n b c p", ""},
		{"given instructions, a memo gets a place", MemoEdit{Slug: "p", Instructions: "P.", Pragmas: []Item{{"filter", "topic=p"}}, BeforeMemo: "a"}, "p a b c", ""},
		{"both positions", MemoEdit{Slug: "n", Instructions: "N.", BeforeMemo: "a", AfterMemo: "b"}, "", "not both"},
		{"next to itself", MemoEdit{Slug: "a", Instructions: "A.", AfterMemo: "a"}, "", "itself"},
		{"no such memo", MemoEdit{Slug: "n", Instructions: "N.", AfterMemo: "z"}, "", "no memo z"},
		{"a memo without instructions", MemoEdit{Slug: "n", Instructions: "N.", AfterMemo: "p"}, "", "no memo p with instructions"},
		{"not a slug", MemoEdit{Slug: "n", Instructions: "N.", AfterMemo: "store"}, "", "store's own sections"},
	} {
		path := writeStore(t, src)
		svc := New(Setup{Stores: []string{path}})
		_, err := svc.WriteMemo(path, "", c.m)
		if c.errHas != "" {
			if err == nil || !strings.Contains(err.Error(), c.errHas) || readFile(t, path) != src {
				t.Errorf("%s: %v, want an error with %q and the file unchanged", c.why, err, c.errHas)
			}
			continue
		}
		if err != nil {
			t.Fatalf("%s: %v", c.why, err)
		}
		sh, _ := svc.Show(path, "")
		if got := strings.Join(sh.Memos, " "); got != c.order {
			t.Errorf("%s: memos %s, want %s:\n%s", c.why, got, c.order, readFile(t, path))
		}
	}
	// Replacing a memo leaves every entry where it was.
	path := writeStore(t, src)
	if _, err := New(Setup{Stores: []string{path}}).WriteMemo(path, "", MemoEdit{Slug: "b", Instructions: "B2.", Pragmas: []Item{{"filter", "topic=b"}}}); err != nil {
		t.Fatal(err)
	}
	if got, want := readFile(t, path), strings.Replace(src, "B.", "B2.", 1); got != want {
		t.Errorf("replaced in place:\n%s\nwant\n%s", got, want)
	}
}
