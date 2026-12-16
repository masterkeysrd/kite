package kitex_test

import (
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// TestKitexImports rejects direct engine and port imports. The only allowed
// direct internal import is internal/equal, the value-comparison rules kitex
// shares with the Kitex DOM host and kites. The only allowed transitive
// internal dependency is internal/event/interest through kitexdt →
// devtools/inspector → core/dom → core/event.
func TestKitexImports(t *testing.T) {
	allowed := map[string]bool{"internal/equal": true}
	const module = "github.com/masterkeysrd/kite/"
	err := filepath.WalkDir(".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		for _, spec := range file.Imports {
			name, err := strconv.Unquote(spec.Path.Value)
			if err != nil {
				return err
			}
			local, ok := strings.CutPrefix(name, module)
			if !ok || allowed[local] {
				continue
			}
			area, _, _ := strings.Cut(local, "/")
			switch area {
			case "internal", "gfx", "term":
				t.Errorf("%s imports %s", path, name)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
