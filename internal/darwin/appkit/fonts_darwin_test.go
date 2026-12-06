package appkit

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestExistingFontPaths(t *testing.T) {
	dir := t.TempDir()
	first := filepath.Join(dir, "emoji.ttc")
	second := filepath.Join(dir, "cjk.ttc")
	subDir := filepath.Join(dir, "subdir")
	for _, f := range []string{first, second} {
		if err := os.WriteFile(f, []byte("x"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(subDir, 0700); err != nil {
		t.Fatal(err)
	}
	got := existingFontPaths([]string{
		"",
		filepath.Join(dir, "missing.ttc"),
		subDir,
		first,
		first,
		second,
	})
	want := []string{first, second}
	if !slices.Equal(got, want) {
		t.Fatalf("existingFontPaths = %v, want %v", got, want)
	}
}

func TestFallbackFontPaths(t *testing.T) {
	paths := FallbackFontPaths()
	if len(paths) == 0 {
		t.Fatal("expected at least one macOS fallback font path")
	}
	for _, p := range paths {
		info, err := os.Stat(p)
		if err != nil || info.IsDir() {
			t.Fatalf("fallback font path %q is not an existing file: %v", p, err)
		}
	}
}
