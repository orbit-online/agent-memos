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
		t.Fatal("the injector didn't start")
	}
	cmd.Process.Signal(os.Interrupt)
	if err := cmd.Wait(); err == nil {
		t.Error("memo exited 0 on SIGINT")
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
