//go:build darwin

package cocoa

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ebitengine/purego/objc"
	"github.com/masterkeysrd/kite/internal/darwin/foundation"
)

// finderReferencePrefix starts the file-reference URLs Finder puts on the
// dragging pasteboard.
const finderReferencePrefix = "file:///.file/id="

func TestResolveDraggedURLFileReference(t *testing.T) {
	file := filepath.Join(t.TempDir(), "dropped.txt")
	if err := os.WriteFile(file, []byte("kite"), 0o600); err != nil {
		t.Fatal(err)
	}

	want, err := filepath.EvalSymlinks(file)
	if err != nil {
		t.Fatal(err)
	}

	onMainThread(t, func() {
		pool := foundation.NewAutoreleasePool()
		defer pool.Drain()

		urlClass := objc.ID(objc.GetClass("NSURL"))
		fileURL := foundation.Send1(
			urlClass,
			objc.RegisterName("fileURLWithPath:"),
			uintptr(foundation.NewString(file).ID()),
		)
		if fileURL == 0 {
			t.Fatal("fileURLWithPath: returned nil")
		}

		reference := foundation.Send0(fileURL, objc.RegisterName("fileReferenceURL"))
		if reference == 0 {
			t.Fatal("fileReferenceURL returned nil")
		}

		urlString := foundation.Send0(reference, objc.RegisterName("absoluteString"))

		got := foundation.StringFromID(urlString).GoString()
		if !strings.HasPrefix(got, finderReferencePrefix) {
			t.Fatalf("absoluteString = %q, want prefix %q", got, finderReferencePrefix)
		}

		path, ok := resolveDraggedURL(urlString)
		if !ok {
			t.Fatalf("resolveDraggedURL(%q) failed", got)
		}
		if path != want {
			t.Errorf("resolveDraggedURL(%q) = %q, want %q", got, path, want)
		}
	})
}

func TestResolveDraggedURLPlainFileURL(t *testing.T) {
	tests := []struct {
		name string
		url  string
		want string
		ok   bool
	}{
		{
			name: "escaped space",
			url:  "file:///tmp/hello%20world.txt",
			want: "/tmp/hello world.txt",
			ok:   true,
		},
		{
			name: "not a file url",
			url:  "https://example.com/a.txt",
			ok:   false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			onMainThread(t, func() {
				pool := foundation.NewAutoreleasePool()
				defer pool.Drain()

				path, ok := resolveDraggedURL(foundation.NewString(tc.url).ID())
				if ok != tc.ok || path != tc.want {
					t.Errorf("resolveDraggedURL(%q) = %q, %v; want %q, %v",
						tc.url, path, ok, tc.want, tc.ok)
				}
			})
		})
	}
}

func TestResolveDraggedURLNil(t *testing.T) {
	if path, ok := resolveDraggedURL(0); ok || path != "" {
		t.Errorf("resolveDraggedURL(0) = %q, %v; want empty, false", path, ok)
	}
}
