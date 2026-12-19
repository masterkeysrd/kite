package x11

import (
	"slices"
	"testing"

	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/key"
	"github.com/masterkeysrd/kite/core/mouse"
	"github.com/masterkeysrd/kite/core/theme"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/internal/linux/xkb"
)

func TestParseScale(t *testing.T) {
	for _, tc := range []struct {
		name            string
		resourceManager string
		gdkScale        string
		qtScale         string
		want            float32
	}{
		{"default", "", "", "", 1},
		{"xft 96", "Xft.dpi:\t96\n", "", "", 1},
		{"xft 192", "Xft.antialias: 1\nXft.dpi:\t192\nXft.hinting: 1\n", "", "", 2},
		{"xft 144", "Xft.dpi: 144", "", "", 1.5},
		{"gdk scale overrides xft", "Xft.dpi: 144", "2", "", 2},
		{"qt scale overrides xft", "Xft.dpi: 144", "", "1.25", 1.25},
		{"invalid values fall back", "Xft.dpi: -10", "abc", "0", 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := parseScale(tc.resourceManager, tc.gdkScale, tc.qtScale); got != tc.want {
				t.Errorf("parseScale = %v, want %v", got, tc.want)
			}
		})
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
		name := cursorName(s)
		if name == "" {
			t.Errorf("cursorName(%v) is empty", s)
		}
		if seen[name] {
			t.Errorf("duplicate cursor name %q for shape %v", name, s)
		}
		seen[name] = true
		if len(cursorFallbacks(s)) == 0 {
			t.Errorf("cursorFallbacks(%v) is empty", s)
		}
	}
}

func TestTranslateButtonAndMotion(t *testing.T) {
	for _, tc := range []struct {
		in     buttonSample
		action mouse.Action
		scale  float32
		want   backend.RawMouseEvent
	}{
		{buttonSample{200, 100, x11ButtonLeft, xkb.X11ShiftMask}, mouse.ActionDown, 2,
			backend.RawMouseEvent{X: 100, Y: 50, Button: mouse.ButtonLeft, Mod: key.ModShift}},
		{
			buttonSample{200, 100, x11ButtonRight, 0},
			mouse.ActionUp,
			2,
			backend.RawMouseEvent{
				X:      100,
				Y:      50,
				Button: mouse.ButtonRight,
				Action: mouse.ActionUp,
			},
		},
		{buttonSample{100, 100, x11ButtonMiddle, xkb.X11ControlMask}, mouse.ActionDown, 1,
			backend.RawMouseEvent{X: 100, Y: 100, Button: mouse.ButtonMiddle, Mod: key.ModCtrl}},
		{buttonSample{100, 100, x11ButtonWheelUp, 0}, mouse.ActionDown, 1,
			backend.RawMouseEvent{X: 100, Y: 100, Action: mouse.ActionWheel, DeltaY: -16}},
		{buttonSample{100, 100, x11ButtonWheelDn, 0}, mouse.ActionDown, 1,
			backend.RawMouseEvent{X: 100, Y: 100, Action: mouse.ActionWheel, DeltaY: 16}},
		{buttonSample{100, 100, x11ButtonWheelLt, 0}, mouse.ActionDown, 1,
			backend.RawMouseEvent{X: 100, Y: 100, Action: mouse.ActionWheel, DeltaX: -16}},
		{buttonSample{100, 100, x11ButtonWheelRt, 0}, mouse.ActionDown, 1,
			backend.RawMouseEvent{X: 100, Y: 100, Action: mouse.ActionWheel, DeltaX: 16}},
	} {
		got := translateButton(tc.in, tc.action, tc.scale)
		if got == nil || *got != tc.want {
			t.Errorf("%+v: got %+v, want %+v", tc.in, got, tc.want)
		}
	}
	up := buttonSample{100, 100, x11ButtonWheelUp, 0}
	if got := translateButton(up, mouse.ActionUp, 1); got != nil {
		t.Errorf("wheel up release = %+v, want nil", got)
	}
	want := backend.RawMouseEvent{X: 200, Y: 100, Button: mouse.ButtonLeft,
		Action: mouse.ActionMove, Mod: key.ModAlt}
	got := translateMotion(300, 150, x11Button1Mask|xkb.X11Mod1Mask, 1.5)
	if got == nil || *got != want {
		t.Errorf("motion = %+v", got)
	}
}

func TestParseColorScheme(t *testing.T) {
	for _, tc := range []struct {
		gtk, xdg string
		want     theme.Scheme
	}{
		{"Adwaita:dark", "GNOME", theme.SchemeDark},
		{"Yaru-dark", "ubuntu:GNOME", theme.SchemeDark},
		{"Adwaita", "GNOME", theme.SchemeLight},
		{"", "", theme.SchemeLight},
	} {
		if got := parseColorScheme(tc.gtk, tc.xdg); got != tc.want {
			t.Errorf("parseColorScheme(%q, %q) = %v, want %v", tc.gtk, tc.xdg, got, tc.want)
		}
	}
}

func TestOpacityToX11Cardinal(t *testing.T) {
	for _, tc := range []struct {
		opacity float32
		want    uint32
	}{
		{0, 0},
		{1, 0xffffffff},
		{0.5, 0x80000000},
		{-1, 0},
		{2, 0xffffffff},
		{1.0, 0xffffffff},
		{0.0, 0},
	} {
		if got := opacityToX11Cardinal(tc.opacity); got != tc.want {
			t.Errorf("opacityToX11Cardinal(%v) = %#x, want %#x", tc.opacity, got, tc.want)
		}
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

func BenchmarkTranslateMotion(b *testing.B) {
	b.ReportAllocs()
	var sink *backend.RawMouseEvent
	for b.Loop() {
		sink = translateMotion(300, 150, x11Button1Mask|xkb.X11Mod1Mask, 1.5)
	}
	_ = sink
}

func BenchmarkTranslateButton(b *testing.B) {
	b.ReportAllocs()
	var sink *backend.RawMouseEvent
	for b.Loop() {
		in := buttonSample{200, 100, x11ButtonLeft, xkb.X11ShiftMask}
		sink = translateButton(in, mouse.ActionDown, 2)
	}
	_ = sink
}

func BenchmarkParseScale(b *testing.B) {
	const res = "Xft.antialias: 1\nXft.dpi:\t144\nXft.hinting: 1\n"
	b.ReportAllocs()
	var sink float32
	for b.Loop() {
		sink = parseScale(res, "", "")
	}
	_ = sink
}

func TestResolveWindowConfigAndAtoms(t *testing.T) {
	tests := []struct {
		name      string
		opts      backend.WindowOptions
		wantCfg   windowConfig
		wantAtoms []string
	}{
		{
			name: "default normal",
			opts: backend.WindowOptions{
				Title: "Kite", Width: 800, Height: 600, Resizable: true,
			},
			wantCfg: windowConfig{},
		},
		{
			name: "normal frameless alwaysOnTop skipTaskbar",
			opts: backend.WindowOptions{
				Frameless:   true,
				AlwaysOnTop: true,
				SkipTaskbar: true,
			},
			wantCfg: windowConfig{
				frameless:   true,
				alwaysOnTop: true,
				skipTaskbar: true,
			},
			wantAtoms: []string{"_NET_WM_STATE_SKIP_TASKBAR", "_NET_WM_STATE_ABOVE"},
		},
		{
			name: "normal skipTaskbar only",
			opts: backend.WindowOptions{SkipTaskbar: true},
			wantCfg: windowConfig{
				skipTaskbar: true,
			},
			wantAtoms: []string{"_NET_WM_STATE_SKIP_TASKBAR"},
		},
		{
			name: "normal alwaysOnTop only",
			opts: backend.WindowOptions{AlwaysOnTop: true},
			wantCfg: windowConfig{
				alwaysOnTop: true,
			},
			wantAtoms: []string{"_NET_WM_STATE_ABOVE"},
		},
		{
			name: "panel role implies frameless alwaysOnTop skipTaskbar",
			opts: backend.WindowOptions{
				Role: backend.WindowRolePanel,
			},
			wantCfg: windowConfig{
				frameless:   true,
				alwaysOnTop: true,
				skipTaskbar: true,
			},
			wantAtoms: []string{"_NET_WM_STATE_SKIP_TASKBAR", "_NET_WM_STATE_ABOVE"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cfg := resolveWindowConfig(tc.opts)
			if cfg != tc.wantCfg {
				t.Fatalf("resolveWindowConfig = %+v, want %+v", cfg, tc.wantCfg)
			}
			atoms := netWMStateAtomNames(cfg)
			if !slices.Equal(atoms, tc.wantAtoms) {
				t.Fatalf("netWMStateAtomNames = %v, want %v", atoms, tc.wantAtoms)
			}
		})
	}
}

func TestComputePanelPosition(t *testing.T) {
	tests := []struct {
		name      string
		anchor    geom.Rect
		hasAnchor bool
		panelW    int32
		panelH    int32
		screenW   int32
		screenH   int32
		wantX     int32
		wantY     int32
	}{
		{
			name:      "unanchored defaults to top-right inset",
			hasAnchor: false,
			panelW:    300,
			panelH:    400,
			screenW:   1920,
			screenH:   1080,
			wantX:     1612,
			wantY:     8,
		},
		{
			name:      "top bar right-half pins right",
			anchor:    geom.Rect{Origin: geom.Point{X: 1620, Y: 0}, Size: geom.Size{Width: 20, Height: 20}},
			hasAnchor: true,
			panelW:    300,
			panelH:    400,
			screenW:   1920,
			screenH:   1080,
			wantX:     1612,
			wantY:     28,
		},
		{
			name:      "top-right anchor clamped with right margin",
			anchor:    geom.Rect{Origin: geom.Point{X: 1880, Y: 0}, Size: geom.Size{Width: 24, Height: 24}},
			hasAnchor: true,
			panelW:    300,
			panelH:    400,
			screenW:   1920,
			screenH:   1080,
			wantX:     1612,
			wantY:     32,
		},
		{
			name:      "top-left anchor pins left with margin",
			anchor:    geom.Rect{Origin: geom.Point{X: 10, Y: 0}, Size: geom.Size{Width: 20, Height: 20}},
			hasAnchor: true,
			panelW:    300,
			panelH:    400,
			screenW:   1920,
			screenH:   1080,
			wantX:     8,
			wantY:     28,
		},
		{
			name:      "bottom bar anchor pins right above bar",
			anchor:    geom.Rect{Origin: geom.Point{X: 1700, Y: 1056}, Size: geom.Size{Width: 24, Height: 24}},
			hasAnchor: true,
			panelW:    300,
			panelH:    400,
			screenW:   1920,
			screenH:   1080,
			wantX:     1612,
			wantY:     648,
		},
		{
			name:      "right vertical bar bottom-aligned",
			anchor:    geom.Rect{Origin: geom.Point{X: 1896, Y: 600}, Size: geom.Size{Width: 24, Height: 24}},
			hasAnchor: true,
			panelW:    300,
			panelH:    400,
			screenW:   1920,
			screenH:   1080,
			wantX:     1588,
			wantY:     672,
		},
		{
			name:      "left vertical bar bottom-aligned",
			anchor:    geom.Rect{Origin: geom.Point{X: 0, Y: 600}, Size: geom.Size{Width: 24, Height: 24}},
			hasAnchor: true,
			panelW:    300,
			panelH:    400,
			screenW:   1920,
			screenH:   1080,
			wantX:     32,
			wantY:     672,
		},
		{
			name:      "panel larger than screen clamps to origin",
			anchor:    geom.Rect{Origin: geom.Point{X: 400, Y: 10}, Size: geom.Size{Width: 20, Height: 20}},
			hasAnchor: true,
			panelW:    2200,
			panelH:    1200,
			screenW:   1920,
			screenH:   1080,
			wantX:     0,
			wantY:     0,
		},
		{
			name:      "negative anchor clamped with margin",
			anchor:    geom.Rect{Origin: geom.Point{X: -50, Y: -20}},
			hasAnchor: true,
			panelW:    300,
			panelH:    400,
			screenW:   1920,
			screenH:   1080,
			wantX:     8,
			wantY:     8,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			gotX, gotY := computePanelPosition(tc.anchor, tc.hasAnchor, tc.panelW, tc.panelH, tc.screenW, tc.screenH)
			if gotX != tc.wantX || gotY != tc.wantY {
				t.Fatalf("computePanelPosition = (%d, %d), want (%d, %d)", gotX, gotY, tc.wantX, tc.wantY)
			}
		})
	}
}

func TestBuildWMStateMessage(t *testing.T) {
	const (
		win   = uintptr(0x100)
		state = uintptr(0x50)
		first = uintptr(0x51)
		other = uintptr(0x52)
	)
	tests := []struct {
		name   string
		add    bool
		second uintptr
		want   [5]uint64
	}{
		{"add one", true, 0, [5]uint64{uint64(netWMStateAdd), uint64(first), 0, ewmhSourceApplication, 0}},
		{"remove one", false, 0, [5]uint64{uint64(netWMStateRemove), uint64(first), 0, ewmhSourceApplication, 0}},
		{"add two", true, other, [5]uint64{uint64(netWMStateAdd), uint64(first), uint64(other), ewmhSourceApplication, 0}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			msg := buildWMStateMessage(win, state, tc.add, first, tc.second)
			if msg.Type != evClientMessage || msg.Window != win || msg.MessageType != state || msg.Format != 32 {
				t.Errorf("unexpected header: %+v", msg)
			}
			if msg.Data != tc.want {
				t.Errorf("Data = %v, want %v", msg.Data, tc.want)
			}
		})
	}
}

func TestBuildActivateMessage(t *testing.T) {
	msg := buildActivateMessage(0x100, 0x60)
	if msg.Type != evClientMessage || msg.Window != 0x100 || msg.MessageType != 0x60 || msg.Format != 32 {
		t.Errorf("unexpected header: %+v", msg)
	}
	if want := [5]uint64{ewmhSourceApplication, 0, 0, 0, 0}; msg.Data != want {
		t.Errorf("Data = %v, want %v", msg.Data, want)
	}
}

func TestStateContains(t *testing.T) {
	tests := []struct {
		name   string
		states []uintptr
		atom   uintptr
		want   bool
	}{
		{"present", []uintptr{1, 2, 3}, 2, true},
		{"absent", []uintptr{1, 3}, 2, false},
		{"empty", nil, 2, false},
		{"zero atom never matches", []uintptr{0}, 0, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := stateContains(tc.states, tc.atom); got != tc.want {
				t.Errorf("stateContains(%v, %d) = %v, want %v", tc.states, tc.atom, got, tc.want)
			}
		})
	}
}

func TestWithStateAtom(t *testing.T) {
	tests := []struct {
		name   string
		states []uintptr
		atom   uintptr
		add    bool
		want   []uintptr
	}{
		{"add", []uintptr{1}, 2, true, []uintptr{1, 2}},
		{"add twice keeps one", []uintptr{1, 2}, 2, true, []uintptr{1, 2}},
		{"remove", []uintptr{1, 2}, 1, false, []uintptr{2}},
		{"remove last", []uintptr{1}, 1, false, []uintptr{}},
		{"remove absent", []uintptr{1}, 5, false, []uintptr{1}},
		{"zero atom is ignored", []uintptr{1}, 0, true, []uintptr{1}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := withStateAtom(tc.states, tc.atom, tc.add)
			if !slices.Equal(got, tc.want) {
				t.Errorf("withStateAtom(%v, %d, %v) = %v, want %v",
					tc.states, tc.atom, tc.add, got, tc.want)
			}
		})
	}
}

func TestResolveWindowConfigCustomTitleBar(t *testing.T) {
	if cfg := resolveWindowConfig(backend.WindowOptions{}); cfg.frameless {
		t.Error("default WindowOptions resolved frameless = true, want false")
	}
	if cfg := resolveWindowConfig(backend.WindowOptions{TitleBarStyle: backend.TitleBarCustom}); !cfg.frameless {
		t.Error("TitleBarCustom resolved frameless = false, want true")
	}
}

func TestX11MoveResizeDirection(t *testing.T) {
	for _, tc := range []struct {
		name    string
		edge    backend.ResizeEdge
		wantDir uint32
		wantOK  bool
	}{
		{"none is invalid", backend.ResizeEdgeNone, 0, false},
		{"top-left corner", backend.ResizeEdgeTopLeft, 0, true},
		{"top edge", backend.ResizeEdgeTop, 1, true},
		{"top-right corner", backend.ResizeEdgeTopRight, 2, true},
		{"right edge", backend.ResizeEdgeRight, 3, true},
		{"bottom-right corner", backend.ResizeEdgeBottomRight, 4, true},
		{"bottom edge", backend.ResizeEdgeBottom, 5, true},
		{"bottom-left corner", backend.ResizeEdgeBottomLeft, 6, true},
		{"left edge", backend.ResizeEdgeLeft, 7, true},
		{"unknown edge is invalid", backend.ResizeEdge(99), 0, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			gotDir, gotOK := x11MoveResizeDirection(tc.edge)
			if gotDir != tc.wantDir || gotOK != tc.wantOK {
				t.Errorf("x11MoveResizeDirection(%d) = (%d, %v), want (%d, %v)", tc.edge, gotDir, gotOK, tc.wantDir, tc.wantOK)
			}
		})
	}
}

func TestBuildMoveResizeMessage(t *testing.T) {
	const (
		win  = uintptr(0x100)
		atom = uintptr(0x42)
	)
	msg := buildMoveResizeMessage(win, atom, netWMMoveResizeMove, 320, 140, 1)
	if msg.Type != evClientMessage {
		t.Errorf("Type = %d, want %d", msg.Type, evClientMessage)
	}
	if msg.Window != win {
		t.Errorf("Window = %#x, want %#x", msg.Window, win)
	}
	if msg.MessageType != atom {
		t.Errorf("MessageType = %#x, want %#x", msg.MessageType, atom)
	}
	if msg.Format != 32 {
		t.Errorf("Format = %d, want 32", msg.Format)
	}
	wantData := [5]uint64{320, 140, uint64(netWMMoveResizeMove), 1, ewmhSourceApplication}
	if msg.Data != wantData {
		t.Errorf("Data = %v, want %v", msg.Data, wantData)
	}
}

func TestBuildToggleMaximizeMessage(t *testing.T) {
	const (
		win   = uintptr(0x100)
		state = uintptr(0x50)
		horz  = uintptr(0x51)
		vert  = uintptr(0x52)
	)
	msg := buildToggleMaximizeMessage(win, state, horz, vert)
	if msg.Type != evClientMessage || msg.Window != win || msg.MessageType != state || msg.Format != 32 {
		t.Errorf("unexpected header: %+v", msg)
	}
	wantData := [5]uint64{uint64(netWMStateToggle), uint64(horz), uint64(vert), ewmhSourceApplication, 0}
	if msg.Data != wantData {
		t.Errorf("Data = %v, want %v", msg.Data, wantData)
	}
}

func TestIsMaximizedState(t *testing.T) {
	const (
		horz = uintptr(101)
		vert = uintptr(102)
	)
	for _, tc := range []struct {
		name   string
		states []uintptr
		horz   uintptr
		vert   uintptr
		want   bool
	}{
		{"empty", nil, horz, vert, false},
		{"zero atoms", []uintptr{0}, 0, 0, false},
		{"horz only", []uintptr{horz}, horz, vert, false},
		{"vert only", []uintptr{vert}, horz, vert, false},
		{"horz and vert", []uintptr{horz, vert}, horz, vert, true},
		{"vert and horz", []uintptr{vert, horz}, horz, vert, true},
		{"unrelated atoms including atom 7", []uintptr{7, 999}, horz, vert, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := isMaximizedState(tc.states, tc.horz, tc.vert); got != tc.want {
				t.Errorf("isMaximizedState(%v) = %v, want %v", tc.states, got, tc.want)
			}
		})
	}
}

func TestSizeHintsFor(t *testing.T) {
	const gravity = sizeHintPWinGravity
	tests := []struct {
		name      string
		resizable bool
		minW      int32
		minH      int32
		maxW      int32
		maxH      int32
		wantFlags int64
		want      xSizeHints
	}{
		{
			name: "free", resizable: true,
			wantFlags: gravity,
		},
		{
			name: "fixed pins both limits to the size", resizable: false,
			wantFlags: gravity | sizeHintPMinSize | sizeHintPMaxSize,
			want:      xSizeHints{MinWidth: 800, MinHeight: 600, MaxWidth: 800, MaxHeight: 600},
		},
		{
			name: "min only", resizable: true, minW: 100, minH: 50,
			wantFlags: gravity | sizeHintPMinSize,
			want:      xSizeHints{MinWidth: 100, MinHeight: 50},
		},
		{
			name: "max only on one axis leaves the other unbounded", resizable: true, maxW: 900,
			wantFlags: gravity | sizeHintPMaxSize,
			want:      xSizeHints{MaxWidth: 900, MaxHeight: noSizeLimit},
		},
		{
			name: "min and max", resizable: true, minW: 100, minH: 50, maxW: 900, maxH: 700,
			wantFlags: gravity | sizeHintPMinSize | sizeHintPMaxSize,
			want:      xSizeHints{MinWidth: 100, MinHeight: 50, MaxWidth: 900, MaxHeight: 700},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := sizeHintsFor(tc.resizable, 800, 600, tc.minW, tc.minH, tc.maxW, tc.maxH)
			if got.Flags != tc.wantFlags || got.WinGravity != staticGravity {
				t.Errorf("Flags = %#x gravity %d, want %#x gravity %d",
					got.Flags, got.WinGravity, tc.wantFlags, staticGravity)
			}
			if got.MinWidth != tc.want.MinWidth || got.MinHeight != tc.want.MinHeight ||
				got.MaxWidth != tc.want.MaxWidth || got.MaxHeight != tc.want.MaxHeight {
				t.Errorf("limits = min %dx%d max %dx%d, want min %dx%d max %dx%d",
					got.MinWidth, got.MinHeight, got.MaxWidth, got.MaxHeight,
					tc.want.MinWidth, tc.want.MinHeight, tc.want.MaxWidth, tc.want.MaxHeight)
			}
		})
	}
}

func TestPixelHelpers(t *testing.T) {
	if got := physicalLimit(0, 2); got != 0 {
		t.Errorf("physicalLimit(0) = %d, want 0 (no limit)", got)
	}
	if got := physicalLimit(100, 2); got != 200 {
		t.Errorf("physicalLimit(100, 2) = %d, want 200", got)
	}
	tests := []struct {
		logical, scale float32
		want           int32
	}{
		{0, 2, 0},
		{-300, 1, -300},
		{10.4, 1, 10},
		{10.5, 2, 21},
		{5, 0, 5},
	}
	for _, tc := range tests {
		if got := roundPixels(tc.logical, tc.scale); got != tc.want {
			t.Errorf("roundPixels(%v, %v) = %d, want %d", tc.logical, tc.scale, got, tc.want)
		}
	}
	if got := clampLimit(50, 100, 0); got != 100 {
		t.Errorf("clampLimit(50, 100, 0) = %v, want 100", got)
	}
	if got := clampLimit(900, 0, 500); got != 500 {
		t.Errorf("clampLimit(900, 0, 500) = %v, want 500", got)
	}
	if got := clampLimit(300, 0, 0); got != 300 {
		t.Errorf("clampLimit(300, 0, 0) = %v, want 300", got)
	}
}
