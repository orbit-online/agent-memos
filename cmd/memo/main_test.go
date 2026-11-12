package main

import (
	"errors"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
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
	Unix   bool // only on unix, where store directories and home are path values
}

// build builds memo and returns the binary's path.
func build(t *testing.T) string {
	bin := filepath.Join(t.TempDir(), "memo")
	if runtime.GOOS == "windows" {
		bin += ".exe"
	}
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
			if c.Unix && runtime.GOOS == "windows" {
				t.Skip("unix only")
			}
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
			// The default config is home/.config/agent-memos/config.yaml:
			// Windows takes the home directory from USERPROFILE and the
			// config directory from AppData.
			home, config := filepath.Join(dir, "home"), filepath.Join(dir, "home", ".config")
			cmd.Env = append(os.Environ(), "HOME="+home, "USERPROFILE="+home, "XDG_CONFIG_HOME="+config, "AppData="+config)
			out, err := cmd.Output()
			code := 0
			var exit *exec.ExitError
			if errors.As(err, &exit) {
				code = exit.ExitCode()
			} else if err != nil {
				t.Fatal(err)
			}
			out = []byte(strings.ReplaceAll(string(out), dir+string(filepath.Separator), ""))
			if runtime.GOOS == "windows" {
				out = unixOutput(out, c.Files)
			}
			if string(out) != c.Stdout || code != c.Exit {
				t.Errorf("exit %d, stdout:\n%s\nwant exit %d, stdout:\n%s", code, out, c.Exit, c.Stdout)
			}
		})
	}
}

// unixOutput is Windows output as on unix: its text for a missing file,
// and / between the directories of the case's files.
func unixOutput(out []byte, files map[string]string) []byte {
	pairs := []string{"The system cannot find the file specified.", "no such file or directory"}
	for name := range files {
		if dir := path.Dir(name); dir != "." {
			pairs = append(pairs, filepath.FromSlash(dir)+`\`, dir+"/")
		}
	}
	return []byte(strings.NewReplacer(pairs...).Replace(string(out)))
}

// dump prints every store memo ships byte for byte.
func TestDump(t *testing.T) {
	bin := build(t)
	for _, name := range []string{"core", "agent", "facets", "interface", "memos", "conventions", "docs"} {
		out, err := exec.Command(bin, "dump", "embed:"+name).Output()
		want, ok := agentmemos.Store(name)
		if err != nil || !ok || string(out) != string(want) {
			t.Errorf("dump embed:%s: %v, %d bytes, want %d", name, err, len(out), len(want))
		}
	}
}
