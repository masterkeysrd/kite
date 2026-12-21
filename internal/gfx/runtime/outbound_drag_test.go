package runtime

import (
	"testing"

	"github.com/masterkeysrd/kite/core/blob"
	"github.com/masterkeysrd/kite/core/datatransfer"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/gfx/element"
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/internal/engine"
	"github.com/masterkeysrd/kite/internal/gpu/gputest"
)

func TestDragEffectsOf(t *testing.T) {
	tests := []struct {
		allowed datatransfer.EffectAllowed
		want    backend.DragEffect
	}{
		{datatransfer.EffectAllowedNone, backend.DragEffectNone},
		{datatransfer.EffectAllowedCopy, backend.DragEffectCopy},
		{datatransfer.EffectAllowedCopyLink, backend.DragEffectCopy | backend.DragEffectLink},
		{datatransfer.EffectAllowedCopyMove, backend.DragEffectCopy | backend.DragEffectMove},
		{datatransfer.EffectAllowedLink, backend.DragEffectLink},
		{datatransfer.EffectAllowedLinkMove, backend.DragEffectLink | backend.DragEffectMove},
		{datatransfer.EffectAllowedMove, backend.DragEffectMove},
		{datatransfer.EffectAllowedAll, backend.DragEffectAll},
		{datatransfer.EffectAllowedUninitialized, backend.DragEffectAll},
	}

	for _, tc := range tests {
		t.Run(string(tc.allowed), func(t *testing.T) {
			if got := dragEffectsOf(tc.allowed); got != tc.want {
				t.Errorf("dragEffectsOf(%q) = %d, want %d", tc.allowed, got, tc.want)
			}
		})
	}
}

func TestDropEffectOf(t *testing.T) {
	tests := []struct {
		name   string
		effect backend.DragEffect
		want   datatransfer.DropEffect
	}{
		{"none", backend.DragEffectNone, datatransfer.DropEffectNone},
		{"copy", backend.DragEffectCopy, datatransfer.DropEffectCopy},
		{"move", backend.DragEffectMove, datatransfer.DropEffectMove},
		{"link", backend.DragEffectLink, datatransfer.DropEffectLink},
		{"copy wins", backend.DragEffectAll, datatransfer.DropEffectCopy},
		{
			"move over link",
			backend.DragEffectMove | backend.DragEffectLink,
			datatransfer.DropEffectMove,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := dropEffectOf(tc.effect); got != tc.want {
				t.Errorf("dropEffectOf(%d) = %q, want %q", tc.effect, got, tc.want)
			}
		})
	}
}

func TestOutboundDragOf(t *testing.T) {
	memory := blob.NewFile([]byte("data"), "note.txt", blob.FileOptions{Type: "text/plain"})
	req := engine.OutboundDragRequest{
		Position: geom.Point{X: 250, Y: 40},
		Hotspot:  geom.Point{X: 5, Y: 6},
		Allowed:  datatransfer.EffectAllowedCopyMove,
		Entries: []datatransfer.Entry{
			{Kind: datatransfer.KindString, Type: "text/plain", Data: "hi"},
			{Kind: datatransfer.KindFile, File: memory},
			{Kind: datatransfer.KindFile},
		},
	}

	drag, ok := outboundDragOf(req, 2)
	if !ok {
		t.Fatal("outboundDragOf refused a drag with data")
	}

	if drag.Position != req.Position || drag.Hotspot != req.Hotspot || drag.Scale != 2 {
		t.Errorf("drag = %+v, want the request's position, hotspot and scale 2", drag)
	}

	if drag.Allowed != backend.DragEffectCopy|backend.DragEffectMove {
		t.Errorf("allowed = %d, want copy and move", drag.Allowed)
	}

	if len(drag.Items) != 2 {
		t.Fatalf("items = %+v, want the text and the readable file only", drag.Items)
	}

	if drag.Items[0].IsFile || drag.Items[0].Data != "hi" {
		t.Errorf("first item = %+v, want the text", drag.Items[0])
	}

	file := drag.Items[1]
	if !file.IsFile || file.File.Name != "note.txt" || string(file.File.Data) != "data" {
		t.Errorf("file item = %+v, want an in-memory note.txt carrying its bytes", file)
	}
}

func TestOutboundDragOfRefusals(t *testing.T) {
	text := []datatransfer.Entry{{Kind: datatransfer.KindString, Type: "text/plain", Data: "x"}}

	tests := []struct {
		name string
		req  engine.OutboundDragRequest
	}{
		{"effect none", engine.OutboundDragRequest{
			Allowed: datatransfer.EffectAllowedNone,
			Entries: text,
		}},
		{"no entries", engine.OutboundDragRequest{Allowed: datatransfer.EffectAllowedAll}},
		{"nothing readable", engine.OutboundDragRequest{
			Allowed: datatransfer.EffectAllowedAll,
			Entries: []datatransfer.Entry{{Kind: datatransfer.KindFile}},
		}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if _, ok := outboundDragOf(tc.req, 1); ok {
				t.Error("outboundDragOf offered a drag the OS cannot carry")
			}
		})
	}
}

// dragCapture is an OutboundDragTarget that remembers the drag it was given.
type dragCapture struct {
	drag backend.OutboundDrag
	got  bool
}

func (c *dragCapture) StartOutboundDrag(drag backend.OutboundDrag, _ func(backend.DragEffect)) {
	c.drag, c.got = drag, true
}

func TestBindOutboundDragAttachesPreviewBitmap(t *testing.T) {
	const scale = 2

	card := element.Box().Style(
		style.S().
			Width(style.Px(80)).
			Height(style.Px(30)).
			Background(style.RGB(200, 40, 40)),
	)
	badge := element.Box().Style(
		style.S().
			Width(style.Px(40)).
			Height(style.Px(20)).
			Background(style.RGB(40, 40, 200)),
	)

	tests := []struct {
		name          string
		element       *element.BoxElement
		width, height int
	}{
		{name: "source card", element: card, width: 80 * scale, height: 30 * scale},
		{name: "custom drag image", element: badge, width: 40 * scale, height: 20 * scale},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			e := New(Options{Width: 300, Height: 200, ScaleFactor: scale})
			e.Bind(new(gputest.Recorder))
			defer e.Close()

			e.Mount(element.Box(card, badge))
			e.Flush()
			e.SetCaps(backend.CapOutboundDrag)

			target := new(dragCapture)
			BindOutboundDrag(e, target)

			req := engine.OutboundDragRequest{
				Source:  card,
				Element: tc.element,
				Opacity: 0.65,
				Allowed: datatransfer.EffectAllowedCopy,
				Entries: []datatransfer.Entry{
					{Kind: datatransfer.KindString, Type: "text/plain", Data: "x"},
				},
			}

			if !e.drag.Outbound(req, func(datatransfer.DropEffect) {}) || !target.got {
				t.Fatal("the drag was not handed to the OS")
			}

			img := target.drag.Image
			if img == nil {
				t.Fatal("OutboundDrag.Image is nil")
			}

			if got := img.Bounds(); got.Dx() != tc.width || got.Dy() != tc.height {
				t.Errorf("image = %dx%d, want %dx%d", got.Dx(), got.Dy(), tc.width, tc.height)
			}

			if target.drag.Scale != scale {
				t.Errorf("scale = %v, want %d", target.drag.Scale, scale)
			}

			middle := img.RGBAAt(tc.width/2, tc.height/2)
			if middle.A == 0 || middle.A == 255 {
				t.Errorf("center alpha = %d, want a translucent painted pixel", middle.A)
			}
		})
	}
}
