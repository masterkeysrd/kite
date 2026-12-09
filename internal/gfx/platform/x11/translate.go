package x11

import (
	"math"
	"strconv"
	"strings"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/gfx/style"
	internalevent "github.com/masterkeysrd/kite/internal/event"
	"github.com/masterkeysrd/kite/internal/gfx/platform/contract"
	"github.com/masterkeysrd/kite/internal/linux/xkb"
	"github.com/masterkeysrd/kite/internal/xdg"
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

// parseColorScheme infers dark/light preference from Linux desktop environment hints.
func parseColorScheme(gtkTheme, xdgDesktop string) event.ColorScheme {
	return parseColorSchemeOutput("", gtkTheme, xdgDesktop)
}

// opacityToX11Cardinal converts a whole-window opacity in [0, 1] to the
// 32-bit CARDINAL value used by the EWMH _NET_WM_WINDOW_OPACITY property.
func opacityToX11Cardinal(opacity float32) uint32 {
	clamped := min(max(float64(opacity), 0), 1)
	return uint32(math.Round(clamped * 0xffffffff))
}

// parseColorSchemeOutput infers dark/light preference from GTK_THEME, gsettings
// org.gnome.desktop.interface color-scheme output, and XDG_CURRENT_DESKTOP.
func parseColorSchemeOutput(gsettingsOut, gtkTheme, xdgDesktop string) event.ColorScheme {
	return xdg.ParseColorSchemeOutput(gsettingsOut, gtkTheme, xdgDesktop)
}

type windowConfig struct {
	frameless     bool
	alwaysOnTop   bool
	skipTaskbar   bool
	nonActivating bool
}

func resolveWindowConfig(opts contract.WindowOptions) windowConfig {
	if opts.Role == contract.WindowRolePanel {
		return windowConfig{
			frameless:     true,
			alwaysOnTop:   true,
			skipTaskbar:   true,
			nonActivating: opts.NonActivating,
		}
	}
	return windowConfig{
		frameless:     opts.Frameless || opts.TitleBarStyle == contract.TitleBarCustom,
		alwaysOnTop:   opts.AlwaysOnTop,
		skipTaskbar:   opts.SkipTaskbar,
		nonActivating: opts.NonActivating,
	}
}

func netWMStateAtomNames(cfg windowConfig) []string {
	var names []string
	if cfg.skipTaskbar {
		names = append(names, "_NET_WM_STATE_SKIP_TASKBAR")
	}
	if cfg.alwaysOnTop {
		names = append(names, "_NET_WM_STATE_ABOVE")
	}
	return names
}

const (
	panelAnchorGap     int32 = 8
	panelDefaultMargin int32 = 8
)

// X11 ClientMessage event type and EWMH constants.
const (
	evClientMessage = 33

	// EWMH _NET_WM_MOVERESIZE direction values (clockwise from top-left).
	netWMMoveResizeSizeTopLeft     uint32 = 0
	netWMMoveResizeSizeTop         uint32 = 1
	netWMMoveResizeSizeTopRight    uint32 = 2
	netWMMoveResizeSizeRight       uint32 = 3
	netWMMoveResizeSizeBottomRight uint32 = 4
	netWMMoveResizeSizeBottom      uint32 = 5
	netWMMoveResizeSizeBottomLeft  uint32 = 6
	netWMMoveResizeSizeLeft        uint32 = 7
	netWMMoveResizeMove            uint32 = 8

	netWMStateToggle uint32 = 2

	// EWMH source indication: 1 = normal application.
	ewmhSourceApplication uint64 = 1
)

// xClientMessageEvent mirrors XClientMessageEvent from <X11/Xlib.h> on 64-bit
// LP64 Linux (96 bytes; Data at offset 56).
type xClientMessageEvent struct {
	Type        int32
	_           int32
	Serial      uint64
	SendEvent   int32
	_           int32
	Display     uintptr
	Window      uintptr
	MessageType uintptr
	Format      int32
	_           int32
	Data        [5]uint64
}

// x11MoveResizeDirection maps a Kite [contract.ResizeEdge] to the EWMH
// _NET_WM_MOVERESIZE direction constant (0..7, clockwise from top-left),
// returning false for [contract.ResizeEdgeNone].
func x11MoveResizeDirection(edge contract.ResizeEdge) (uint32, bool) {
	switch edge {
	case contract.ResizeEdgeTopLeft:
		return netWMMoveResizeSizeTopLeft, true
	case contract.ResizeEdgeTop:
		return netWMMoveResizeSizeTop, true
	case contract.ResizeEdgeTopRight:
		return netWMMoveResizeSizeTopRight, true
	case contract.ResizeEdgeRight:
		return netWMMoveResizeSizeRight, true
	case contract.ResizeEdgeBottomRight:
		return netWMMoveResizeSizeBottomRight, true
	case contract.ResizeEdgeBottom:
		return netWMMoveResizeSizeBottom, true
	case contract.ResizeEdgeBottomLeft:
		return netWMMoveResizeSizeBottomLeft, true
	case contract.ResizeEdgeLeft:
		return netWMMoveResizeSizeLeft, true
	default:
		return 0, false
	}
}

// buildMoveResizeMessage constructs an EWMH _NET_WM_MOVERESIZE client message
// (format 32) targeting window, to be sent to the root window via XSendEvent.
func buildMoveResizeMessage(window, moveResizeAtom uintptr, direction uint32, rootX, rootY int32, button uint32) xClientMessageEvent {
	return xClientMessageEvent{
		Type:        evClientMessage,
		Window:      window,
		MessageType: moveResizeAtom,
		Format:      32,
		Data: [5]uint64{
			uint64(rootX),
			uint64(rootY),
			uint64(direction),
			uint64(button),
			ewmhSourceApplication,
		},
	}
}

// buildToggleMaximizeMessage constructs an EWMH _NET_WM_STATE toggle client
// message for both _NET_WM_STATE_MAXIMIZED_HORZ and _NET_WM_STATE_MAXIMIZED_VERT,
// to be sent to the root window via XSendEvent.
func buildToggleMaximizeMessage(window, wmStateAtom, horzAtom, vertAtom uintptr) xClientMessageEvent {
	return xClientMessageEvent{
		Type:        evClientMessage,
		Window:      window,
		MessageType: wmStateAtom,
		Format:      32,
		Data: [5]uint64{
			uint64(netWMStateToggle),
			uint64(horzAtom),
			uint64(vertAtom),
			ewmhSourceApplication,
			0,
		},
	}
}

// isMaximizedState reports whether an EWMH _NET_WM_STATE property contains both
// _NET_WM_STATE_MAXIMIZED_HORZ and _NET_WM_STATE_MAXIMIZED_VERT.
func isMaximizedState(states []uintptr, maximizedHorz, maximizedVert uintptr) bool {
	if maximizedHorz == 0 || maximizedVert == 0 {
		return false
	}
	hasHorz, hasVert := false, false
	for _, st := range states {
		if st == maximizedHorz {
			hasHorz = true
		}
		if st == maximizedVert {
			hasVert = true
		}
	}
	return hasHorz && hasVert
}

type x11BarEdge uint8

const (
	x11BarBottom x11BarEdge = iota
	x11BarTop
	x11BarLeft
	x11BarRight
)

// computePanelPosition computes the screen-space (x, y) pixel origin for a
// floating panel window inside the full screen bounds.
func computePanelPosition(anchor geom.Rect, hasAnchor bool, panelW, panelH, screenW, screenH int32) (x, y int32) {
	return computePanelPositionInWorkArea(anchor, hasAnchor, panelW, panelH, 0, 0, screenW, screenH)
}

// computePanelPositionInWorkArea computes the screen-space (x, y) pixel origin
// for a floating panel window inside the EWMH work area, matching Windows 4-edge
// tray flyout anchoring:
//   - Top / Bottom bars: right-aligned (or left-aligned if the tray icon is on
//     the left half), spaced by panelAnchorGap from the bar edge.
//   - Left / Right vertical bars: bottom-aligned to the work area with
//     panelDefaultMargin from the bottom edge, spaced by panelAnchorGap from the bar.
func computePanelPositionInWorkArea(anchor geom.Rect, hasAnchor bool, panelW, panelH, workX, workY, workW, workH int32) (x, y int32) {
	if panelW < 0 {
		panelW = 0
	}
	if panelH < 0 {
		panelH = 0
	}
	workLeft := workX
	workTop := workY
	workRight := workX + workW
	workBottom := workY + workH

	if !hasAnchor || workW <= 0 || workH <= 0 {
		x = workRight - panelW - panelDefaultMargin
		y = workTop + panelDefaultMargin
		return clampPanelOriginInWorkArea(x, y, panelW, panelH, workX, workY, workW, workH, panelDefaultMargin, panelDefaultMargin)
	}

	anchorCenterX := anchor.Origin.X + anchor.Size.Width/2
	anchorCenterY := anchor.Origin.Y + anchor.Size.Height/2
	anchorRight := anchor.Origin.X + anchor.Size.Width
	anchorBottom := anchor.Origin.Y + anchor.Size.Height

	var edge x11BarEdge
	switch {
	case anchorCenterY >= float32(workBottom):
		edge = x11BarBottom
	case anchorCenterY <= float32(workTop):
		edge = x11BarTop
	case anchorCenterX <= float32(workLeft):
		edge = x11BarLeft
	case anchorCenterX >= float32(workRight):
		edge = x11BarRight
	default:
		distBottom := float32(workBottom) - anchorCenterY
		distTop := anchorCenterY - float32(workTop)
		distLeft := anchorCenterX - float32(workLeft)
		distRight := float32(workRight) - anchorCenterX

		edge = x11BarBottom
		best := distBottom
		if distTop < best {
			best = distTop
			edge = x11BarTop
		}
		if distLeft < best {
			best = distLeft
			edge = x11BarLeft
		}
		if distRight < best {
			edge = x11BarRight
		}
	}

	workMidX := float32(workLeft) + float32(workW)/2
	var marginX, marginY int32
	switch edge {
	case x11BarBottom:
		if anchorCenterX >= workMidX {
			x = workRight - panelW - panelDefaultMargin
		} else {
			x = workLeft + panelDefaultMargin
		}
		bottomEdge := workBottom
		if anchor.Origin.Y < float32(workBottom) && anchorBottom >= float32(workBottom-4) {
			bottomEdge = int32(math.Round(float64(anchor.Origin.Y)))
		}
		y = bottomEdge - panelH - panelAnchorGap
		marginX = panelDefaultMargin
		marginY = panelAnchorGap
	case x11BarTop:
		if anchorCenterX >= workMidX {
			x = workRight - panelW - panelDefaultMargin
		} else {
			x = workLeft + panelDefaultMargin
		}
		topEdge := workTop
		if anchorBottom > float32(workTop) && anchor.Origin.Y <= float32(workTop+4) {
			topEdge = int32(math.Round(float64(anchorBottom)))
		}
		y = topEdge + panelAnchorGap
		marginX = panelDefaultMargin
		marginY = panelAnchorGap
	case x11BarLeft:
		leftEdge := workLeft
		if anchorRight > float32(workLeft) && anchor.Origin.X <= float32(workLeft+4) {
			leftEdge = int32(math.Round(float64(anchorRight)))
		}
		x = leftEdge + panelAnchorGap
		y = workBottom - panelH - panelDefaultMargin
		marginX = panelAnchorGap
		marginY = panelDefaultMargin
	case x11BarRight:
		rightEdge := workRight
		if anchor.Origin.X < float32(workRight) && anchorRight >= float32(workRight-4) {
			rightEdge = int32(math.Round(float64(anchor.Origin.X)))
		}
		x = rightEdge - panelW - panelAnchorGap
		y = workBottom - panelH - panelDefaultMargin
		marginX = panelAnchorGap
		marginY = panelDefaultMargin
	}

	return clampPanelOriginInWorkArea(x, y, panelW, panelH, workX, workY, workW, workH, marginX, marginY)
}

func clampPanelOriginInWorkArea(x, y, panelW, panelH, workX, workY, workW, workH, marginX, marginY int32) (int32, int32) {
	if workW > 0 {
		minX := workX + marginX
		maxX := workX + workW - panelW - marginX
		if maxX < minX {
			minX = workX
			maxX = max(workX, workX+workW-panelW)
		}
		x = min(max(x, minX), maxX)
	} else if x < 0 {
		x = 0
	}
	if workH > 0 {
		minY := workY + marginY
		maxY := workY + workH - panelH - marginY
		if maxY < minY {
			minY = workY
			maxY = max(workY, workY+workH-panelH)
		}
		y = min(max(y, minY), maxY)
	} else if y < 0 {
		y = 0
	}
	return x, y
}
