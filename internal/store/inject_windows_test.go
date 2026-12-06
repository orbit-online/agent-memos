package store_test

import "testing"

func TestProgramNotLocalOnWindows(t *testing.T) {
	for _, name := range []string{`..\x`, `a\..\..\x`, "a:b", "CON"} {
		refusedProgram(t, name)
	}
}
