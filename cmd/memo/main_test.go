package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strings"
	"testing"
	"time"

	agentmemos "github.com/orbit-online/agent-memos"
	"github.com/orbit-online/agent-memos/internal/fixture"
)

type cliCase struct {
	Name   string
	Files  map[string]string
	Args   []string
	Stdout string
	Exit   int
	Unix   bool
}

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
	for _, c := range fixture.Load[cliCase](t, "../../conformance/cli.yaml") {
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

func unixOutput(out []byte, files map[string]string) []byte {
	pairs := []string{"The system cannot find the file specified.", "no such file or directory"}
	for name := range files {
		if dir := path.Dir(name); dir != "." {
			pairs = append(pairs, filepath.FromSlash(dir)+`\`, dir+"/")
		}
	}
	return []byte(strings.NewReplacer(pairs...).Replace(string(out)))
}

func TestDump(t *testing.T) {
	bin := build(t)
	for _, name := range []string{"base", "agent", "session", "facets", "usage", "memos", "conventions", "docs", "setup"} {
		out, err := exec.Command(bin, "dump", "embed:"+name).Output()
		want, werr := agentmemos.Store(name)
		if err != nil || werr != nil || string(out) != string(want) {
			t.Errorf("dump embed:%s: %v, %d bytes, want %d", name, err, len(out), len(want))
		}
	}
}

func TestBuildVersion(t *testing.T) {
	bi := &debug.BuildInfo{Main: debug.Module{Version: "v0.3.6-0.20261201000000-92d4c75653b9"}}
	for _, c := range []struct {
		set  string
		bi   *debug.BuildInfo
		want string
	}{
		{"v9.9.9", bi, "v9.9.9"},
		{"", bi, bi.Main.Version},
		{"", &debug.BuildInfo{Main: debug.Module{Version: "(devel)"}}, "(devel)"},
		{"", nil, "(devel)"},
	} {
		if got := buildVersion(c.set, c.bi); got != c.want {
			t.Errorf("buildVersion(%q, %v) = %q, want %q", c.set, c.bi, got, c.want)
		}
	}
}

// A write to standard output that fails exits 74, also over the exit code
// of a command that found a problem.
func TestFailedWrite(t *testing.T) {
	full, err := os.OpenFile("/dev/full", os.O_WRONLY, 0)
	if err != nil {
		t.Skip("no /dev/full")
	}
	defer full.Close()
	bin := build(t)
	dir := t.TempDir()
	files := map[string]string{
		"bad.memo":    "-- store/properties --\nversion=1.0\nname=bad\n-- a/pragmas --\nfilter=topic<>x\n-- a/instructions --\nx\n",
		"static.memo": "-- store/properties --\nversion=1.0\nname=s\n-- store/types --\nteam=string\n-- store/values/static --\nteam=platform\n",
		"config.yaml": "stores:\n  - store: embed:memos\n    exclude: [writing-term-fit]\n",
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, args := range [][]string{
		{"dump", "embed:base"},
		{"get", "--store=embed:base", "--", "a=b"},
		{"list", "--store=embed:base"},
		{"check", "--store=bad.memo"},
		{"lint", "--store=bad.memo"},
		{"show", "injected", "--store=static.memo"},
		{"show", "excluded", "--config=config.yaml"},
		{"--version"},
		{"--help"},
	} {
		cmd := exec.Command(bin, args...)
		cmd.Dir = dir
		cmd.Stdout = full
		var stderr strings.Builder
		cmd.Stderr = &stderr
		err := cmd.Run()
		var exit *exec.ExitError
		if !errors.As(err, &exit) || exit.ExitCode() != 74 || !strings.Contains(stderr.String(), "write /dev/stdout: no space left on device\n") {
			t.Errorf("%s: %v, stderr %q", strings.Join(args, " "), err, stderr.String())
		}
	}
}

// memo lsp exits 0 after shutdown and exit, otherwise 1 (LSP 3.17), with
// the input error that ended it if there was one.
func TestLSPExit(t *testing.T) {
	bin := build(t)
	frame := func(body string) string { return fmt.Sprintf("Content-Length: %d\r\n\r\n%s", len(body), body) }
	shutdown, exit := frame(`{"jsonrpc":"2.0","id":1,"method":"shutdown"}`), frame(`{"jsonrpc":"2.0","method":"exit"}`)
	for _, c := range []struct {
		name, in, stderr string
		code             int
	}{
		{"exit without shutdown", exit, "Exit without shutdown\n", 1},
		{"end of input", "", "Input ended without shutdown\n", 1},
		{"garbage", "garbage\n", "jsonrpc2: invalid message header\n", 1},
		{"shutdown then exit", shutdown, "", 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, bin, "lsp", "--store=embed:base")
			in, _ := cmd.StdinPipe()
			out, _ := cmd.StdoutPipe()
			var stderr strings.Builder
			cmd.Stderr = &stderr
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			io.WriteString(in, c.in)
			if c.in == shutdown {
				// A client sends exit after the response to shutdown.
				out.Read(make([]byte, 1))
				io.WriteString(in, exit)
			}
			in.Close()
			io.Copy(io.Discard, out)
			cmd.Wait()
			if code := cmd.ProcessState.ExitCode(); code != c.code || stderr.String() != c.stderr {
				t.Errorf("exit %d, stderr %q; want %d, %q", code, stderr.String(), c.code, c.stderr)
			}
		})
	}
}
