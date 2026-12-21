package win32

import (
	"testing"

	"github.com/masterkeysrd/kite/core/a11y"
	"github.com/masterkeysrd/kite/core/geom"
)

func TestControlTypeOf(t *testing.T) {
	tests := []struct {
		role string
		want uiaControlType
	}{
		{"button", 50000},
		{"checkbox", 50002},
		{"combobox", 50003},
		{"textbox", 50004},
		{"link", 50005},
		{"img", 50006},
		{"option", 50007},
		{"listbox", 50008},
		{"menu", 50009},
		{"menubar", 50010},
		{"menuitem", 50011},
		{"progressbar", 50012},
		{"radio", 50013},
		{"scrollbar", 50014},
		{"slider", 50015},
		{"spinbutton", 50016},
		{"status", 50017},
		{"tablist", 50018},
		{"tab", 50019},
		{"heading", 50020},
		{"toolbar", 50021},
		{"tooltip", 50022},
		{"tree", 50023},
		{"treeitem", 50024},
		{"mystery", 50025},
		{"group", 50026},
		{"grid", 50028},
		{"row", 50029},
		{"document", 50030},
		{"dialog", 50032},
		{"", 50033},
		{"columnheader", 50035},
		{"table", 50036},
		{"separator", 50038},
	}

	for _, tt := range tests {
		t.Run(tt.role, func(t *testing.T) {
			if got := controlTypeOf(tt.role); got != tt.want {
				t.Fatalf("controlTypeOf(%q) = %d, want %d", tt.role, got, tt.want)
			}
		})
	}
}

func TestPatternsOf(t *testing.T) {
	tests := []struct {
		name string
		node a11y.Node
		want uiaPatterns
	}{
		{
			name: "button invokes",
			node: a11y.Node{Role: "button", Actions: a11y.ActionPress},
			want: uiaPatternInvoke,
		},
		{
			name: "checkbox toggles",
			node: a11y.Node{
				Role:    "checkbox",
				Actions: a11y.ActionPress,
				States:  a11y.StateChecked,
			},
			want: uiaPatternToggle,
		},
		{
			name: "expandable",
			node: a11y.Node{Role: "treeitem", States: a11y.StateExpanded},
			want: uiaPatternExpandCollapse | uiaPatternSelectionItem,
		},
		{
			name: "text value",
			node: a11y.Node{Role: "textbox"},
			want: uiaPatternValue,
		},
		{
			name: "slider range",
			node: a11y.Node{Role: "slider", HasValueNow: true},
			want: uiaPatternRangeValue,
		},
		{
			name: "scrollable item",
			node: a11y.Node{Role: "listitem", Actions: a11y.ActionScrollIntoView},
			want: uiaPatternScrollItem,
		},
		{
			name: "plain group",
			node: a11y.Node{Role: "group"},
			want: 0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := patternsOf(tt.node); got != tt.want {
				t.Fatalf("patternsOf = %b, want %b", got, tt.want)
			}
		})
	}
}

func TestToggleStateOf(t *testing.T) {
	tests := []struct {
		states a11y.StateMask
		want   uiaToggleState
	}{
		{0, uiaToggleOff},
		{a11y.StateChecked, uiaToggleOn},
		{a11y.StatePressed, uiaToggleOn},
		{a11y.StateMixed, uiaToggleIndeterminate},
		{a11y.StateChecked | a11y.StateMixed, uiaToggleIndeterminate},
	}

	for _, tt := range tests {
		if got := toggleStateOf(tt.states); got != tt.want {
			t.Errorf("toggleStateOf(%b) = %d, want %d", tt.states, got, tt.want)
		}
	}
}

func TestExpandStateOf(t *testing.T) {
	tests := []struct {
		states a11y.StateMask
		want   uiaExpandState
	}{
		{0, uiaLeafNode},
		{a11y.StateExpanded, uiaExpanded},
		{a11y.StateCollapsed, uiaCollapsed},
	}

	for _, tt := range tests {
		if got := expandStateOf(tt.states); got != tt.want {
			t.Errorf("expandStateOf(%b) = %d, want %d", tt.states, got, tt.want)
		}
	}
}

func TestLiveSettingOf(t *testing.T) {
	tests := map[string]uiaLiveSetting{
		"":          uiaLiveOff,
		"off":       uiaLiveOff,
		"polite":    uiaLivePolite,
		"assertive": uiaLiveAssertive,
	}

	for live, want := range tests {
		if got := liveSettingOf(live); got != want {
			t.Errorf("liveSettingOf(%q) = %d, want %d", live, got, want)
		}
	}
}

func TestScreenRectOf(t *testing.T) {
	bounds := geom.Rect{
		Origin: geom.Point{X: 10, Y: 20},
		Size:   geom.Size{Width: 30, Height: 40},
	}

	got := screenRectOf(bounds, 2, 100, 200)
	want := uiaRect{Left: 120, Top: 240, Width: 60, Height: 80}

	if got != want {
		t.Fatalf("screenRectOf = %+v, want %+v", got, want)
	}

	if unscaled := screenRectOf(bounds, 0, 0, 0); unscaled.Left != 10 {
		t.Fatalf("zero scale left = %v, want 10", unscaled.Left)
	}
}

func TestAutomationIDOf(t *testing.T) {
	if got := automationIDOf(7); got != "kite-7" {
		t.Fatalf("automationIDOf = %q, want kite-7", got)
	}
}

func TestPatternsHas(t *testing.T) {
	patterns := uiaPatternInvoke | uiaPatternValue

	if !patterns.has(uiaPatternValue) || patterns.has(uiaPatternToggle) {
		t.Fatalf("has misreports %b", patterns)
	}
}
