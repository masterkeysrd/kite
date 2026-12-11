package host_test

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// goosGuardSkip lists path prefixes (relative to the repo root) whose files
// may reference runtime.GOOS: the native backend packages themselves
// legitimately resolve OS conventions, and driver_*.go selects GPU drivers
// per OS.
var goosGuardSkip = []string{
	filepath.Join("internal", "gfx", "platform") + string(os.PathSeparator),
}

func TestSharedGfxCodeAvoidsRuntimeGOOS(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", "..", "..", ".."))
	if err != nil {
		t.Fatalf("resolve repo root: %v", err)
	}
	pattern := regexp.MustCompile(`runtime\.GOOS`)
	var offenders []string
	scanDirs := []string{"gfx", filepath.Join("internal", "gfx")}

	for _, dir := range scanDirs {
		base := filepath.Join(root, dir)
		err := filepath.WalkDir(base, func(path string, d os.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				return nil
			}
			name := d.Name()
			if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
				return nil
			}
			rel, err := filepath.Rel(root, path)
			if err != nil {
				return err
			}
			if strings.HasPrefix(rel, goosGuardSkip[0]) {
				return nil
			}
			if strings.HasPrefix(name, "driver_") {
				return nil
			}
			src, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			if pattern.Match(src) {
				offenders = append(offenders, rel)
			}
			return nil
		})
		if err != nil {
			t.Fatalf("walk %s: %v", dir, err)
		}
	}
	if len(offenders) > 0 {
		t.Errorf("shared GFX code must use backend.Traits instead of runtime.GOOS; offenders:\n  %s",
			strings.Join(offenders, "\n  "))
	}
}
