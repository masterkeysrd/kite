package wayland

import (
	"bytes"
	"testing"
)

func TestCSDHitTest(t *testing.T) {
	const w, h = 400, 300

	tests := []struct {
		name      string
		x, y      float32
		resizable bool
		maximized bool
		want      csdHitZone
		wantEdge  uint32
		wantCur   string
	}{
		{"out of bounds negative", -1, 10, true, false, csdHitNone, 0, "default"},
		{"out of bounds past right", w, 10, true, false, csdHitNone, 0, "default"},
		{"out of bounds past bottom", 10, h, true, false, csdHitNone, 0, "default"},
		{"content area", 200, 150, true, false, csdHitNone, 0, "default"},
		{"titlebar move", 100, 18, true, false, csdHitMove, 0, "default"},
		{"close button", w - 18, 18, true, false, csdHitClose, 0, "default"},
		{"maximize button", float32(w - csdButtonWidth - 18), 18, true, false, csdHitMaximize, 0, "default"},
		{"minimize button", float32(w - 2*csdButtonWidth - 18), 18, true, false, csdHitMinimize, 0, "default"},
		{"non-resizable hides maximize, shifts minimize", float32(w - csdButtonWidth - 18), 18, false, false, csdHitMinimize, 0, "default"},
		{"non-resizable left of minimize is move", float32(w - 2*csdButtonWidth - 18), 18, false, false, csdHitMove, 0, "default"},

		// Resize edges & corners when resizable && !maximized.
		{"top edge", 200, 1, true, false, csdHitResizeTop, 1, "ns-resize"},
		{"bottom edge", 200, h - 1, true, false, csdHitResizeBottom, 2, "ns-resize"},
		{"left edge", 1, 150, true, false, csdHitResizeLeft, 4, "ew-resize"},
		{"right edge", w - 1, 150, true, false, csdHitResizeRight, 8, "ew-resize"},
		{"top-left corner", 2, 2, true, false, csdHitResizeTopLeft, 5, "nwse-resize"},
		{"bottom-left corner", 2, h - 2, true, false, csdHitResizeBottomLeft, 6, "nesw-resize"},
		{"top-right corner", w - 2, 2, true, false, csdHitResizeTopRight, 9, "nesw-resize"},
		{"bottom-right corner", w - 2, h - 2, true, false, csdHitResizeBottomRight, 10, "nwse-resize"},

		// Disabled resize when maximized or !resizable.
		{"top edge maximized is move", 200, 1, true, true, csdHitMove, 0, "default"},
		{"bottom edge maximized is none", 200, h - 1, true, true, csdHitNone, 0, "default"},
		{"top edge non-resizable is move", 200, 1, false, false, csdHitMove, 0, "default"},
		{"close button when maximized", w - 10, 10, true, true, csdHitClose, 0, "default"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := csdHitTest(tc.x, tc.y, w, h, tc.resizable, tc.maximized)
			if got != tc.want {
				t.Errorf("csdHitTest(%v,%v) = %v, want %v", tc.x, tc.y, got, tc.want)
			}
			if edge := got.resizeEdge(); edge != tc.wantEdge {
				t.Errorf("resizeEdge() = %d, want %d", edge, tc.wantEdge)
			}
			if cur := got.cursorShapeName(); cur != tc.wantCur {
				t.Errorf("cursorShapeName() = %q, want %q", cur, tc.wantCur)
			}
			if len(got.cursorNames()) == 0 {
				t.Error("cursorNames() returned empty slice")
			}
		})
	}
}

func TestCSDGeometryHelpers(t *testing.T) {
	if csdTitlebarHeight != 38 || csdButtonWidth != 36 || csdButtonHeight != 38 || csdCornerRadius != 10 {
		t.Fatalf("unexpected CSD constants: h=%d bw=%d bh=%d r=%d",
			csdTitlebarHeight, csdButtonWidth, csdButtonHeight, csdCornerRadius)
	}

	gx, gy, gw, gh := csdWindowGeometry(640, 480, false)
	if gx != 0 || gy != -csdTitlebarHeight || gw != 640 || gh != 480+csdTitlebarHeight {
		t.Errorf("csdWindowGeometry(640,480,false) = (%d,%d,%d,%d), want (0,%d,640,%d)",
			gx, gy, gw, gh, -csdTitlebarHeight, 480+csdTitlebarHeight)
	}

	gx, gy, gw, gh = csdWindowGeometry(0, 0, true)
	if gx != 0 || gy != -csdTitlebarHeight || gw != 1 || gh != 1+csdTitlebarHeight {
		t.Errorf("csdWindowGeometry(0,0,true) = (%d,%d,%d,%d), want clamped (0,%d,1,%d)",
			gx, gy, gw, gh, -csdTitlebarHeight, 1+csdTitlebarHeight)
	}

	cw, ch := csdContentSize(800, 600)
	if cw != 800 || ch != 600-csdTitlebarHeight {
		t.Errorf("csdContentSize(800,600) = (%d,%d), want (800,%d)", cw, ch, 600-csdTitlebarHeight)
	}
	cw, ch = csdContentSize(200, 20)
	if cw != 200 || ch != 1 {
		t.Errorf("csdContentSize(200,20) = (%d,%d), want (200,1)", cw, ch)
	}
	cw, ch = csdContentSize(0, 0)
	if cw != 0 || ch != 0 {
		t.Errorf("csdContentSize(0,0) = (%d,%d), want (0,0)", cw, ch)
	}
}

func TestRenderCSDTitlebar(t *testing.T) {
	w, h := 480, int(csdTitlebarHeight)
	bufDarkFocused := make([]byte, w*h*4)
	// Pre-fill with non-zero bytes to verify rounded corners clear outside pixels.
	for i := range bufDarkFocused {
		bufDarkFocused[i] = 0xAA
	}
	bufDarkUnfocused := make([]byte, w*h*4)
	bufLightFocused := make([]byte, w*h*4)
	bufLightUnfocused := make([]byte, w*h*4)
	bufNoTitle := make([]byte, w*h*4)
	bufCloseHover := make([]byte, w*h*4)
	bufMaximized := make([]byte, w*h*4)

	renderCSDTitlebar(bufDarkFocused, w, h, 1, "Kite Window", true, csdHitNone, true, true, false)
	renderCSDTitlebar(bufDarkUnfocused, w, h, 1, "Kite Window", true, csdHitNone, false, true, false)
	renderCSDTitlebar(bufLightFocused, w, h, 1, "Kite Window", false, csdHitNone, true, true, false)
	renderCSDTitlebar(bufLightUnfocused, w, h, 1, "Kite Window", false, csdHitNone, false, true, false)
	renderCSDTitlebar(bufNoTitle, w, h, 1, "", true, csdHitNone, true, true, false)
	renderCSDTitlebar(bufCloseHover, w, h, 1, "Kite Window", true, csdHitClose, true, true, false)
	renderCSDTitlebar(bufMaximized, w, h, 1, "Kite Window", true, csdHitNone, true, true, true)

	if bytes.Equal(bufDarkFocused, bufDarkUnfocused) {
		t.Error("expected focused and unfocused dark titlebars to differ")
	}
	if bytes.Equal(bufLightFocused, bufLightUnfocused) {
		t.Error("expected focused and unfocused light titlebars to differ")
	}
	if bytes.Equal(bufDarkFocused, bufLightFocused) {
		t.Error("expected dark and light titlebars to differ")
	}
	if bytes.Equal(bufDarkFocused, bufNoTitle) {
		t.Error("expected title text to render pixels into buffer")
	}
	if bytes.Equal(bufDarkFocused, bufCloseHover) {
		t.Error("expected close hover to change button pixels")
	}

	// Verify rounded top corners when !maximized vs square corners when maximized.
	if got := bufDarkFocused[0:4]; got[0] != 0 || got[1] != 0 || got[2] != 0 || got[3] != 0 {
		t.Errorf("top-left pixel (!maximized) = %v, want [0 0 0 0]", got)
	}
	tr := (w - 1) * 4
	if got := bufDarkFocused[tr : tr+4]; got[0] != 0 || got[1] != 0 || got[2] != 0 || got[3] != 0 {
		t.Errorf("top-right pixel (!maximized) = %v, want [0 0 0 0]", got)
	}
	if got := bufMaximized[3]; got != 255 {
		t.Errorf("top-left alpha (maximized) = %d, want 255", got)
	}
	if got := bufMaximized[tr+3]; got != 255 {
		t.Errorf("top-right alpha (maximized) = %d, want 255", got)
	}
	// Bottom corners remain square even when !maximized.
	bl := ((h - 1) * w) * 4
	if got := bufDarkFocused[bl+3]; got != 255 {
		t.Errorf("bottom-left alpha (!maximized) = %d, want 255", got)
	}

	// Verify centered title text rendered non-empty pixels in the center band and respected margins.
	centerTextChanged := false
	for y := 8; y < h-8; y++ {
		for x := w/2 - 40; x < w/2+40; x++ {
			i := (y*w + x) * 4
			if !bytes.Equal(bufDarkFocused[i:i+4], bufNoTitle[i:i+4]) {
				centerTextChanged = true
				break
			}
		}
		if centerTextChanged {
			break
		}
	}
	if !centerTextChanged {
		t.Error("expected centered title text to modify pixels in center title band")
	}

	// Verify maximize vs restore icon pixels differ inside the maximize button slot.
	_, maxRect, _, buttonsLeft := csdButtonLayout(int32(w), true)
	maxIconDiff := false
	for y := 10; y < h-10; y++ {
		for x := int(maxRect.x) + 8; x < int(maxRect.x+maxRect.w)-8; x++ {
			i := (y*w + x) * 4
			if !bytes.Equal(bufDarkFocused[i:i+4], bufMaximized[i:i+4]) {
				maxIconDiff = true
				break
			}
		}
		if maxIconDiff {
			break
		}
	}
	if !maxIconDiff {
		t.Error("expected maximize and restore icons to differ inside maximize button slot")
	}

	// Verify close hover circular pill has #E04848 (BGR = 0x48, 0x48, 0xE0, 0xFF) inside the pill
	// (e.g. above the centered X stroke at py=10) and white X at center.
	px := w - int(csdButtonWidth)/2
	py := 10
	idx := (py*w + px) * 4
	if bufCloseHover[idx+0] != 0x48 || bufCloseHover[idx+1] != 0x48 || bufCloseHover[idx+2] != 0xE0 || bufCloseHover[idx+3] != 0xFF {
		t.Errorf("close hover pill pixel at (%d,%d) = [B=%d G=%d R=%d A=%d], want [72 72 224 255]",
			px, py, bufCloseHover[idx+0], bufCloseHover[idx+1], bufCloseHover[idx+2], bufCloseHover[idx+3])
	}
	// Outside the 24px circular pill (e.g. top-left corner of the close button slot at py=3) should still be titlebar bg.
	outsideIdx := (3*w + (w - int(csdButtonWidth) + 2)) * 4
	pal := getCSDPalette(true, true)
	if bufCloseHover[outsideIdx+0] != pal.bg.b || bufCloseHover[outsideIdx+1] != pal.bg.g ||
		bufCloseHover[outsideIdx+2] != pal.bg.r || bufCloseHover[outsideIdx+3] != pal.bg.a {
		t.Errorf("pixel outside close circle pill = %v, want bg %v", bufCloseHover[outsideIdx:outsideIdx+4], pal.bg)
	}

	// Verify bottom 1px hairline divider color at (0, h-1).
	divIdx := ((h - 1) * w) * 4
	if bufDarkFocused[divIdx+0] != pal.divider.b || bufDarkFocused[divIdx+1] != pal.divider.g ||
		bufDarkFocused[divIdx+2] != pal.divider.r || bufDarkFocused[divIdx+3] != pal.divider.a {
		t.Errorf("bottom divider pixel = %v, want %v", bufDarkFocused[divIdx:divIdx+4], pal.divider)
	}

	// Verify narrow truncation does not bleed into left margin (<14px) or button gap (>= buttonsLeft-14).
	bufTrunc := make([]byte, 240*h*4)
	bufTruncNoTitle := make([]byte, 240*h*4)
	_, _, _, narrowButtonsLeft := csdButtonLayout(240, true)
	renderCSDTitlebar(bufTrunc, 240, h, 1, "A very long window title that must truncate cleanly with ellipsis", true, csdHitNone, true, true, false)
	renderCSDTitlebar(bufTruncNoTitle, 240, h, 1, "", true, csdHitNone, true, true, false)
	for y := 4; y < h-2; y++ {
		for x := 0; x < 12; x++ {
			i := (y*240 + x) * 4
			if !bytes.Equal(bufTrunc[i:i+4], bufTruncNoTitle[i:i+4]) {
				t.Fatalf("text bled into left margin at (%d,%d)", x, y)
			}
		}
		for x := int(narrowButtonsLeft) - 12; x < int(narrowButtonsLeft); x++ {
			i := (y*240 + x) * 4
			if !bytes.Equal(bufTrunc[i:i+4], bufTruncNoTitle[i:i+4]) {
				t.Fatalf("text bled into button gap at (%d,%d)", x, y)
			}
		}
	}
	_ = buttonsLeft

	// Verify HiDPI 2x, narrow ellipsis, and malformed buffer sizes do not panic.
	buf2x := make([]byte, (w*2)*(h*2)*4)
	renderCSDTitlebar(buf2x, w*2, h*2, 2, "A very long window title that must clip cleanly with ellipsis", false, csdHitMaximize, true, true, false)
	if buf2x[3] != 0 {
		t.Errorf("HiDPI 2x top-left alpha = %d, want 0", buf2x[3])
	}
	bufNarrow := make([]byte, 90*h*4)
	renderCSDTitlebar(bufNarrow, 90, h, 1, "LongTitle", true, csdHitMinimize, true, false, false)
	renderCSDTitlebar(nil, 100, h, 1, "short", true, csdHitNone, true, true, false)
	renderCSDTitlebar(make([]byte, 16), 0, 0, 0, "zero", true, csdHitNone, true, true, false)
}

func BenchmarkCSDHitTest(b *testing.B) {
	b.ReportAllocs()
	var sink csdHitZone
	for b.Loop() {
		sink = csdHitTest(1260, 18, 1280, float32(csdTitlebarHeight), true, false)
	}
	_ = sink
}

func BenchmarkRenderCSDTitlebar(b *testing.B) {
	b.Run("1280x38_1x", func(b *testing.B) {
		h := int(csdTitlebarHeight)
		buf := make([]byte, 1280*h*4)
		renderCSDTitlebar(buf, 1280, h, 1, "Kite Dashboard — Wayland", true, csdHitClose, true, true, false)
		b.ResetTimer()
		b.ReportAllocs()
		for b.Loop() {
			renderCSDTitlebar(buf, 1280, h, 1, "Kite Dashboard — Wayland", true, csdHitClose, true, true, false)
		}
	})
	b.Run("2560x76_2x", func(b *testing.B) {
		h := int(csdTitlebarHeight) * 2
		buf := make([]byte, 2560*h*4)
		renderCSDTitlebar(buf, 2560, h, 2, "Kite Dashboard — Wayland", true, csdHitClose, true, true, false)
		b.ResetTimer()
		b.ReportAllocs()
		for b.Loop() {
			renderCSDTitlebar(buf, 2560, h, 2, "Kite Dashboard — Wayland", true, csdHitClose, true, true, false)
		}
	})
}
