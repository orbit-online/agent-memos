//go:build unix

package main

import (
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// A signal that ends memo ends the injectors it runs, and what they
// started, though they run in a process group of their own.
func TestSignalEndsInjectors(t *testing.T) {
	bin := build(t)
	dir := t.TempDir()
	cmd := exec.Command(bin, "check", "--store="+injectorStore(t, dir, 30))
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	started := injectorPids(t, cmd, dir)
	cmd.Process.Signal(os.Interrupt)
	wait(t, cmd)
	if ws := cmd.ProcessState.Sys().(syscall.WaitStatus); !ws.Signaled() || ws.Signal() != syscall.SIGINT {
		t.Errorf("memo ended with %v", cmd.ProcessState)
	}
	gone(t, started)
}

// A get that a signal interrupts answers nothing, ends the injector and
// what it started, removes its bin directory and ends by the signal. The
// re-raised SIGQUIT ends memo with the goroutine dump of Go and exit
// status 2.
func TestSignalEndsGet(t *testing.T) {
	bin := build(t)
	for _, sig := range []syscall.Signal{syscall.SIGTERM, syscall.SIGINT, syscall.SIGHUP, syscall.SIGQUIT} {
		t.Run(sig.String(), func(t *testing.T) {
			dir := t.TempDir()
			tmp := filepath.Join(dir, "tmp")
			if err := os.Mkdir(tmp, 0o755); err != nil {
				t.Fatal(err)
			}
			var out, errOut strings.Builder
			cmd := exec.Command(bin, "get", "--store="+injectorStore(t, dir, 30), "--", "a=b")
			cmd.Env = append(os.Environ(), "TMPDIR="+tmp, "XDG_RUNTIME_DIR="+tmp)
			cmd.Stdout = &out
			cmd.Stderr = &errOut
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			started := injectorPids(t, cmd, dir)
			at := time.Now()
			cmd.Process.Signal(sig)
			wait(t, cmd)
			// Well within the time limit of the injector.
			if d := time.Since(at); d > 2*time.Second {
				t.Errorf("memo ended %v after the signal", d)
			}
			ws := cmd.ProcessState.Sys().(syscall.WaitStatus)
			if sig == syscall.SIGQUIT {
				if ws.ExitStatus() != 2 || !strings.HasPrefix(errOut.String(), "SIGQUIT: quit") {
					t.Errorf("memo ended with %v, stderr %.40q", cmd.ProcessState, errOut.String())
				}
			} else if !ws.Signaled() || ws.Signal() != sig {
				t.Errorf("memo ended with %v", cmd.ProcessState)
			}
			if out.Len() > 0 {
				t.Errorf("memo answered %q", out.String())
			}
			gone(t, started)
			if left, _ := os.ReadDir(tmp); len(left) > 0 {
				t.Errorf("memo left %s behind", left[0].Name())
			}
		})
	}
}

// A signal to memo mcp ends the injectors of the calls in flight, removes
// their bin directory and ends memo by the signal.
func TestSignalEndsMCP(t *testing.T) {
	bin := build(t)
	dir := t.TempDir()
	tmp := filepath.Join(dir, "tmp")
	if err := os.Mkdir(tmp, 0o755); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(bin, "mcp", "--store="+injectorStore(t, dir, 30))
	cmd.Env = append(os.Environ(), "TMPDIR="+tmp, "XDG_RUNTIME_DIR="+tmp)
	// The input stays open, so the session and the call go on.
	in, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	io.WriteString(in, `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"t","version":"1"}}}`+"\n"+
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`+"\n"+
		`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"get","arguments":{"notification":""}}}`+"\n")
	started := injectorPids(t, cmd, dir)
	at := time.Now()
	cmd.Process.Signal(syscall.SIGTERM)
	wait(t, cmd)
	// Well within the time limit of the injector.
	if d := time.Since(at); d > 2*time.Second {
		t.Errorf("memo ended %v after the signal", d)
	}
	if ws := cmd.ProcessState.Sys().(syscall.WaitStatus); !ws.Signaled() || ws.Signal() != syscall.SIGTERM {
		t.Errorf("memo ended with %v", cmd.ProcessState)
	}
	gone(t, started)
	if left, _ := os.ReadDir(tmp); len(left) > 0 {
		t.Errorf("memo left %s behind", left[0].Name())
	}
}

// A memo started with SIGHUP ignored, as by nohup, keeps ignoring it.
func TestSignalIgnoredHangup(t *testing.T) {
	bin := build(t)
	dir := t.TempDir()
	var out strings.Builder
	cmd := exec.Command("sh", "-c", `trap "" HUP; exec "$0" "$@"`, bin, "get", "--store="+injectorStore(t, dir, 1), "--", "a=b")
	cmd.Env = append(os.Environ(), "TMPDIR="+dir, "XDG_RUNTIME_DIR="+dir)
	cmd.Stdout = &out
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	injectorPids(t, cmd, dir)
	cmd.Process.Signal(syscall.SIGHUP)
	if err := wait(t, cmd); err != nil || out.String() != "OK\n" {
		t.Errorf("memo ended with %v and answered %q", err, out.String())
	}
}

// injectorStore writes a store to dir whose injector backgrounds a sleep of
// secs seconds and waits for it. Both write their PIDs to dir/pids.
func injectorStore(t *testing.T, dir string, secs int) string {
	t.Helper()
	pids := filepath.Join(dir, "pids")
	src := "-- store/properties --\nversion=1.0\nname=s\n-- store/values/dynamic --\nunix=x\n" +
		"-- store/bin/x --\n#!/bin/sh\nsleep " + strconv.Itoa(secs) + " & echo $! >>" + pids + "\necho $$ >>" + pids + "\nwait\n"
	path := filepath.Join(dir, "s.memo")
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// injectorPids waits for the injector of injectorStore to start, and
// returns its PID and that of its sleep.
func injectorPids(t *testing.T, cmd *exec.Cmd, dir string) []string {
	t.Helper()
	for range 50 {
		if b, _ := os.ReadFile(filepath.Join(dir, "pids")); strings.Count(string(b), "\n") == 2 {
			return strings.Fields(string(b))
		}
		time.Sleep(100 * time.Millisecond)
	}
	cmd.Process.Kill()
	t.Fatal("the injector didn't start")
	return nil
}

func gone(t *testing.T, pids []string) {
	t.Helper()
	for _, s := range pids {
		pid, _ := strconv.Atoi(s)
		for range 10 {
			if syscall.Kill(pid, 0) != nil {
				break
			}
			time.Sleep(100 * time.Millisecond)
		}
		if syscall.Kill(pid, 0) == nil {
			syscall.Kill(pid, syscall.SIGKILL)
			t.Errorf("process %d outlived memo", pid)
		}
	}
}

func wait(t *testing.T, cmd *exec.Cmd) error {
	t.Helper()
	timer := time.AfterFunc(10*time.Second, func() { cmd.Process.Kill() })
	err := cmd.Wait()
	if !timer.Stop() {
		t.Fatal("memo hung")
	}
	return err
}
