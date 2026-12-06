package x11

import (
	"math"
	"strconv"
	"strings"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/key"
	"github.com/masterkeysrd/kite/gfx/style"
	internalevent "github.com/masterkeysrd/kite/internal/event"
	"github.com/masterkeysrd/kite/internal/linux/xkb"
)

const (
	defaultDPI       = 96.0
	wheelStepLogical = float32(16)
	x11ButtonLeft    = 1
	x11ButtonMiddle  = 2
	x11ButtonRight   = 3
	x11ButtonWheelUp = 4
	x11ButtonWheelDn = 5
	x11ButtonWheelLt = 6
	x11ButtonWheelRt = 7
)

// parseScale determines the HiDPI scale factor from environment overrides and
// the X11 RESOURCE_MANAGER string (Xft.dpi).
func parseScale(resourceManager, gdkScale, qtScale string) float32 {
	if s, ok := parsePositiveScale(gdkScale); ok {
		return s
	}
	if s, ok := parsePositiveScale(qtScale); ok {
		return s
	}
	if dpi, ok := parseXftDPI(resourceManager); ok {
		return float32(dpi / defaultDPI)
	}
	return 1
}

func parsePositiveScale(raw string) (float32, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0, false
	}
	v, err := strconv.ParseFloat(raw, 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) || v <= 0 {
		return 0, false
	}
	return float32(v), true
}

func parseXftDPI(resourceManager string) (float64, bool) {
	for line := range strings.SplitSeq(resourceManager, "\n") {
		line = strings.TrimSpace(line)
		rest, ok := strings.CutPrefix(line, "Xft.dpi:")
		if !ok {
			continue
		}
		v, err := strconv.ParseFloat(strings.TrimSpace(rest), 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) || v <= 0 {
			continue
		}
		return v, true
	}
	return 0, false
}

// cursorName returns the standard Xcursor theme name for a Kite CursorShape.
func cursorName(shape style.CursorShape) string {
	switch shape {
	case style.CursorPointer:
		return "hand2"
	case style.CursorText:
		return "xterm"
	case style.CursorNotAllowed:
		return "not-allowed"
	case style.CursorGrab:
		return "grab"
	case style.CursorResizeEW:
		return "ew-resize"
	case style.CursorResizeNS:
		return "ns-resize"
	default:
		return "left_ptr"
	}
}

// cursorFallbacks returns alternative Xcursor names if the primary theme name is missing.
func cursorFallbacks(shape style.CursorShape) []string {
	switch shape {
	case style.CursorPointer:
		return []string{"hand2", "pointer", "hand1"}
	case style.CursorText:
		return []string{"xterm", "text"}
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

// scaleToLogical converts physical pixel coordinates to logical points.
func scaleToLogical(physical int32, scale float32) float32 {
	if scale <= 0 {
		scale = 1
	}
	return float32(physical) / scale
}

// logicalToPhysical converts a logical size in points to physical pixels (>= 1).
func logicalToPhysical(logical, scale float32) int32 {
	if scale <= 0 {
		scale = 1
	}
	px := int32(math.Round(float64(logical * scale)))
	if px < 1 {
		return 1
	}
	return px
}

// translateButton translates an X11 ButtonPress or ButtonRelease event into RawMouse.
// Returns nil if the event has no Kite representation (e.g. scroll release or unknown button).
func translateButton(x, y int32, button, state uint32, release bool, scale float32) *internalevent.RawMouse {
	mod := xkb.ModifiersFromX11State(state)
	lx := scaleToLogical(x, scale)
	ly := scaleToLogical(y, scale)

	switch button {
	case x11ButtonLeft:
		return &internalevent.RawMouse{X: lx, Y: ly, Button: event.ButtonLeft, Up: release, Mod: mod}
	case x11ButtonMiddle:
		return &internalevent.RawMouse{X: lx, Y: ly, Button: event.ButtonMiddle, Up: release, Mod: mod}
	case x11ButtonRight:
		return &internalevent.RawMouse{X: lx, Y: ly, Button: event.ButtonRight, Up: release, Mod: mod}
	case x11ButtonWheelUp:
		if release {
			return nil
		}
		return &internalevent.RawMouse{X: lx, Y: ly, DeltaY: -wheelStepLogical, Mod: mod}
	case x11ButtonWheelDn:
		if release {
			return nil
		}
		return &internalevent.RawMouse{X: lx, Y: ly, DeltaY: wheelStepLogical, Mod: mod}
	case x11ButtonWheelLt:
		if release {
			return nil
		}
		return &internalevent.RawMouse{X: lx, Y: ly, DeltaX: -wheelStepLogical, Mod: mod}
	case x11ButtonWheelRt:
		if release {
			return nil
		}
		return &internalevent.RawMouse{X: lx, Y: ly, DeltaX: wheelStepLogical, Mod: mod}
	default:
		return nil
	}
}

// translateMotion translates an X11 MotionNotify/EnterNotify/LeaveNotify event into RawMouse.
func translateMotion(x, y int32, state uint32, scale float32) *internalevent.RawMouse {
	return &internalevent.RawMouse{
		X:      scaleToLogical(x, scale),
		Y:      scaleToLogical(y, scale),
		Button: activeMouseButton(state),
		Move:   true,
		Mod:    xkb.ModifiersFromX11State(state),
	}
}

const (
	x11Button1Mask uint32 = 1 << 8
	x11Button2Mask uint32 = 1 << 9
	x11Button3Mask uint32 = 1 << 10
)

func activeMouseButton(state uint32) event.MouseButton {
	switch {
	case state&x11Button1Mask != 0:
		return event.ButtonLeft
	case state&x11Button2Mask != 0:
		return event.ButtonMiddle
	case state&x11Button3Mask != 0:
		return event.ButtonRight
	default:
		return event.ButtonNone
	}
}

// modifiersFromState converts an X11 event state bitmask to key.Mod.
func modifiersFromState(state uint32) key.Mod {
	return xkb.ModifiersFromX11State(state)
}

// parseColorScheme infers dark/light preference from Linux desktop environment hints.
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
