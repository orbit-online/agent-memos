// Package fixture loads the conformance files that the tests of several
// packages read. It imports no package of memo, so the tests of any
// package can use it.
package fixture

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

// Load returns the cases of the file at path: JSON when its name ends in
// .json, YAML otherwise.
func Load[T any](t testing.TB, path string) []T {
	t.Helper()
	src, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	unmarshal := yaml.Unmarshal
	if strings.HasSuffix(path, ".json") {
		unmarshal = json.Unmarshal
	}
	var cases []T
	if err := unmarshal(src, &cases); err != nil {
		t.Fatal(err)
	}
	return cases
}
