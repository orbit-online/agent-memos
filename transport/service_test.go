package transport

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// An embedded store comes before the files: the file's type and
// instructions win, and the embedded store's static value is injected
// (who=me, which the scope leaves out as injected).
func TestEmbedded(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a.memo")
	file := "-- store/properties --\nversion=1.0\nname=a.memo\n-- store/types --\nlevel=number\n-- a/pragmas --\nfilter=level>=2 who=me\n-- a/instructions --\nFrom the file.\n"
	if err := os.WriteFile(path, []byte(file), 0o644); err != nil {
		t.Fatal(err)
	}
	embedded := "-- store/properties --\nversion=1.0\nname=core\n-- store/types --\nlevel=string\nwho=string\n-- store/values/static --\nwho=me\n"
	svc := New([]string{path}, nil)
	svc.Embedded = []Embedded{{Source: "embedded:core", Src: []byte(embedded)}}
	want := "BROKEN: retyped: a.memo level:5: level is number, but string in core\n\nSCOPE: level>=2\nFrom the file.\n"
	if got := string(svc.Get([]byte("level=10"))); got != want {
		t.Errorf("get %q, want %q", got, want)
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
