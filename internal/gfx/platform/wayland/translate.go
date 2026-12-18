package wayland

import (
	"math"
	"strings"
	"time"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/key"
	"github.com/masterkeysrd/kite/core/theme"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/internal/xdg"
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
func translatePointerButton(
	at geom.Point, button, state uint32, mod key.Mod,
) *backend.RawMouseEvent {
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
	action := event.MouseDown
	if state == pointerButtonReleased {
		action = event.MouseUp
	}
	return &backend.RawMouseEvent{
		X: at.X, Y: at.Y,
		Button: b,
		Action: action,
		Mod:    mod,
	}
}

// translatePointerAxis translates a wl_pointer.axis event into RawMouse.
func translatePointerAxis(
	at geom.Point, axis uint32, value int32, mod key.Mod,
) *backend.RawMouseEvent {
	delta := wlFixedToFloat32(value)
	if delta == 0 {
		return nil
	}
	m := &backend.RawMouseEvent{X: at.X, Y: at.Y, Action: event.MouseWheel, Mod: mod}
	switch axis {
	case pointerAxisVertical:
		m.DeltaY = delta
	case pointerAxisHorizontal:
		m.DeltaX = delta
	default:
		return nil
	}

	return m
}

// cursorNames returns candidate Wayland cursor theme names for a Kite CursorShape.
func cursorNames(shape backend.Cursor) []string {
	switch shape {
	case backend.CursorPointer:
		return []string{"pointer", "hand2", "hand1"}
	case backend.CursorText:
		return []string{"text", "xterm"}
	case backend.CursorNotAllowed:
		return []string{"not-allowed", "crossed_circle"}
	case backend.CursorGrab:
		return []string{"grab", "hand1", "fleur"}
	case backend.CursorResizeEW:
		return []string{"ew-resize", "sb_h_double_arrow"}
	case backend.CursorResizeNS:
		return []string{"ns-resize", "sb_v_double_arrow"}
	default:
		return []string{"left_ptr", "default"}
	}
}

// parseColorSchemeOutput infers dark/light preference from GTK_THEME, gsettings
// org.gnome.desktop.interface color-scheme output, and XDG_CURRENT_DESKTOP.
func parseColorSchemeOutput(gsettingsOut, gtkTheme, xdgDesktop string) event.ColorScheme {
	return xdg.ParseColorSchemeOutput(gsettingsOut, gtkTheme, xdgDesktop)
}

type decorationMode uint8

const (
	decorationNone decorationMode = iota
	decorationServerSide
	decorationLibdecor
	decorationBuiltinCSD
)

// wantsFramelessDecorations reports whether a window opts out of all
// server-side and client-side decorations: explicit frameless windows,
// floating panels, and custom-titlebar windows (which render their own
// headerbar inside the content area) all request a frameless xdg_toplevel.
func wantsFramelessDecorations(opts backend.WindowOptions) bool {
	return opts.Frameless ||
		opts.Role == backend.WindowRolePanel ||
		opts.TitleBarStyle == backend.TitleBarCustom
}

// wantsTransparentSurface reports whether window options require a
// per-pixel transparent Wayland surface: [theme.BackdropTransparent], a
// custom-titlebar window (rounded corners composite against the compositor),
// or an initial transparency.
func wantsTransparentSurface(opts backend.WindowOptions) bool {
	return opts.Backdrop == theme.BackdropTransparent ||
		(opts.TitleBarStyle == backend.TitleBarCustom && opts.Role != backend.WindowRolePanel) ||
		opts.Transparency > 0
}

// resolveDecorOverride maps a typed backend.LinuxWaylandDecoration to
// the decoration override string accepted by chooseDecorationMode. The
// host has already folded KITE_WAYLAND_DECOR into cfg.
func resolveDecorOverride(cfg backend.LinuxWaylandDecoration) string {
	switch cfg {
	case backend.LinuxDecorSSD:
		return "ssd"
	case backend.LinuxDecorLibdecor:
		return "libdecor"
	case backend.LinuxDecorBuiltin:
		return "builtin"
	case backend.LinuxDecorNone:
		return "none"
	default:
		return ""
	}
}

// wantsNativeBackdrop reports whether the typed Linux config permits the
// native Wayland blur backdrop. LinuxBackdropNone suppresses it entirely.
func wantsNativeBackdrop(cfg backend.LinuxBackdropMode) bool {
	return cfg != backend.LinuxBackdropNone
}

// resizeEdge maps a Kite [backend.ResizeEdge] to the xdg_toplevel
// resize edge enum (wl_output/xdg-decoration edge values).
func resizeEdge(edge backend.ResizeEdge) uint32 {
	switch edge {
	case backend.ResizeEdgeTop:
		return xdgResizeEdgeTop
	case backend.ResizeEdgeBottom:
		return xdgResizeEdgeBottom
	case backend.ResizeEdgeLeft:
		return xdgResizeEdgeLeft
	case backend.ResizeEdgeTopLeft:
		return xdgResizeEdgeTopLeft
	case backend.ResizeEdgeBottomLeft:
		return xdgResizeEdgeBottomLeft
	case backend.ResizeEdgeRight:
		return xdgResizeEdgeRight
	case backend.ResizeEdgeTopRight:
		return xdgResizeEdgeTopRight
	case backend.ResizeEdgeBottomRight:
		return xdgResizeEdgeBottomRight
	default:
		return xdgResizeEdgeNone
	}
}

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

const (
	layerAnchorTop    uint32 = 1 << 0
	layerAnchorBottom uint32 = 1 << 1
	layerAnchorLeft   uint32 = 1 << 2
	layerAnchorRight  uint32 = 1 << 3
)

// outputLogicalSize converts a wl_output current physical mode, transform, and
// scale factor into logical screen dimensions.
func outputLogicalSize(modeW, modeH, transform int32, scale float32) (float32, float32) {
	if modeW <= 0 || modeH <= 0 {
		return 0, 0
	}
	// wl_output::transform 1 (90), 3 (270), 5 (flipped-90), 7 (flipped-270) swap axes.
	if transform == 1 || transform == 3 || transform == 5 || transform == 7 {
		modeW, modeH = modeH, modeW
	}
	if scale <= 0 {
		scale = 1
	}
	return float32(modeW) / scale, float32(modeH) / scale
}

func clampLayerMargin(val, maxVal, margin int32) int32 {
	if maxVal < margin {
		maxVal = margin
	}
	if val < margin {
		return margin
	}
	if val > maxVal {
		return maxVal
	}
	return val
}

func isKDEDesktop(xdgDesktop string) bool {
	return xdg.IsKDE(xdgDesktop)
}

type kdePanelEdge uint8

const (
	kdeEdgeUnknown kdePanelEdge = iota
	kdeEdgeTop
	kdeEdgeBottom
	kdeEdgeLeft
	kdeEdgeRight
)

type kdePanelConfig struct {
	edge     kdePanelEdge
	floating bool
}

// parseKDEPanelEdge parses KDE Plasma's plasma-org.kde.plasma.desktop-appletsrc
// to determine which screen edge hosts the system tray panel (Plasma::Types::Location:
// 3 = TopEdge, 4 = BottomEdge, 5 = LeftEdge, 6 = RightEdge).
func parseKDEPanelEdge(content string) kdePanelEdge {
	cfg, _ := parseKDEPanelAppletsRC(content)
	return cfg.edge
}

// parseKDEPanelConfig parses plasma-org.kde.plasma.desktop-appletsrc and
// plasmashellrc to determine the system-tray panel's edge and whether KDE
// Plasma's Floating Panel mode (floating=1) is enabled for that panel.
func parseKDEPanelConfig(appletsRC, plasmashellRC string) kdePanelConfig {
	cfg, panelID := parseKDEPanelAppletsRC(appletsRC)
	if panelID != "" && plasmashellRC != "" {
		if fl, ok := parseKDEPanelFloating(plasmashellRC, panelID); ok {
			cfg.floating = fl
		}
	}
	return cfg
}

func parseKDEPanelAppletsRC(content string) (kdePanelConfig, string) {
	type containment struct {
		location   kdePanelEdge
		isPanel    bool
		hasSysTray bool
		floating   bool
	}
	containments := make(map[string]*containment)
	var order []string
	getContainment := func(id string) *containment {
		c := containments[id]
		if c == nil {
			c = &containment{}
			containments[id] = c
			order = append(order, id)
		}
		return c
	}

	var curID string
	var inApplet bool
	for rawLine := range strings.SplitSeq(content, "\n") {
		line := strings.TrimSpace(rawLine)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			curID = ""
			inApplet = false
			rest, ok := strings.CutPrefix(line, "[Containments][")
			if !ok {
				continue
			}
			end := strings.IndexByte(rest, ']')
			if end <= 0 {
				continue
			}
			id := rest[:end]
			tail := rest[end+1:]
			if tail == "" {
				curID = id
				inApplet = false
			} else if strings.HasPrefix(tail, "[Applets][") && strings.Count(tail, "[") == 2 {
				curID = id
				inApplet = true
			}
			continue
		}
		if curID == "" {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		k = strings.TrimSpace(k)
		v = strings.TrimSpace(v)
		c := getContainment(curID)
		if !inApplet {
			switch k {
			case "location":
				switch v {
				case "3":
					c.location = kdeEdgeTop
				case "4":
					c.location = kdeEdgeBottom
				case "5":
					c.location = kdeEdgeLeft
				case "6":
					c.location = kdeEdgeRight
				}
			case "floating":
				c.floating = v == "1" || strings.EqualFold(v, "true")
			case "plugin":
				switch v {
				case "org.kde.panel":
					c.isPanel = true
				case "org.kde.plasma.private.systemtray", "org.kde.plasma.systemtray":
					c.hasSysTray = true
				}
			}
		} else if k == "plugin" && (v == "org.kde.plasma.systemtray" || v == "org.kde.plasma.private.systemtray") {
			c.hasSysTray = true
		}
	}

	// Prefer the containment that directly hosts the system tray.
	for _, id := range order {
		if c := containments[id]; c.hasSysTray && c.location != kdeEdgeUnknown {
			return kdePanelConfig{edge: c.location, floating: c.floating}, id
		}
	}
	// Fall back to the first panel containment with a valid edge.
	for _, id := range order {
		if c := containments[id]; c.isPanel && c.location != kdeEdgeUnknown {
			return kdePanelConfig{edge: c.location, floating: c.floating}, id
		}
	}
	return kdePanelConfig{}, ""
}

// parseKDEPanelFloating reads floating=<0|1> from ~/.config/plasmashellrc
// under [PlasmaViews][Panel <panelID>].
func parseKDEPanelFloating(content, panelID string) (bool, bool) {
	wantSection := "[PlasmaViews][Panel " + panelID + "]"
	inTarget := false
	for rawLine := range strings.SplitSeq(content, "\n") {
		line := strings.TrimSpace(rawLine)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			inTarget = line == wantSection
			continue
		}
		if !inTarget {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		if strings.TrimSpace(k) == "floating" {
			val := strings.TrimSpace(v)
			return val == "1" || strings.EqualFold(val, "true"), true
		}
	}
	return false, false
}

// computeLayerAnchor calculates zwlr_layer_surface_v1 anchor flags and margins
// (top, right, bottom, left) for a floating panel. Because the layer surface
// uses exclusive_zone = 0, anchoring to the bar's edge lets KWin/wlroots place
// the panel cleanly adjacent to the panel bar without overlapping it, while
// clamping the perpendicular axis keeps the panel inside the output bounds.
func computeLayerAnchor(anchor geom.Rect, hasAnchor bool, width, height, screenW, screenH float32, xdgDesktop string, kde kdePanelConfig) (flags uint32, top, right, bottom, left int32) {
	const (
		edgeMargin        int32 = 8
		kdeBarGap         int32 = 3
		kdeFloatingBarGap int32 = 14
	)
	barGap := kdeBarGap
	if kde.floating {
		barGap = kdeFloatingBarGap
	}
	if !hasAnchor || (anchor.Origin.X <= 0 && anchor.Origin.Y <= 0 && anchor.Size.Width <= 0 && anchor.Size.Height <= 0) || screenW <= 0 || screenH <= 0 {
		if isKDEDesktop(xdgDesktop) {
			switch kde.edge {
			case kdeEdgeTop:
				return layerAnchorTop | layerAnchorRight, barGap, edgeMargin, 0, 0
			case kdeEdgeLeft:
				return layerAnchorBottom | layerAnchorLeft, 0, 0, edgeMargin, barGap
			case kdeEdgeRight:
				return layerAnchorBottom | layerAnchorRight, 0, barGap, edgeMargin, 0
			default:
				return layerAnchorBottom | layerAnchorRight, 0, edgeMargin, barGap, 0
			}
		}
		return layerAnchorTop | layerAnchorRight, edgeMargin, edgeMargin, 0, 0
	}

	cx := anchor.Origin.X + anchor.Size.Width/2
	cy := anchor.Origin.Y + anchor.Size.Height/2

	maxLeft := int32(math.Round(float64(screenW-width))) - edgeMargin
	maxTop := int32(math.Round(float64(screenH-height))) - edgeMargin
	clampedLeft := clampLayerMargin(int32(math.Round(float64(cx-width/2))), maxLeft, edgeMargin)
	clampedTop := clampLayerMargin(int32(math.Round(float64(cy-height/2))), maxTop, edgeMargin)

	distTop := cy
	distBottom := screenH - cy
	distLeft := cx
	distRight := screenW - cx

	// Prefer bottom/top horizontal panels (KDE Plasma default bottom panel,
	// top panels / Waybar) when the click is in the outer vertical quarter or
	// closest to the top/bottom edge.
	if cy >= screenH*0.75 || (distBottom <= distTop && distBottom <= distLeft && distBottom <= distRight) {
		if isKDEDesktop(xdgDesktop) {
			if cx >= screenW/2 {
				return layerAnchorBottom | layerAnchorRight, 0, edgeMargin, barGap, 0
			}
			return layerAnchorBottom | layerAnchorLeft, 0, 0, barGap, edgeMargin
		}
		return layerAnchorBottom | layerAnchorLeft, 0, 0, edgeMargin, clampedLeft
	}
	if cy <= screenH*0.25 || (distTop <= distBottom && distTop <= distLeft && distTop <= distRight) {
		if isKDEDesktop(xdgDesktop) {
			if cx >= screenW/2 {
				return layerAnchorTop | layerAnchorRight, barGap, edgeMargin, 0, 0
			}
			return layerAnchorTop | layerAnchorLeft, barGap, 0, 0, edgeMargin
		}
		return layerAnchorTop | layerAnchorLeft, edgeMargin, 0, 0, clampedLeft
	}
	sideGap := edgeMargin
	if isKDEDesktop(xdgDesktop) {
		sideGap = barGap
	}
	if distLeft <= distRight {
		return layerAnchorTop | layerAnchorLeft, clampedTop, 0, 0, sideGap
	}
	return layerAnchorTop | layerAnchorRight, clampedTop, sideGap, 0, 0
}

const frameCallbackTimeout = 35 * time.Millisecond

// framePacer tracks a Wayland wl_surface.frame callback handle and its arming
// timestamp so the event loop never stalls on uncommitted or compositor-withheld
// frame callbacks, even under continuous input events.
type framePacer struct {
	callback uintptr
	armedAt  time.Time
}

func (p *framePacer) arm(cb uintptr, now time.Time) {
	p.callback = cb
	if cb != 0 {
		p.armedAt = now
	} else {
		p.armedAt = time.Time{}
	}
}

func (p *framePacer) endFrame(presented bool) uintptr {
	if presented || p.callback == 0 {
		return 0
	}
	return p.reset()
}

func (p *framePacer) done(cb uintptr) {
	if p.callback == cb {
		p.callback = 0
		p.armedAt = time.Time{}
	}
}

func (p *framePacer) reset() uintptr {
	cb := p.callback
	p.callback = 0
	p.armedAt = time.Time{}
	return cb
}

func (p *framePacer) active() bool {
	return p.callback != 0
}

func (p *framePacer) expireIfStale(needFrame bool, now time.Time) uintptr {
	if !needFrame || p.callback == 0 {
		return 0
	}
	if !p.armedAt.IsZero() && now.Sub(p.armedAt) < frameCallbackTimeout {
		return 0
	}
	return p.reset()
}

func (p *framePacer) pollTimeout(needFrame bool, now time.Time) time.Duration {
	if !needFrame {
		return -1
	}
	if p.callback == 0 || p.armedAt.IsZero() {
		return 0
	}
	rem := frameCallbackTimeout - now.Sub(p.armedAt)
	if rem <= 0 {
		return 0
	}
	return rem
}

// xdg_positioner enum constants from the Wayland xdg-shell specification.
const (
	xdgPositionerAnchorTopLeft      uint32 = 5
	xdgPositionerAnchorTopRight     uint32 = 7
	xdgPositionerGravityBottomRight uint32 = 8

	xdgPositionerConstraintSlideX uint32 = 1
	xdgPositionerConstraintSlideY uint32 = 2
	xdgPositionerConstraintFlipX  uint32 = 4
	xdgPositionerConstraintFlipY  uint32 = 8
)

type popupPositionerParams struct {
	width, height        int32
	anchorX, anchorY     int32
	anchorW, anchorH     int32
	anchor, gravity      uint32
	constraintAdjustment uint32
	offsetX, offsetY     int32
}

// computePopupPositioner builds valid xdg_positioner parameters from a parent-relative
// logical anchor rectangle and content-to-xdg surface offset.
// Point anchors (width <= 1) open down-right from the point; wider row anchors
// (submenus) open to the right of the row with a small overlap and flip to the
// left automatically when constrained by the monitor edge.
func computePopupPositioner(anchor geom.Rect, offsetX, offsetY int32, width, height float32) popupPositionerParams {
	w := max(int32(1), int32(math.Round(float64(width))))
	h := max(int32(1), int32(math.Round(float64(height))))
	ax := int32(math.Round(float64(anchor.Origin.X))) + offsetX
	ay := int32(math.Round(float64(anchor.Origin.Y))) + offsetY
	aw := max(int32(1), int32(math.Round(float64(anchor.Size.Width))))
	ah := max(int32(1), int32(math.Round(float64(anchor.Size.Height))))

	p := popupPositionerParams{
		width:   w,
		height:  h,
		anchorX: ax,
		anchorY: ay,
		anchorW: aw,
		anchorH: ah,
		gravity: xdgPositionerGravityBottomRight,
		constraintAdjustment: xdgPositionerConstraintFlipX |
			xdgPositionerConstraintFlipY |
			xdgPositionerConstraintSlideX |
			xdgPositionerConstraintSlideY,
	}
	if anchor.Size.Width > 1 {
		p.anchor = xdgPositionerAnchorTopRight
		p.offsetX = -2
		p.offsetY = -4
	} else {
		p.anchor = xdgPositionerAnchorTopLeft
	}
	return p
}

func (p *popupPositionerParams) position(at backend.Placement, offset geom.Point) {
	const (
		top, bottom, left, right                   = 1, 2, 3, 4
		topLeft, bottomLeft, topRight, bottomRight = 5, 6, 7, 8
	)
	edges := [...][3][2]uint32{
		backend.SideBottom: {{bottomLeft, bottomRight}, {bottom, bottom}, {bottomRight, bottomLeft}},
		backend.SideTop:    {{topLeft, topRight}, {top, top}, {topRight, topLeft}},
		backend.SideRight:  {{topRight, bottomRight}, {right, right}, {bottomRight, topRight}},
		backend.SideLeft:   {{topLeft, bottomLeft}, {left, left}, {bottomLeft, topLeft}},
	}
	if at.Side > backend.SideLeft || at.Align > backend.AlignEnd {
		at = backend.Placement{}
	}
	pair := edges[at.Side][at.Align]
	p.anchor, p.gravity = pair[0], pair[1]
	p.offsetX = int32(math.Round(float64(offset.X)))
	p.offsetY = int32(math.Round(float64(offset.Y)))
}

// prepareDisplayRead loops wl_display_prepare_read / wl_display_dispatch_pending
// until prepare returns 0 (incrementing libwayland's reader_count so the caller
// must pair it with one read_events or cancel_read) or dispatchPending fails
// with a fatal display error (returning prepared == false so the caller must
// not call wl_display_cancel_read).
func prepareDisplayRead(
	prepare func() int32,
	dispatchPending func() int32,
	onDispatchErr func() error,
) (prepared bool, err error) {
	prepared = true
	for prepare() != 0 {
		if dispatchPending() < 0 {
			if dErr := onDispatchErr(); dErr != nil {
				err = dErr
				prepared = false
				break
			}
		}
	}
	return prepared, err
}
