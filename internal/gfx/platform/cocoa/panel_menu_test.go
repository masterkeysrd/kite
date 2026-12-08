package cocoa

import (
	"testing"

	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/menu"
)

func TestContextMenuPointToAppKitView(t *testing.T) {
	tests := []struct {
		name       string
		x, y       float32
		viewHeight float64
		wantX      float64
		wantY      float64
	}{
		{"top-left", 10, 0, 600, 10, 600},
		{"middle", 125.5, 200, 600, 125.5, 400},
		{"bottom", 40, 600, 600, 40, 0},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			gx, gy := contextMenuPointToAppKitView(tc.x, tc.y, tc.viewHeight)
			if gx != tc.wantX || gy != tc.wantY {
				t.Errorf("contextMenuPointToAppKitView(%v, %v, %v) = (%v, %v), want (%v, %v)",
					tc.x, tc.y, tc.viewHeight, gx, gy, tc.wantX, tc.wantY)
			}
		})
	}
}

func TestAnchorPanelTopLeft(t *testing.T) {
	visible := geom.Rect{
		Origin: geom.Point{X: 0, Y: 24},
		Size:   geom.Size{Width: 1440, Height: 816},
	}

	tests := []struct {
		name      string
		anchor    geom.Rect
		hasAnchor bool
		visible   geom.Rect
		panelW    float32
		panelH    float32
		gap       float32
		want      geom.Point
	}{
		{
			name:      "left-aligned below menu bar icon",
			anchor:    geom.Rect{Origin: geom.Point{X: 800, Y: 0}, Size: geom.Size{Width: 28, Height: 24}},
			hasAnchor: true,
			visible:   visible,
			panelW:    320,
			panelH:    400,
			gap:       4,
			want:      geom.Point{X: 796, Y: 28},
		},
		{
			name:      "clamped to right edge of visible frame with gap",
			anchor:    geom.Rect{Origin: geom.Point{X: 1380, Y: 0}, Size: geom.Size{Width: 28, Height: 24}},
			hasAnchor: true,
			visible:   visible,
			panelW:    320,
			panelH:    400,
			gap:       4,
			want:      geom.Point{X: 1116, Y: 28},
		},
		{
			name:      "clamped to left edge of visible frame with gap",
			anchor:    geom.Rect{Origin: geom.Point{X: 2, Y: 0}, Size: geom.Size{Width: 24, Height: 24}},
			hasAnchor: true,
			visible:   visible,
			panelW:    320,
			panelH:    400,
			gap:       4,
			want:      geom.Point{X: 4, Y: 28},
		},
		{
			name:      "preserves gap below notched menu bar",
			anchor:    geom.Rect{Origin: geom.Point{X: 900, Y: 6}, Size: geom.Size{Width: 40, Height: 24}},
			hasAnchor: true,
			visible: geom.Rect{
				Origin: geom.Point{X: 0, Y: 37},
				Size:   geom.Size{Width: 1512, Height: 945},
			},
			panelW: 360,
			panelH: 300,
			gap:    6,
			want:   geom.Point{X: 896, Y: 43},
		},
		{
			name:      "flips above anchor near bottom of screen",
			anchor:    geom.Rect{Origin: geom.Point{X: 500, Y: 800}, Size: geom.Size{Width: 40, Height: 24}},
			hasAnchor: true,
			visible:   visible,
			panelW:    300,
			panelH:    200,
			gap:       4,
			want:      geom.Point{X: 496, Y: 596},
		},
		{
			name:      "unanchored defaults to top-right",
			hasAnchor: false,
			visible:   visible,
			panelW:    320,
			panelH:    400,
			gap:       8,
			want:      geom.Point{X: 1112, Y: 32},
		},
		{
			name:      "panel larger than visible frame clamps to visible origin",
			anchor:    geom.Rect{Origin: geom.Point{X: 100, Y: 0}, Size: geom.Size{Width: 24, Height: 24}},
			hasAnchor: true,
			visible:   geom.Rect{Origin: geom.Point{X: 10, Y: 24}, Size: geom.Size{Width: 200, Height: 200}},
			panelW:    320,
			panelH:    400,
			gap:       -5,
			want:      geom.Point{X: 10, Y: 24},
		},
		{
			name:      "secondary display with negative Y",
			anchor:    geom.Rect{Origin: geom.Point{X: 200, Y: -1080}, Size: geom.Size{Width: 24, Height: 24}},
			hasAnchor: true,
			visible:   geom.Rect{Origin: geom.Point{X: 0, Y: -1056}, Size: geom.Size{Width: 1920, Height: 1056}},
			panelW:    300,
			panelH:    360,
			gap:       4,
			want:      geom.Point{X: 196, Y: -1052},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := anchorPanelTopLeft(tc.anchor, tc.hasAnchor, tc.visible, tc.panelW, tc.panelH, tc.gap)
			if got != tc.want {
				t.Errorf("anchorPanelTopLeft = %+v, want %+v", got, tc.want)
			}
		})
	}
}

func TestTopLeftToAppKitScreenPoint(t *testing.T) {
	x, y := topLeftToAppKitScreenPoint(geom.Point{X: 1120, Y: 28}, 900)
	if x != 1120 || y != 872 {
		t.Fatalf("topLeftToAppKitScreenPoint = (%v, %v), want (1120, 872)", x, y)
	}
}

func TestMenuNormalizationForDarwin(t *testing.T) {
	raw := menu.New(
		menu.Submenu("File",
			menu.Item{ID: "new", Label: "New", Shortcut: "primary+n"},
			menu.Separator(),
			menu.RoleItem(menu.RoleQuit),
		),
		menu.Submenu("Edit",
			menu.RoleItem(menu.RoleCopy),
			menu.RoleItem(menu.RolePaste),
		),
		menu.Submenu("Help",
			menu.RoleItem(menu.RoleAbout),
		),
	)

	norm := normalizeForDarwin("Kite", raw)
	if len(norm.Items) != 4 {
		t.Fatalf("normalized top-level count = %d, want 4", len(norm.Items))
	}
	appMenu := norm.Items[0]
	if appMenu.Kind != menu.KindSubmenu || appMenu.Label != "Kite" {
		t.Fatalf("item 0 = %+v, want Application submenu titled Kite", appMenu)
	}
	if _, ok := appMenu.Submenu.FindByID("about"); !ok {
		t.Error("expected RoleAbout extracted into Application submenu")
	}
	if _, ok := appMenu.Submenu.FindByID("quit"); !ok {
		t.Error("expected RoleQuit extracted into Application submenu")
	}
	// Original File menu must remain unmodified and normalized File menu must no longer contain RoleQuit.
	if _, ok := raw.Items[0].Submenu.FindByID("quit"); !ok {
		t.Error("normalizeForDarwin mutated input menu")
	}
	if _, ok := norm.Items[1].Submenu.FindByID("quit"); ok {
		t.Error("expected RoleQuit removed from File submenu")
	}

	// Already-normalized menu should remain intact without creating a second App menu.
	norm2 := normalizeForDarwin("Kite", norm)
	if len(norm2.Items) != 4 || norm2.Items[0].Label != "Kite" {
		t.Errorf("already-normalized menu was altered: %+v", norm2)
	}

	// Top-level RoleAbout/RoleQuit items should also be extracted into App menu.
	topLevel := menu.New(
		menu.RoleItem(menu.RoleAbout),
		menu.Submenu("File", menu.Item{ID: "new", Label: "New"}),
		menu.RoleItem(menu.RoleQuit),
	)
	normTop := normalizeForDarwin("Kite", topLevel)
	if len(normTop.Items) != 2 || normTop.Items[0].Label != "Kite" || normTop.Items[1].Label != "File" {
		t.Fatalf("top-level normalization unexpected: %+v", normTop)
	}
	if len(normTop.Items[0].Submenu.Items) != 3 {
		t.Fatalf("expected About, Separator, Quit in App menu, got %+v", normTop.Items[0].Submenu.Items)
	}
}

func TestClampPopupTopLeft(t *testing.T) {
	visible := geom.Rect{
		Origin: geom.Point{X: 0, Y: 24},
		Size:   geom.Size{Width: 1440, Height: 876},
	}
	tests := []struct {
		name string
		pos  geom.Point
		w, h float32
		want geom.Point
	}{
		{"fits inside", geom.Point{X: 300, Y: 200}, 220, 180, geom.Point{X: 300, Y: 200}},
		{"flips left near right edge", geom.Point{X: 1350, Y: 200}, 220, 180, geom.Point{X: 1130, Y: 200}},
		{"flips up near bottom edge", geom.Point{X: 300, Y: 820}, 220, 180, geom.Point{X: 300, Y: 640}},
		{"clamps top below menu bar", geom.Point{X: 100, Y: 10}, 220, 180, geom.Point{X: 100, Y: 24}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := clampPopupTopLeft(tc.pos, visible, tc.w, tc.h); got != tc.want {
				t.Fatalf("clampPopupTopLeft(%+v) = %+v, want %+v", tc.pos, got, tc.want)
			}
		})
	}
}
