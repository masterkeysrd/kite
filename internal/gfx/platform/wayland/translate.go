package wayland

import (
	"math"
	"strings"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/key"
	"github.com/masterkeysrd/kite/gfx/style"
	internalevent "github.com/masterkeysrd/kite/internal/event"
)

// Linux evdev button codes from <linux/input-event-codes.h>.
const (
	btnLeft   uint32 = 0x110
	btnRight  uint32 = 0x111
	btnMiddle uint32 = 0x112
)

// Wayland pointer button states and scroll axes.
const (
	pointerButtonReleased uint32 = 0
	pointerButtonPressed  uint32 = 1

	pointerAxisVertical   uint32 = 0
	pointerAxisHorizontal uint32 = 1
)

// wlFixedToFloat32 converts a Wayland 24.8 signed fixed-point value to float32.
func wlFixedToFloat32(v int32) float32 {
	return float32(v) / 256.0
}

// fractionalScale converts a wp_fractional_scale_v1 scale120 value to a float32 scale factor.
func fractionalScale(scale120 uint32) float32 {
	if scale120 == 0 {
		return 1
	}
	return float32(scale120) / 120.0
}

// integerScale converts a wl_output integer scale factor to float32, clamping <= 0 to 1.
func integerScale(factor int32) float32 {
	if factor <= 0 {
		return 1
	}
	return float32(factor)
}

// translatePointerButton translates a wl_pointer.button event into RawMouse.
func translatePointerButton(x, y float32, button, state uint32, mod key.Mod) *internalevent.RawMouse {
	var b event.MouseButton
	switch button {
	case btnLeft:
		b = event.ButtonLeft
	case btnRight:
		b = event.ButtonRight
	case btnMiddle:
		b = event.ButtonMiddle
	default:
		return nil
	}
	return &internalevent.RawMouse{
		X:      x,
		Y:      y,
		Button: b,
		Up:     state == pointerButtonReleased,
		Mod:    mod,
	}
}

// translatePointerAxis translates a wl_pointer.axis event into RawMouse.
func translatePointerAxis(x, y float32, axis uint32, value int32, mod key.Mod) *internalevent.RawMouse {
	delta := wlFixedToFloat32(value)
	if delta == 0 {
		return nil
	}
	switch axis {
	case pointerAxisVertical:
		return &internalevent.RawMouse{X: x, Y: y, DeltaY: delta, Mod: mod}
	case pointerAxisHorizontal:
		return &internalevent.RawMouse{X: x, Y: y, DeltaX: delta, Mod: mod}
	default:
		return nil
	}
}

// cursorNames returns candidate Wayland cursor theme names for a Kite CursorShape.
func cursorNames(shape style.CursorShape) []string {
	switch shape {
	case style.CursorPointer:
		return []string{"pointer", "hand2", "hand1"}
	case style.CursorText:
		return []string{"text", "xterm"}
	case style.CursorNotAllowed:
		return []string{"not-allowed", "crossed_circle"}
	case style.CursorGrab:
		return []string{"grab", "hand1", "fleur"}
	case style.CursorResizeEW:
		return []string{"ew-resize", "sb_h_double_arrow"}
	case style.CursorResizeNS:
		return []string{"ns-resize", "sb_v_double_arrow"}
	default:
		return []string{"left_ptr", "default"}
	}
}

// parseColorScheme infers dark/light preference from desktop hints.
func parseColorScheme(gtkTheme, xdgDesktop string) event.ColorScheme {
	return parseColorSchemeOutput("", gtkTheme, xdgDesktop)
}

// parseColorSchemeOutput infers dark/light preference from GTK_THEME, gsettings
// org.gnome.desktop.interface color-scheme output, and XDG_CURRENT_DESKTOP.
func parseColorSchemeOutput(gsettingsOut, gtkTheme, xdgDesktop string) event.ColorScheme {
	gtkLower := strings.ToLower(gtkTheme)
	if strings.Contains(gtkLower, "dark") {
		return event.ColorSchemeDark
	}
	if strings.Contains(gtkLower, "light") {
		return event.ColorSchemeLight
	}
	gs := strings.ToLower(strings.TrimSpace(strings.Trim(strings.TrimSpace(gsettingsOut), "'\"")))
	switch gs {
	case "prefer-dark":
		return event.ColorSchemeDark
	case "prefer-light", "default":
		return event.ColorSchemeLight
	}
	if strings.Contains(strings.ToLower(xdgDesktop), "dark") {
		return event.ColorSchemeDark
	}
	return event.ColorSchemeLight
}

type decorationMode uint8

const (
	decorationNone decorationMode = iota
	decorationServerSide
	decorationLibdecor
	decorationBuiltinCSD
)

func chooseDecorationMode(override string, frameless, hasServerDecorationManager, hasLibdecor, hasBuiltinCSD bool) decorationMode {
	if frameless {
		return decorationNone
	}
	switch strings.ToLower(strings.TrimSpace(override)) {
	case "none":
		return decorationNone
	case "ssd":
		if hasServerDecorationManager {
			return decorationServerSide
		}
	case "libdecor":
		if hasLibdecor {
			return decorationLibdecor
		}
	case "builtin":
		if hasBuiltinCSD {
			return decorationBuiltinCSD
		}
	}
	if hasServerDecorationManager {
		return decorationServerSide
	}
	if hasLibdecor {
		return decorationLibdecor
	}
	if hasBuiltinCSD {
		return decorationBuiltinCSD
	}
	return decorationNone
}

type imeCursorRect struct {
	x, y, w, h int32
}

type imeAction uint8

const (
	imeActionNone imeAction = iota
	imeActionEnable
	imeActionUpdateRect
	imeActionDisable
)

// imeTracker quantizes logical caret rectangles to integer Wayland surface
// coordinates and tracks active/inactive state transitions for zwp_text_input_v3.
type imeTracker struct {
	active bool
	rect   imeCursorRect
}

func quantizeIMECursorRect(r geom.Rect) imeCursorRect {
	x := int32(math.Round(float64(r.Origin.X)))
	y := int32(math.Round(float64(r.Origin.Y)))
	w := int32(math.Round(float64(r.Size.Width)))
	h := int32(math.Round(float64(r.Size.Height)))
	if x < 0 {
		x = 0
	}
	if y < 0 {
		y = 0
	}
	if w < 1 {
		w = 1
	}
	if h < 1 {
		h = 1
	}
	return imeCursorRect{x: x, y: y, w: w, h: h}
}

func (t *imeTracker) update(r geom.Rect, active bool) (imeAction, imeCursorRect) {
	if !active {
		if !t.active {
			return imeActionNone, imeCursorRect{}
		}
		t.active = false
		t.rect = imeCursorRect{}
		return imeActionDisable, imeCursorRect{}
	}
	q := quantizeIMECursorRect(r)
	if !t.active {
		t.active = true
		t.rect = q
		return imeActionEnable, q
	}
	if q == t.rect {
		return imeActionNone, q
	}
	t.rect = q
	return imeActionUpdateRect, q
}
