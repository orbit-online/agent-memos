// Package agentmemos holds the stores memo ships.
package agentmemos

import (
	"embed"
	"errors"
)

//go:generate go run ./internal/docgen
//go:generate go run ./internal/paseogen

//go:embed spec/base.memo stores/*.memo
var files embed.FS

func Store(name string) ([]byte, error) {
	path := "stores/" + name + ".memo"
	if name == "base" {
		path = "spec/base.memo"
	}
	if src, err := files.ReadFile(path); err == nil {
		return src, nil
	}
	return nil, errors.New("memo ships no store " + name)
}
