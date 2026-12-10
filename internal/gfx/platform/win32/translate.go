package win32

import (
	"math"
	"unicode"
	"unicode/utf16"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/key"
	"github.com/masterkeysrd/kite/core/theme"
	"github.com/masterkeysrd/kite/gfx/style"
	internalevent "github.com/masterkeysrd/kite/internal/event"
	"github.com/masterkeysrd/kite/internal/gfx/platform"
)

const (
	defaultDPI       = 96.0
	wheelDeltaNotch  = 120.0
	wheelNotchPixels = 48.0 // 3 lines × 16 logical px
)

// Win32 virtual-key codes (WinUser.h).
const (
	vkBack       uint32 = 0x08
	vkTab        uint32 = 0x09
	vkReturn     uint32 = 0x0D
	vkShift      uint32 = 0x10
	vkControl    uint32 = 0x11
	vkMenu       uint32 = 0x12 // Alt
	vkEscape     uint32 = 0x1B
	vkSpace      uint32 = 0x20
	vkPrior      uint32 = 0x21 // Page Up
	vkNext       uint32 = 0x22 // Page Down
	vkEnd        uint32 = 0x23
	vkHome       uint32 = 0x24
	vkLeft       uint32 = 0x25
	vkUp         uint32 = 0x26
	vkRight      uint32 = 0x27
	vkDown       uint32 = 0x28
	vkInsert     uint32 = 0x2D
	vkDelete     uint32 = 0x2E
	vk0          uint32 = 0x30
	vk9          uint32 = 0x39
	vkA          uint32 = 0x41
	vkZ          uint32 = 0x5A
	vkLWin       uint32 = 0x5B
	vkRWin       uint32 = 0x5C
	vkF1         uint32 = 0x70
	vkF2         uint32 = 0x71
	vkF3         uint32 = 0x72
	vkF4         uint32 = 0x73
	vkF5         uint32 = 0x74
	vkF6         uint32 = 0x75
	vkF7         uint32 = 0x76
	vkF8         uint32 = 0x77
	vkF9         uint32 = 0x78
	vkF10        uint32 = 0x79
	vkF11        uint32 = 0x7A
	vkF12        uint32 = 0x7B
	vkLShift     uint32 = 0xA0
	vkRShift     uint32 = 0xA1
	vkLControl   uint32 = 0xA2
	vkRControl   uint32 = 0xA3
	vkLMenu      uint32 = 0xA4
	vkRMenu      uint32 = 0xA5
	vkOem1       uint32 = 0xBA // ;
	vkOemPlus    uint32 = 0xBB // =
	vkOemComma   uint32 = 0xBC // ,
	vkOemMinus   uint32 = 0xBD // -
	vkOemPeriod  uint32 = 0xBE // .
	vkOem2       uint32 = 0xBF // /
	vkOem3       uint32 = 0xC0 // `
	vkOem4       uint32 = 0xDB // [
	vkOem5       uint32 = 0xDC // \
	vkOem6       uint32 = 0xDD // ]
	vkOem7       uint32 = 0xDE // '
	vkProcessKey uint32 = 0xE5
)

// Win32 mouse wParam flags (MK_*).
const (
	mkLButton uintptr = 0x0001
	mkRButton uintptr = 0x0002
	mkShift   uintptr = 0x0004
	mkControl uintptr = 0x0008
	mkMButton uintptr = 0x0010
)

// Win32 window style and extended style flags.
const (
	wsOverlapped   uint32 = 0x00000000
	wsPopup        uint32 = 0x80000000
	wsClipChildren uint32 = 0x02000000
	wsClipSiblings uint32 = 0x04000000
	wsCaption      uint32 = 0x00C00000
	wsSysMenu      uint32 = 0x00080000
	wsThickFrame   uint32 = 0x00040000
	wsMinimizeBox  uint32 = 0x00020000
	wsMaximizeBox  uint32 = 0x00010000

	wsExTopMost             uint32 = 0x00000008
	wsExToolWindow          uint32 = 0x00000080
	wsExAppWindow           uint32 = 0x00040000
	wsExNoRedirectionBitmap uint32 = 0x00200000
	wsExNoActivate          uint32 = 0x08000000
	wsExLayered             uint32 = 0x00080000
)

// Win32 WM_ACTIVATE states.
const (
	waInactive    uint16 = 0
	waActive      uint16 = 1
	waClickActive uint16 = 2
)

// Win32 standard cursor integer resource IDs (MAKEINTRESOURCEW(IDC_*)).
const (
	idcArrow   uintptr = 32512
	idcIBeam   uintptr = 32513
	idcSizeWE  uintptr = 32644
	idcSizeNS  uintptr = 32645
	idcSizeAll uintptr = 32646
	idcNo      uintptr = 32648
	idcHand    uintptr = 32649
)

// modifiersFromState packs boolean modifier states into a Kite key.Mod bitmask.
func modifiersFromState(shift, ctrl, alt, meta bool) key.Mod {
	var mod key.Mod
	if shift {
		mod |= key.ModShift
	}
	if ctrl {
		mod |= key.ModCtrl
	}
	if alt {
		mod |= key.ModAlt
	}
	if meta {
		mod |= key.ModMeta
	}
	return mod
}

// activeButtonFromWParam reports the primary mouse button held in a Win32 mouse wParam.
func activeButtonFromWParam(wParam uintptr) event.MouseButton {
	switch {
	case wParam&mkLButton != 0:
		return event.ButtonLeft
	case wParam&mkMButton != 0:
		return event.ButtonMiddle
	case wParam&mkRButton != 0:
		return event.ButtonRight
	default:
		return event.ButtonNone
	}
}

// isKeyRepeat reports whether bit 30 (previous key state) is set in a WM_KEY*/WM_CHAR lParam.
func isKeyRepeat(lParam uintptr) bool {
	return (lParam & (1 << 30)) != 0
}

func hasShortcutMod(mod key.Mod) bool {
	return mod&(key.ModCtrl|key.ModAlt|key.ModMeta|key.ModSuper) != 0
}

// translateVirtualKey maps a Win32 VK_* code and modifier mask into a Kite key.Key.
// Plain printable keydowns without shortcut modifiers return (zero, false) so WM_CHAR
// delivers the layout-translated text without double-emitting.
func translateVirtualKey(vk uint32, mod key.Mod, repeat, up bool) (key.Key, bool) {
	if vk == vkProcessKey {
		return key.Key{}, false
	}

	isRep := repeat && !up

	switch vk {
	case vkBack:
		return key.Key{Code: key.KeyBackspace, Mod: mod, IsRepeat: isRep}, true
	case vkTab:
		return key.Key{Code: key.KeyTab, Mod: mod, IsRepeat: isRep}, true
	case vkReturn:
		return key.Key{Code: key.KeyEnter, Mod: mod, IsRepeat: isRep}, true
	case vkEscape:
		return key.Key{Code: key.KeyEscape, Mod: mod, IsRepeat: isRep}, true
	case vkLeft:
		return key.Key{Code: key.KeyLeft, Mod: mod, IsRepeat: isRep}, true
	case vkRight:
		return key.Key{Code: key.KeyRight, Mod: mod, IsRepeat: isRep}, true
	case vkUp:
		return key.Key{Code: key.KeyUp, Mod: mod, IsRepeat: isRep}, true
	case vkDown:
		return key.Key{Code: key.KeyDown, Mod: mod, IsRepeat: isRep}, true
	case vkHome:
		return key.Key{Code: key.KeyHome, Mod: mod, IsRepeat: isRep}, true
	case vkEnd:
		return key.Key{Code: key.KeyEnd, Mod: mod, IsRepeat: isRep}, true
	case vkPrior:
		return key.Key{Code: key.KeyPgUp, Mod: mod, IsRepeat: isRep}, true
	case vkNext:
		return key.Key{Code: key.KeyPgDown, Mod: mod, IsRepeat: isRep}, true
	case vkInsert:
		return key.Key{Code: key.KeyInsert, Mod: mod, IsRepeat: isRep}, true
	case vkDelete:
		return key.Key{Code: key.KeyDelete, Mod: mod, IsRepeat: isRep}, true
	case vkF1:
		return key.Key{Code: key.KeyF1, Mod: mod, IsRepeat: isRep}, true
	case vkF2:
		return key.Key{Code: key.KeyF2, Mod: mod, IsRepeat: isRep}, true
	case vkF3:
		return key.Key{Code: key.KeyF3, Mod: mod, IsRepeat: isRep}, true
	case vkF4:
		return key.Key{Code: key.KeyF4, Mod: mod, IsRepeat: isRep}, true
	case vkF5:
		return key.Key{Code: key.KeyF5, Mod: mod, IsRepeat: isRep}, true
	case vkF6:
		return key.Key{Code: key.KeyF6, Mod: mod, IsRepeat: isRep}, true
	case vkF7:
		return key.Key{Code: key.KeyF7, Mod: mod, IsRepeat: isRep}, true
	case vkF8:
		return key.Key{Code: key.KeyF8, Mod: mod, IsRepeat: isRep}, true
	case vkF9:
		return key.Key{Code: key.KeyF9, Mod: mod, IsRepeat: isRep}, true
	case vkF10:
		return key.Key{Code: key.KeyF10, Mod: mod, IsRepeat: isRep}, true
	case vkF11:
		return key.Key{Code: key.KeyF11, Mod: mod, IsRepeat: isRep}, true
	case vkF12:
		return key.Key{Code: key.KeyF12, Mod: mod, IsRepeat: isRep}, true
	}

	if !up && !hasShortcutMod(mod) {
		return key.Key{}, false
	}

	var code rune
	switch {
	case vk == vkSpace:
		code = key.KeySpace
	case vk >= vkA && vk <= vkZ:
		code = rune('a' + (vk - vkA))
	case vk >= vk0 && vk <= vk9:
		code = rune('0' + (vk - vk0))
	case vk == vkOem1:
		code = ';'
	case vk == vkOemPlus:
		code = '='
	case vk == vkOemComma:
		code = ','
	case vk == vkOemMinus:
		code = '-'
	case vk == vkOemPeriod:
		code = '.'
	case vk == vkOem2:
		code = '/'
	case vk == vkOem3:
		code = '`'
	case vk == vkOem4:
		code = '['
	case vk == vkOem5:
		code = '\\'
	case vk == vkOem6:
		code = ']'
	case vk == vkOem7:
		code = '\''
	default:
		return key.Key{}, false
	}

	return key.Key{Code: code, Mod: mod, IsRepeat: isRep}, true
}

// surrogateState assembles UTF-16 surrogate pairs delivered across consecutive WM_CHAR messages.
type surrogateState struct {
	high uint16
}

// feed consumes one UTF-16 code unit from WM_CHAR and returns the decoded Unicode
// scalar value when a complete rune is available.
func (s *surrogateState) feed(unit uint16) (rune, bool) {
	if unit >= 0xD800 && unit <= 0xDBFF {
		s.high = unit
		return 0, false
	}
	if unit >= 0xDC00 && unit <= 0xDFFF {
		if s.high == 0 {
			return 0, false
		}
		r := utf16.DecodeRune(rune(s.high), rune(unit))
		s.high = 0
		if r == unicode.ReplacementChar {
			return 0, false
		}
		return r, true
	}
	s.high = 0
	return rune(unit), true
}

// translateChar converts a WM_CHAR UTF-16 code unit into a printable Kite key.Key.
// Control characters (< 0x20 and 0x7F) and non-AltGr shortcut combinations are filtered.
func translateChar(s *surrogateState, unit uint16, mod key.Mod, repeat bool) (key.Key, bool) {
	r, ok := s.feed(unit)
	if !ok {
		return key.Key{}, false
	}
	if r < 0x20 || r == 0x7F {
		return key.Key{}, false
	}

	hasCtrl := mod&key.ModCtrl != 0
	hasAlt := mod&key.ModAlt != 0
	hasMetaOrSuper := mod&(key.ModMeta|key.ModSuper) != 0
	isAltGr := hasCtrl && hasAlt && !hasMetaOrSuper
	if hasMetaOrSuper || ((hasCtrl || hasAlt) && !isAltGr) {
		return key.Key{}, false
	}

	outMod := mod
	if isAltGr {
		outMod &^= key.ModCtrl | key.ModAlt
	}

	return key.Key{
		Code:     unicode.ToLower(r),
		Text:     string(r),
		Mod:      outMod,
		IsRepeat: repeat,
	}, true
}

// parseLParamSigned extracts signed 16-bit X and Y coordinates from a Win32 lParam.
func parseLParamSigned(lParam uintptr) (x, y int32) {
	return int32(int16(lParam & 0xFFFF)), int32(int16((lParam >> 16) & 0xFFFF))
}

// wheelDeltaFromWParam extracts the signed 16-bit wheel delta from a WM_MOUSEWHEEL/WM_MOUSEHWHEEL wParam.
func wheelDeltaFromWParam(wParam uintptr) int16 {
	return int16((wParam >> 16) & 0xFFFF)
}

// dpiToScale converts a Win32 DPI value into a logical scale factor, clamping 0 to 1.0.
func dpiToScale(dpi uint32) float32 {
	if dpi == 0 {
		return 1.0
	}
	return float32(dpi) / defaultDPI
}

// physicalToLogical converts physical pixels into logical points.
func physicalToLogical(px int32, scale float32) float32 {
	if scale <= 0 {
		scale = 1.0
	}
	return float32(px) / scale
}

// logicalToPhysical converts logical points into rounded physical pixels.
func logicalToPhysical(logical, scale float32) int32 {
	if scale <= 0 {
		scale = 1.0
	}
	return int32(math.Round(float64(logical * scale)))
}

// imeCaretPhysicalRect converts a logical caret rectangle into physical client
// pixel coordinates for Win32 IMM32 composition and candidate positioning.
func imeCaretPhysicalRect(r geom.Rect, scale float32) (left, top, right, bottom int32) {
	if scale <= 0 {
		scale = 1.0
	}
	left = logicalToPhysical(r.Origin.X, scale)
	top = logicalToPhysical(r.Origin.Y, scale)
	w := logicalToPhysical(r.Size.Width, scale)
	h := logicalToPhysical(r.Size.Height, scale)
	if w < 1 {
		w = 1
	}
	if h < 1 {
		h = 1
	}
	return left, top, left + w, top + h
}

// translateWheel converts a Win32 WM_MOUSEWHEEL or WM_MOUSEHWHEEL delta into a Kite RawMouse.
// Kite follows DOM sign conventions: DeltaY > 0 scrolls down, DeltaY < 0 scrolls up,
// and DeltaX > 0 scrolls right.
func translateWheel(lx, ly float32, wheelDelta int16, horizontal bool, mod key.Mod) *internalevent.RawMouse {
	if wheelDelta == 0 {
		return nil
	}
	delta := float32(wheelDelta) / wheelDeltaNotch * wheelNotchPixels
	if horizontal {
		return &internalevent.RawMouse{
			X:      lx,
			Y:      ly,
			DeltaX: delta,
			Mod:    mod,
		}
	}
	return &internalevent.RawMouse{
		X:      lx,
		Y:      ly,
		DeltaY: -delta,
		Mod:    mod,
	}
}

// windowStyles computes the Win32 WS_* and WS_EX_* flags for the requested window chrome.
func windowStyles(frameless, resizable bool) (style, exStyle uint32) {
	exStyle = wsExAppWindow
	if frameless {
		return wsPopup | wsClipSiblings | wsClipChildren, exStyle
	}
	style = wsOverlapped | wsCaption | wsSysMenu | wsMinimizeBox | wsClipSiblings | wsClipChildren
	if resizable {
		style |= wsThickFrame | wsMaximizeBox
	}
	return style, exStyle
}

// WM_NCHITTEST result codes and WM_SIZE state codes shared by the portable
// custom-titlebar helpers and the Windows message handlers.
const (
	htClient      = 1
	htCaption     = 2
	htMinButton   = 8
	htMaxButton   = 9
	htClose       = 20
	htLeft        = 10
	htRight       = 11
	htTop         = 12
	htTopLeft     = 13
	htTopRight    = 14
	htBottom      = 15
	htBottomLeft  = 16
	htBottomRight = 17

	sizeMaximized = 2
)

// wantsCustomTitleBar reports whether a window opts into the custom
// (content-into-titlebar) chrome. Frameless windows and floating panels keep
// their existing presentation, so they never receive custom titlebar handling.
func wantsCustomTitleBar(opts platform.WindowOptions) bool {
	return opts.TitleBarStyle == platform.TitleBarCustom &&
		!opts.Frameless &&
		opts.Role != platform.WindowRolePanel
}

// calcCustomTitleBarClientRect computes the client-area insets applied to
// NCCALCSIZE_PARAMS.rgrc[0] for a custom-titlebar window.
//
// When not maximized, top inset is 0 so the client area extends all the way to
// the top edge (removing the native non-client titlebar) while preserving the
// invisible DWM resize borders (sideX on left/right, sideY on bottom) when
// resizable. When maximized, Windows overhangs the invisible frame past the
// monitor work area, so the client rect is re-inset to stay inside work bounds.
func calcCustomTitleBarClientRect(
	windowLeft, windowTop, windowRight, windowBottom int32,
	workLeft, workTop, workRight, workBottom int32,
	frameX, frameY, padBorder int32,
	resizable, maximized bool,
) (left, top, right, bottom int32) {
	sideX := max(frameX+padBorder, 0)
	sideY := max(frameY+padBorder, 0)
	if maximized {
		if workRight > workLeft && workBottom > workTop {
			if over := workLeft - windowLeft; over > 0 {
				left += over
			}
			if over := workTop - windowTop; over > 0 {
				top += over
			}
			if over := windowRight - workRight; over > 0 {
				right -= over
			}
			if over := windowBottom - workBottom; over > 0 {
				bottom -= over
			}
			return left, top, right, bottom
		}
		return sideX, sideY, -sideX, -sideY
	}
	if !resizable {
		return 0, 0, 0, 0
	}
	return sideX, 0, -sideX, -sideY
}

// hitTestCustomTitleBar maps a physical point relative to the outer window
// rectangle (0..winW, 0..winH) to a Win32 HT* hit-test code for a custom
// titlebar window. When resizable and not maximized, the outer border strips
// report native resize hit codes (including the top edge since WM_NCCALCSIZE
// removes the top non-client area); the interior always reports HTCLIENT so
// interactive widgets inside the headerbar receive mouse input while window
// dragging uses StartDrag (WM_NCLBUTTONDOWN + HTCAPTION).
func hitTestCustomTitleBar(x, y, winW, winH, borderX, borderY int32, resizable, maximized bool) int32 {
	if borderX < 0 {
		borderX = 0
	}
	if borderY < 0 {
		borderY = 0
	}
	if resizable && !maximized {
		onTop := y < borderY
		onBottom := y >= winH-borderY
		onLeft := x < borderX
		onRight := x >= winW-borderX
		switch {
		case onTop && onLeft:
			return htTopLeft
		case onTop && onRight:
			return htTopRight
		case onBottom && onLeft:
			return htBottomLeft
		case onBottom && onRight:
			return htBottomRight
		case onTop:
			return htTop
		case onBottom:
			return htBottom
		case onLeft:
			return htLeft
		case onRight:
			return htRight
		}
	}
	return htClient
}

// resizeEdgeToHitTest maps a Kite [platform.ResizeEdge] to its Win32 HT*
// hit-test code, returning 0 for [platform.ResizeEdgeNone].
func resizeEdgeToHitTest(edge platform.ResizeEdge) uint32 {
	switch edge {
	case platform.ResizeEdgeTop:
		return htTop
	case platform.ResizeEdgeBottom:
		return htBottom
	case platform.ResizeEdgeLeft:
		return htLeft
	case platform.ResizeEdgeRight:
		return htRight
	case platform.ResizeEdgeTopLeft:
		return htTopLeft
	case platform.ResizeEdgeTopRight:
		return htTopRight
	case platform.ResizeEdgeBottomLeft:
		return htBottomLeft
	case platform.ResizeEdgeBottomRight:
		return htBottomRight
	default:
		return 0
	}
}

// WM_SYSCOMMAND codes a drawn window control triggers.
const (
	scMinimize = 0xF020
	scMaximize = 0xF030
	scClose    = 0xF060
	scRestore  = 0xF120
)

// controlHitCode maps a drawn window control kind to its Win32 HT* hit-test
// code, returning 0 for [platform.ControlNone] and unknown kinds.
func controlHitCode(kind platform.ControlKind) int32 {
	switch kind {
	case platform.ControlMinimize:
		return htMinButton
	case platform.ControlMaximize:
		return htMaxButton
	case platform.ControlClose:
		return htClose
	default:
		return 0
	}
}

// hitTestControlRegions maps a point in physical pixels, relative to the top
// left corner of the window content, to the HT* code of the drawn window
// control under it. regions are in logical points and scale is the window's
// device pixels per logical point. It returns 0 when no control is hit, so
// callers keep the code they had; Windows 11 shows the Snap Layouts flyout
// when the code is HTMAXBUTTON.
func hitTestControlRegions(x, y int32, scale float32, regions []platform.ControlRegion) int32 {
	if scale <= 0 {
		scale = 1
	}
	px, py := float32(x)/scale, float32(y)/scale
	for _, r := range regions {
		code := controlHitCode(r.Kind)
		if code == 0 {
			continue
		}
		inX := px >= r.Rect.Origin.X && px < r.Rect.Origin.X+r.Rect.Size.Width
		inY := py >= r.Rect.Origin.Y && py < r.Rect.Origin.Y+r.Rect.Size.Height
		if inX && inY {
			return code
		}
	}
	return 0
}

// controlSysCommand maps the HT* code of a released drawn window control to
// the WM_SYSCOMMAND it performs, returning 0 for other codes. The maximize
// control restores a maximized window.
func controlSysCommand(code uintptr, maximized bool) uintptr {
	switch code {
	case htMinButton:
		return scMinimize
	case htMaxButton:
		if maximized {
			return scRestore
		}
		return scMaximize
	case htClose:
		return scClose
	default:
		return 0
	}
}

// isMaximizedState reports whether a WM_SIZE wParam indicates a maximized
// window.
func isMaximizedState(wParam uintptr) bool {
	return wParam == sizeMaximized
}

// canUseWin32LayeredOpacity reports whether whole-window opacity can be
// applied natively via WS_EX_LAYERED + SetLayeredWindowAttributes. Windows
// with WS_EX_NOREDIRECTIONBITMAP (DirectComposition premultiplied-alpha
// swapchains) must fall back to Kite's client-side scene opacity instead.
func canUseWin32LayeredOpacity(exStyle uint32) bool {
	return (exStyle & wsExNoRedirectionBitmap) == 0
}

// win32FrameMarginKind classifies which DwmExtendFrameIntoClientArea margin a
// window should carry. An active backdrop material owns the frame, so no
// extension is applied. A transparent window (without an active backdrop)
// needs the full {-1,-1,-1,-1} sheet-of-glass frame so DirectComposition
// premultiplied-alpha pixels show through. A custom-titlebar window needs the
// 1px top margin so the DWM drop shadow survives WM_NCCALCSIZE. Everything
// else resets the extension to {0,0,0,0}.
type win32FrameMargin int

const (
	win32FrameMarginNone win32FrameMargin = iota
	win32FrameMarginTransparent
	win32FrameMarginCustomTitleBar
)

func win32FrameMarginKind(backdropActive, transparent, customTitleBar bool) win32FrameMargin {
	if backdropActive {
		return win32FrameMarginNone
	}
	if transparent {
		return win32FrameMarginTransparent
	}
	if customTitleBar {
		return win32FrameMarginCustomTitleBar
	}
	return win32FrameMarginNone
}

// opacityToAlphaByte converts a [0, 1] opacity into the LWA_ALPHA byte value
// (0 = fully transparent, 255 = fully opaque).
func opacityToAlphaByte(opacity float32) byte {
	if opacity <= 0 {
		return 0
	}
	if opacity >= 1 {
		return 255
	}
	return byte(math.Round(float64(opacity) * 255))
}

// clampOpacity clamps opacity into [0, 1], mapping NaN to fully opaque.
func clampOpacity(opacity float32) float32 {
	if math.IsNaN(float64(opacity)) {
		return 1
	}
	if opacity < 0 {
		return 0
	}
	if opacity > 1 {
		return 1
	}
	return opacity
}

// resolveCornerPreference maps a contract Windows corner preference override
// onto the DWMWCP_* value for DWMWA_WINDOW_CORNER_PREFERENCE. WindowsCornerAuto
// returns (0, false) so callers keep their existing default behavior.
func resolveCornerPreference(pref platform.WindowsCornerPreference) (uint32, bool) {
	switch pref {
	case platform.WindowsCornerRound:
		return 2, true // DWMWCP_ROUND
	case platform.WindowsCornerRoundSmall:
		return 3, true // DWMWCP_ROUNDSMALL
	case platform.WindowsCornerDoNotRound:
		return 1, true // DWMWCP_DONOTROUND
	default:
		return 0, false
	}
}

// windowStylesForOptions computes Win32 WS_* and WS_EX_* flags from WindowOptions,
// handling normal windows, floating utility panels, AlwaysOnTop, and SkipTaskbar.
func windowStylesForOptions(opts platform.WindowOptions) (style, exStyle uint32) {
	if opts.Role == platform.WindowRolePanel {
		style = wsPopup | wsClipSiblings | wsClipChildren
		exStyle = wsExToolWindow | wsExTopMost
		if opts.NonActivating {
			exStyle |= wsExNoActivate
			if opts.Backdrop != theme.BackdropNone || opts.Transparent {
				// Non-activating floating popups (menus) use DirectComposition
				// premultiplied alpha without WS_CAPTION or DWMWA_SYSTEMBACKDROP_TYPE
				// so DWM never fills inactive popups with flat gray fallback; Kite's
				// GPU SDF renders the exact WinUI 3 rounded corners + soft shadow.
				exStyle |= wsExNoRedirectionBitmap
			}
			return style, exStyle
		}
		// Active tray panels and tray menus always include WS_CAPTION (collapsed
		// to 0 px by WM_NCCALCSIZE) so Windows 11 DWMWCP_ROUND renders 8 px
		// rounded corners and DWM shadow even when Backdrop is None or Acrylic
		// is disabled; WS_EX_NOREDIRECTIONBITMAP is added when Backdrop is set.
		style |= wsCaption
		if opts.Backdrop != theme.BackdropNone || opts.Transparent {
			exStyle |= wsExNoRedirectionBitmap
		}
		return style, exStyle
	}
	style, exStyle = windowStyles(opts.Frameless, opts.Resizable)
	if opts.SkipTaskbar {
		exStyle &^= wsExAppWindow
		exStyle |= wsExToolWindow
	}
	if opts.AlwaysOnTop {
		exStyle |= wsExTopMost
	}
	if opts.Backdrop != theme.BackdropNone || opts.Transparent {
		exStyle |= wsExNoRedirectionBitmap
	}
	if opts.NonActivating {
		exStyle |= wsExNoActivate
	}
	return style, exStyle
}

// shouldHidePanelOnActivate reports whether a WM_ACTIVATE state transition
// should auto-hide a visible, unpinned HideOnBlur window.
func shouldHidePanelOnActivate(hideOnBlur, pinned, visible, inPopupMenu bool, activeState uint16) bool {
	return hideOnBlur && !pinned && visible && !inPopupMenu && activeState == waInactive
}

// rectToLogical converts physical pixel rectangle bounds to a logical geom.Rect.
func rectToLogical(left, top, right, bottom int32, scale float32) geom.Rect {
	return geom.Rect{
		Origin: geom.Point{
			X: physicalToLogical(left, scale),
			Y: physicalToLogical(top, scale),
		},
		Size: geom.Size{
			Width:  physicalToLogical(right-left, scale),
			Height: physicalToLogical(bottom-top, scale),
		},
	}
}

// computeUnanchoredPanelPos computes the default bottom-right work-area origin
// for a floating panel shown without a tray icon anchor rect.
func computeUnanchoredPanelPos(workArea geom.Rect, panelW, panelH, gap float32) geom.Point {
	if gap < 0 {
		gap = 0
	}
	if panelW < 0 {
		panelW = 0
	}
	if panelH < 0 {
		panelH = 0
	}
	workLeft := workArea.Origin.X
	workTop := workArea.Origin.Y
	workRight := workArea.Origin.X + workArea.Size.Width
	workBottom := workArea.Origin.Y + workArea.Size.Height

	x := workRight - panelW - gap
	y := workBottom - panelH - gap

	maxX := max(workLeft, workRight-panelW)
	maxY := max(workTop, workBottom-panelH)
	x = min(max(x, workLeft), maxX)
	y = min(max(y, workTop), maxY)
	return geom.Point{X: x, Y: y}
}

// cursorResourceID maps a Kite CursorShape to a Win32 standard cursor ID (IDC_*).
func cursorResourceID(shape style.CursorShape) uintptr {
	switch shape {
	case style.CursorPointer:
		return idcHand
	case style.CursorText:
		return idcIBeam
	case style.CursorNotAllowed:
		return idcNo
	case style.CursorGrab:
		return idcSizeAll
	case style.CursorResizeEW:
		return idcSizeWE
	case style.CursorResizeNS:
		return idcSizeNS
	default:
		return idcArrow
	}
}

// parseAppsUseLightTheme translates the Windows AppsUseLightTheme registry DWORD
// into a Kite ColorScheme. Missing values default to light mode.
func parseAppsUseLightTheme(val uint32, ok bool) event.ColorScheme {
	if !ok {
		return event.ColorSchemeLight
	}
	if val == 0 {
		return event.ColorSchemeDark
	}
	return event.ColorSchemeLight
}

type taskbarEdge uint8

const (
	taskbarEdgeBottom taskbarEdge = iota
	taskbarEdgeTop
	taskbarEdgeLeft
	taskbarEdgeRight
)

// anchorInsideRect reports whether anchor's center lies within container (with
// a 2px tolerance for DPI rounding), used to determine whether a tray icon is
// currently hosted inside the Windows overflow flyout rather than on the taskbar.
func anchorInsideRect(anchor, container geom.Rect) bool {
	if container.Size.Width <= 0 || container.Size.Height <= 0 {
		return false
	}
	cx := anchor.Origin.X + anchor.Size.Width/2
	cy := anchor.Origin.Y + anchor.Size.Height/2
	const tol float32 = 2
	return cx >= container.Origin.X-tol &&
		cx <= container.Origin.X+container.Size.Width+tol &&
		cy >= container.Origin.Y-tol &&
		cy <= container.Origin.Y+container.Size.Height+tol
}

// anchorRectForTaskbar computes the clamped logical screen (x, y) origin for
// a tray panel relative to the tray icon's anchor rect and the monitor's work
// area, handling bottom, top, left, and right taskbar placements.
func anchorRectForTaskbar(anchor, workArea geom.Rect, panelW, panelH, gap float32) geom.Point {
	return anchorRectWithExclusion(anchor, workArea, geom.Rect{}, false, panelW, panelH, gap, gap)
}

// anchorRectWithExclusion computes the clamped logical screen (x, y) origin
// for a tray panel relative to anchor, workArea, and an optional visible
// overflow tray exclusion rectangle (e.g. TopLevelWindowForOverflowXamlIsland).
// barGap controls spacing away from the taskbar or overflow popup; edgeMargin
// controls perpendicular breathing room from the monitor's work-area edges
// (horizontal margin on top/bottom taskbars, vertical margin on left/right taskbars).
func anchorRectWithExclusion(anchor, workArea, exclude geom.Rect, hasExclude bool, panelW, panelH, barGap, edgeMargin float32) geom.Point {
	if barGap < 0 {
		barGap = 0
	}
	if edgeMargin < 0 {
		edgeMargin = 0
	}
	if panelW < 0 {
		panelW = 0
	}
	if panelH < 0 {
		panelH = 0
	}

	workLeft := workArea.Origin.X
	workTop := workArea.Origin.Y
	workRight := workArea.Origin.X + workArea.Size.Width
	workBottom := workArea.Origin.Y + workArea.Size.Height

	anchorCenterX := anchor.Origin.X + anchor.Size.Width/2
	anchorCenterY := anchor.Origin.Y + anchor.Size.Height/2
	anchorRight := anchor.Origin.X + anchor.Size.Width
	anchorBottom := anchor.Origin.Y + anchor.Size.Height

	var edge taskbarEdge
	switch {
	case anchorCenterY >= workBottom:
		edge = taskbarEdgeBottom
	case anchorCenterY <= workTop:
		edge = taskbarEdgeTop
	case anchorCenterX <= workLeft:
		edge = taskbarEdgeLeft
	case anchorCenterX >= workRight:
		edge = taskbarEdgeRight
	default:
		// Auto-hide taskbar or overflow flyout inside the work area: pick the nearest edge.
		distBottom := workBottom - anchorCenterY
		distTop := anchorCenterY - workTop
		distLeft := anchorCenterX - workLeft
		distRight := workRight - anchorCenterX

		edge = taskbarEdgeBottom
		best := distBottom
		if distTop < best {
			best = distTop
			edge = taskbarEdgeTop
		}
		if distLeft < best {
			best = distLeft
			edge = taskbarEdgeLeft
		}
		if distRight < best {
			edge = taskbarEdgeRight
		}
	}

	excludeValid := hasExclude && exclude.Size.Width > 0 && exclude.Size.Height > 0 && anchorInsideRect(anchor, exclude)

	workMidX := workLeft + workArea.Size.Width/2

	var x, y float32
	var clampXMargin, clampYMargin float32
	switch edge {
	case taskbarEdgeBottom:
		if anchorCenterX >= workMidX {
			x = workRight - panelW - edgeMargin
		} else {
			x = workLeft + edgeMargin
		}
		bottomEdge := workBottom
		if excludeValid && exclude.Origin.Y < bottomEdge {
			bottomEdge = exclude.Origin.Y
		} else if anchor.Origin.Y < workBottom && anchorBottom >= workBottom-4 {
			// Auto-hide taskbar touching the bottom edge of the work area:
			// sit directly above the taskbar icon instead of overlapping it.
			bottomEdge = anchor.Origin.Y
		}
		y = bottomEdge - panelH - barGap
		clampXMargin = edgeMargin
		clampYMargin = barGap
	case taskbarEdgeTop:
		if anchorCenterX >= workMidX {
			x = workRight - panelW - edgeMargin
		} else {
			x = workLeft + edgeMargin
		}
		topEdge := workTop
		if excludeValid && exclude.Origin.Y+exclude.Size.Height > topEdge {
			topEdge = exclude.Origin.Y + exclude.Size.Height
		} else if anchorBottom > workTop && anchor.Origin.Y <= workTop+4 {
			topEdge = anchorBottom
		}
		y = topEdge + barGap
		clampXMargin = edgeMargin
		clampYMargin = barGap
	case taskbarEdgeLeft:
		leftEdge := workLeft
		if excludeValid && exclude.Origin.X+exclude.Size.Width > leftEdge {
			leftEdge = exclude.Origin.X + exclude.Size.Width
		} else if anchorRight > workLeft && anchor.Origin.X <= workLeft+4 {
			leftEdge = anchorRight
		}
		x = leftEdge + barGap
		// Native Windows flyouts on vertical taskbars bottom-align with edgeMargin from bottom.
		y = workBottom - panelH - edgeMargin
		clampXMargin = barGap
		clampYMargin = edgeMargin
	case taskbarEdgeRight:
		rightEdge := workRight
		if excludeValid && exclude.Origin.X < rightEdge {
			rightEdge = exclude.Origin.X
		} else if anchor.Origin.X < workRight && anchorRight >= workRight-4 {
			rightEdge = anchor.Origin.X
		}
		x = rightEdge - panelW - barGap
		// Native Windows flyouts on vertical taskbars bottom-align with edgeMargin from bottom.
		y = workBottom - panelH - edgeMargin
		clampXMargin = barGap
		clampYMargin = edgeMargin
	}

	minX := workLeft + clampXMargin
	maxX := workRight - panelW - clampXMargin
	if maxX < minX {
		minX = workLeft
		maxX = max(workLeft, workRight-panelW)
	}
	minY := workTop + clampYMargin
	maxY := workBottom - panelH - clampYMargin
	if maxY < minY {
		minY = workTop
		maxY = max(workTop, workBottom-panelH)
	}
	x = min(max(x, minX), maxX)
	y = min(max(y, minY), maxY)
	return geom.Point{X: x, Y: y}
}

// chromeStyleBits are the window style bits fullscreen takes away: the caption,
// the resize border, the system menu and the minimize and maximize boxes.
const chromeStyleBits = wsCaption | wsThickFrame | wsSysMenu | wsMinimizeBox | wsMaximizeBox

// styleForResizable adds or removes the resize border and maximize box, the
// style bits that make a window user-resizable. Other bits stay as they are.
func styleForResizable(style uint32, resizable bool) uint32 {
	const bits = wsThickFrame | wsMaximizeBox
	if resizable {
		return style | bits
	}
	return style &^ bits
}

// styleWithoutChrome removes the window chrome for fullscreen.
func styleWithoutChrome(style uint32) uint32 {
	return style &^ chromeStyleBits
}

// styleWithChrome puts the chrome bits saved in chrome back into style.
func styleWithChrome(style, chrome uint32) uint32 {
	return styleWithoutChrome(style) | (chrome & chromeStyleBits)
}

// clampAxis limits v to [lo, hi]. A zero limit means no limit on that side.
func clampAxis(v, lo, hi float32) float32 {
	if hi > 0 && v > hi {
		v = hi
	}
	if lo > 0 && v < lo {
		v = lo
	}
	return v
}
