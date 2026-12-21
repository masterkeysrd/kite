package cocoa

import (
	"testing"

	"github.com/masterkeysrd/kite/core/a11y"
	"github.com/masterkeysrd/kite/core/geom"
)

func TestAXRoleMapping(t *testing.T) {
	tests := []struct {
		name    string
		node    a11y.Node
		role    string
		subrole string
	}{
		{"button", a11y.Node{Role: "button"}, "AXButton", ""},
		{
			"toggle button",
			a11y.Node{Role: "button", States: a11y.StatePressed},
			"AXButton",
			"AXToggle",
		},
		{"checkbox", a11y.Node{Role: "checkbox"}, "AXCheckBox", ""},
		{"switch", a11y.Node{Role: "switch"}, "AXCheckBox", "AXSwitch"},
		{"radio", a11y.Node{Role: "radio"}, "AXRadioButton", ""},
		{"textbox", a11y.Node{Role: "textbox"}, "AXTextField", ""},
		{"multiline", a11y.Node{Role: "textbox", States: a11y.StateMultiline}, "AXTextArea", ""},
		{"searchbox", a11y.Node{Role: "searchbox"}, "AXTextField", "AXSearchField"},
		{"combobox", a11y.Node{Role: "combobox"}, "AXComboBox", ""},
		{
			"readonly combobox",
			a11y.Node{Role: "combobox", States: a11y.StateReadOnly},
			"AXPopUpButton",
			"",
		},
		{"listbox", a11y.Node{Role: "listbox"}, "AXList", ""},
		{"list", a11y.Node{Role: "list"}, "AXList", ""},
		{"table", a11y.Node{Role: "table"}, "AXTable", ""},
		{"grid", a11y.Node{Role: "grid"}, "AXTable", ""},
		{"row", a11y.Node{Role: "row"}, "AXRow", ""},
		{"cell", a11y.Node{Role: "cell"}, "AXCell", ""},
		{"gridcell", a11y.Node{Role: "gridcell"}, "AXCell", ""},
		{"tablist", a11y.Node{Role: "tablist"}, "AXTabGroup", ""},
		{"tab", a11y.Node{Role: "tab"}, "AXRadioButton", "AXTabButton"},
		{"menu", a11y.Node{Role: "menu"}, "AXMenu", ""},
		{"menuitem", a11y.Node{Role: "menuitem"}, "AXMenuItem", ""},
		{"menubar", a11y.Node{Role: "menubar"}, "AXMenuBar", ""},
		{"dialog", a11y.Node{Role: "dialog"}, "AXGroup", "AXDialog"},
		{"modal dialog", a11y.Node{Role: "dialog", States: a11y.StateModal}, "AXSheet", "AXDialog"},
		{"alertdialog", a11y.Node{Role: "alertdialog"}, "AXGroup", "AXSystemDialog"},
		{"progressbar", a11y.Node{Role: "progressbar"}, "AXProgressIndicator", ""},
		{"meter", a11y.Node{Role: "meter"}, "AXLevelIndicator", ""},
		{"slider", a11y.Node{Role: "slider"}, "AXSlider", ""},
		{"scrollbar", a11y.Node{Role: "scrollbar"}, "AXScrollBar", ""},
		{"link", a11y.Node{Role: "link"}, "AXLink", ""},
		{"img", a11y.Node{Role: "img"}, "AXImage", ""},
		{"toolbar", a11y.Node{Role: "toolbar"}, "AXToolbar", ""},
		{"heading", a11y.Node{Role: "heading"}, "AXHeading", ""},
		{"separator", a11y.Node{Role: "separator"}, "AXSplitter", ""},
		{"document", a11y.Node{Role: "document"}, "AXWebArea", ""},
		{"tree", a11y.Node{Role: "tree"}, "AXOutline", ""},
		{"treeitem", a11y.Node{Role: "treeitem"}, "AXRow", "AXOutlineRow"},
		{"group", a11y.Node{Role: "group"}, "AXGroup", ""},
		{"generic", a11y.Node{Role: "generic"}, "AXGroup", ""},
		{"navigation", a11y.Node{Role: "navigation"}, "AXGroup", "AXLandmarkNavigation"},
		{"alert", a11y.Node{Role: "alert"}, "AXGroup", "AXApplicationAlert"},
		{"unknown", a11y.Node{Role: "no-such-role"}, "AXUnknown", ""},
		{"empty", a11y.Node{}, "AXUnknown", ""},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := axRoleOf(&tc.node); got != tc.role {
				t.Errorf("role = %q, want %q", got, tc.role)
			}

			if got := axSubroleOf(&tc.node); got != tc.subrole {
				t.Errorf("subrole = %q, want %q", got, tc.subrole)
			}
		})
	}
}

func TestAXValue(t *testing.T) {
	tests := []struct {
		name string
		node a11y.Node
		want axValue
	}{
		{"unchecked", a11y.Node{Role: "checkbox"}, axValue{Kind: axValueNumber, Number: 0}},
		{
			"checked",
			a11y.Node{Role: "checkbox", States: a11y.StateChecked},
			axValue{Kind: axValueNumber, Number: 1},
		},
		{
			"mixed wins over checked",
			a11y.Node{Role: "checkbox", States: a11y.StateChecked | a11y.StateMixed},
			axValue{Kind: axValueNumber, Number: 2},
		},
		{
			"switch on",
			a11y.Node{Role: "switch", States: a11y.StateChecked},
			axValue{Kind: axValueNumber, Number: 1},
		},
		{
			"selected tab",
			a11y.Node{Role: "tab", States: a11y.StateSelected},
			axValue{Kind: axValueNumber, Number: 1},
		},
		{
			"slider",
			a11y.Node{Role: "slider", HasValueNow: true, ValueNow: 42.5},
			axValue{Kind: axValueNumber, Number: 42.5},
		},
		{
			"slider with text only",
			a11y.Node{Role: "slider", ValueText: "loud"},
			axValue{Kind: axValueText, Text: "loud"},
		},
		{"text", a11y.Node{Role: "textbox", Value: "hi"}, axValue{Kind: axValueText, Text: "hi"}},
		{
			"pressed button",
			a11y.Node{Role: "button", States: a11y.StatePressed},
			axValue{Kind: axValueNumber, Number: 1},
		},
		{"plain button", a11y.Node{Role: "button"}, axValue{}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := axValueOf(&tc.node); got != tc.want {
				t.Errorf("value = %+v, want %+v", got, tc.want)
			}
		})
	}
}

func TestAXStates(t *testing.T) {
	all := a11y.Node{
		States: a11y.StateExpanded | a11y.StateSelected | a11y.StateFocused,
	}
	if !axEnabled(&all) || !axExpanded(&all) || !axSelected(&all) || !axFocused(&all) {
		t.Errorf("states of %b not all reported", all.States)
	}

	off := a11y.Node{States: a11y.StateDisabled}
	if axEnabled(&off) || axExpanded(&off) || axSelected(&off) || axFocused(&off) {
		t.Errorf("states of %b wrongly reported", off.States)
	}
}

func TestAXRangeAndHelp(t *testing.T) {
	node := a11y.Node{HasValueMin: true, HasValueMax: true, ValueMin: 1, ValueMax: 9}
	if lo, hi, ok := axRange(&node); !ok || lo != 1 || hi != 9 {
		t.Errorf("range = %v, %v, %v", lo, hi, ok)
	}

	if _, _, ok := axRange(&a11y.Node{}); ok {
		t.Error("empty node reports a range")
	}

	if got := axHelp(&a11y.Node{Description: "d", Placeholder: "p"}); got != "d" {
		t.Errorf("help = %q, want d", got)
	}

	if got := axHelp(&a11y.Node{Placeholder: "p"}); got != "p" {
		t.Errorf("help = %q, want p", got)
	}
}

func TestAXViewFrame(t *testing.T) {
	bounds := geom.Rect{
		Origin: geom.Point{X: 10, Y: 20},
		Size:   geom.Size{Width: 100, Height: 30},
	}

	x, y, width, height := axViewFrame(bounds, 200)
	if x != 10 || y != 150 || width != 100 || height != 30 {
		t.Errorf("frame = %v %v %v %v, want 10 150 100 30", x, y, width, height)
	}
}

func TestAXAnnouncementPriority(t *testing.T) {
	if got := axAnnouncementPriority(a11y.Announcement{HighPriority: true}); got != axPriorityHigh {
		t.Errorf("high = %d, want %d", got, axPriorityHigh)
	}

	if got := axAnnouncementPriority(a11y.Announcement{}); got != axPriorityMedium {
		t.Errorf("medium = %d, want %d", got, axPriorityMedium)
	}
}
