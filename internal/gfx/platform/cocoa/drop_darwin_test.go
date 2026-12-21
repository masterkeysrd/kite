//go:build darwin

package cocoa

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ebitengine/purego/objc"
	"github.com/masterkeysrd/kite/gfx/backend"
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

func TestDragOperationMask(t *testing.T) {
	tests := []struct {
		name    string
		effects backend.DragEffect
		want    uint64
	}{
		{"none", backend.DragEffectNone, 0},
		{"copy", backend.DragEffectCopy, dragOperationCopy},
		{"move", backend.DragEffectMove, dragOperationMove},
		{"link", backend.DragEffectLink, dragOperationLink},
		{
			"copy and move",
			backend.DragEffectCopy | backend.DragEffectMove,
			dragOperationCopy | dragOperationMove,
		},
		{
			"all",
			backend.DragEffectAll,
			dragOperationCopy | dragOperationMove | dragOperationLink,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := dragOperationMask(tc.effects); got != tc.want {
				t.Errorf("dragOperationMask(%d) = %d, want %d", tc.effects, got, tc.want)
			}
		})
	}
}

func TestDragEffectOf(t *testing.T) {
	tests := []struct {
		name      string
		operation uint64
		want      backend.DragEffect
	}{
		{"none", dragOperationNone, backend.DragEffectNone},
		{"copy", dragOperationCopy, backend.DragEffectCopy},
		{"generic is a copy", dragOperationGeneric, backend.DragEffectCopy},
		{"move", dragOperationMove, backend.DragEffectMove},
		{"delete is a move", dragOperationDelete, backend.DragEffectMove},
		{"link", dragOperationLink, backend.DragEffectLink},
		{"move wins over copy", dragOperationMove | dragOperationCopy, backend.DragEffectMove},
		{"unknown bits", 1 << 20, backend.DragEffectNone},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := dragEffectOf(tc.operation); got != tc.want {
				t.Errorf("dragEffectOf(%d) = %d, want %d", tc.operation, got, tc.want)
			}
		})
	}
}

func TestDragOperationRoundTrip(t *testing.T) {
	for _, effect := range []backend.DragEffect{
		backend.DragEffectCopy, backend.DragEffectMove, backend.DragEffectLink,
	} {
		if got := dragEffectOf(dragOperationMask(effect)); got != effect {
			t.Errorf("round trip of %d = %d", effect, got)
		}
	}
}

func TestPasteboardTypeOf(t *testing.T) {
	tests := []struct {
		mime string
		want string
	}{
		{"text/plain", plainTextType},
		{"TEXT/PLAIN", plainTextType},
		{"", plainTextType},
		{"text", plainTextType},
		{"text/html", htmlType},
		{"text/uri-list", urlType},
		{"application/x-kite", "application/x-kite"},
	}

	for _, tc := range tests {
		t.Run(tc.mime, func(t *testing.T) {
			if got := pasteboardTypeOf(tc.mime); got != tc.want {
				t.Errorf("pasteboardTypeOf(%q) = %q, want %q", tc.mime, got, tc.want)
			}
		})
	}
}

func TestNewTextPasteboardItem(t *testing.T) {
	onMainThread(t, func() {
		pool := foundation.NewAutoreleasePool()
		defer pool.Drain()

		items := []backend.OutboundDragItem{
			{Type: "text/plain", Data: "plain"},
			{Type: "text/html", Data: "<b>bold</b>"},
			{IsFile: true, File: backend.DroppedFile{Path: "/tmp/ignored"}},
		}

		item := newTextPasteboardItem(items)
		if item == 0 {
			t.Error("newTextPasteboardItem returned no item for text")

			return
		}

		for typ, want := range map[string]string{
			plainTextType: "plain",
			htmlType:      "<b>bold</b>",
		} {
			got := foundation.Send1(
				item,
				selStringForType,
				uintptr(foundation.NewString(typ).ID()),
			)
			if text := foundation.StringFromID(got).GoString(); got == 0 || text != want {
				t.Errorf("stringForType(%q) = %q, want %q", typ, text, want)
			}
		}
	})
}

func TestNewTextPasteboardItemWithoutText(t *testing.T) {
	onMainThread(t, func() {
		pool := foundation.NewAutoreleasePool()
		defer pool.Drain()

		files := []backend.OutboundDragItem{
			{IsFile: true, File: backend.DroppedFile{Path: "/tmp/a"}},
		}

		if item := newTextPasteboardItem(files); item != 0 {
			t.Errorf("newTextPasteboardItem(files only) = %v, want none", item)
		}
	})
}

func TestPasteboardWriters(t *testing.T) {
	file := filepath.Join(t.TempDir(), "dragged.txt")
	if err := os.WriteFile(file, []byte("kite"), 0o600); err != nil {
		t.Fatal(err)
	}

	onMainThread(t, func() {
		pool := foundation.NewAutoreleasePool()
		defer pool.Drain()

		writers := pasteboardWriters([]backend.OutboundDragItem{
			{Type: "text/plain", Data: "hello"},
			{IsFile: true, File: backend.DroppedFile{Name: "dragged.txt", Path: file}},
			{IsFile: true, File: backend.DroppedFile{Name: "memory.txt", Data: []byte("x")}},
		})
		if len(writers) != 2 {
			t.Errorf("got %d writers, want a text item and one file URL", len(writers))

			return
		}

		path, ok := filePathOf(writers[1])
		if !ok || path != file {
			t.Errorf("file writer path = %q, %v; want %q", path, ok, file)
		}
	})

	onMainThread(t, func() {
		if writers := pasteboardWriters(nil); len(writers) != 0 {
			t.Errorf("pasteboardWriters(nil) = %d writers, want none", len(writers))
		}
	})
}
