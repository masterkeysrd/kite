package backend_test

import (
	"go/build"
	"os"
	"path/filepath"
	"regexp"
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

// envGuardAllowlist maps repo-relative file paths to the reason they may read
// the process environment. Each entry point reads only its own variables: the
// native backend reads the backend variables and the gfx app config reads the
// app variables. The guard covers the GFX stack and the Linux helpers it
// shares (internal/linux, internal/xdg); standalone services such as
// platform/tray capture their own environment at their entry point and are
// not scanned.
var envGuardAllowlist = map[string]string{
	filepath.Join("gfx", "backend", "skyglow", "environment.go"): "the native backend captures " +
		"the backend variables (KITE_GFX_DRIVER, validation, display backend, decoration) " +
		"and the desktop detection inputs once",
	filepath.Join("gfx", "config.go"): "gfx.NewApp reads the app variables " +
		"(KITE_GFX_RASTERIZER, KITE_GFX_DEBUG)",
	filepath.Join("internal", "linux", "dbus", "wire.go"): "standalone D-Bus transport shared " +
		"with platform/tray; DBUS_SESSION_BUS_ADDRESS and XDG_RUNTIME_DIR locate the bus and " +
		"are not GFX configuration",
}

func repoRoot(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatalf("resolve repo root: %v", err)
	}
	return root
}

func TestOnlyAllowlistedFilesReadProcessEnvironment(t *testing.T) {
	root := repoRoot(t)
	pattern := regexp.MustCompile(
		`\bos\.(Getenv|LookupEnv|Environ|ExpandEnv|UserHomeDir|UserConfigDir|UserCacheDir)\b` +
			`|\bsyscall\.Getenv\b`)
	scanDirs := []string{
		"gfx",
		filepath.Join("internal", "gfx"),
		filepath.Join("internal", "gpu"),
		filepath.Join("internal", "linux"),
		filepath.Join("internal", "xdg"),
	}

	var offenders []string
	used := map[string]bool{}
	for _, dir := range scanDirs {
		err := filepath.WalkDir(
			filepath.Join(root, dir),
			func(path string, d os.DirEntry, err error) error {
				if err != nil {
					return err
				}
				name := d.Name()
				if d.IsDir() || !strings.HasSuffix(name, ".go") ||
					strings.HasSuffix(name, "_test.go") {
					return nil
				}
				rel, err := filepath.Rel(root, path)
				if err != nil {
					return err
				}
				src, err := os.ReadFile(path)
				if err != nil {
					return err
				}
				if !pattern.Match(src) {
					return nil
				}
				if _, ok := envGuardAllowlist[rel]; ok {
					used[rel] = true
					return nil
				}
				offenders = append(offenders, rel)
				return nil
			},
		)
		if err != nil {
			t.Fatalf("walk %s: %v", dir, err)
		}
	}
	if len(offenders) > 0 {
		t.Errorf("only skyglow and the gfx app config may read the process environment; "+
			"take an Environment instead. Offenders:\n  %s",
			strings.Join(offenders, "\n  "))
	}
	for rel := range envGuardAllowlist {
		if !used[rel] {
			t.Errorf("stale env guard allowlist entry %s: file no longer reads the environment", rel)
		}
	}
}

func TestSharedGfxCodeAvoidsRuntimeGOOS(t *testing.T) {
	root := repoRoot(t)
	pattern := regexp.MustCompile(`runtime\.GOOS`)
	platformDir := filepath.Join("internal", "gfx", "platform") + string(os.PathSeparator)
	var offenders []string
	for _, dir := range []string{"gfx", filepath.Join("internal", "gfx")} {
		err := filepath.WalkDir(
			filepath.Join(root, dir),
			func(path string, d os.DirEntry, err error) error {
				if err != nil {
					return err
				}
				name := d.Name()
				if d.IsDir() || !strings.HasSuffix(name, ".go") ||
					strings.HasSuffix(name, "_test.go") {
					return nil
				}
				rel, err := filepath.Rel(root, path)
				if err != nil {
					return err
				}
				if strings.HasPrefix(rel, platformDir) {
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
			},
		)
		if err != nil {
			t.Fatalf("walk %s: %v", dir, err)
		}
	}
	if len(offenders) > 0 {
		t.Errorf("shared GFX code must use backend.Traits instead of runtime.GOOS; offenders:\n  %s",
			strings.Join(offenders, "\n  "))
	}
}
