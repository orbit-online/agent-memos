package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"

	agentmemos "github.com/orbit-online/agent-memos"
)

type cliCase struct {
	Name   string
	Files  map[string]string
	Args   []string
	Stdout string
	Exit   int
}

// build builds memo and returns the binary's path.
func build(t *testing.T) string {
	bin := filepath.Join(t.TempDir(), "memo")
	if out, err := exec.Command("go", "build", "-trimpath", "-o", bin, ".").CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}
	return bin
}

func TestCLI(t *testing.T) {
	bin := build(t)
	src, err := os.ReadFile("../../conformance/cli.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var cases []cliCase
	if err := yaml.Unmarshal(src, &cases); err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		t.Run(c.Name, func(t *testing.T) {
			dir := t.TempDir()
			for name, content := range c.Files {
				p := filepath.Join(dir, name)
				if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			cmd := exec.Command(bin, c.Args...)
			cmd.Dir = dir
			// The default config is home/.config/agent-memos/config.yaml.
			cmd.Env = append(os.Environ(), "HOME="+filepath.Join(dir, "home"), "XDG_CONFIG_HOME="+filepath.Join(dir, "home/.config"))
			out, err := cmd.Output()
			code := 0
			var exit *exec.ExitError
			if errors.As(err, &exit) {
				code = exit.ExitCode()
			} else if err != nil {
				t.Fatal(err)
			}
			out = []byte(strings.ReplaceAll(string(out), dir+string(filepath.Separator), ""))
			if string(out) != c.Stdout || code != c.Exit {
				t.Errorf("exit %d, stdout:\n%s\nwant exit %d, stdout:\n%s", code, out, c.Exit, c.Stdout)
			}
		})
	}
}

// dump prints every store memo ships byte for byte.
func TestDump(t *testing.T) {
	bin := build(t)
	for _, name := range []string{"core", "agent", "facets", "interface", "memos", "docs"} {
		out, err := exec.Command(bin, "dump", "embed:"+name).Output()
		want, ok := agentmemos.Store(name)
		if err != nil || !ok || string(out) != string(want) {
			t.Errorf("dump embed:%s: %v, %d bytes, want %d", name, err, len(out), len(want))
		}
	}
}
