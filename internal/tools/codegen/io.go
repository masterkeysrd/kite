package codegen

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
)

// Output represents one generated file target and its rendered contents.
type Output struct {
	Path    string
	Content []byte
}

// WriteOrCheck compares each output against disk. When check is false, changed
// files are written (creating parent directories if needed). When check is true,
// disk is not modified. The returned slice lists every path whose content
// differed from disk (or did not exist).
func WriteOrCheck(outputs []Output, check bool) ([]string, error) {
	var changed []string
	for _, out := range outputs {
		existing, err := os.ReadFile(out.Path)
		if err == nil && bytes.Equal(existing, out.Content) {
			continue
		}
		if err != nil && !os.IsNotExist(err) {
			return changed, fmt.Errorf("read %s: %w", out.Path, err)
		}
		changed = append(changed, out.Path)
		if check {
			continue
		}
		if dir := filepath.Dir(out.Path); dir != "" && dir != "." {
			if err := os.MkdirAll(dir, 0o755); err != nil {
				return changed, fmt.Errorf("mkdir %s: %w", dir, err)
			}
		}
		if err := os.WriteFile(out.Path, out.Content, 0o644); err != nil {
			return changed, fmt.Errorf("write %s: %w", out.Path, err)
		}
	}
	return changed, nil
}
