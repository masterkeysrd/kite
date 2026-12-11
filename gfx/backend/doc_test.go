package backend_test

import (
	"go/build"
	"strings"
	"testing"
)

var forbidden = map[string]bool{
	"github.com/masterkeysrd/kite/core/dom":  true,
	"github.com/masterkeysrd/kite/gfx/style": true,
	"github.com/masterkeysrd/kite/kitex":     true,
}

func TestImportsNothingInternal(t *testing.T) {
	pkg, err := build.ImportDir(".", 0)
	if err != nil {
		t.Fatalf("ImportDir: %v", err)
	}
	for _, path := range pkg.Imports {
		internal := strings.Contains(path, "/internal/") || strings.HasSuffix(path, "/internal")
		if internal || forbidden[path] {
			t.Errorf("gfx/backend imports %s; the contract must stay public-only", path)
		}
	}
}
