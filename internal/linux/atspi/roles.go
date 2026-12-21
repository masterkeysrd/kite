package atspi

import "github.com/masterkeysrd/kite/core/a11y"

// Role is an AT-SPI2 role number (AtspiRole).
type Role uint32

// AT-SPI2 roles the bridge reports.
const (
	RoleInvalid       Role = 0
	RoleAlert         Role = 2
	RoleCheckBox      Role = 7
	RoleCheckMenuItem Role = 8
	RoleColumnHeader  Role = 10
	RoleComboBox      Role = 11
	RoleDialog        Role = 16
	RoleFrame         Role = 23
	RoleImage         Role = 27
	RoleLabel         Role = 29
	RoleList          Role = 31
	RoleListItem      Role = 32
	RoleMenu          Role = 33
	RoleMenuBar       Role = 34
	RoleMenuItem      Role = 35
	RolePageTab       Role = 37
	RolePageTabList   Role = 38
	RolePanel         Role = 39
	RolePasswordText  Role = 40
	RoleProgressBar   Role = 42
	RolePushButton    Role = 43
	RoleRadioButton   Role = 44
	RoleRadioMenuItem Role = 45
	RoleRowHeader     Role = 47
	RoleScrollBar     Role = 48
	RoleSeparator     Role = 50
	RoleSlider        Role = 51
	RoleSpinButton    Role = 52
	RoleStatusBar     Role = 54
	RoleTable         Role = 55
	RoleTableCell     Role = 56
	RoleText          Role = 61
	RoleToggleButton  Role = 62
	RoleToolBar       Role = 63
	RoleToolTip       Role = 64
	RoleTree          Role = 65
	RoleUnknown       Role = 67
	RoleApplication   Role = 75
	RoleDocumentFrame Role = 82
	RoleHeading       Role = 83
	RoleForm          Role = 87
	RoleLink          Role = 88
	RoleTableRow      Role = 90
	RoleTreeItem      Role = 91
	RoleGrouping      Role = 99
	RoleLevelBar      Role = 103
	RoleArticle       Role = 109
	RoleLandmark      Role = 110
	RoleLog           Role = 111
	RoleMath          Role = 113
	RoleTimer         Role = 115
)

// roles maps WAI-ARIA roles to AT-SPI2 roles. "frame", "window" and
// "password" are not ARIA roles; the engine uses them for the top-level
// surface and for masked text fields.
var roles = map[string]Role{
	"button":           RolePushButton,
	"checkbox":         RoleCheckBox,
	"switch":           RoleToggleButton,
	"radio":            RoleRadioButton,
	"textbox":          RoleText,
	"searchbox":        RoleText,
	"password":         RolePasswordText,
	"label":            RoleLabel,
	"combobox":         RoleComboBox,
	"listbox":          RoleList,
	"list":             RoleList,
	"option":           RoleListItem,
	"listitem":         RoleListItem,
	"table":            RoleTable,
	"grid":             RoleTable,
	"row":              RoleTableRow,
	"cell":             RoleTableCell,
	"gridcell":         RoleTableCell,
	"columnheader":     RoleColumnHeader,
	"rowheader":        RoleRowHeader,
	"tablist":          RolePageTabList,
	"tab":              RolePageTab,
	"menu":             RoleMenu,
	"menuitem":         RoleMenuItem,
	"menuitemcheckbox": RoleCheckMenuItem,
	"menuitemradio":    RoleRadioMenuItem,
	"menubar":          RoleMenuBar,
	"dialog":           RoleDialog,
	"alertdialog":      RoleAlert,
	"alert":            RoleAlert,
	"status":           RoleStatusBar,
	"log":              RoleLog,
	"timer":            RoleTimer,
	"math":             RoleMath,
	"progressbar":      RoleProgressBar,
	"meter":            RoleLevelBar,
	"slider":           RoleSlider,
	"spinbutton":       RoleSpinButton,
	"scrollbar":        RoleScrollBar,
	"link":             RoleLink,
	"img":              RoleImage,
	"figure":           RoleImage,
	"toolbar":          RoleToolBar,
	"tooltip":          RoleToolTip,
	"heading":          RoleHeading,
	"separator":        RoleSeparator,
	"tree":             RoleTree,
	"treeitem":         RoleTreeItem,
	"document":         RoleDocumentFrame,
	"application":      RoleApplication,
	"article":          RoleArticle,
	"form":             RoleForm,
	"frame":            RoleFrame,
	"window":           RoleFrame,
	"banner":           RoleLandmark,
	"complementary":    RoleLandmark,
	"contentinfo":      RoleLandmark,
	"main":             RoleLandmark,
	"navigation":       RoleLandmark,
	"search":           RoleLandmark,
	"region":           RoleGrouping,
	"group":            RoleGrouping,
	"radiogroup":       RoleGrouping,
	"rowgroup":         RoleGrouping,
	"feed":             RoleGrouping,
	"tabpanel":         RolePanel,
	"generic":          RolePanel,
	"presentation":     RolePanel,
	"none":             RolePanel,
}

// roleNames are the non-localized AT-SPI2 role names.
var roleNames = map[Role]string{
	RoleAlert:         "alert",
	RoleCheckBox:      "check box",
	RoleCheckMenuItem: "check menu item",
	RoleColumnHeader:  "column header",
	RoleComboBox:      "combo box",
	RoleDialog:        "dialog",
	RoleFrame:         "frame",
	RoleImage:         "image",
	RoleLabel:         "label",
	RoleList:          "list",
	RoleListItem:      "list item",
	RoleMenu:          "menu",
	RoleMenuBar:       "menu bar",
	RoleMenuItem:      "menu item",
	RolePageTab:       "page tab",
	RolePageTabList:   "page tab list",
	RolePanel:         "panel",
	RolePasswordText:  "password text",
	RoleProgressBar:   "progress bar",
	RolePushButton:    "push button",
	RoleRadioButton:   "radio button",
	RoleRadioMenuItem: "radio menu item",
	RoleRowHeader:     "row header",
	RoleScrollBar:     "scroll bar",
	RoleSeparator:     "separator",
	RoleSlider:        "slider",
	RoleSpinButton:    "spin button",
	RoleStatusBar:     "status bar",
	RoleTable:         "table",
	RoleTableCell:     "table cell",
	RoleText:          "text",
	RoleToggleButton:  "toggle button",
	RoleToolBar:       "tool bar",
	RoleToolTip:       "tool tip",
	RoleTree:          "tree",
	RoleApplication:   "application",
	RoleDocumentFrame: "document frame",
	RoleHeading:       "heading",
	RoleForm:          "form",
	RoleLink:          "link",
	RoleTableRow:      "table row",
	RoleTreeItem:      "tree item",
	RoleGrouping:      "grouping",
	RoleLevelBar:      "level bar",
	RoleArticle:       "article",
	RoleLandmark:      "landmark",
	RoleLog:           "log",
	RoleMath:          "math",
	RoleTimer:         "timer",
}

// RoleOf maps a WAI-ARIA role to an AT-SPI2 role. A node without a role is a
// panel and an unknown role is [RoleUnknown].
func RoleOf(role string) Role {
	if role == "" {
		return RolePanel
	}

	if mapped, ok := roles[role]; ok {
		return mapped
	}

	return RoleUnknown
}

// Name returns the AT-SPI2 role name, such as "push button".
func (r Role) Name() string {
	if name, ok := roleNames[r]; ok {
		return name
	}

	return "unknown"
}

// State is an AT-SPI2 state number (AtspiStateType).
type State uint32

// AT-SPI2 states the bridge reports.
const (
	StateBusy            State = 3
	StateChecked         State = 4
	StateCollapsed       State = 5
	StateEditable        State = 7
	StateEnabled         State = 8
	StateExpandable      State = 9
	StateExpanded        State = 10
	StateFocusable       State = 11
	StateFocused         State = 12
	StateModal           State = 16
	StateMultiLine       State = 17
	StateMultiselectable State = 18
	StatePressed         State = 20
	StateSelectable      State = 22
	StateSelected        State = 23
	StateSensitive       State = 24
	StateShowing         State = 25
	StateSingleLine      State = 26
	StateVisible         State = 30
	StateIndeterminate   State = 32
	StateRequired        State = 33
	StateInvalidEntry    State = 36
)

// StateBits is an AT-SPI2 state set: bit n of the 64-bit set is state n,
// carried as two little-endian 32-bit words.
type StateBits [2]uint32

// Set adds a state to the set.
func (b *StateBits) Set(state State) {
	b[state/32] |= 1 << (state % 32)
}

// Has reports whether the set contains a state.
func (b StateBits) Has(state State) bool {
	return b[state/32]&(1<<(state%32)) != 0
}

var editableRoles = map[string]bool{
	"textbox":   true,
	"searchbox": true,
	"password":  true,
	"combobox":  true,
}

// StatesOf maps the states of a node with the given role to an AT-SPI2 state
// set. Every node is visible and showing; interactive states follow mask.
func StatesOf(role string, mask a11y.StateMask) StateBits {
	var bits StateBits

	bits.Set(StateVisible)
	bits.Set(StateShowing)

	if !mask.Has(a11y.StateDisabled) {
		bits.Set(StateEnabled)
		bits.Set(StateSensitive)
	}

	for _, rule := range stateRules {
		if mask&rule.mask != 0 {
			for _, state := range rule.states {
				bits.Set(state)
			}
		}
	}

	if editableRoles[role] {
		setTextStates(&bits, mask)
	}

	return bits
}

// setTextStates adds the states of a text field.
func setTextStates(bits *StateBits, mask a11y.StateMask) {
	if !mask.Has(a11y.StateReadOnly) {
		bits.Set(StateEditable)
	}

	if mask.Has(a11y.StateMultiline) {
		bits.Set(StateMultiLine)
	} else {
		bits.Set(StateSingleLine)
	}
}

// stateRule adds states to the set when any bit of mask is present.
type stateRule struct {
	mask   a11y.StateMask
	states []State
}

var stateRules = []stateRule{
	{a11y.StateFocused, []State{StateFocused}},
	{a11y.StateFocusable, []State{StateFocusable}},
	{a11y.StateChecked, []State{StateChecked}},
	{a11y.StateMixed, []State{StateIndeterminate}},
	{a11y.StateExpanded, []State{StateExpandable, StateExpanded}},
	{a11y.StateCollapsed, []State{StateExpandable, StateCollapsed}},
	{a11y.StateSelected, []State{StateSelectable, StateSelected}},
	{a11y.StatePressed, []State{StatePressed}},
	{a11y.StateModal, []State{StateModal}},
	{a11y.StateRequired, []State{StateRequired}},
	{a11y.StateInvalid, []State{StateInvalidEntry}},
	{a11y.StateBusy, []State{StateBusy}},
	{a11y.StateMultiselectable, []State{StateMultiselectable}},
}
