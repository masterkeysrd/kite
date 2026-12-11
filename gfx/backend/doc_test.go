package backend_test

import (
	"go/build"
	"strings"
	"testing"
)

func TestImportsNothingInternal(t *testing.T) {
	pkg, err := build.ImportDir(".", 0)
	if err != nil {
		t.Fatalf("ImportDir: %v", err)
	}
	for _, path := range pkg.Imports {
		if strings.Contains(path, "/internal/") || strings.HasSuffix(path, "/internal") {
			t.Errorf("gfx/backend imports %s; the contract must stay public-only", path)
		}
	}
}
