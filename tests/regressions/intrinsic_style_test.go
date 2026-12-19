// Package regressions – Intrinsic Style Layer regression tests (TSK-022).
//
// These tests verify that UA-mandated properties set via IntrinsicStyle()
// resist author overrides and are honoured end-to-end through the full engine
// pipeline (sync → style → layout → paint).
package regressions

import (
	"image/color"
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
	"github.com/masterkeysrd/kite/internal/render"
	"github.com/masterkeysrd/kite/term"
	"github.com/masterkeysrd/kite/term/backend/headless"
	"github.com/masterkeysrd/kite/term/element"
	"github.com/masterkeysrd/kite/term/style"
)

// ---------------------------------------------------------------------------
// intrinsicClipElement — a minimal replaced-element stub for regression tests
// ---------------------------------------------------------------------------

// intrinsicClipElement is a test element that UA-forces OverflowX:Clip via
// IntrinsicStyle(), modelling a replaced element like <input>. It also serves
// as a render.CustomObjectProvider to get its own render.Box.
type intrinsicClipElement struct {
	internaldom.ElementStorage
	rawStyle style.Style
}

func newIntrinsicClipElement(doc dom.Document, rawStyle style.Style) *intrinsicClipElement {
	e := &intrinsicClipElement{rawStyle: rawStyle}
	e.ElementStorage = internaldom.NewElement(doc, "clip-input", e)

	return e
}

func (e *intrinsicClipElement) RawStyle() style.Style     { return e.rawStyle }
func (e *intrinsicClipElement) DefaultStyle() style.Style { return style.S() }
func (e *intrinsicClipElement) IntrinsicStyle() style.Style {
	return style.S().OverflowX(style.OverflowClip)
}
func (e *intrinsicClipElement) IsDirtyStyle() bool { return false }

var _ render.CustomObjectProvider = (*intrinsicClipElement)(nil)

func (e *intrinsicClipElement) CreateRenderObject() render.Object {
	return render.NewBox(e, e)
}

// ---------------------------------------------------------------------------
// TestIntrinsicStyle_OverflowClipResistsAuthorOverride
// ---------------------------------------------------------------------------

// TestIntrinsicStyle_OverflowClipResistsAuthorOverride verifies that an
// element with intrinsic OverflowX:Clip resists an author attempt to set
// OverflowX:Visible. Content placed outside the element's content box must be
// clipped in the output framebuffer.
func TestIntrinsicStyle_OverflowClipResistsAuthorOverride(t *testing.T) {
	b := headless.New(40, 5)
	eng := term.New(b)
	defer eng.Stop()

	// Author tries to set OverflowX:Visible — intrinsic layer must override.
	doc := term.NewDocument()
	clipEl := newIntrinsicClipElement(doc, style.S().Width(style.Cells(10)).Height(style.Cells(1)).OverflowX(style.OverflowVisible))

	// Child: 30-cell wide red box — would spill without clipping.
	child := element.Box().Style(style.S().Width(style.Cells(30)).Height(style.Cells(1)).Background(color.RGBA{255, 0, 0, 255}))

	// Connect: clipEl → child using the DOM node directly.
	clipEl.AppendChild(child)

	// Wrap in a root box.
	root := doc.CreateElement("root")
	root.AppendChild(clipEl)
	eng.Mount(root)

	eng.Frame()
	fr := b.LastFrame()
	if fr.Surface == nil {
		t.Fatal("no frame surface produced")
	}

	// Verify the intrinsic clip won: cells 0..9 may have red, cells 10+ must not.
	for x := 10; x < 30; x++ {
		cell := fr.Surface.CellAt(x, 0)
		if cell.Bg == (color.RGBA{255, 0, 0, 255}) {
			t.Errorf("cell (%d,0): intrinsic OverflowX:Clip was bypassed — red content leaked outside the 10-cell boundary", x)
		}
	}
}
