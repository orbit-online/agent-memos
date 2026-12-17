package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestTitle(t *testing.T) {
	for _, c := range []struct{ version, want string }{
		{"v1.2.3", "memo v1.2.3"},
		{"v1.2.3-0.20261201000000-92d4c75653b9", "memo v1.2.3-0.2"},
		{"(devel)", "memo"},
	} {
		// Named other than memo, so that comm reads "memo" only after the write.
		bin := filepath.Join(t.TempDir(), "title-test")
		build := exec.Command("go", "build", "-trimpath", "-ldflags", "-X main.version="+c.version, "-o", bin, ".")
		if out, err := build.CombinedOutput(); err != nil {
			t.Fatalf("build: %v\n%s", err, out)
		}
		cmd := exec.Command(bin, "mcp", "--store=embed:base")
		in, err := cmd.StdinPipe()
		if err != nil {
			t.Fatal(err)
		}
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		comm := "/proc/" + strconv.Itoa(cmd.Process.Pid) + "/comm"
		var got string
		for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
			b, _ := os.ReadFile(comm)
			if got = strings.TrimSuffix(string(b), "\n"); got == c.want {
				break
			}
		}
		_ = in.Close()
		_ = cmd.Wait()
		if got != c.want {
			t.Errorf("version %q: %s holds %q, want %q", c.version, comm, got, c.want)
		}
	}
}
