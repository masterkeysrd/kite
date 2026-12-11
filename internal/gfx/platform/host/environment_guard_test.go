package host_test

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// envGuardAllowlist maps repo-relative file paths to the reason they may still
// read the process environment. The guard covers the GFX stack and the Linux
// helpers it shares (internal/linux, internal/xdg); standalone services such as
// platform/tray capture their own environment at their entry point and are not
// scanned.
var envGuardAllowlist = map[string]string{
	filepath.Join("internal", "linux", "dbus", "wire.go"): "standalone D-Bus transport shared with platform/tray; " +
		"DBUS_SESSION_BUS_ADDRESS and XDG_RUNTIME_DIR locate the bus and are not GFX configuration",
}

func TestOnlyHostReadsProcessEnvironment(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", "..", "..", ".."))
	if err != nil {
		t.Fatalf("resolve repo root: %v", err)
	}
	pattern := regexp.MustCompile(
		`\bos\.(Getenv|LookupEnv|Environ|ExpandEnv|UserHomeDir|UserConfigDir|UserCacheDir)\b` +
			`|\bsyscall\.Getenv\b`)
	hostDir := filepath.Join("internal", "gfx", "platform", "host") + string(os.PathSeparator)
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
		err := filepath.WalkDir(filepath.Join(root, dir), func(path string, d os.DirEntry, err error) error {
			if err != nil {
				return err
			}
			name := d.Name()
			if d.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
				return nil
			}
			rel, err := filepath.Rel(root, path)
			if err != nil {
				return err
			}
			if strings.HasPrefix(rel, hostDir) {
				return nil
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
		})
		if err != nil {
			t.Fatalf("walk %s: %v", dir, err)
		}
	}
	if len(offenders) > 0 {
		t.Errorf("only internal/gfx/platform/host may read the process environment; take an Environment instead. Offenders:\n  %s",
			strings.Join(offenders, "\n  "))
	}
	for rel := range envGuardAllowlist {
		if !used[rel] {
			t.Errorf("stale env guard allowlist entry %s: file no longer reads the environment", rel)
		}
	}
}
