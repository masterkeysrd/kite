package paint

import (
	"image"
	"testing"
	"time"

	"github.com/masterkeysrd/kite/gfx/style"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
	port "github.com/masterkeysrd/kite/internal/gfx"
	"github.com/masterkeysrd/kite/internal/gfx/text"
	"github.com/masterkeysrd/kite/internal/layout"
	"github.com/masterkeysrd/kite/internal/render"
)

const (
	previewCardWidth  = 120
	previewCardHeight = 40
	previewSample     = "Kite drag preview"
)

// previewCard builds a rounded, bordered card holding one line of text.
func previewCard(tb testing.TB, withText bool) (*Painter, render.Object) {
	tb.Helper()

	doc := internaldom.NewDocument()
	fonts := text.NewFontRegistry()
	painter := New(fonts)

	cardStyle := style.DefaultStyle()
	cardStyle.Background = style.Hex("#ffffff")
	cardStyle.Border = style.BorderRounded(2, style.Hex("#2060c0"), 8)
	cardStyle.Color = style.Hex("#14262e")

	el := doc.CreateElement("card")
	box := render.NewBox(el, el)
	box.SetComputed(&cardStyle)

	frag := &layout.Fragment{
		Node: box,
		Size: layout.Size{
			Width:  port.PxToUnit(previewCardWidth),
			Height: port.PxToUnit(previewCardHeight),
		},
	}

	if withText {
		frag.Children = []layout.FragmentLink{previewText(doc, fonts, box, &cardStyle)}
	}

	box.SetCachedLayout(layout.ConstraintSpace{}, frag)

	return painter, box
}

// previewText builds the text child of previewCard.
func previewText(
	doc *internaldom.Document,
	fonts *text.FontRegistry,
	parent render.Object,
	computed *style.Computed,
) layout.FragmentLink {
	shaped := text.NewShaper(fonts).ShapeGlyphs(previewSample, computed)
	line := &shaped
	clusters := []layout.ShapedCluster{
		{Bytes: []byte(previewSample), Advance: port.PxToUnit(100)},
	}
	textFrag := &layout.Fragment{
		Node:       render.NewText(doc.CreateTextNode(previewSample), nil),
		ParentNode: parent,
		Size: layout.Size{
			Width:  port.PxToUnit(100),
			Height: port.PxToUnit(20),
		},
		Text:      clusters,
		TextShape: line,
	}

	return layout.FragmentLink{
		Offset:   layout.Pt(port.PxToUnit(10), port.PxToUnit(10)),
		Fragment: textFrag,
	}
}

func alphaAt(img *image.RGBA, x, y int) uint8 { return img.RGBAAt(x, y).A }

func TestDragPreviewDimensions(t *testing.T) {
	tests := []struct {
		name          string
		scale         float32
		width, height int
	}{
		{name: "scale one", scale: 1, width: 120, height: 40},
		{name: "retina", scale: 2, width: 240, height: 80},
		{name: "zero scale defaults to one", scale: 0, width: 120, height: 40},
		{name: "clamped to the maximum", scale: 10, width: 512, height: 171},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			painter, card := previewCard(t, false)

			img := painter.DragPreview(card, tc.scale, 1, time.Time{})
			if img == nil {
				t.Fatal("DragPreview returned nil for a sized element")
			}

			got := img.Bounds()
			if got.Dx() != tc.width || got.Dy() != tc.height {
				t.Errorf("size = %dx%d, want %dx%d", got.Dx(), got.Dy(), tc.width, tc.height)
			}
		})
	}
}

func TestDragPreviewPaintsBackgroundBorderAndRoundedCorners(t *testing.T) {
	painter, card := previewCard(t, false)

	img := painter.DragPreview(card, 1, 1, time.Time{})
	if img == nil {
		t.Fatal("DragPreview returned nil")
	}

	if got := img.RGBAAt(60, 20); got.A != 255 || got.R < 250 || got.G < 250 || got.B < 250 {
		t.Errorf("background pixel = %+v, want opaque white", got)
	}

	border := img.RGBAAt(60, 0)
	if border.A != 255 || border.B <= border.R {
		t.Errorf("top border pixel = %+v, want opaque blue", border)
	}

	if corner := alphaAt(img, 0, 0); corner != 0 {
		t.Errorf("rounded corner alpha = %d, want transparent", corner)
	}
}

func TestDragPreviewPaintsText(t *testing.T) {
	plain, card := previewCard(t, false)
	withText, textCard := previewCard(t, true)

	blank := plain.DragPreview(card, 2, 1, time.Time{})
	inked := withText.DragPreview(textCard, 2, 1, time.Time{})

	if blank == nil || inked == nil {
		t.Fatal("DragPreview returned nil")
	}

	if string(blank.Pix) == string(inked.Pix) {
		t.Error("text left the preview identical to the card without text")
	}
}

func TestDragPreviewAppliesOpacityAsOneGroup(t *testing.T) {
	painter, card := previewCard(t, false)

	img := painter.DragPreview(card, 1, 0.5, time.Time{})
	if img == nil {
		t.Fatal("DragPreview returned nil")
	}

	got := img.RGBAAt(60, 20)
	if got.A < 126 || got.A > 129 {
		t.Errorf("faded alpha = %d, want about 128", got.A)
	}

	if got.R > got.A || got.G > got.A || got.B > got.A {
		t.Errorf("pixel %+v is not premultiplied", got)
	}
}

func TestDragPreviewIsNilWithoutArea(t *testing.T) {
	painter, card := previewCard(t, false)

	if img := painter.DragPreview(nil, 1, 1, time.Time{}); img != nil {
		t.Error("DragPreview(nil) returned an image")
	}

	el := internaldom.NewDocument().CreateElement("empty")
	empty := render.NewBox(el, el)
	if img := painter.DragPreview(empty, 1, 1, time.Time{}); img != nil {
		t.Error("DragPreview of an unlaid-out object returned an image")
	}

	card.(*render.Box).SetCachedLayout(layout.ConstraintSpace{}, &layout.Fragment{Node: card})

	if img := painter.DragPreview(card, 1, 1, time.Time{}); img != nil {
		t.Error("DragPreview of a zero-size fragment returned an image")
	}
}

func BenchmarkDragPreview(b *testing.B) {
	painter, card := previewCard(b, true)
	painter.DragPreview(card, 2, 0.65, time.Time{})

	b.ReportAllocs()
	b.ResetTimer()

	for range b.N {
		painter.DragPreview(card, 2, 0.65, time.Time{})
	}
}
