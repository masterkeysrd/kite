package main

import (
	"bytes"
	"fmt"
	"go/format"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/masterkeysrd/kite/devtools/protocol"
)

func TestDocumentedErrors(t *testing.T) {
	guide, err := os.ReadFile(filepath.Join("..", "..", "..", page))
	if err != nil {
		t.Fatal(err)
	}

	codes := protocol.Errors()
	for _, code := range []int{
		protocol.ParseError, protocol.InvalidRequest, protocol.UnknownMethod,
		protocol.InvalidParams, protocol.InternalError, protocol.NotResponding,
		protocol.TargetGone, protocol.UnsupportedPort, protocol.StaleNode,
	} {
		entry := fmt.Sprintf("- `%d`: %s\n", code, codes[code])
		if codes[code] == "" || bytes.Count(guide, []byte(entry)) != 1 {
			t.Errorf("expected one reference entry for %s", entry)
		}
	}
}

func TestOutputs(t *testing.T) {
	root := filepath.Join("..", "..", "..")
	files, err := generate(root)
	if err != nil {
		t.Fatal(err)
	}

	for _, path := range []string{
		"devtools/dispatch_gen.go",
		"devtools/kdp/api_gen.go",
		"devtools/protocol/kdp.json",
		"docs/tooling/kdp.md",
	} {
		t.Run(path, func(t *testing.T) {
			checkOutput(t, root, path, files[path])
		})
	}
}

// checkOutput compares each artifact with its checked-in counterpart.
func checkOutput(t *testing.T, root, path string, data []byte) {
	t.Helper()

	if strings.HasSuffix(path, ".go") {
		src, err := format.Source(data)
		if err != nil {
			t.Fatal(err)
		}
		data = src
	}

	disk, err := os.ReadFile(filepath.Join(root, path))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(data, disk) {
		t.Error("run go generate ./devtools/protocol")
	}
}
