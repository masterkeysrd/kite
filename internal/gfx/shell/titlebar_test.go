package shell_test

import (
	"testing"
	"time"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/internal/gfx/platform"
	"github.com/masterkeysrd/kite/internal/gfx/shell"
)

type recordedActions struct {
	calls []string
	edge  platform.ResizeEdge
	menuX float32
	menuY float32
}

var _ shell.WindowActions = (*recordedActions)(nil)

func (r *recordedActions) StartDrag() { r.calls = append(r.calls, "drag") }

func (r *recordedActions) StartResize(edge platform.ResizeEdge) {
	r.calls = append(r.calls, "resize")
	r.edge = edge
}

func (r *recordedActions) Minimize() { r.calls = append(r.calls, "minimize") }

func (r *recordedActions) ToggleMaximize() { r.calls = append(r.calls, "toggle") }

func (r *recordedActions) Close() { r.calls = append(r.calls, "close") }

func (r *recordedActions) ShowWindowMenu(x, y float32) bool {
	r.calls = append(r.calls, "menu")
	r.menuX, r.menuY = x, y
	return true
}

func TestPressTracker(t *testing.T) {
	now := time.Unix(1000, 0)
	tracker := shell.PressTracker{Now: func() time.Time { return now }}

	if tracker.Press(10, 10) {
		t.Fatal("first press must not be a double press")
	}
	now = now.Add(200 * time.Millisecond)
	if !tracker.Press(12, 11) {
		t.Fatal("second press within the interval and slop must be a double press")
	}
	now = now.Add(100 * time.Millisecond)
	if tracker.Press(12, 11) {
		t.Fatal("a third press starts over")
	}
	now = now.Add(500 * time.Millisecond)
	if tracker.Press(12, 11) {
		t.Fatal("a slow second press is not a double press")
	}
	now = now.Add(100 * time.Millisecond)
	if tracker.Press(60, 60) {
		t.Fatal("a distant second press is not a double press")
	}
}

func TestTitleBarBehaviorPress(t *testing.T) {
	tests := []struct {
		name   string
		traits platform.Traits
		button event.MouseButton
		double bool
		want   []string
		eaten  bool
	}{
		{"left press drags", platform.Traits{}, event.ButtonLeft, false,
			[]string{"drag"}, true},
		{"double press maximizes by default", platform.Traits{}, event.ButtonLeft, true,
			[]string{"drag", "toggle"}, true},
		{"double press minimizes by trait",
			platform.Traits{TitleBarDoubleClick: platform.TitleBarDoubleClickMinimize},
			event.ButtonLeft, true, []string{"drag", "minimize"}, true},
		{"double press does nothing by trait",
			platform.Traits{TitleBarDoubleClick: platform.TitleBarDoubleClickNone},
			event.ButtonLeft, true, []string{"drag"}, true},
		{"right press opens the window menu", platform.Traits{}, event.ButtonRight, false,
			[]string{"menu"}, true},
		{"right press does nothing by trait",
			platform.Traits{TitleBarRightClick: platform.TitleBarRightClickNone},
			event.ButtonRight, false, nil, false},
		{"middle press is ignored", platform.Traits{}, event.ButtonMiddle, false, nil, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			actions := &recordedActions{}
			now := time.Unix(1000, 0)
			b := shell.TitleBarBehavior{
				Actions: actions,
				Traits:  tc.traits,
				Tracker: shell.PressTracker{Now: func() time.Time { return now }},
			}
			if tc.double {
				b.Press(tc.button, 5, 5)
				now = now.Add(100 * time.Millisecond)
			}
			eaten := b.Press(tc.button, 5, 6)
			if eaten != tc.eaten {
				t.Errorf("consumed = %v, want %v", eaten, tc.eaten)
			}
			if len(actions.calls) != len(tc.want) {
				t.Fatalf("calls = %v, want %v", actions.calls, tc.want)
			}
			for i := range tc.want {
				if actions.calls[i] != tc.want[i] {
					t.Errorf("calls = %v, want %v", actions.calls, tc.want)
				}
			}
		})
	}
}

func TestTitleBarBehaviorMenuPosition(t *testing.T) {
	actions := &recordedActions{}
	b := shell.TitleBarBehavior{Actions: actions}
	b.Press(event.ButtonRight, 33, 7)
	if actions.menuX != 33 || actions.menuY != 7 {
		t.Errorf("menu at (%v, %v), want (33, 7)", actions.menuX, actions.menuY)
	}
}

func BenchmarkResizeEdgeAt(b *testing.B) {
	b.ReportAllocs()
	for b.Loop() {
		shell.ResizeEdgeAt(2, 150, 400, 300, 6)
	}
}

func TestResizeEdgeAt(t *testing.T) {
	const w, h, b = 400, 300, 6
	tests := []struct {
		name string
		x, y float32
		want platform.ResizeEdge
	}{
		{"interior", 200, 150, platform.ResizeEdgeNone},
		{"top", 200, 2, platform.ResizeEdgeTop},
		{"bottom", 200, 297, platform.ResizeEdgeBottom},
		{"left", 2, 150, platform.ResizeEdgeLeft},
		{"right", 397, 150, platform.ResizeEdgeRight},
		{"top left corner", 2, 2, platform.ResizeEdgeTopLeft},
		{"top left corner from the left strip", 2, 10, platform.ResizeEdgeTopLeft},
		{"top right corner", 397, 3, platform.ResizeEdgeTopRight},
		{"bottom left corner", 3, 297, platform.ResizeEdgeBottomLeft},
		{"bottom right corner", 397, 297, platform.ResizeEdgeBottomRight},
		{"outside", -1, 10, platform.ResizeEdgeNone},
		{"past the right edge", 400, 10, platform.ResizeEdgeNone},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := shell.ResizeEdgeAt(tc.x, tc.y, w, h, b); got != tc.want {
				t.Errorf("ResizeEdgeAt(%v, %v) = %v, want %v", tc.x, tc.y, got, tc.want)
			}
		})
	}
	if got := shell.ResizeEdgeAt(2, 2, w, h, 0); got != platform.ResizeEdgeNone {
		t.Errorf("zero border = %v, want none", got)
	}
}
