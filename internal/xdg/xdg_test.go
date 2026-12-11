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
	override := t.TempDir()
	tests := []struct {
		name string
		set  func(*Env, string)
		get  func(Env) string
		// fallback is the directory below home used when the variable is
		// unset or not absolute; empty means there is none.
		fallback string
	}{
		{"config", func(e *Env, v string) { e.ConfigHome = v }, Env.UserConfigHome, ".config"},
		{"data", func(e *Env, v string) { e.DataHome = v }, Env.UserDataHome, filepath.Join(".local", "share")},
		{"cache", func(e *Env, v string) { e.CacheHome = v }, Env.UserCacheHome, ".cache"},
		{"runtime", func(e *Env, v string) { e.RuntimeDir = v }, Env.UserRuntimeDir, ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			want := ""
			if tc.fallback != "" {
				want = filepath.Join(home, tc.fallback)
			}
			for _, value := range []string{"", "relative"} {
				env := Env{Home: home}
				tc.set(&env, value)
				if got := tc.get(env); got != want {
					t.Errorf("value %q: got %q, want %q", value, got, want)
				}
			}
			env := Env{Home: home}
			tc.set(&env, override)
			if got := tc.get(env); got != override {
				t.Errorf("override: got %q, want %q", got, override)
			}
		})
	}
	if got := (Env{}).UserConfigHome(); got != "" {
		t.Errorf("no home and no override: got %q, want empty", got)
	}
	if got := (Env{Home: "relative"}).UserConfigHome(); got != "" {
		t.Errorf("relative home: got %q, want empty", got)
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
