package xdg

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestFileURI(t *testing.T) {
	cases := map[string]string{
		"/":         "file:///",
		"/a b/🪁#?%": "file:///a%20b/%F0%9F%AA%81%23%3F%25",
	}
	if runtime.GOOS == "windows" {
		cases[`C:\file name`] = "file:///C:/file%20name"
		cases[`\\server\share\name`] = "file://server/share/name"
	}
	for path, want := range cases {
		if got := FileURI(path); got != want {
			t.Errorf("FileURI(%q) = %q, want %q", path, got, want)
		}
	}
}

func TestBaseDirectories(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	for _, tc := range []struct {
		key      string
		get      func() string
		fallback string
	}{
		{"XDG_CONFIG_HOME", ConfigHome, filepath.Join(home, ".config")},
		{"XDG_DATA_HOME", DataHome, filepath.Join(home, ".local", "share")},
		{"XDG_CACHE_HOME", CacheHome, filepath.Join(home, ".cache")},
		{"XDG_RUNTIME_DIR", RuntimeDir, ""},
	} {
		for _, value := range []string{"", "relative"} {
			t.Setenv(tc.key, value)
			if got := tc.get(); got != tc.fallback {
				t.Errorf("%s=%q: got %q, want %q", tc.key, value, got, tc.fallback)
			}
		}
		t.Setenv(tc.key, home)
		if got := tc.get(); got != home {
			t.Errorf("%s override: got %q, want %q", tc.key, got, home)
		}
	}
}

func TestDesktopLaunchers(t *testing.T) {
	if runtime.GOOS != "linux" {
		if !errors.Is(Open(t.Context(), "/"), errors.ErrUnsupported) || !errors.Is(Reveal(t.Context(), "/"), errors.ErrUnsupported) {
			t.Fatal("expected unsupported desktop operations")
		}
		return
	}
	const target = "/tmp/a b/name,$(literal)"
	for _, tc := range []struct {
		name   string
		run    func(context.Context, string) error
		failed string
		want   string
	}{
		{"open", Open, "", "xdg-open\n" + target + "\n"},
		{"gio fallback", Open, "xdg-open", "gio\nopen\n" + target + "\n"},
		{"reveal", Reveal, "", "dbus-send\n--session\n--dest=org.freedesktop.FileManager1\n--type=method_call\n--print-reply\n/org/freedesktop/FileManager1\norg.freedesktop.FileManager1.ShowItems\narray:string:file:///tmp/a%20b/name%2C$%28literal%29\nstring:\n"},
		{"reveal fallback", Reveal, "dbus-send", "xdg-open\n/tmp/a b\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			log := filepath.Join(dir, "args")
			t.Setenv("PATH", dir)
			t.Setenv("LOG", log)
			t.Setenv("FAIL", tc.failed)
			for _, tool := range []string{"xdg-open", "gio", "dbus-send"} {
				script := "#!/bin/sh\nname=${0##*/}\n[ \"$name\" != \"$FAIL\" ] || exit 1\nprintf '%s\\n' \"$name\" \"$@\" > \"$LOG\"\n"
				if err := os.WriteFile(filepath.Join(dir, tool), []byte(script), 0700); err != nil {
					t.Fatal(err)
				}
			}
			if err := tc.run(t.Context(), target); err != nil {
				t.Fatal(err)
			}
			got, err := os.ReadFile(log)
			if err != nil || string(got) != tc.want {
				t.Fatalf("argv = %q, %v; want %q", got, err, tc.want)
			}
		})
	}
}

func TestFallbackFontPaths(t *testing.T) {
	paths := FallbackFontPaths()
	if runtime.GOOS != "linux" {
		if len(paths) != 0 {
			t.Fatalf("expected no Linux fallback paths on %s, got %v", runtime.GOOS, paths)
		}
		return
	}
	for _, p := range paths {
		if !filepath.IsAbs(p) {
			t.Fatalf("fallback font path %q is not absolute", p)
		}
		info, err := os.Stat(p)
		if err != nil || info.IsDir() {
			t.Fatalf("fallback font path %q is not an existing file: %v", p, err)
		}
	}
}
