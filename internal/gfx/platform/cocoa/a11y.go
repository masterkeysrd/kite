package cocoa

import (
	"github.com/masterkeysrd/kite/core/a11y"
	"github.com/masterkeysrd/kite/core/geom"
)

// NSAccessibilityRole strings, as AppKit spells them.
const (
	axRoleButton            = "AXButton"
	axRoleCell              = "AXCell"
	axRoleCheckBox          = "AXCheckBox"
	axRoleComboBox          = "AXComboBox"
	axRoleGroup             = "AXGroup"
	axRoleHeading           = "AXHeading"
	axRoleImage             = "AXImage"
	axRoleLevelIndicator    = "AXLevelIndicator"
	axRoleLink              = "AXLink"
	axRoleList              = "AXList"
	axRoleMenu              = "AXMenu"
	axRoleMenuBar           = "AXMenuBar"
	axRoleMenuItem          = "AXMenuItem"
	axRoleOutline           = "AXOutline"
	axRolePopUpButton       = "AXPopUpButton"
	axRoleProgressIndicator = "AXProgressIndicator"
	axRoleRadioButton       = "AXRadioButton"
	axRoleRadioGroup        = "AXRadioGroup"
	axRoleRow               = "AXRow"
	axRoleScrollArea        = "AXScrollArea"
	axRoleScrollBar         = "AXScrollBar"
	axRoleSheet             = "AXSheet"
	axRoleSlider            = "AXSlider"
	axRoleSplitter          = "AXSplitter"
	axRoleStaticText        = "AXStaticText"
	axRoleTabGroup          = "AXTabGroup"
	axRoleTable             = "AXTable"
	axRoleTextArea          = "AXTextArea"
	axRoleTextField         = "AXTextField"
	axRoleToolbar           = "AXToolbar"
	axRoleUnknown           = "AXUnknown"
	axRoleWebArea           = "AXWebArea"
	axRoleIncrementor       = "AXIncrementor"
)

// NSAccessibilitySubrole strings.
const (
	axSubroleDialog           = "AXDialog"
	axSubroleSystemDialog     = "AXSystemDialog"
	axSubroleSwitch           = "AXSwitch"
	axSubroleSearchField      = "AXSearchField"
	axSubroleTabButton        = "AXTabButton"
	axSubroleToggle           = "AXToggle"
	axSubroleOutlineRow       = "AXOutlineRow"
	axSubroleLandmarkBanner   = "AXLandmarkBanner"
	axSubroleLandmarkComp     = "AXLandmarkComplementary"
	axSubroleLandmarkInfo     = "AXLandmarkContentInfo"
	axSubroleLandmarkMain     = "AXLandmarkMain"
	axSubroleLandmarkNav      = "AXLandmarkNavigation"
	axSubroleLandmarkSearch   = "AXLandmarkSearch"
	axSubroleLandmarkRegion   = "AXLandmarkRegion"
	axSubroleStatus           = "AXApplicationStatus"
	axSubroleAlert            = "AXApplicationAlert"
	axSubroleLog              = "AXApplicationLog"
	axSubroleTimer            = "AXApplicationTimer"
	axSubroleTooltip          = "AXUserInterfaceTooltip"
	axSubroleDocumentArticle  = "AXDocumentArticle"
	axSubroleDocumentNote     = "AXDocumentNote"
	axSubroleDocumentMath     = "AXDocumentMath"
	axSubroleApplicationGroup = "AXApplicationGroup"
)

// NSAccessibilityPriorityLevel values for announcement notifications.
const (
	axPriorityMedium = 50
	axPriorityHigh   = 90
)

// Notification and user-info key names AppKit posts under.
const (
	axNotificationFocusChanged = "AXFocusedUIElementChanged"
	axNotificationAnnouncement = "AXAnnouncementRequested"
	axKeyAnnouncement          = "AXAnnouncementKey"
	axKeyPriority              = "AXPriorityKey"
)

// Checkbox-like values AppKit expects as NSNumber 0, 1 or 2.
const (
	axValueOff   = 0
	axValueOn    = 1
	axValueMixed = 2
)

// axRoleEntry pairs an AppKit role with its optional subrole.
type axRoleEntry struct {
	role    string
	subrole string
}

// axRoles maps WAI-ARIA roles to the closest NSAccessibility role.
var axRoles = map[string]axRoleEntry{
	"button":           {role: axRoleButton},
	"checkbox":         {role: axRoleCheckBox},
	"switch":           {role: axRoleCheckBox, subrole: axSubroleSwitch},
	"radio":            {role: axRoleRadioButton},
	"radiogroup":       {role: axRoleRadioGroup},
	"textbox":          {role: axRoleTextField},
	"searchbox":        {role: axRoleTextField, subrole: axSubroleSearchField},
	"combobox":         {role: axRoleComboBox},
	"listbox":          {role: axRoleList},
	"option":           {role: axRoleRow},
	"menu":             {role: axRoleMenu},
	"menuitem":         {role: axRoleMenuItem},
	"menuitemcheckbox": {role: axRoleMenuItem},
	"menuitemradio":    {role: axRoleMenuItem},
	"menubar":          {role: axRoleMenuBar},
	"tab":              {role: axRoleRadioButton, subrole: axSubroleTabButton},
	"tablist":          {role: axRoleTabGroup},
	"tabpanel":         {role: axRoleGroup},
	"dialog":           {role: axRoleGroup, subrole: axSubroleDialog},
	"alertdialog":      {role: axRoleGroup, subrole: axSubroleSystemDialog},
	"alert":            {role: axRoleGroup, subrole: axSubroleAlert},
	"status":           {role: axRoleGroup, subrole: axSubroleStatus},
	"log":              {role: axRoleGroup, subrole: axSubroleLog},
	"timer":            {role: axRoleGroup, subrole: axSubroleTimer},
	"tooltip":          {role: axRoleGroup, subrole: axSubroleTooltip},
	"list":             {role: axRoleList},
	"listitem":         {role: axRoleGroup},
	"feed":             {role: axRoleList},
	"table":            {role: axRoleTable},
	"grid":             {role: axRoleTable},
	"treegrid":         {role: axRoleTable},
	"rowgroup":         {role: axRoleGroup},
	"row":              {role: axRoleRow},
	"cell":             {role: axRoleCell},
	"gridcell":         {role: axRoleCell},
	"columnheader":     {role: axRoleCell},
	"rowheader":        {role: axRoleCell},
	"tree":             {role: axRoleOutline},
	"treeitem":         {role: axRoleRow, subrole: axSubroleOutlineRow},
	"progressbar":      {role: axRoleProgressIndicator},
	"meter":            {role: axRoleLevelIndicator},
	"slider":           {role: axRoleSlider},
	"spinbutton":       {role: axRoleIncrementor},
	"scrollbar":        {role: axRoleScrollBar},
	"separator":        {role: axRoleSplitter},
	"link":             {role: axRoleLink},
	"img":              {role: axRoleImage},
	"figure":           {role: axRoleGroup},
	"math":             {role: axRoleGroup, subrole: axSubroleDocumentMath},
	"heading":          {role: axRoleHeading},
	"toolbar":          {role: axRoleToolbar},
	"region":           {role: axRoleGroup, subrole: axSubroleLandmarkRegion},
	"form":             {role: axRoleGroup},
	"banner":           {role: axRoleGroup, subrole: axSubroleLandmarkBanner},
	"complementary":    {role: axRoleGroup, subrole: axSubroleLandmarkComp},
	"contentinfo":      {role: axRoleGroup, subrole: axSubroleLandmarkInfo},
	"main":             {role: axRoleGroup, subrole: axSubroleLandmarkMain},
	"navigation":       {role: axRoleGroup, subrole: axSubroleLandmarkNav},
	"search":           {role: axRoleGroup, subrole: axSubroleLandmarkSearch},
	"article":          {role: axRoleGroup, subrole: axSubroleDocumentArticle},
	"note":             {role: axRoleGroup, subrole: axSubroleDocumentNote},
	"group":            {role: axRoleGroup},
	"document":         {role: axRoleWebArea},
	"application":      {role: axRoleGroup, subrole: axSubroleApplicationGroup},
	"generic":          {role: axRoleGroup},
	"presentation":     {role: axRoleGroup},
	"none":             {role: axRoleGroup},
}

// axRoleOf returns the NSAccessibility role for node, or AXUnknown for a
// role without a mapping. A read-only combo box is a pop-up button, a modal
// dialog a sheet and a multiline text box a text area.
func axRoleOf(node *a11y.Node) string {
	entry, ok := axRoles[node.Role]
	if !ok {
		return axRoleUnknown
	}

	switch {
	case node.Role == "combobox" && node.States.Has(a11y.StateReadOnly):
		return axRolePopUpButton
	case node.Role == "dialog" && node.States.Has(a11y.StateModal):
		return axRoleSheet
	case node.Role == "textbox" && node.States.Has(a11y.StateMultiline):
		return axRoleTextArea
	}

	return entry.role
}

// axSubroleOf returns the NSAccessibility subrole for node, or "".
func axSubroleOf(node *a11y.Node) string {
	entry, ok := axRoles[node.Role]
	if !ok {
		return ""
	}

	if node.Role == "button" && node.States.Has(a11y.StatePressed) {
		return axSubroleToggle
	}

	return entry.subrole
}

// axRoleKind says how a role exposes its value.
type axRoleKind uint8

const (
	axKindPlain axRoleKind = iota
	axKindToggle
	axKindRange
	axKindText
)

// axKinds lists the roles whose value is not a plain string.
var axKinds = map[string]axRoleKind{
	"checkbox":         axKindToggle,
	"switch":           axKindToggle,
	"radio":            axKindToggle,
	"menuitemcheckbox": axKindToggle,
	"menuitemradio":    axKindToggle,
	"tab":              axKindToggle,
	"slider":           axKindRange,
	"progressbar":      axKindRange,
	"meter":            axKindRange,
	"scrollbar":        axKindRange,
	"spinbutton":       axKindRange,
	"textbox":          axKindText,
	"searchbox":        axKindText,
	"combobox":         axKindText,
}

// axValueKind is the Objective-C type of an accessibility value.
type axValueKind uint8

const (
	// axValueNone means the element has no value.
	axValueNone axValueKind = iota
	// axValueNumber is an NSNumber.
	axValueNumber
	// axValueText is an NSString.
	axValueText
)

// axValue is the value an element reports.
type axValue struct {
	Kind   axValueKind
	Number float64
	Text   string
}

// axValueOf returns the accessibility value of node: 0, 1 or 2 for toggles,
// the current number for ranges and the text for everything else.
func axValueOf(node *a11y.Node) axValue {
	switch axKinds[node.Role] {
	case axKindToggle:
		return axValue{Kind: axValueNumber, Number: axToggleState(node)}
	case axKindRange:
		if node.HasValueNow {
			return axValue{Kind: axValueNumber, Number: node.ValueNow}
		}
	default:
		if node.States.Has(a11y.StatePressed) {
			return axValue{Kind: axValueNumber, Number: axValueOn}
		}
	}

	text := node.Value
	if text == "" {
		text = node.ValueText
	}

	if text == "" {
		return axValue{Kind: axValueNone}
	}

	return axValue{Kind: axValueText, Text: text}
}

// axToggleState returns 0 (off), 1 (on) or 2 (mixed) for a checkable node.
func axToggleState(node *a11y.Node) float64 {
	switch {
	case node.States.Has(a11y.StateMixed):
		return axValueMixed
	case node.States.Has(a11y.StateChecked), node.States.Has(a11y.StateSelected):
		return axValueOn
	default:
		return axValueOff
	}
}

// axEnabled reports whether node accepts interaction.
func axEnabled(node *a11y.Node) bool { return !node.States.Has(a11y.StateDisabled) }

// axExpanded reports whether node is expanded.
func axExpanded(node *a11y.Node) bool { return node.States.Has(a11y.StateExpanded) }

// axSelected reports whether node is selected.
func axSelected(node *a11y.Node) bool { return node.States.Has(a11y.StateSelected) }

// axFocused reports whether node holds keyboard focus.
func axFocused(node *a11y.Node) bool { return node.States.Has(a11y.StateFocused) }

// axRange returns the minimum and maximum of a range node and whether it has
// either.
func axRange(node *a11y.Node) (minimum, maximum float64, ok bool) {
	return node.ValueMin, node.ValueMax, node.HasValueMin || node.HasValueMax
}

// axHelp returns the longer description AppKit shows as help text.
func axHelp(node *a11y.Node) string {
	if node.Description != "" {
		return node.Description
	}

	return node.Placeholder
}

// axViewFrame converts a top-left logical rectangle into AppKit's
// bottom-left coordinates inside a view viewHeight tall.
func axViewFrame(bounds geom.Rect, viewHeight float64) (x, y, width, height float64) {
	width = float64(bounds.Size.Width)
	height = float64(bounds.Size.Height)
	x = float64(bounds.Origin.X)
	y = viewHeight - float64(bounds.Origin.Y) - height

	return x, y, width, height
}

// axAnnouncementPriority returns the NSAccessibilityPriorityLevel of msg.
func axAnnouncementPriority(msg a11y.Announcement) int {
	if msg.HighPriority {
		return axPriorityHigh
	}

	return axPriorityMedium
}
