package win32

import (
	"fmt"

	"github.com/masterkeysrd/kite/core/a11y"
	"github.com/masterkeysrd/kite/core/geom"
)

// uiaControlType is a UI Automation ControlType identifier.
type uiaControlType int32

// UI Automation control types the bridge reports.
const (
	uiaControlButton      uiaControlType = 50000
	uiaControlCheckBox    uiaControlType = 50002
	uiaControlComboBox    uiaControlType = 50003
	uiaControlEdit        uiaControlType = 50004
	uiaControlHyperlink   uiaControlType = 50005
	uiaControlImage       uiaControlType = 50006
	uiaControlListItem    uiaControlType = 50007
	uiaControlList        uiaControlType = 50008
	uiaControlMenu        uiaControlType = 50009
	uiaControlMenuBar     uiaControlType = 50010
	uiaControlMenuItem    uiaControlType = 50011
	uiaControlProgressBar uiaControlType = 50012
	uiaControlRadioButton uiaControlType = 50013
	uiaControlScrollBar   uiaControlType = 50014
	uiaControlSlider      uiaControlType = 50015
	uiaControlSpinner     uiaControlType = 50016
	uiaControlStatusBar   uiaControlType = 50017
	uiaControlTab         uiaControlType = 50018
	uiaControlTabItem     uiaControlType = 50019
	uiaControlText        uiaControlType = 50020
	uiaControlToolBar     uiaControlType = 50021
	uiaControlToolTip     uiaControlType = 50022
	uiaControlTree        uiaControlType = 50023
	uiaControlTreeItem    uiaControlType = 50024
	uiaControlCustom      uiaControlType = 50025
	uiaControlGroup       uiaControlType = 50026
	uiaControlDataGrid    uiaControlType = 50028
	uiaControlDataItem    uiaControlType = 50029
	uiaControlDocument    uiaControlType = 50030
	uiaControlWindow      uiaControlType = 50032
	uiaControlPane        uiaControlType = 50033
	uiaControlHeaderItem  uiaControlType = 50035
	uiaControlTable       uiaControlType = 50036
	uiaControlSeparator   uiaControlType = 50038
)

// uiaControlTypes maps WAI-ARIA roles to the control type that exposes them.
var uiaControlTypes = map[string]uiaControlType{
	"button":           uiaControlButton,
	"checkbox":         uiaControlCheckBox,
	"switch":           uiaControlCheckBox,
	"menuitemcheckbox": uiaControlCheckBox,
	"radio":            uiaControlRadioButton,
	"menuitemradio":    uiaControlRadioButton,
	"textbox":          uiaControlEdit,
	"searchbox":        uiaControlEdit,
	"combobox":         uiaControlComboBox,
	"listbox":          uiaControlList,
	"list":             uiaControlList,
	"option":           uiaControlListItem,
	"listitem":         uiaControlListItem,
	"menu":             uiaControlMenu,
	"menubar":          uiaControlMenuBar,
	"menuitem":         uiaControlMenuItem,
	"tab":              uiaControlTabItem,
	"tablist":          uiaControlTab,
	"tabpanel":         uiaControlPane,
	"dialog":           uiaControlWindow,
	"alertdialog":      uiaControlWindow,
	"alert":            uiaControlText,
	"log":              uiaControlText,
	"timer":            uiaControlText,
	"heading":          uiaControlText,
	"math":             uiaControlText,
	"note":             uiaControlText,
	"status":           uiaControlStatusBar,
	"table":            uiaControlTable,
	"grid":             uiaControlDataGrid,
	"row":              uiaControlDataItem,
	"cell":             uiaControlDataItem,
	"gridcell":         uiaControlDataItem,
	"columnheader":     uiaControlHeaderItem,
	"rowheader":        uiaControlHeaderItem,
	"progressbar":      uiaControlProgressBar,
	"meter":            uiaControlProgressBar,
	"img":              uiaControlImage,
	"figure":           uiaControlImage,
	"link":             uiaControlHyperlink,
	"slider":           uiaControlSlider,
	"spinbutton":       uiaControlSpinner,
	"scrollbar":        uiaControlScrollBar,
	"tree":             uiaControlTree,
	"treeitem":         uiaControlTreeItem,
	"separator":        uiaControlSeparator,
	"toolbar":          uiaControlToolBar,
	"tooltip":          uiaControlToolTip,
	"document":         uiaControlDocument,
	"article":          uiaControlDocument,
	"application":      uiaControlPane,
	"generic":          uiaControlPane,
	"presentation":     uiaControlPane,
	"none":             uiaControlPane,
	"region":           uiaControlGroup,
	"form":             uiaControlGroup,
	"group":            uiaControlGroup,
	"radiogroup":       uiaControlGroup,
	"rowgroup":         uiaControlGroup,
	"feed":             uiaControlGroup,
	"banner":           uiaControlGroup,
	"complementary":    uiaControlGroup,
	"contentinfo":      uiaControlGroup,
	"main":             uiaControlGroup,
	"navigation":       uiaControlGroup,
	"search":           uiaControlGroup,
}

// controlTypeOf returns the control type for a WAI-ARIA role. A node without
// a role is a plain pane and an unknown role is custom.
func controlTypeOf(role string) uiaControlType {
	if role == "" {
		return uiaControlPane
	}

	if control, ok := uiaControlTypes[role]; ok {
		return control
	}

	return uiaControlCustom
}

// uiaPatterns is the set of UI Automation control patterns a node supports.
type uiaPatterns uint8

// Control patterns derived from a node.
const (
	uiaPatternInvoke uiaPatterns = 1 << iota
	uiaPatternToggle
	uiaPatternExpandCollapse
	uiaPatternValue
	uiaPatternRangeValue
	uiaPatternSelectionItem
	uiaPatternScrollItem
)

// has reports whether every pattern in want is set.
func (p uiaPatterns) has(want uiaPatterns) bool { return p&want == want }

var (
	uiaToggleRoles = map[string]bool{
		"checkbox":         true,
		"switch":           true,
		"menuitemcheckbox": true,
	}
	uiaSelectionRoles = map[string]bool{
		"radio":         true,
		"menuitemradio": true,
		"option":        true,
		"tab":           true,
		"treeitem":      true,
	}
	uiaValueRoles = map[string]bool{
		"textbox":   true,
		"searchbox": true,
		"combobox":  true,
	}
	uiaRangeRoles = map[string]bool{
		"slider":      true,
		"spinbutton":  true,
		"scrollbar":   true,
		"progressbar": true,
		"meter":       true,
	}
)

// patternsOf derives the control patterns a node supports from its role,
// states and actions.
func patternsOf(node a11y.Node) uiaPatterns {
	var patterns uiaPatterns

	toggles := uiaToggleRoles[node.Role] ||
		node.States&(a11y.StateChecked|a11y.StateMixed|a11y.StatePressed) != 0

	if node.Actions.Has(a11y.ActionPress) {
		patterns |= uiaPatternInvoke
	}

	if toggles && (node.Actions.Has(a11y.ActionPress) || uiaToggleRoles[node.Role]) {
		patterns = patterns&^uiaPatternInvoke | uiaPatternToggle
	}

	if node.States&(a11y.StateExpanded|a11y.StateCollapsed) != 0 ||
		node.Actions&(a11y.ActionExpand|a11y.ActionCollapse) != 0 {
		patterns |= uiaPatternExpandCollapse
	}

	if uiaValueRoles[node.Role] || node.Actions.Has(a11y.ActionSetValue) {
		patterns |= uiaPatternValue
	}

	if uiaRangeRoles[node.Role] || node.HasValueNow {
		patterns |= uiaPatternRangeValue
	}

	if uiaSelectionRoles[node.Role] || node.States.Has(a11y.StateSelected) {
		patterns |= uiaPatternSelectionItem
	}

	if node.Actions.Has(a11y.ActionScrollIntoView) {
		patterns |= uiaPatternScrollItem
	}

	return patterns
}

// uiaToggleState is a UI Automation ToggleState value.
type uiaToggleState int32

// Toggle states.
const (
	uiaToggleOff uiaToggleState = iota
	uiaToggleOn
	uiaToggleIndeterminate
)

// toggleStateOf reports the toggle state of a node.
func toggleStateOf(states a11y.StateMask) uiaToggleState {
	switch {
	case states.Has(a11y.StateMixed):
		return uiaToggleIndeterminate
	case states&(a11y.StateChecked|a11y.StatePressed) != 0:
		return uiaToggleOn
	default:
		return uiaToggleOff
	}
}

// uiaExpandState is a UI Automation ExpandCollapseState value.
type uiaExpandState int32

// Expand and collapse states.
const (
	uiaCollapsed uiaExpandState = iota
	uiaExpanded
	_ // PartiallyExpanded, which no node reports.
	uiaLeafNode
)

// expandStateOf reports the expand and collapse state of a node.
func expandStateOf(states a11y.StateMask) uiaExpandState {
	switch {
	case states.Has(a11y.StateExpanded):
		return uiaExpanded
	case states.Has(a11y.StateCollapsed):
		return uiaCollapsed
	default:
		return uiaLeafNode
	}
}

// uiaLiveSetting is a UI Automation LiveSetting value.
type uiaLiveSetting int32

// Live settings.
const (
	uiaLiveOff uiaLiveSetting = iota
	uiaLivePolite
	uiaLiveAssertive
)

// liveSettingOf maps an aria-live value to a live setting.
func liveSettingOf(live string) uiaLiveSetting {
	switch live {
	case "polite":
		return uiaLivePolite
	case "assertive":
		return uiaLiveAssertive
	default:
		return uiaLiveOff
	}
}

// uiaRect is a UiaRect: a rectangle in physical screen pixels.
type uiaRect struct {
	Left, Top, Width, Height float64
}

// screenRectOf converts bounds, in logical client coordinates, to physical
// screen pixels. The origin is the screen position of the client area's
// top-left corner in physical pixels.
func screenRectOf(bounds geom.Rect, scale float32, originX, originY int32) uiaRect {
	if scale <= 0 {
		scale = 1
	}

	return uiaRect{
		Left:   float64(originX) + float64(bounds.Origin.X*scale),
		Top:    float64(originY) + float64(bounds.Origin.Y*scale),
		Width:  float64(bounds.Size.Width * scale),
		Height: float64(bounds.Size.Height * scale),
	}
}

// automationIDOf names a node for UI Automation clients.
func automationIDOf(id a11y.NodeID) string {
	return fmt.Sprintf("kite-%d", id)
}
