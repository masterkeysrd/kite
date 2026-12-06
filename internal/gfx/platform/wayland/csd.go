package wayland

import (
	"image"
	"math"
	"strings"
	"sync"
	"unicode/utf8"

	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gomedium"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

const (
	csdTitlebarHeight int32 = 38
	csdBorderWidth    int32 = 4
	csdCornerWidth    int32 = 8
	csdButtonWidth    int32 = 36
	csdButtonHeight   int32 = 38
	csdCornerRadius   int32 = 10
)

// Wayland xdg_toplevel_resize_edge values from xdg-shell.xml.
const (
	xdgResizeEdgeNone        uint32 = 0
	xdgResizeEdgeTop         uint32 = 1
	xdgResizeEdgeBottom      uint32 = 2
	xdgResizeEdgeLeft        uint32 = 4
	xdgResizeEdgeTopLeft     uint32 = 5
	xdgResizeEdgeBottomLeft  uint32 = 6
	xdgResizeEdgeRight       uint32 = 8
	xdgResizeEdgeTopRight    uint32 = 9
	xdgResizeEdgeBottomRight uint32 = 10
)

type csdHitZone uint8

const (
	csdHitNone csdHitZone = iota
	csdHitMove
	csdHitClose
	csdHitMaximize
	csdHitMinimize
	csdHitResizeTop
	csdHitResizeBottom
	csdHitResizeLeft
	csdHitResizeTopLeft
	csdHitResizeBottomLeft
	csdHitResizeRight
	csdHitResizeTopRight
	csdHitResizeBottomRight
)

func (h csdHitZone) isResize() bool {
	return h >= csdHitResizeTop && h <= csdHitResizeBottomRight
}

func (h csdHitZone) resizeEdge() uint32 {
	switch h {
	case csdHitResizeTop:
		return xdgResizeEdgeTop
	case csdHitResizeBottom:
		return xdgResizeEdgeBottom
	case csdHitResizeLeft:
		return xdgResizeEdgeLeft
	case csdHitResizeTopLeft:
		return xdgResizeEdgeTopLeft
	case csdHitResizeBottomLeft:
		return xdgResizeEdgeBottomLeft
	case csdHitResizeRight:
		return xdgResizeEdgeRight
	case csdHitResizeTopRight:
		return xdgResizeEdgeTopRight
	case csdHitResizeBottomRight:
		return xdgResizeEdgeBottomRight
	default:
		return xdgResizeEdgeNone
	}
}

func (h csdHitZone) cursorShapeName() string {
	switch h {
	case csdHitResizeLeft, csdHitResizeRight:
		return "ew-resize"
	case csdHitResizeTop, csdHitResizeBottom:
		return "ns-resize"
	case csdHitResizeTopLeft, csdHitResizeBottomRight:
		return "nwse-resize"
	case csdHitResizeTopRight, csdHitResizeBottomLeft:
		return "nesw-resize"
	default:
		return "default"
	}
}

func (h csdHitZone) cursorNames() []string {
	switch h {
	case csdHitResizeLeft, csdHitResizeRight:
		return []string{"ew-resize", "sb_h_double_arrow"}
	case csdHitResizeTop, csdHitResizeBottom:
		return []string{"ns-resize", "sb_v_double_arrow"}
	case csdHitResizeTopLeft, csdHitResizeBottomRight:
		return []string{"nwse-resize", "bd_double_arrow", "top_left_corner", "bottom_right_corner"}
	case csdHitResizeTopRight, csdHitResizeBottomLeft:
		return []string{"nesw-resize", "fd_double_arrow", "top_right_corner", "bottom_left_corner"}
	default:
		return []string{"default", "left_ptr"}
	}
}

type csdRect struct {
	x, y, w, h int32
}

func (r csdRect) contains(px, py float32) bool {
	return r.w > 0 && r.h > 0 && px >= float32(r.x) && px < float32(r.x+r.w) && py >= float32(r.y) && py < float32(r.y+r.h)
}

// csdButtonLayout computes titlebar button rectangles from right to left.
func csdButtonLayout(width int32, resizable bool) (minRect, maxRect, closeRect csdRect, buttonsLeft int32) {
	if width <= 0 {
		return csdRect{}, csdRect{}, csdRect{}, 0
	}
	right := width
	take := func() csdRect {
		if right <= 0 {
			return csdRect{}
		}
		x := right - csdButtonWidth
		w := csdButtonWidth
		if x < 0 {
			w = right
			x = 0
		}
		right = x
		return csdRect{x: x, y: 0, w: w, h: csdButtonHeight}
	}

	closeRect = take()
	if resizable {
		maxRect = take()
	}
	minRect = take()
	return minRect, maxRect, closeRect, right
}

// csdHitTest classifies a pointer position in frame coordinates [0, width) x [0, height).
func csdHitTest(x, y, width, height float32, resizable, maximized bool) csdHitZone {
	if width <= 0 || height <= 0 || x < 0 || y < 0 || x >= width || y >= height {
		return csdHitNone
	}

	bw := float32(csdBorderWidth)
	cw := float32(csdCornerWidth)
	tbH := float32(csdTitlebarHeight)

	if resizable && !maximized {
		onTop := y < bw
		onBottom := height > tbH && y >= height-bw
		onLeft := x < bw
		onRight := x >= width-bw

		if onTop {
			if x < cw {
				return csdHitResizeTopLeft
			}
			if x >= width-cw {
				return csdHitResizeTopRight
			}
			return csdHitResizeTop
		}
		if onBottom {
			if x < cw {
				return csdHitResizeBottomLeft
			}
			if x >= width-cw {
				return csdHitResizeBottomRight
			}
			return csdHitResizeBottom
		}
		if onLeft && y >= tbH {
			if y >= height-cw {
				return csdHitResizeBottomLeft
			}
			return csdHitResizeLeft
		}
		if onRight && y >= tbH {
			if y >= height-cw {
				return csdHitResizeBottomRight
			}
			return csdHitResizeRight
		}
	}

	if y < tbH {
		minRect, maxRect, closeRect, _ := csdButtonLayout(int32(width), resizable)
		if closeRect.contains(x, y) {
			return csdHitClose
		}
		if resizable && maxRect.contains(x, y) {
			return csdHitMaximize
		}
		if minRect.contains(x, y) {
			return csdHitMinimize
		}
		if resizable && !maximized && x < bw {
			if y < cw {
				return csdHitResizeTopLeft
			}
			return csdHitResizeLeft
		}
		return csdHitMove
	}

	return csdHitNone
}

// csdWindowGeometry returns (x, y, w, h) for xdg_surface::set_window_geometry.
// The titlebar subsurface lives at (0, -csdTitlebarHeight) above the content surface.
func csdWindowGeometry(contentW, contentH int32, _ bool) (x, y, w, h int32) {
	if contentW < 1 {
		contentW = 1
	}
	if contentH < 1 {
		contentH = 1
	}
	return 0, -csdTitlebarHeight, contentW, contentH + csdTitlebarHeight
}

// csdContentSize converts an xdg_toplevel configure size into content dimensions.
func csdContentSize(configuredW, configuredH int32) (contentW, contentH int32) {
	if configuredW <= 0 || configuredH <= 0 {
		return 0, 0
	}
	contentW = configuredW
	contentH = configuredH - csdTitlebarHeight
	if contentH < 1 {
		contentH = 1
	}
	return contentW, contentH
}

func csdIntScale(scale float32) int {
	if scale <= 1 {
		return 1
	}
	s := int(math.Ceil(float64(scale)))
	if s < 1 {
		return 1
	}
	return s
}

type csdColor struct {
	r, g, b, a uint8
}

type csdPalette struct {
	bg           csdColor
	fg           csdColor
	divider      csdColor
	topHighlight csdColor
	buttonRest   csdColor
	buttonHover  csdColor
	closeHover   csdColor
	closeFg      csdColor
}

func getCSDPalette(dark, focused bool) csdPalette {
	if dark {
		if focused {
			return csdPalette{
				bg:           csdColor{0x2E, 0x2E, 0x32, 255},
				fg:           csdColor{0xF0, 0xF0, 0xF2, 255},
				divider:      csdColor{0x1C, 0x1C, 0x1F, 255},
				topHighlight: csdColor{0x3C, 0x3C, 0x42, 255},
				buttonRest:   csdColor{0x3D, 0x3D, 0x42, 255},
				buttonHover:  csdColor{0x4D, 0x4D, 0x54, 255},
				closeHover:   csdColor{0xE0, 0x48, 0x48, 255},
				closeFg:      csdColor{255, 255, 255, 255},
			}
		}
		return csdPalette{
			bg:           csdColor{0x24, 0x24, 0x28, 255},
			fg:           csdColor{0x9A, 0x9A, 0xA2, 255},
			divider:      csdColor{0x1C, 0x1C, 0x1F, 255},
			topHighlight: csdColor{0x2D, 0x2D, 0x33, 255},
			buttonRest:   csdColor{0x2E, 0x2E, 0x34, 255},
			buttonHover:  csdColor{0x3D, 0x3D, 0x44, 255},
			closeHover:   csdColor{0xE0, 0x48, 0x48, 255},
			closeFg:      csdColor{255, 255, 255, 255},
		}
	}
	if focused {
		return csdPalette{
			bg:           csdColor{0xF6, 0xF6, 0xF7, 255},
			fg:           csdColor{0x24, 0x24, 0x28, 255},
			divider:      csdColor{0xD6, 0xD6, 0xDA, 255},
			topHighlight: csdColor{0xFF, 0xFF, 0xFF, 255},
			buttonRest:   csdColor{0xE6, 0xE6, 0xEA, 255},
			buttonHover:  csdColor{0xDA, 0xDA, 0xE0, 255},
			closeHover:   csdColor{0xE0, 0x48, 0x48, 255},
			closeFg:      csdColor{255, 255, 255, 255},
		}
	}
	return csdPalette{
		bg:           csdColor{0xEB, 0xEB, 0xED, 255},
		fg:           csdColor{0x7A, 0x7A, 0x82, 255},
		divider:      csdColor{0xD6, 0xD6, 0xDA, 255},
		topHighlight: csdColor{0xF4, 0xF4, 0xF6, 255},
		buttonRest:   csdColor{0xDF, 0xDF, 0xE4, 255},
		buttonHover:  csdColor{0xD3, 0xD3, 0xDA, 255},
		closeHover:   csdColor{0xE0, 0x48, 0x48, 255},
		closeFg:      csdColor{255, 255, 255, 255},
	}
}

var (
	csdFontOnce sync.Once
	csdFont     *opentype.Font
	csdFontErr  error

	csdFacesMu sync.Mutex
	csdFaces   = make(map[int]font.Face)
)

func getLockedCSDFace(scale int) (font.Face, bool) {
	csdFontOnce.Do(func() {
		csdFont, csdFontErr = opentype.Parse(gomedium.TTF)
	})
	if csdFontErr != nil || csdFont == nil {
		return nil, false
	}
	csdFacesMu.Lock()
	face := csdFaces[scale]
	if face == nil {
		var err error
		face, err = opentype.NewFace(csdFont, &opentype.FaceOptions{
			Size:    13 * float64(scale),
			DPI:     72,
			Hinting: font.HintingFull,
		})
		if err != nil {
			csdFacesMu.Unlock()
			return nil, false
		}
		csdFaces[scale] = face
	}
	return face, true
}

// renderCSDTitlebar renders the titlebar into an ARGB8888 (little-endian [B, G, R, A]) buffer.
func renderCSDTitlebar(dst []byte, widthPx, heightPx int, scale int, title string, dark bool, hover csdHitZone, focused bool, resizable bool, maximized bool) {
	if widthPx <= 0 || heightPx <= 0 || len(dst) < widthPx*heightPx*4 {
		return
	}
	if scale < 1 {
		scale = 1
	}

	pal := getCSDPalette(dark, focused)
	dividerH := min(scale, heightPx)
	highlightH := min(scale, max(0, heightPx-dividerH))
	bh := heightPx - dividerH

	var radius float64
	if !maximized {
		radius = float64(int(csdCornerRadius) * scale)
		maxR := min(float64(widthPx)*0.5, float64(heightPx))
		if radius > maxR {
			radius = maxR
		}
	}

	csdFillTitlebarBackground(dst, widthPx, heightPx, highlightH, dividerH, radius, pal)

	logicalW := int32(widthPx / scale)
	if logicalW < 1 {
		logicalW = 1
	}
	minRect, maxRect, closeRect, buttonsLeft := csdButtonLayout(logicalW, resizable)

	drawButton := func(r csdRect, zone csdHitZone, kind int) {
		if r.w <= 0 || r.h <= 0 {
			return
		}
		bx := int(r.x) * scale
		bw := int(r.w) * scale
		if bx+bw > widthPx {
			bw = widthPx - bx
		}
		if bw <= 0 || bh <= 0 {
			return
		}

		pillCol := pal.buttonRest
		fg := pal.fg
		if hover == zone {
			if zone == csdHitClose {
				pillCol = pal.closeHover
				fg = pal.closeFg
			} else {
				pillCol = pal.buttonHover
			}
		}

		cx := float64(bx) + float64(bw)*0.5
		cy := float64(bh) * 0.5
		pillR := 12.0 * float64(scale)
		if maxPillR := float64(min(bw, bh)) * 0.48; pillR > maxPillR {
			pillR = maxPillR
		}
		if pillR > 0 {
			csdFillCircleAA(dst, widthPx, bh, cx, cy, pillR, pillCol)
		}

		s := float64(scale)
		stroke := 1.4 * s

		switch kind {
		case 0: // Minimize
			half := 4.0 * s
			csdDrawLineAA(dst, widthPx, bh, cx-half, cy, cx+half, cy, stroke, fg)
		case 1: // Maximize / Restore
			if maximized {
				csdDrawRestoreIcon(dst, widthPx, bh, cx, cy, s, stroke, fg)
			} else {
				csdStrokeRoundedRectAA(dst, widthPx, bh, cx, cy, 4.0*s, 4.0*s, 1.0*s, stroke, fg)
			}
		case 2: // Close
			csdDrawCloseIcon(dst, widthPx, bh, cx, cy, 3.8*s, stroke, fg)
		}
	}

	drawButton(minRect, csdHitMinimize, 0)
	if resizable {
		drawButton(maxRect, csdHitMaximize, 1)
	}
	drawButton(closeRect, csdHitClose, 2)

	csdDrawTitleText(dst, widthPx, bh, scale, title, int(buttonsLeft)*scale, pal.fg)
}

func csdFillTitlebarBackground(dst []byte, widthPx, heightPx, highlightH, dividerH int, radius float64, pal csdPalette) {
	cornerMaxX := 0
	if radius > 0 {
		cornerMaxX = min(widthPx/2, int(math.Ceil(radius+0.5)))
	}
	rightStart := widthPx - cornerMaxX

	for y := range heightPx {
		var rowCol csdColor
		switch {
		case y < highlightH:
			rowCol = pal.topHighlight
		case y >= heightPx-dividerH:
			rowCol = pal.divider
		default:
			rowCol = pal.bg
		}

		rowOff := y * widthPx * 4
		py := float64(y) + 0.5
		if radius <= 0 || py >= radius+0.5 {
			csdFillRowOpaque(dst[rowOff:rowOff+widthPx*4], rowCol)
			continue
		}

		// Left rounded corner.
		for x := 0; x < cornerMaxX; x++ {
			px := float64(x) + 0.5
			dist := math.Hypot(radius-px, radius-py) - radius
			csdWritePremulCoverage(dst, rowOff+x*4, rowCol, 0.5-dist)
		}

		// Middle opaque span.
		if rightStart > cornerMaxX {
			csdFillRowOpaque(dst[rowOff+cornerMaxX*4:rowOff+rightStart*4], rowCol)
		}

		// Right rounded corner.
		rx := float64(widthPx) - radius
		for x := max(cornerMaxX, rightStart); x < widthPx; x++ {
			px := float64(x) + 0.5
			dist := math.Hypot(px-rx, radius-py) - radius
			csdWritePremulCoverage(dst, rowOff+x*4, rowCol, 0.5-dist)
		}
	}
}

func csdFillRowOpaque(row []byte, col csdColor) {
	for i := 0; i < len(row); i += 4 {
		row[i+0] = col.b
		row[i+1] = col.g
		row[i+2] = col.r
		row[i+3] = col.a
	}
}

func csdWritePremulCoverage(dst []byte, idx int, col csdColor, cov float64) {
	if cov <= 0 {
		dst[idx+0] = 0
		dst[idx+1] = 0
		dst[idx+2] = 0
		dst[idx+3] = 0
		return
	}
	if cov >= 1 {
		dst[idx+0] = col.b
		dst[idx+1] = col.g
		dst[idx+2] = col.r
		dst[idx+3] = col.a
		return
	}
	a := (float64(col.a) / 255.0) * cov
	dst[idx+0] = uint8(math.Round(float64(col.b) * a))
	dst[idx+1] = uint8(math.Round(float64(col.g) * a))
	dst[idx+2] = uint8(math.Round(float64(col.r) * a))
	dst[idx+3] = uint8(math.Round(255.0 * a))
}

func csdDrawTitleText(dst []byte, widthPx, bh, scale int, title string, buttonsLeftPx int, col csdColor) {
	title = strings.TrimSpace(title)
	if title == "" || bh <= 0 {
		return
	}
	leftMargin := 14 * scale
	rightLimit := buttonsLeftPx - 14*scale
	availW := rightLimit - leftMargin
	if availW <= 0 {
		return
	}

	face, ok := getLockedCSDFace(scale)
	if !ok {
		return
	}
	defer csdFacesMu.Unlock()

	availFixed := fixed.I(availW)
	adv := csdMeasureString(face, title)
	drawBytes := len(title)
	useEllipsis := false

	const ellipsis = '…'
	if adv > availFixed {
		ellipsisAdv, _ := face.GlyphAdvance(ellipsis)
		if ellipsisAdv > availFixed {
			return
		}
		var prefixAdv fixed.Int26_6
		prev := rune(-1)
		drawBytes = 0
		for i, r := range title {
			var kern fixed.Int26_6
			if prev >= 0 {
				kern = face.Kern(prev, r)
			}
			gAdv, _ := face.GlyphAdvance(r)
			endKern := face.Kern(r, ellipsis)
			if prefixAdv+kern+gAdv+endKern+ellipsisAdv > availFixed {
				break
			}
			prefixAdv += kern + gAdv
			drawBytes = i + utf8.RuneLen(r)
			prev = r
		}
		trimmed := strings.TrimRight(title[:drawBytes], " \t")
		if len(trimmed) != drawBytes {
			drawBytes = len(trimmed)
			prefixAdv = csdMeasureString(face, title[:drawBytes])
		}
		if drawBytes == 0 {
			adv = ellipsisAdv
		} else {
			lastR, _ := utf8.DecodeLastRuneInString(title[:drawBytes])
			adv = prefixAdv + face.Kern(lastR, ellipsis) + ellipsisAdv
		}
		useEllipsis = true
	}

	textW := float64(adv) / 64.0
	startX := (float64(widthPx) - textW) * 0.5
	if startX+textW > float64(rightLimit) {
		startX = float64(rightLimit) - textW
	}
	if startX < float64(leftMargin) {
		startX = float64(leftMargin)
	}

	metrics := face.Metrics()
	capH := metrics.CapHeight
	if capH <= 0 {
		capH = metrics.Ascent - metrics.Descent
	}
	baselineY := (bh + capH.Round()) / 2
	dot := fixed.Point26_6{
		X: fixed.I(int(math.Round(startX))),
		Y: fixed.I(baselineY),
	}

	prev := rune(-1)
	for _, r := range title[:drawBytes] {
		if prev >= 0 {
			dot.X += face.Kern(prev, r)
		}
		dr, mask, maskp, gAdv, _ := face.Glyph(dot, r)
		if !dr.Empty() {
			csdBlendGlyphMask(dst, widthPx, bh, dr, mask, maskp, col)
		}
		dot.X += gAdv
		prev = r
	}
	if useEllipsis {
		if prev >= 0 {
			dot.X += face.Kern(prev, ellipsis)
		}
		dr, mask, maskp, _, _ := face.Glyph(dot, ellipsis)
		if !dr.Empty() {
			csdBlendGlyphMask(dst, widthPx, bh, dr, mask, maskp, col)
		}
	}
}

func csdMeasureString(face font.Face, s string) fixed.Int26_6 {
	var total fixed.Int26_6
	prev := rune(-1)
	for _, r := range s {
		if prev >= 0 {
			total += face.Kern(prev, r)
		}
		gAdv, _ := face.GlyphAdvance(r)
		total += gAdv
		prev = r
	}
	return total
}

func csdBlendGlyphMask(dst []byte, widthPx, heightPx int, dr image.Rectangle, mask image.Image, maskp image.Point, col csdColor) {
	if mask == nil {
		return
	}
	x0 := max(0, dr.Min.X)
	y0 := max(0, dr.Min.Y)
	x1 := min(widthPx, dr.Max.X)
	y1 := min(heightPx, dr.Max.Y)
	if x0 >= x1 || y0 >= y1 {
		return
	}

	if alphaMask, ok := mask.(*image.Alpha); ok {
		stride := alphaMask.Stride
		pix := alphaMask.Pix
		offX := maskp.X - dr.Min.X - alphaMask.Rect.Min.X
		offY := maskp.Y - dr.Min.Y - alphaMask.Rect.Min.Y
		for y := y0; y < y1; y++ {
			mRow := (y+offY)*stride + offX
			dRow := y * widthPx * 4
			for x := x0; x < x1; x++ {
				cov8 := pix[mRow+x]
				if cov8 != 0 {
					csdBlendPixelU8At(dst, dRow+x*4, col, cov8)
				}
			}
		}
		return
	}

	offX := maskp.X - dr.Min.X
	offY := maskp.Y - dr.Min.Y
	for y := y0; y < y1; y++ {
		dRow := y * widthPx * 4
		for x := x0; x < x1; x++ {
			_, _, _, a := mask.At(x+offX, y+offY).RGBA()
			cov8 := uint8(a >> 8)
			if cov8 != 0 {
				csdBlendPixelU8At(dst, dRow+x*4, col, cov8)
			}
		}
	}
}

func csdBlendPixelU8At(dst []byte, i int, col csdColor, cov8 uint8) {
	a := uint32(cov8)
	if col.a != 255 {
		a = (uint32(col.a)*uint32(cov8) + 127) / 255
	}
	if a == 0 {
		return
	}
	if a == 255 {
		dst[i+0] = col.b
		dst[i+1] = col.g
		dst[i+2] = col.r
		dst[i+3] = 255
		return
	}
	invA := 255 - a
	dst[i+0] = uint8((uint32(col.b)*a + uint32(dst[i+0])*invA + 127) / 255)
	dst[i+1] = uint8((uint32(col.g)*a + uint32(dst[i+1])*invA + 127) / 255)
	dst[i+2] = uint8((uint32(col.r)*a + uint32(dst[i+2])*invA + 127) / 255)
	dst[i+3] = uint8((255*a + uint32(dst[i+3])*invA + 127) / 255)
}

func csdBlendPixel(dst []byte, widthPx, heightPx, x, y int, col csdColor, cov float64) {
	if x < 0 || y < 0 || x >= widthPx || y >= heightPx || cov <= 0 {
		return
	}
	if cov > 1 {
		cov = 1
	}
	a := (float64(col.a) / 255.0) * cov
	invA := 1.0 - a
	i := (y*widthPx + x) * 4
	dst[i+0] = uint8(math.Round(float64(col.b)*a + float64(dst[i+0])*invA))
	dst[i+1] = uint8(math.Round(float64(col.g)*a + float64(dst[i+1])*invA))
	dst[i+2] = uint8(math.Round(float64(col.r)*a + float64(dst[i+2])*invA))
	dst[i+3] = uint8(math.Round(255.0*a + float64(dst[i+3])*invA))
}

func csdFillCircleAA(dst []byte, widthPx, heightPx int, cx, cy, radius float64, col csdColor) {
	minX := max(0, int(math.Floor(cx-radius-1)))
	maxX := min(widthPx-1, int(math.Ceil(cx+radius+1)))
	minY := max(0, int(math.Floor(cy-radius-1)))
	maxY := min(heightPx-1, int(math.Ceil(cy+radius+1)))
	for y := minY; y <= maxY; y++ {
		py := float64(y) + 0.5
		for x := minX; x <= maxX; x++ {
			px := float64(x) + 0.5
			dist := math.Hypot(px-cx, py-cy) - radius
			if dist <= -0.5 {
				csdBlendPixel(dst, widthPx, heightPx, x, y, col, 1)
			} else if dist < 0.5 {
				csdBlendPixel(dst, widthPx, heightPx, x, y, col, 0.5-dist)
			}
		}
	}
}

func csdSDFRoundedBox(dx, dy, bx, by, r float64) float64 {
	qx := math.Abs(dx) - (bx - r)
	qy := math.Abs(dy) - (by - r)
	return math.Hypot(max(qx, 0), max(qy, 0)) + min(max(qx, qy), 0) - r
}

func csdStrokeRoundedRectAA(dst []byte, widthPx, heightPx int, cx, cy, halfW, halfH, cornerR, stroke float64, col csdColor) {
	halfT := stroke * 0.5
	pad := int(math.Ceil(halfT + 1.5))
	minX := max(0, int(math.Floor(cx-halfW))-pad)
	maxX := min(widthPx-1, int(math.Ceil(cx+halfW))+pad)
	minY := max(0, int(math.Floor(cy-halfH))-pad)
	maxY := min(heightPx-1, int(math.Ceil(cy+halfH))+pad)

	for y := minY; y <= maxY; y++ {
		dy := float64(y) + 0.5 - cy
		for x := minX; x <= maxX; x++ {
			dx := float64(x) + 0.5 - cx
			sd := csdSDFRoundedBox(dx, dy, halfW, halfH, cornerR)
			cov := halfT + 0.5 - math.Abs(sd)
			if cov > 0 {
				csdBlendPixel(dst, widthPx, heightPx, x, y, col, cov)
			}
		}
	}
}

func csdDrawRestoreIcon(dst []byte, widthPx, heightPx int, cx, cy, scale, stroke float64, col csdColor) {
	half := 3.1 * scale
	shift := 1.2 * scale
	cornerR := 0.8 * scale
	halfT := stroke * 0.5
	pad := int(math.Ceil(half + shift + halfT + 1.5))

	minX := max(0, int(math.Floor(cx))-pad)
	maxX := min(widthPx-1, int(math.Ceil(cx))+pad)
	minY := max(0, int(math.Floor(cy))-pad)
	maxY := min(heightPx-1, int(math.Ceil(cy))+pad)

	fcx, fcy := cx-shift, cy+shift
	bcx, bcy := cx+shift, cy-shift

	for y := minY; y <= maxY; y++ {
		py := float64(y) + 0.5
		for x := minX; x <= maxX; x++ {
			px := float64(x) + 0.5
			sdFront := csdSDFRoundedBox(px-fcx, py-fcy, half, half, cornerR)
			sdBack := csdSDFRoundedBox(px-bcx, py-bcy, half, half, cornerR)

			covFront := min(1.0, max(0.0, halfT+0.5-math.Abs(sdFront)))
			covBack := min(1.0, max(0.0, halfT+0.5-math.Abs(sdBack)))
			if covBack > 0 {
				insideFront := min(1.0, max(0.0, 0.5-(sdFront-halfT)))
				covBack *= 1.0 - insideFront
			}
			cov := max(covFront, covBack)
			if cov > 0 {
				csdBlendPixel(dst, widthPx, heightPx, x, y, col, cov)
			}
		}
	}
}

func csdDrawCloseIcon(dst []byte, widthPx, heightPx int, cx, cy, half, stroke float64, col csdColor) {
	halfT := stroke * 0.5
	pad := int(math.Ceil(half + halfT + 1.5))
	minX := max(0, int(math.Floor(cx))-pad)
	maxX := min(widthPx-1, int(math.Ceil(cx))+pad)
	minY := max(0, int(math.Floor(cy))-pad)
	maxY := min(heightPx-1, int(math.Ceil(cy))+pad)

	x0, y0 := cx-half, cy-half
	x1, y1 := cx+half, cy+half
	dx := x1 - x0
	dy := y1 - y0
	lenSq := dx*dx + dy*dy

	for y := minY; y <= maxY; y++ {
		py := float64(y) + 0.5
		for x := minX; x <= maxX; x++ {
			px := float64(x) + 0.5
			d1 := csdSegmentDist(px, py, x0, y0, dx, dy, lenSq)
			d2 := csdSegmentDist(px, py, x1, y0, -dx, dy, lenSq)
			dist := min(d1, d2)
			cov := halfT + 0.5 - dist
			if cov > 0 {
				csdBlendPixel(dst, widthPx, heightPx, x, y, col, cov)
			}
		}
	}
}

func csdSegmentDist(px, py, x0, y0, dx, dy, lenSq float64) float64 {
	if lenSq == 0 {
		return math.Hypot(px-x0, py-y0)
	}
	t := ((px-x0)*dx + (py-y0)*dy) / lenSq
	if t < 0 {
		t = 0
	} else if t > 1 {
		t = 1
	}
	return math.Hypot(px-(x0+t*dx), py-(y0+t*dy))
}

func csdDrawLineAA(dst []byte, widthPx, heightPx int, x0, y0, x1, y1, thickness float64, col csdColor) {
	halfT := thickness * 0.5
	pad := int(math.Ceil(halfT + 1.5))
	minX := max(0, int(math.Floor(min(x0, x1)))-pad)
	maxX := min(widthPx-1, int(math.Ceil(max(x0, x1)))+pad)
	minY := max(0, int(math.Floor(min(y0, y1)))-pad)
	maxY := min(heightPx-1, int(math.Ceil(max(y0, y1)))+pad)

	dx := x1 - x0
	dy := y1 - y0
	lenSq := dx*dx + dy*dy

	for y := minY; y <= maxY; y++ {
		py := float64(y) + 0.5
		for x := minX; x <= maxX; x++ {
			px := float64(x) + 0.5
			dist := csdSegmentDist(px, py, x0, y0, dx, dy, lenSq)
			cov := halfT + 0.5 - dist
			if cov > 0 {
				csdBlendPixel(dst, widthPx, heightPx, x, y, col, cov)
			}
		}
	}
}
