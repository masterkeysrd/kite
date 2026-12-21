package win32

import (
	"strconv"
	"strings"
	"testing"

	"github.com/masterkeysrd/kite/gfx/backend"
)

func TestDropEffectMapping(t *testing.T) {
	tests := []struct {
		name    string
		effects backend.DragEffect
		flags   uint32
	}{
		{"none", backend.DragEffectNone, 0},
		{"copy", backend.DragEffectCopy, 1},
		{"move", backend.DragEffectMove, 2},
		{"link", backend.DragEffectLink, 4},
		{"all", backend.DragEffectAll, 7},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := dropEffectsOf(tc.effects); got != tc.flags {
				t.Errorf("dropEffectsOf(%d) = %d, want %d", tc.effects, got, tc.flags)
			}
		})
	}
}

func TestDragEffectOfDrop(t *testing.T) {
	tests := []struct {
		name  string
		flags uint32
		want  backend.DragEffect
	}{
		{"none", 0, backend.DragEffectNone},
		{"copy", dropEffectCopy, backend.DragEffectCopy},
		{"move", dropEffectMove, backend.DragEffectMove},
		{"link", dropEffectLink, backend.DragEffectLink},
		{"copy wins", dropEffectCopy | dropEffectMove, backend.DragEffectCopy},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := dragEffectOfDrop(tc.flags); got != tc.want {
				t.Errorf("dragEffectOfDrop(%d) = %d, want %d", tc.flags, got, tc.want)
			}
		})
	}
}

func TestPayloadOf(t *testing.T) {
	got := payloadOf([]backend.OutboundDragItem{
		{Type: "text/plain", Data: "first"},
		{Type: "text/plain", Data: "second"},
		{Type: "text/html", Data: "<b>x</b>"},
		{IsFile: true, File: backend.DroppedFile{Path: `C:\a.txt`}},
		{IsFile: true, File: backend.DroppedFile{Name: "mem.txt", Data: []byte("x")}},
	})

	if got.text != "first" || got.html != "<b>x</b>" {
		t.Errorf("text, html = %q, %q; want first, <b>x</b>", got.text, got.html)
	}

	if len(got.paths) != 1 || got.paths[0] != `C:\a.txt` {
		t.Errorf("paths = %q, want the one with a path", got.paths)
	}
}

func TestHdropBytes(t *testing.T) {
	data := hdropBytes([]string{"a", "bc"})

	if data[0] != dropFilesHeaderSize || data[dropFilesWideOffset] != 1 {
		t.Fatalf("header = %v, want pFiles and fWide set", data[:dropFilesHeaderSize])
	}

	body := data[dropFilesHeaderSize:]
	want := []byte{'a', 0, 0, 0, 'b', 0, 'c', 0, 0, 0, 0, 0}

	if string(body) != string(want) {
		t.Errorf("body = %v, want %v", body, want)
	}
}

func TestCFHTMLBytesOffsets(t *testing.T) {
	const fragment = "<b>hi</b>"

	data := string(cfHTMLBytes(fragment))

	for _, marker := range []struct {
		key  string
		want int
	}{
		{"StartFragment:", strings.Index(data, fragment)},
		{"EndFragment:", strings.Index(data, fragment) + len(fragment)},
		{"StartHTML:", strings.Index(data, "<html>")},
	} {
		at := strings.Index(data, marker.key) + len(marker.key)

		got, err := strconv.Atoi(data[at : at+10])
		if err != nil || got != marker.want {
			t.Errorf("%s = %d (%v), want %d", marker.key, got, err, marker.want)
		}
	}

	if !strings.HasSuffix(data, "</html>\x00") {
		t.Errorf("data does not end with the closing tag and NUL")
	}
}
