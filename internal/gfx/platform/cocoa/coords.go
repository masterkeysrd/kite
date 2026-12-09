package cocoa

import (
	"strings"
	"sync/atomic"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/menu"
	"github.com/masterkeysrd/kite/core/theme"
	"github.com/masterkeysrd/kite/internal/gfx/platform/contract"
)

func FlipY(cocoaY, viewHeight float64) float32 {
	return float32(viewHeight - cocoaY)
}

// imeRectToAppKitView converts a Kite top-left logical caret rectangle into
// AppKit's bottom-left view coordinate system.
func imeRectToAppKitView(r geom.Rect, viewHeight float64) (x, y, w, h float64) {
	x = float64(r.Origin.X)
	w = float64(r.Size.Width)
	h = float64(r.Size.Height)
	if w < 1 {
		w = 1
	}
	if h < 1 {
		h = 1
	}
	y = viewHeight - float64(r.Origin.Y) - h
	return x, y, w, h
}

// contextMenuPointToAppKitView converts a Kite top-left logical window point
// into AppKit's bottom-left NSView coordinates for NSMenu popup positioning.
func contextMenuPointToAppKitView(x, y float32, viewHeight float64) (float64, float64) {
	return float64(x), viewHeight - float64(y)
}

const panelAnchorLeftInset float32 = 4

// anchorPanelTopLeft computes the clamped top-left logical screen origin for
// a floating panel relative to anchor (when hasAnchor is true) and the target
// screen's visible frame (in Kite top-left screen coordinates).
func anchorPanelTopLeft(anchor geom.Rect, hasAnchor bool, visibleFrame geom.Rect, panelW, panelH, gap float32) geom.Point {
	if gap < 0 {
		gap = 0
	}
	if panelW < 0 {
		panelW = 0
	}
	if panelH < 0 {
		panelH = 0
	}

	visLeft := visibleFrame.Origin.X
	visTop := visibleFrame.Origin.Y
	visRight := visibleFrame.Origin.X + visibleFrame.Size.Width
	visBottom := visibleFrame.Origin.Y + visibleFrame.Size.Height

	var x, y float32
	if !hasAnchor {
		x = visRight - panelW - gap
		y = visTop + gap
	} else {
		// Match macOS NSStatusItem menu alignment: align the panel's left edge
		// to the status item's outer highlight pill (4pt left of button bounds)
		// and clamp inward if near the screen edge.
		x = anchor.Origin.X - panelAnchorLeftInset

		yBelow := max(anchor.Origin.Y+anchor.Size.Height, visTop) + gap
		yAbove := anchor.Origin.Y - gap - panelH
		if yBelow+panelH <= visBottom {
			y = yBelow
		} else if yAbove >= visTop {
			y = yAbove
		} else {
			overflowBelow := (yBelow + panelH) - visBottom
			overflowAbove := visTop - yAbove
			if overflowAbove < overflowBelow {
				y = yAbove
			} else {
				y = yBelow
			}
		}
	}

	minX := visLeft
	maxX := max(visLeft, visRight-panelW)
	if visRight-visLeft >= panelW+2*gap {
		minX = visLeft + gap
		maxX = visRight - panelW - gap
	}
	maxY := max(visTop, visBottom-panelH)
	x = min(max(x, minX), maxX)
	y = min(max(y, visTop), maxY)
	return geom.Point{X: x, Y: y}
}

// clampPopupTopLeft clamps a popup menu's desired screen top-left origin inside
// visibleFrame, flipping left/up from pos if it overflows the right/bottom edge.
func clampPopupTopLeft(pos geom.Point, visibleFrame geom.Rect, popupW, popupH float32) geom.Point {
	visLeft := visibleFrame.Origin.X
	visTop := visibleFrame.Origin.Y
	visRight := visibleFrame.Origin.X + visibleFrame.Size.Width
	visBottom := visibleFrame.Origin.Y + visibleFrame.Size.Height

	x := pos.X
	if x+popupW > visRight {
		x = pos.X - popupW
	}
	y := pos.Y
	if y+popupH > visBottom {
		y = pos.Y - popupH
	}
	maxX := max(visLeft, visRight-popupW)
	maxY := max(visTop, visBottom-popupH)
	x = min(max(x, visLeft), maxX)
	y = min(max(y, visTop), maxY)
	return geom.Point{X: x, Y: y}
}

// topLeftToAppKitScreenPoint converts a Kite top-left screen point into an
// AppKit bottom-left-origin screen point suitable for NSWindow.setFrameTopLeftPoint:.
func topLeftToAppKitScreenPoint(pt geom.Point, primaryScreenHeight float64) (x, y float64) {
	return float64(pt.X), primaryScreenHeight - float64(pt.Y)
}

func backingPixels(points, scale float64) float64 {
	return points * scale
}

func scrollDelta(delta float64, precise bool) float32 {
	if precise {
		return float32(delta)
	}
	return float32(delta * 16)
}

func appearance(name string) event.ColorScheme {
	if strings.Contains(name, "Dark") {
		return event.ColorSchemeDark
	}
	return event.ColorSchemeLight
}

const (
	nsVisualEffectMaterialPopover               = 6
	nsVisualEffectMaterialSidebar               = 7
	nsVisualEffectMaterialUnderWindowBackground = 21
	nsVisualEffectMaterialHUDWindow             = 13 // NSVisualEffectMaterialHUDWindow

	// Portable mirrors of appkit.GlassEffectStyleRegular / GlassEffectStyleClear
	// so this file stays buildable on non-Darwin platforms. theme_darwin_test.go
	// asserts they match the appkit constants.
	nsGlassEffectStyleRegular = 0
	nsGlassEffectStyleClear   = 1
)

// resolvedMacOSBackdrop describes the concrete native backdrop a resolved
// [contract.MacOSBackdropMaterial] maps to. Glass requests that cannot be
// honored on the running macOS version (macOS < 26 lacks NSGlassEffectView)
// fall back to the NSVisualEffectMaterial vibrancy instead.
type resolvedMacOSBackdrop struct {
	material int
	glass    bool
	style    int
}

// resolveMacOSBackdropMaterial maps a [contract.MacOSBackdropMaterial] override
// for the semantic backdrop role b onto a concrete NSVisualEffectMaterial or
// NSGlassEffectView style. isPanel reports whether the window is a floating
// panel: panels default to liquid glass on macOS 26+. glassAvailable reports
// whether the running macOS version provides NSGlassEffectView (macOS 26+);
// when false, liquid-glass requests gracefully fall back to
// NSVisualEffectMaterial vibrancy.
func resolveMacOSBackdropMaterial(pref contract.MacOSBackdropMaterial, b theme.Backdrop, isPanel, glassAvailable bool) (resolvedMacOSBackdrop, bool) {
	if b == theme.BackdropNone {
		return resolvedMacOSBackdrop{}, false
	}
	switch pref {
	case contract.MacOSBackdropAuto:
		if isPanel && glassAvailable {
			return resolvedMacOSBackdrop{glass: true, style: glassStyleForBackdrop(b)}, true
		}
		material, ok := backdropMaterial(b)
		if !ok {
			return resolvedMacOSBackdrop{}, false
		}
		return resolvedMacOSBackdrop{material: material}, true
	case contract.MacOSBackdropLiquidGlass, contract.MacOSBackdropLiquidGlassClear:
		if glassAvailable {
			style := nsGlassEffectStyleRegular
			if pref == contract.MacOSBackdropLiquidGlassClear {
				style = nsGlassEffectStyleClear
			}
			return resolvedMacOSBackdrop{glass: true, style: style}, true
		}
		// macOS < 26: fall back to the idiomatic vibrancy for the role.
		material, ok := backdropMaterial(b)
		if !ok {
			material = nsVisualEffectMaterialPopover
		}
		return resolvedMacOSBackdrop{material: material}, true
	case contract.MacOSBackdropUnderWindowBackground:
		return resolvedMacOSBackdrop{material: nsVisualEffectMaterialUnderWindowBackground}, true
	case contract.MacOSBackdropSidebar:
		return resolvedMacOSBackdrop{material: nsVisualEffectMaterialSidebar}, true
	case contract.MacOSBackdropPopover:
		return resolvedMacOSBackdrop{material: nsVisualEffectMaterialPopover}, true
	case contract.MacOSBackdropHUDWindow:
		return resolvedMacOSBackdrop{material: nsVisualEffectMaterialHUDWindow}, true
	default:
		return resolvedMacOSBackdrop{}, false
	}
}

// wantsMacOSTransparentSurface reports whether opts requests a per-pixel
// transparent NSWindow surface.
func wantsMacOSTransparentSurface(opts contract.WindowOptions) bool {
	return opts.Transparent
}

func backdropMaterial(b theme.Backdrop) (material int, ok bool) {
	switch b {
	case theme.BackdropPanel:
		return nsVisualEffectMaterialPopover, true
	case theme.BackdropWindow:
		return nsVisualEffectMaterialUnderWindowBackground, true
	case theme.BackdropSidebar:
		return nsVisualEffectMaterialSidebar, true
	default:
		return 0, false
	}
}

// glassStyleForBackdrop picks the idiomatic NSGlassEffectView style for a
// semantic backdrop role: window and sidebar glass reads better in the clear
// style, panels and popovers in the regular style.
func glassStyleForBackdrop(b theme.Backdrop) int {
	if b == theme.BackdropWindow || b == theme.BackdropSidebar {
		return nsGlassEffectStyleClear
	}
	return nsGlassEffectStyleRegular
}

func appearanceNameForPreference(p theme.Preference) string {
	switch p {
	case theme.PreferenceLight:
		return "NSAppearanceNameAqua"
	case theme.PreferenceDark:
		return "NSAppearanceNameDarkAqua"
	default:
		return ""
	}
}

type wakeBatch struct {
	pending  atomic.Bool
	sleeping atomic.Bool
}

// request marks a frame wake pending and reports whether the main thread is
// currently sleeping in NextEvent and needs a synthetic NSEvent posted.
func (b *wakeBatch) request() bool {
	if !b.pending.CompareAndSwap(false, true) {
		return false
	}
	return b.sleeping.Load()
}

// beginSleep prepares to block in NextEvent. It returns true when the caller
// should block until an event arrives, or false when a wake is already pending.
func (b *wakeBatch) beginSleep() bool {
	if b.pending.Load() {
		return false
	}
	b.sleeping.Store(true)
	if b.pending.Load() {
		b.sleeping.Store(false)
		return false
	}
	return true
}

func (b *wakeBatch) endSleep() {
	b.sleeping.Store(false)
}

func (b *wakeBatch) consume() {
	b.pending.Store(false)
}

// normalizeForDarwin returns a copy of m shaped for macOS menu bars without
// mutating m. It ensures an Application menu titled appName exists at index 0,
// extracting top-level or misplaced [menu.RoleAbout] and [menu.RoleQuit] items
// into it unless an existing Application menu already holds them.
func normalizeForDarwin(appName string, m menu.Menu) menu.Menu {
	out := m.Clone()

	hasAppMenu := false
	if len(out.Items) > 0 && out.Items[0].Kind == menu.KindSubmenu {
		first := out.Items[0]
		if (appName != "" && strings.EqualFold(first.Label, appName)) ||
			(first.Label == "" && (menuHasRole(first.Submenu, menu.RoleAbout) || menuHasRole(first.Submenu, menu.RoleQuit))) {
			hasAppMenu = true
			if out.Items[0].Label == "" && appName != "" {
				out.Items[0].Label = appName
			}
		}
	}

	var appMenu menu.Item
	startIdx := 0
	if hasAppMenu {
		appMenu = out.Items[0]
		startIdx = 1
	} else {
		appMenu = menu.Submenu(appName)
	}

	needAbout := !menuHasRole(appMenu.Submenu, menu.RoleAbout)
	needQuit := !menuHasRole(appMenu.Submenu, menu.RoleQuit)

	if !needAbout && !needQuit {
		if !hasAppMenu {
			out.Items = append([]menu.Item{appMenu}, out.Items...)
		}
		return out
	}

	var extractedAbout []menu.Item
	var extractedQuit []menu.Item
	var remaining []menu.Item
	extractedTopLevel := false

	for i := startIdx; i < len(out.Items); i++ {
		it := out.Items[i]
		switch {
		case it.Kind == menu.KindAction && it.Role == menu.RoleAbout && needAbout:
			extractedAbout = append(extractedAbout, it)
			extractedTopLevel = true
			needAbout = false
		case it.Kind == menu.KindAction && it.Role == menu.RoleQuit && needQuit:
			extractedQuit = append(extractedQuit, it)
			extractedTopLevel = true
			needQuit = false
		case it.Kind == menu.KindSubmenu || len(it.Submenu.Items) > 0:
			var abouts, quits []menu.Item
			it.Submenu, abouts, quits = extractRolesFromMenu(it.Submenu, needAbout, needQuit)
			if len(abouts) > 0 {
				extractedAbout = append(extractedAbout, abouts...)
				needAbout = false
			}
			if len(quits) > 0 {
				extractedQuit = append(extractedQuit, quits...)
				needQuit = false
			}
			remaining = append(remaining, it)
		default:
			remaining = append(remaining, it)
		}
	}

	if extractedTopLevel {
		remaining = cleanSeparators(remaining)
	}

	if len(extractedAbout) > 0 {
		if len(appMenu.Submenu.Items) > 0 {
			var next []menu.Item
			next = append(next, extractedAbout...)
			next = append(next, menu.Separator())
			next = append(next, appMenu.Submenu.Items...)
			appMenu.Submenu.Items = cleanSeparators(next)
		} else {
			appMenu.Submenu.Items = append(appMenu.Submenu.Items, extractedAbout...)
		}
	}

	if len(extractedQuit) > 0 {
		if len(appMenu.Submenu.Items) > 0 {
			appMenu.Submenu.Items = append(appMenu.Submenu.Items, menu.Separator())
		}
		appMenu.Submenu.Items = cleanSeparators(append(appMenu.Submenu.Items, extractedQuit...))
	}

	out.Items = append([]menu.Item{appMenu}, remaining...)
	return out
}

func menuHasRole(m menu.Menu, role menu.Role) bool {
	for _, it := range m.Items {
		if it.Kind == menu.KindAction && it.Role == role {
			return true
		}
		if it.Kind == menu.KindSubmenu || len(it.Submenu.Items) > 0 {
			if menuHasRole(it.Submenu, role) {
				return true
			}
		}
	}
	return false
}

func extractRolesFromMenu(m menu.Menu, wantAbout, wantQuit bool) (menu.Menu, []menu.Item, []menu.Item) {
	if !wantAbout && !wantQuit {
		return m, nil, nil
	}
	var abouts []menu.Item
	var quits []menu.Item
	var kept []menu.Item
	changed := false

	for _, it := range m.Items {
		switch {
		case it.Kind == menu.KindAction && it.Role == menu.RoleAbout && wantAbout:
			abouts = append(abouts, it)
			wantAbout = false
			changed = true
		case it.Kind == menu.KindAction && it.Role == menu.RoleQuit && wantQuit:
			quits = append(quits, it)
			wantQuit = false
			changed = true
		case it.Kind == menu.KindSubmenu || len(it.Submenu.Items) > 0:
			var subAbouts, subQuits []menu.Item
			it.Submenu, subAbouts, subQuits = extractRolesFromMenu(it.Submenu, wantAbout, wantQuit)
			if len(subAbouts) > 0 {
				abouts = append(abouts, subAbouts...)
				wantAbout = false
				changed = true
			}
			if len(subQuits) > 0 {
				quits = append(quits, subQuits...)
				wantQuit = false
				changed = true
			}
			kept = append(kept, it)
		default:
			kept = append(kept, it)
		}
	}

	if changed {
		m.Items = cleanSeparators(kept)
	}
	return m, abouts, quits
}

func cleanSeparators(items []menu.Item) []menu.Item {
	if len(items) == 0 {
		return nil
	}
	var out []menu.Item
	for _, it := range items {
		if it.Kind == menu.KindSeparator {
			if len(out) == 0 || out[len(out)-1].Kind == menu.KindSeparator {
				continue
			}
		}
		out = append(out, it)
	}
	for len(out) > 0 && out[len(out)-1].Kind == menu.KindSeparator {
		out = out[:len(out)-1]
	}
	return out
}
