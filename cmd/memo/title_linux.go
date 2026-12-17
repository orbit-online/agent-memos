package main

import "os"

// setTitle names the process for ps, top and pgrep, which read at most 15
// bytes of it.
func setTitle(ver string) {
	title := "memo"
	if ver != "(devel)" {
		title += " " + ver
	}
	f, err := os.OpenFile("/proc/self/comm", os.O_WRONLY, 0)
	if err != nil {
		return
	}
	_, _ = f.WriteString(title[:min(len(title), 15)])
	_ = f.Close()
}
