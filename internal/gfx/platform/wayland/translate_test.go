package wayland

import (
	"errors"
	"testing"
	"time"

	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/key"
	"github.com/masterkeysrd/kite/core/mouse"
	"github.com/masterkeysrd/kite/core/theme"
	"github.com/masterkeysrd/kite/gfx/backend"
)

func TestWLFixedToFloat32(t *testing.T) {
	for _, tc := range []struct {
		raw  int32
		want float32
	}{
		{0, 0},
		{256, 1},
		{384, 1.5},
		{-256, -1},
		{128, 0.5},
	} {
		if got := wlFixedToFloat32(tc.raw); got != tc.want {
			t.Errorf("wlFixedToFloat32(%d) = %v, want %v", tc.raw, got, tc.want)
		}
	}
}

func TestScales(t *testing.T) {
	if got := fractionalScale(0); got != 1 {
		t.Errorf("fractionalScale(0) = %v, want 1", got)
	}
	if got := fractionalScale(120); got != 1 {
		t.Errorf("fractionalScale(120) = %v, want 1", got)
	}
	if got := fractionalScale(150); got != 1.25 {
		t.Errorf("fractionalScale(150) = %v, want 1.25", got)
	}
	if got := fractionalScale(240); got != 2 {
		t.Errorf("fractionalScale(240) = %v, want 2", got)
	}
	if got := integerScale(0); got != 1 {
		t.Errorf("integerScale(0) = %v, want 1", got)
	}
	if got := integerScale(-2); got != 1 {
		t.Errorf("integerScale(-2) = %v, want 1", got)
	}
	if got := integerScale(2); got != 2 {
		t.Errorf("integerScale(2) = %v, want 2", got)
	}
}

func TestPointerTranslation(t *testing.T) {
	for _, tc := range []struct {
		button, state uint32
		mod           key.Mod
		want          backend.RawMouseEvent
	}{
		{btnLeft, pointerButtonPressed, key.ModShift,
			backend.RawMouseEvent{X: 10, Y: 20, Button: mouse.ButtonLeft, Mod: key.ModShift}},
		{btnRight, pointerButtonReleased, 0,
			backend.RawMouseEvent{X: 10, Y: 20, Button: mouse.ButtonRight, Action: mouse.ActionUp}},
		{btnMiddle, pointerButtonPressed, key.ModCtrl,
			backend.RawMouseEvent{X: 10, Y: 20, Button: mouse.ButtonMiddle, Mod: key.ModCtrl}},
	} {
		got := translatePointerButton(geom.Point{X: 10, Y: 20}, tc.button, tc.state, tc.mod)
		if got == nil || *got != tc.want {
			t.Errorf("button %d = %+v, want %+v", tc.button, got, tc.want)
		}
	}
	at := geom.Point{X: 10, Y: 20}
	if got := translatePointerButton(at, 0x199, pointerButtonPressed, 0); got != nil {
		t.Errorf("unknown button = %+v, want nil", got)
	}
	for _, tc := range []struct {
		axis   uint32
		value  int32
		dx, dy float32
	}{
		{pointerAxisVertical, 256 * 15, 0, 15},
		{pointerAxisHorizontal, -256 * 10, -10, 0},
	} {
		got := translatePointerAxis(geom.Point{X: 5, Y: 6}, tc.axis, tc.value, 0)
		want := backend.RawMouseEvent{
			X: 5, Y: 6, Action: mouse.ActionWheel, DeltaX: tc.dx, DeltaY: tc.dy,
		}
		if got == nil || *got != want {
			t.Errorf("axis %d = %+v, want %+v", tc.axis, got, want)
		}
	}
	if got := translatePointerAxis(geom.Point{X: 5, Y: 6}, pointerAxisVertical, 0, 0); got != nil {
		t.Errorf("zero axis = %+v, want nil", got)
	}
}

func TestCursorNames(t *testing.T) {
	shapes := []backend.Cursor{
		backend.CursorDefault,
		backend.CursorPointer,
		backend.CursorText,
		backend.CursorNotAllowed,
		backend.CursorGrab,
		backend.CursorResizeEW,
		backend.CursorResizeNS,
	}
	seen := make(map[string]bool)
	for _, s := range shapes {
		names := cursorNames(s)
		if len(names) == 0 || names[0] == "" {
			t.Errorf("cursorNames(%v) empty", s)
		}
		if seen[names[0]] {
			t.Errorf("duplicate primary cursor name %q", names[0])
		}
		seen[names[0]] = true
	}
}

func TestChooseDecorationMode(t *testing.T) {
	tests := []struct {
		name           string
		override       string
		frameless      bool
		hasServerDecor bool
		hasLibdecor    bool
		hasBuiltinCSD  bool
		want           decorationMode
	}{
		{
			name:           "frameless suppresses all decoration tiers",
			override:       "builtin",
			frameless:      true,
			hasServerDecor: true,
			hasLibdecor:    true,
			hasBuiltinCSD:  true,
			want:           decorationNone,
		},
		{
			name:           "frameless without decorations",
			frameless:      true,
			hasServerDecor: false,
			hasLibdecor:    false,
			hasBuiltinCSD:  false,
			want:           decorationNone,
		},
		{
			name:           "server-side decoration preferred over libdecor and builtin",
			hasServerDecor: true,
			hasLibdecor:    true,
			hasBuiltinCSD:  true,
			want:           decorationServerSide,
		},
		{
			name:           "server-side decoration without libdecor",
			hasServerDecor: true,
			hasLibdecor:    false,
			hasBuiltinCSD:  true,
			want:           decorationServerSide,
		},
		{
			name:           "libdecor used when no server-side decoration manager",
			hasServerDecor: false,
			hasLibdecor:    true,
			hasBuiltinCSD:  true,
			want:           decorationLibdecor,
		},
		{
			name:           "builtin CSD used when no ssd or libdecor",
			hasServerDecor: false,
			hasLibdecor:    false,
			hasBuiltinCSD:  true,
			want:           decorationBuiltinCSD,
		},
		{
			name:           "raw xdg-shell fallback when nothing available",
			hasServerDecor: false,
			hasLibdecor:    false,
			hasBuiltinCSD:  false,
			want:           decorationNone,
		},
		{
			name:           "override auto behaves like empty",
			override:       "auto",
			hasServerDecor: false,
			hasLibdecor:    false,
			hasBuiltinCSD:  true,
			want:           decorationBuiltinCSD,
		},
		{
			name:           "override builtin forces Tier 3 even when ssd and libdecor exist",
			override:       "builtin",
			hasServerDecor: true,
			hasLibdecor:    true,
			hasBuiltinCSD:  true,
			want:           decorationBuiltinCSD,
		},
		{
			name:           "override libdecor prefers libdecor over ssd",
			override:       "libdecor",
			hasServerDecor: true,
			hasLibdecor:    true,
			hasBuiltinCSD:  true,
			want:           decorationLibdecor,
		},
		{
			name:           "override ssd picks ssd when available",
			override:       "ssd",
			hasServerDecor: true,
			hasLibdecor:    true,
			hasBuiltinCSD:  true,
			want:           decorationServerSide,
		},
		{
			name:           "override none disables decorations",
			override:       "none",
			hasServerDecor: true,
			hasLibdecor:    true,
			hasBuiltinCSD:  true,
			want:           decorationNone,
		},
		{
			name:           "override builtin falls back to none when subcompositor/shm missing",
			override:       "builtin",
			hasServerDecor: false,
			hasLibdecor:    false,
			hasBuiltinCSD:  false,
			want:           decorationNone,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := chooseDecorationMode(tc.override, tc.frameless, tc.hasServerDecor, tc.hasLibdecor, tc.hasBuiltinCSD); got != tc.want {
				t.Errorf("chooseDecorationMode(%q, %v, %v, %v, %v) = %v, want %v",
					tc.override, tc.frameless, tc.hasServerDecor, tc.hasLibdecor, tc.hasBuiltinCSD, got, tc.want)
			}
		})
	}
}

func TestParseColorSchemeOutput(t *testing.T) {
	tests := []struct {
		name      string
		gsettings string
		gtk       string
		xdg       string
		want      theme.Scheme
	}{
		{"gsettings prefer-dark", "'prefer-dark'\n", "", "ubuntu:GNOME", theme.SchemeDark},
		{"gsettings prefer-light", "'prefer-light'\n", "", "ubuntu:GNOME", theme.SchemeLight},
		{"gsettings default", "'default'\n", "", "ubuntu:GNOME", theme.SchemeLight},
		{
			name:      "gtk dark overrides prefer-light",
			gsettings: "'prefer-light'\n",
			gtk:       "Adwaita:dark",
			xdg:       "GNOME",
			want:      theme.SchemeDark,
		},
		{
			name:      "gtk light overrides prefer-dark",
			gsettings: "'prefer-dark'\n",
			gtk:       "Yaru-light",
			xdg:       "ubuntu:GNOME",
			want:      theme.SchemeLight,
		},
		{
			name:      "gtk neutral honors gsettings prefer-dark",
			gsettings: "'prefer-dark'\n",
			gtk:       "Adwaita",
			xdg:       "GNOME",
			want:      theme.SchemeDark,
		},
		{"empty fallback light", "", "", "", theme.SchemeLight},
		{"empty fallback xdg dark", "", "", "Custom-Dark", theme.SchemeDark},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := parseColorSchemeOutput(tc.gsettings, tc.gtk, tc.xdg); got != tc.want {
				t.Errorf("parseColorSchemeOutput(%q, %q, %q) = %v, want %v",
					tc.gsettings, tc.gtk, tc.xdg, got, tc.want)
			}
		})
	}
}

func TestQuantizeIMECursorRect(t *testing.T) {
	tests := []struct {
		name string
		rect geom.Rect
		want imeCursorRect
	}{
		{
			name: "normal rect",
			rect: geom.Rect{Origin: geom.Point{X: 12.6, Y: 34.4}, Size: geom.Size{Width: 1.4, Height: 18.7}},
			want: imeCursorRect{x: 13, y: 34, w: 1, h: 19},
		},
		{
			name: "negative origin and zero size clamped",
			rect: geom.Rect{Origin: geom.Point{X: -5, Y: -2}, Size: geom.Size{Width: 0, Height: 0}},
			want: imeCursorRect{x: 0, y: 0, w: 1, h: 1},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := quantizeIMECursorRect(tc.rect); got != tc.want {
				t.Errorf("quantizeIMECursorRect(%+v) = %+v, want %+v", tc.rect, got, tc.want)
			}
		})
	}
}

func TestIMETrackerTransitions(t *testing.T) {
	var tr imeTracker

	// Inactive -> inactive is a no-op.
	if act, _ := tr.update(geom.Rect{}, false); act != imeActionNone {
		t.Fatalf("inactive->inactive action = %v, want imeActionNone", act)
	}

	// Inactive -> active enables and sets rect.
	r1 := geom.Rect{Origin: geom.Point{X: 10.2, Y: 20.4}, Size: geom.Size{Width: 1.2, Height: 16.0}}
	act, q := tr.update(r1, true)
	if act != imeActionEnable || q != (imeCursorRect{x: 10, y: 20, w: 1, h: 16}) {
		t.Fatalf("inactive->active = (%v, %+v), want (enable, {10 20 1 16})", act, q)
	}

	// Sub-pixel jitter that quantizes identically is deduped.
	r1Jitter := geom.Rect{Origin: geom.Point{X: 10.4, Y: 19.8}, Size: geom.Size{Width: 1.4, Height: 16.2}}
	if act, _ := tr.update(r1Jitter, true); act != imeActionNone {
		t.Fatalf("same quantized rect action = %v, want imeActionNone", act)
	}

	// Moved rect updates cursor rectangle.
	r2 := geom.Rect{Origin: geom.Point{X: 18, Y: 20}, Size: geom.Size{Width: 1, Height: 16}}
	act, q = tr.update(r2, true)
	if act != imeActionUpdateRect || q != (imeCursorRect{x: 18, y: 20, w: 1, h: 16}) {
		t.Fatalf("moved rect = (%v, %+v), want (updateRect, {18 20 1 16})", act, q)
	}

	// Active -> inactive disables.
	if act, _ := tr.update(geom.Rect{}, false); act != imeActionDisable {
		t.Fatalf("active->inactive action = %v, want imeActionDisable", act)
	}

	// Repeated inactive is a no-op again.
	if act, _ := tr.update(geom.Rect{}, false); act != imeActionNone {
		t.Fatalf("second inactive action = %v, want imeActionNone", act)
	}
}

func TestParseKDEPanelEdge(t *testing.T) {
	topPanelRC := `
[Containments][1]
location=1
plugin=org.kde.plasma.folder

[Containments][2]
formfactor=2
location=3
plugin=org.kde.panel

[Containments][2][Applets][10]
plugin=org.kde.plasma.systemtray
`
	if got := parseKDEPanelEdge(topPanelRC); got != kdeEdgeTop {
		t.Fatalf("top panel = %v, want kdeEdgeTop", got)
	}

	multiPanelRC := `
[Containments][2]
location=4
plugin=org.kde.panel

[Containments][5]
location=3
plugin=org.kde.panel

[Containments][5][Applets][12]
plugin=org.kde.plasma.systemtray
`
	if got := parseKDEPanelEdge(multiPanelRC); got != kdeEdgeTop {
		t.Fatalf("multi panel with tray on top = %v, want kdeEdgeTop", got)
	}

	rightPanelRC := `
[Containments][7]
location=6
plugin=org.kde.panel
`
	if got := parseKDEPanelEdge(rightPanelRC); got != kdeEdgeRight {
		t.Fatalf("right panel fallback = %v, want kdeEdgeRight", got)
	}

	plasmaShellRC := `
[PlasmaViews][Panel 5]
floating=1
thickness=44

[PlasmaViews][Panel 2]
floating=0
`
	cfg := parseKDEPanelConfig(multiPanelRC, plasmaShellRC)
	if cfg.edge != kdeEdgeTop || !cfg.floating {
		t.Fatalf("parseKDEPanelConfig floating top panel = %+v, want {top, true}", cfg)
	}
	cfgDocked := parseKDEPanelConfig(topPanelRC, plasmaShellRC)
	if cfgDocked.edge != kdeEdgeTop || cfgDocked.floating {
		t.Fatalf("parseKDEPanelConfig docked panel = %+v, want {top, false}", cfgDocked)
	}
}

func TestComputeLayerAnchor(t *testing.T) {
	// Unanchored fallback on non-KDE -> top-right with 8px margin.
	flags, top, right, bottom, left := computeLayerAnchor(geom.Rect{}, false, 320, 420, 1920, 1080, "sway", kdePanelConfig{})
	if flags != layerAnchorTop|layerAnchorRight || top != 8 || right != 8 || bottom != 0 || left != 0 {
		t.Fatalf("unanchored sway = (%#x, %d, %d, %d, %d)", flags, top, right, bottom, left)
	}

	// Unanchored fallback on KDE with top panel -> top-right (3px below top bar, 8px from right edge).
	flags, top, right, bottom, left = computeLayerAnchor(geom.Rect{}, false, 320, 420, 1920, 1080, "KDE", kdePanelConfig{edge: kdeEdgeTop})
	if flags != layerAnchorTop|layerAnchorRight || top != 3 || right != 8 || bottom != 0 || left != 0 {
		t.Fatalf("unanchored KDE top = (%#x, %d, %d, %d, %d)", flags, top, right, bottom, left)
	}

	// Unanchored fallback on KDE with floating bottom panel -> 14px clearance above taskbar.
	flags, top, right, bottom, left = computeLayerAnchor(geom.Rect{}, false, 320, 420, 1920, 1080, "KDE", kdePanelConfig{edge: kdeEdgeBottom, floating: true})
	if flags != layerAnchorBottom|layerAnchorRight || top != 0 || right != 8 || bottom != 14 || left != 0 {
		t.Fatalf("unanchored KDE floating bottom = (%#x, %d, %d, %d, %d)", flags, top, right, bottom, left)
	}

	// Unanchored fallback on KDE with bottom/unknown panel -> bottom-right (3px above taskbar, 8px from right edge).
	flags, top, right, bottom, left = computeLayerAnchor(geom.Rect{}, false, 320, 420, 1920, 1080, "KDE", kdePanelConfig{})
	if flags != layerAnchorBottom|layerAnchorRight || top != 0 || right != 8 || bottom != 3 || left != 0 {
		t.Fatalf("unanchored KDE = (%#x, %d, %d, %d, %d)", flags, top, right, bottom, left)
	}

	// Unknown output bounds -> safe fallback (never pushes off-screen).
	flags, top, right, bottom, left = computeLayerAnchor(geom.Rect{Origin: geom.Point{X: 1850, Y: 1060}}, true, 320, 420, 0, 0, "KDE", kdePanelConfig{edge: kdeEdgeBottom})
	if flags != layerAnchorBottom|layerAnchorRight || top != 0 || right != 8 || bottom != 3 || left != 0 {
		t.Fatalf("unknown output KDE = (%#x, %d, %d, %d, %d)", flags, top, right, bottom, left)
	}

	// KDE default bottom-right tray click -> right-aligned to bottom-right corner
	// matching native KDE Plasma 6 system-tray popups.
	flags, top, right, bottom, left = computeLayerAnchor(geom.Rect{Origin: geom.Point{X: 1480, Y: 1060}}, true, 320, 420, 1920, 1080, "KDE", kdePanelConfig{edge: kdeEdgeBottom})
	if flags != layerAnchorBottom|layerAnchorRight || top != 0 || right != 8 || bottom != 3 || left != 0 {
		t.Fatalf("kde bottom-right = (%#x, %d, %d, %d, %d), want (bottom|right, 0, 8, 3, 0)", flags, top, right, bottom, left)
	}

	// Non-KDE bottom bar click -> centered on anchor, clamped 8px inside right edge.
	flags, top, right, bottom, left = computeLayerAnchor(geom.Rect{Origin: geom.Point{X: 1850, Y: 1060}}, true, 320, 420, 1920, 1080, "sway", kdePanelConfig{})
	if flags != layerAnchorBottom|layerAnchorLeft || top != 0 || right != 0 || bottom != 8 || left != 1592 {
		t.Fatalf("sway bottom-right = (%#x, %d, %d, %d, %d), want (bottom|left, 0, 0, 8, 1592)", flags, top, right, bottom, left)
	}

	// Top bar tray click -> anchored 8px below top bar, centered on anchor when inside bounds.
	flags, top, right, bottom, left = computeLayerAnchor(geom.Rect{Origin: geom.Point{X: 1000, Y: 24}, Size: geom.Size{Width: 20, Height: 20}}, true, 300, 200, 1920, 1080, "sway", kdePanelConfig{})
	if flags != layerAnchorTop|layerAnchorLeft || top != 8 || right != 0 || bottom != 0 || left != 860 {
		t.Fatalf("top bar = (%#x, %d, %d, %d, %d), want (top|left, 8, 0, 0, 860)", flags, top, right, bottom, left)
	}

	// Vertical right panel -> anchored to right edge, vertically clamped.
	flags, top, right, bottom, left = computeLayerAnchor(geom.Rect{Origin: geom.Point{X: 1900, Y: 540}}, true, 320, 420, 1920, 1080, "KDE", kdePanelConfig{edge: kdeEdgeRight})
	if flags != layerAnchorTop|layerAnchorRight || top != 330 || right != 3 || bottom != 0 || left != 0 {
		t.Fatalf("right vertical bar = (%#x, %d, %d, %d, %d), want (top|right, 330, 3, 0, 0)", flags, top, right, bottom, left)
	}

	// Vertical left panel -> anchored to left edge, vertically clamped.
	flags, top, right, bottom, left = computeLayerAnchor(geom.Rect{Origin: geom.Point{X: 20, Y: 540}}, true, 320, 420, 1920, 1080, "KDE", kdePanelConfig{edge: kdeEdgeLeft})
	if flags != layerAnchorTop|layerAnchorLeft || top != 330 || right != 0 || bottom != 0 || left != 3 {
		t.Fatalf("left vertical bar = (%#x, %d, %d, %d, %d), want (top|left, 330, 0, 0, 3)", flags, top, right, bottom, left)
	}

	// Out-of-bounds / physical HiDPI coordinates still clamp cleanly inside the logical output.
	flags, top, right, bottom, left = computeLayerAnchor(geom.Rect{Origin: geom.Point{X: 3700, Y: 2100}}, true, 320, 420, 1920, 1080, "KDE", kdePanelConfig{edge: kdeEdgeBottom})
	if flags != layerAnchorBottom|layerAnchorRight || bottom != 3 || right != 8 {
		t.Fatalf("clamped HiDPI KDE = (%#x, %d, %d, %d, %d), want (bottom|right, bottom=3, right=8)", flags, top, right, bottom, left)
	}

	// Rotated output swaps physical width/height before dividing by scale.
	if w, h := outputLogicalSize(3840, 2160, 1, 2); w != 1080 || h != 1920 {
		t.Fatalf("rotated outputLogicalSize = (%v, %v), want (1080, 1920)", w, h)
	}
}

func TestFramePacerNonPresentingClearsImmediately(t *testing.T) {
	var p framePacer
	t0 := time.Unix(100, 0)

	p.arm(0x1234, t0)
	if !p.active() {
		t.Fatal("expected pacer active after arm")
	}

	// Non-presenting frame must immediately release the uncommitted wl_surface.frame callback.
	if stale := p.endFrame(false); stale != 0x1234 {
		t.Fatalf("endFrame(false) = %#x, want 0x1234", stale)
	}
	if p.active() {
		t.Fatal("expected pacer inactive after non-presenting frame")
	}
	if got := p.pollTimeout(true, t0.Add(time.Millisecond)); got != 0 {
		t.Fatalf("pollTimeout(needFrame=true) after non-presenting frame = %v, want 0", got)
	}
}

func TestFramePacerCommittedDeadlineNeverStallsUnderContinuousInput(t *testing.T) {
	var p framePacer
	t0 := time.Unix(100, 0)

	p.arm(0x5678, t0)
	if stale := p.endFrame(true); stale != 0 {
		t.Fatalf("endFrame(true) = %#x, want 0", stale)
	}
	if !p.active() {
		t.Fatal("expected pacer active after presenting frame")
	}

	// Idle window sleeps indefinitely (no CPU spin).
	if got := p.pollTimeout(false, t0.Add(5*time.Millisecond)); got != -1 {
		t.Fatalf("pollTimeout(needFrame=false) = %v, want -1", got)
	}

	// Pending needFrame must ALWAYS return a finite remaining deadline, never -1.
	got := p.pollTimeout(true, t0.Add(10*time.Millisecond))
	want := frameCallbackTimeout - 10*time.Millisecond
	if got != want {
		t.Fatalf("pollTimeout(needFrame=true, +10ms) = %v, want %v", got, want)
	}
	if expired := p.expireIfStale(true, t0.Add(10*time.Millisecond)); expired != 0 {
		t.Fatalf("expireIfStale(+10ms) = %#x, want 0", expired)
	}

	// Once frameCallbackTimeout elapses, continuous input (n > 0) must still expire the callback.
	tExp := t0.Add(frameCallbackTimeout)
	if got := p.pollTimeout(true, tExp); got != 0 {
		t.Fatalf("pollTimeout(needFrame=true, at deadline) = %v, want 0", got)
	}
	if expired := p.expireIfStale(true, tExp); expired != 0x5678 {
		t.Fatalf("expireIfStale(at deadline) = %#x, want 0x5678", expired)
	}
	if p.active() {
		t.Fatal("expected pacer inactive after expiration")
	}
}

func TestFramePacerDoneAndReset(t *testing.T) {
	var p framePacer
	t0 := time.Unix(100, 0)

	p.arm(0x1111, t0)
	p.done(0x9999) // unrelated callback ignored
	if !p.active() {
		t.Fatal("unrelated done must not clear active callback")
	}
	p.done(0x1111)
	if p.active() {
		t.Fatal("matching done must clear active callback")
	}

	p.arm(0x2222, t0)
	if got := p.reset(); got != 0x2222 {
		t.Fatalf("reset() = %#x, want 0x2222", got)
	}
	if p.active() {
		t.Fatal("reset must leave pacer inactive")
	}
}

func TestPopupPositionerPlacement(t *testing.T) {
	for _, tc := range []struct {
		side            backend.Side
		align           backend.Alignment
		anchor, gravity uint32
	}{
		{backend.SideBottom, backend.AlignStart, 6, 8},
		{backend.SideTop, backend.AlignCenter, 1, 1},
		{backend.SideRight, backend.AlignEnd, 8, 7},
		{backend.SideLeft, backend.AlignStart, 5, 6},
	} {
		var p popupPositionerParams
		at := backend.Placement{Side: tc.side, Align: tc.align}
		p.position(at, geom.Point{X: -2, Y: -4})
		if p.anchor != tc.anchor || p.gravity != tc.gravity || p.offsetX != -2 || p.offsetY != -4 {
			t.Errorf("placement %+v: got %+v, want %+v", at, p, tc)
		}
	}
}

func TestComputePopupPositioner(t *testing.T) {
	// Point anchor (context menu / menu bar dropdown) with CSD/libdecor offset.
	pt := computePopupPositioner(geom.Rect{Origin: geom.Point{X: 120.4, Y: 36.6}}, 0, 38, 220, 140)
	if pt.width != 220 || pt.height != 140 {
		t.Fatalf("point size = (%d, %d), want (220, 140)", pt.width, pt.height)
	}
	if pt.anchorX != 120 || pt.anchorY != 75 || pt.anchorW != 1 || pt.anchorH != 1 {
		t.Fatalf("point anchor rect = (%d, %d, %d, %d), want (120, 75, 1, 1)", pt.anchorX, pt.anchorY, pt.anchorW, pt.anchorH)
	}
	if pt.anchor != xdgPositionerAnchorTopLeft || pt.gravity != xdgPositionerGravityBottomRight {
		t.Fatalf("point anchor/gravity = (%d, %d)", pt.anchor, pt.gravity)
	}
	if pt.offsetX != 0 || pt.offsetY != 0 {
		t.Fatalf("point offset = (%d, %d), want (0, 0)", pt.offsetX, pt.offsetY)
	}

	// Row anchor (cascading submenu) anchors at top-right of the row with small overlap.
	sub := computePopupPositioner(geom.Rect{
		Origin: geom.Point{X: 8, Y: 48},
		Size:   geom.Size{Width: 204, Height: 28},
	}, 0, 0, 180, 96)
	if sub.anchor != xdgPositionerAnchorTopRight || sub.gravity != xdgPositionerGravityBottomRight {
		t.Fatalf("submenu anchor/gravity = (%d, %d)", sub.anchor, sub.gravity)
	}
	if sub.anchorX != 8 || sub.anchorY != 48 || sub.anchorW != 204 || sub.anchorH != 28 {
		t.Fatalf("submenu anchor rect = (%d, %d, %d, %d)", sub.anchorX, sub.anchorY, sub.anchorW, sub.anchorH)
	}
	if sub.offsetX != -2 || sub.offsetY != -4 {
		t.Fatalf("submenu offset = (%d, %d), want (-2, -4)", sub.offsetX, sub.offsetY)
	}

	// Degenerate zero sizes clamp to >= 1 to satisfy xdg_positioner spec.
	zero := computePopupPositioner(geom.Rect{}, 0, 0, 0, -5)
	if zero.width < 1 || zero.height < 1 || zero.anchorW < 1 || zero.anchorH < 1 {
		t.Fatalf("zero clamp failed: %+v", zero)
	}
}

func BenchmarkWLFixedToFloat32(b *testing.B) {
	b.ReportAllocs()
	var sink float32
	for b.Loop() {
		sink = wlFixedToFloat32(384)
	}
	_ = sink
}

func BenchmarkTranslatePointerButton(b *testing.B) {
	b.ReportAllocs()
	var sink *backend.RawMouseEvent
	for b.Loop() {
		at := geom.Point{X: 100, Y: 200}
		sink = translatePointerButton(at, btnLeft, pointerButtonPressed, key.ModShift)
	}
	_ = sink
}

func BenchmarkTranslatePointerAxis(b *testing.B) {
	b.ReportAllocs()
	var sink *backend.RawMouseEvent
	for b.Loop() {
		sink = translatePointerAxis(geom.Point{X: 100, Y: 200}, pointerAxisVertical, 256*15, 0)
	}
	_ = sink
}

func BenchmarkFramePacer(b *testing.B) {
	var p framePacer
	now := time.Unix(1000, 0)
	b.ReportAllocs()
	var sink time.Duration
	for b.Loop() {
		p.arm(42, now)
		sink = p.pollTimeout(true, now.Add(8*time.Millisecond))
		p.endFrame(true)
		p.expireIfStale(true, now.Add(16*time.Millisecond))
		p.done(42)
		now = now.Add(16 * time.Millisecond)
	}
	_ = sink
}

func TestPrepareDisplayRead(t *testing.T) {
	fatalErr := errors.New("wayland: display error")

	t.Run("immediate prepare succeeds", func(t *testing.T) {
		readerCount := 0
		prepared, err := prepareDisplayRead(
			func() int32 {
				readerCount++
				return 0
			},
			func() int32 {
				t.Fatal("dispatchPending should not be called when prepare returns 0")
				return 0
			},
			func() error { return fatalErr },
		)
		if err != nil {
			t.Fatalf("unexpected err: %v", err)
		}
		if !prepared {
			t.Fatal("expected prepared = true")
		}
		if readerCount != 1 {
			t.Fatalf("readerCount = %d, want 1", readerCount)
		}
	})

	t.Run("dispatch failure clears prepared without underflowing readerCount", func(t *testing.T) {
		readerCount := 0
		closed := false
		cancels := 0

		prepared, err := prepareDisplayRead(
			func() int32 { return -1 },
			func() int32 { return -1 },
			func() error { return fatalErr },
		)
		if !errors.Is(err, fatalErr) {
			t.Fatalf("err = %v, want %v", err, fatalErr)
		}
		if err != nil {
			closed = true
		}
		if prepared {
			t.Fatal("expected prepared = false after dispatch error")
		}
		if closed && prepared {
			cancels++
			readerCount--
		}
		if cancels != 0 || readerCount != 0 {
			t.Fatalf("cancels=%d readerCount=%d, want 0 and 0", cancels, readerCount)
		}
	})

	t.Run("dispatch succeeds and sets closed before prepare returns zero", func(t *testing.T) {
		readerCount := 0
		closed := false
		prepCalls := 0
		cancels := 0

		prepared, err := prepareDisplayRead(
			func() int32 {
				prepCalls++
				if prepCalls == 1 {
					return -1
				}
				readerCount++
				return 0
			},
			func() int32 {
				closed = true
				return 1
			},
			func() error { return fatalErr },
		)
		if err != nil {
			t.Fatalf("unexpected err: %v", err)
		}
		if !prepared {
			t.Fatal("expected prepared = true")
		}
		if closed && prepared {
			cancels++
			readerCount--
		}
		if cancels != 1 || readerCount != 0 {
			t.Fatalf("cancels=%d readerCount=%d, want 1 and 0", cancels, readerCount)
		}
	})

	t.Run("transient nil dispatch error retries until prepare returns zero", func(t *testing.T) {
		readerCount := 0
		prepCalls := 0

		prepared, err := prepareDisplayRead(
			func() int32 {
				prepCalls++
				if prepCalls == 1 {
					return -1
				}
				readerCount++
				return 0
			},
			func() int32 { return -1 },
			func() error { return nil },
		)
		if err != nil {
			t.Fatalf("unexpected err: %v", err)
		}
		if !prepared || readerCount != 1 {
			t.Fatalf("prepared=%v readerCount=%d, want true and 1", prepared, readerCount)
		}
	})
}

func TestWantsFramelessDecorations(t *testing.T) {
	for _, tc := range []struct {
		name string
		opts backend.WindowOptions
		want bool
	}{
		{"native default", backend.WindowOptions{}, false},
		{"custom titlebar", backend.WindowOptions{TitleBarStyle: backend.TitleBarCustom}, true},
		{"frameless", backend.WindowOptions{Frameless: true}, true},
		{"panel", backend.WindowOptions{Role: backend.WindowRolePanel}, true},
		{"custom panel", backend.WindowOptions{TitleBarStyle: backend.TitleBarCustom, Role: backend.WindowRolePanel}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := wantsFramelessDecorations(tc.opts); got != tc.want {
				t.Errorf("wantsFramelessDecorations = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestResizeEdge(t *testing.T) {
	for _, tc := range []struct {
		edge backend.ResizeEdge
		want uint32
	}{
		{backend.ResizeEdgeNone, xdgResizeEdgeNone},
		{backend.ResizeEdgeTop, xdgResizeEdgeTop},
		{backend.ResizeEdgeBottom, xdgResizeEdgeBottom},
		{backend.ResizeEdgeLeft, xdgResizeEdgeLeft},
		{backend.ResizeEdgeRight, xdgResizeEdgeRight},
		{backend.ResizeEdgeTopLeft, xdgResizeEdgeTopLeft},
		{backend.ResizeEdgeTopRight, xdgResizeEdgeTopRight},
		{backend.ResizeEdgeBottomLeft, xdgResizeEdgeBottomLeft},
		{backend.ResizeEdgeBottomRight, xdgResizeEdgeBottomRight},
		{backend.ResizeEdge(99), xdgResizeEdgeNone},
	} {
		if got := resizeEdge(tc.edge); got != tc.want {
			t.Errorf("resizeEdge(%d) = %d, want %d", tc.edge, got, tc.want)
		}
	}
}
