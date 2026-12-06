//go:build unix

package main

import (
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
	pids := filepath.Join(dir, "pids")
	src := "-- store/properties --\nversion=1.0\nname=s\n-- store/values/dynamic --\nunix=x\n" +
		"-- store/bin/x --\n#!/bin/sh\nsleep 30 & echo $! >>" + pids + "\necho $$ >>" + pids + "\nwait\n"
	if err := os.WriteFile(filepath.Join(dir, "s.memo"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(bin, "check", "--store="+filepath.Join(dir, "s.memo"))
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	var started []string
	for range 50 {
		if b, _ := os.ReadFile(pids); strings.Count(string(b), "\n") == 2 {
			started = strings.Fields(string(b))
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if started == nil {
		cmd.Process.Kill()
		t.Fatal("the injector didn't start")
	}
	cmd.Process.Signal(os.Interrupt)
	wait(t, cmd)
	if ws := cmd.ProcessState.Sys().(syscall.WaitStatus); !ws.Signaled() || ws.Signal() != syscall.SIGINT {
		t.Errorf("memo ended with %v", cmd.ProcessState)
	}
	for _, s := range started {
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

// A get that a signal interrupts answers nothing, removes its bin
// directory and ends by the signal.
func TestSignalEndsGet(t *testing.T) {
	bin := build(t)
	for _, sig := range []syscall.Signal{syscall.SIGTERM, syscall.SIGINT} {
		t.Run(sig.String(), func(t *testing.T) {
			dir := t.TempDir()
			tmp := filepath.Join(dir, "tmp")
			if err := os.Mkdir(tmp, 0o755); err != nil {
				t.Fatal(err)
			}
			started := filepath.Join(dir, "started")
			src := "-- store/properties --\nversion=1.0\nname=s\n-- store/values/dynamic --\nunix=x\n" +
				"-- store/bin/x --\n#!/bin/sh\n: >" + started + "\nexec sleep 30\n"
			if err := os.WriteFile(filepath.Join(dir, "s.memo"), []byte(src), 0o644); err != nil {
				t.Fatal(err)
			}
			var out strings.Builder
			cmd := exec.Command(bin, "get", "--store="+filepath.Join(dir, "s.memo"), "--", "a=b")
			cmd.Env = append(os.Environ(), "TMPDIR="+tmp, "XDG_RUNTIME_DIR="+tmp)
			cmd.Stdout = &out
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			for i := 0; ; i++ {
				if _, err := os.Stat(started); err == nil {
					break
				}
				if i == 50 {
					cmd.Process.Kill()
					t.Fatal("the injector didn't start")
				}
				time.Sleep(100 * time.Millisecond)
			}
			cmd.Process.Signal(sig)
			wait(t, cmd)
			if ws := cmd.ProcessState.Sys().(syscall.WaitStatus); !ws.Signaled() || ws.Signal() != sig {
				t.Errorf("memo ended with %v", cmd.ProcessState)
			}
			if out.Len() > 0 {
				t.Errorf("memo answered %q", out.String())
			}
			if left, _ := os.ReadDir(tmp); len(left) > 0 {
				t.Errorf("memo left %s behind", left[0].Name())
			}
		})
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
