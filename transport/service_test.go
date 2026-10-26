package transport

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// An embedded store takes its place in store order: core, named first,
// types and injects date, so the file's filter on it covers; a name memo
// ships no store for is a read problem.
func TestEmbed(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("core's windows injector needs PowerShell")
	}
	path := filepath.Join(t.TempDir(), "a.memo")
	file := "-- store/properties --\nversion=1.0\nname=a.memo\n-- a/pragmas --\nfilter=date>=2000-01-01 topic=x\n-- a/instructions --\nSince 2000.\n"
	if err := os.WriteFile(path, []byte(file), 0o644); err != nil {
		t.Fatal(err)
	}
	want := "OK\n\nSCOPE: topic=x\nSince 2000.\n"
	if got := string(New([]string{Embed + "core", path}, nil).Get([]byte("topic=x"))); got != want {
		t.Errorf("get %q, want %q", got, want)
	}
	want = "BROKEN: read: embed:nope: memo ships no store nope\n"
	if got := string(New([]string{Embed + "nope"}, nil).Get(nil)); !strings.HasPrefix(got, want) {
		t.Errorf("get %q, want it to start with %q", got, want)
	}
}

// injectorStore is a store whose injector reports the call's transport
// and whether its _meta holds k=v.
func injectorStore(t *testing.T) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("scripts are shell scripts")
	}
	path := filepath.Join(t.TempDir(), "a.memo")
	src := "-- store/properties --\nversion=1.0\nname=a.memo\n-- store/types --\ntransport=string\nmeta=string\n" +
		"-- store/values/dynamic --\ndefault=x\n-- store/bin/x --\n#!/bin/sh\necho \"transport=$MEMO_TRANSPORT\"\n" +
		"case \"$MEMO_MCP_META\" in *'\"k\":\"v\"'*) echo meta=yes;; esac\n" +
		"-- cli/pragmas --\nfilter=transport=cli\n-- cli/instructions --\nCLI.\n" +
		"-- mcp/pragmas --\nfilter=transport=mcp\n-- mcp/instructions --\nMCP.\n" +
		"-- meta/pragmas --\nfilter=meta=yes\n-- meta/instructions --\nMeta.\n"
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestCLITransport(t *testing.T) {
	got := string(New([]string{injectorStore(t)}, nil).Get(nil))
	if !strings.Contains(got, "CLI.") || strings.Contains(got, "MCP.") || strings.Contains(got, "Meta.") {
		t.Errorf("get %q, want only the CLI memo", got)
	}
}
