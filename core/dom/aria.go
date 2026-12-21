package dom

import (
	"strconv"
	"strings"
)

// CheckedState is the tri-state aria-checked value. The zero value is unset.
type CheckedState uint8

const (
	// CheckedUnset means the element is not checkable.
	CheckedUnset CheckedState = iota
	// CheckedFalse means unchecked.
	CheckedFalse
	// CheckedTrue means checked.
	CheckedTrue
	// CheckedMixed means partially checked.
	CheckedMixed
)

// PressedState is the tri-state aria-pressed value. The zero value is unset.
type PressedState uint8

const (
	// PressedUnset means the element is not a toggle button.
	PressedUnset PressedState = iota
	// PressedFalse means not pressed.
	PressedFalse
	// PressedTrue means pressed.
	PressedTrue
	// PressedMixed means partially pressed.
	PressedMixed
)

// ExpandedState is the aria-expanded value. The zero value is unset.
type ExpandedState uint8

const (
	// ExpandedUnset means the element is not expandable.
	ExpandedUnset ExpandedState = iota
	// ExpandedFalse means collapsed.
	ExpandedFalse
	// ExpandedTrue means expanded.
	ExpandedTrue
)

// SelectedState is the aria-selected value. The zero value is unset.
type SelectedState uint8

const (
	// SelectedUnset means the element is not selectable.
	SelectedUnset SelectedState = iota
	// SelectedFalse means not selected.
	SelectedFalse
	// SelectedTrue means selected.
	SelectedTrue
)

// LiveMode is the aria-live politeness. The zero value is off.
type LiveMode uint8

const (
	// LiveOff announces no updates.
	LiveOff LiveMode = iota
	// LivePolite announces updates when the user is idle.
	LivePolite
	// LiveAssertive announces updates immediately.
	LiveAssertive
)

// AriaOrientation is the aria-orientation value. The zero value is auto.
type AriaOrientation uint8

const (
	// AriaOrientationAuto uses the role's default orientation.
	AriaOrientationAuto AriaOrientation = iota
	// AriaOrientationHorizontal lays the widget out horizontally.
	AriaOrientationHorizontal
	// AriaOrientationVertical lays the widget out vertically.
	AriaOrientationVertical
)

// AriaHasPopup is the aria-haspopup value. The zero value is none.
type AriaHasPopup uint8

const (
	// AriaHasPopupNone means no popup.
	AriaHasPopupNone AriaHasPopup = iota
	// AriaHasPopupMenu opens a menu.
	AriaHasPopupMenu
	// AriaHasPopupListbox opens a listbox.
	AriaHasPopupListbox
	// AriaHasPopupTree opens a tree.
	AriaHasPopupTree
	// AriaHasPopupGrid opens a grid.
	AriaHasPopupGrid
	// AriaHasPopupDialog opens a dialog.
	AriaHasPopupDialog
)

// AriaInvalid is the aria-invalid value. The zero value is false.
type AriaInvalid uint8

const (
	// AriaInvalidFalse means the value is valid.
	AriaInvalidFalse AriaInvalid = iota
	// AriaInvalidTrue means the value is invalid.
	AriaInvalidTrue
	// AriaInvalidGrammar means a grammatical error.
	AriaInvalidGrammar
	// AriaInvalidSpelling means a spelling error.
	AriaInvalidSpelling
)

// AriaCurrent is the aria-current value. The zero value is false.
type AriaCurrent uint8

const (
	// AriaCurrentFalse means not the current item.
	AriaCurrentFalse AriaCurrent = iota
	// AriaCurrentTrue is the current item.
	AriaCurrentTrue
	// AriaCurrentPage is the current page in a set.
	AriaCurrentPage
	// AriaCurrentStep is the current step in a process.
	AriaCurrentStep
	// AriaCurrentLocation is the current location.
	AriaCurrentLocation
	// AriaCurrentDate is the current date.
	AriaCurrentDate
	// AriaCurrentTime is the current time.
	AriaCurrentTime
)

// AriaSort is the aria-sort value. The zero value is none.
type AriaSort uint8

const (
	// AriaSortNone means unsorted.
	AriaSortNone AriaSort = iota
	// AriaSortAscending sorts in ascending order.
	AriaSortAscending
	// AriaSortDescending sorts in descending order.
	AriaSortDescending
	// AriaSortOther sorts by another algorithm.
	AriaSortOther
)

// AriaNotifyPriority orders an announcement. The zero value is normal.
type AriaNotifyPriority uint8

const (
	// AriaNotifyNormal queues the announcement politely.
	AriaNotifyNormal AriaNotifyPriority = iota
	// AriaNotifyHigh interrupts pending announcements.
	AriaNotifyHigh
)

// AriaNotifyOptions configures one announcement. The zero value is normal.
type AriaNotifyOptions struct {
	// Priority orders the announcement against pending ones.
	Priority AriaNotifyPriority
}

// AriaState is a snapshot of an element's WAI-ARIA semantics. Zero values
// mean the state is unset or at its default.
type AriaState struct {
	Role            Role
	Hidden          bool
	Disabled        bool
	ReadOnly        bool
	Required        bool
	Modal           bool
	Busy            bool
	Multiline       bool
	Multiselectable bool
	Atomic          bool

	Checked     CheckedState
	Pressed     PressedState
	Expanded    ExpandedState
	Selected    SelectedState
	Live        LiveMode
	Orientation AriaOrientation
	HasPopup    AriaHasPopup
	Invalid     AriaInvalid
	Current     AriaCurrent
	Sort        AriaSort

	Level    int
	PosInSet int
	SetSize  int
	RowCount int
	ColCount int
	RowIndex int
	ColIndex int

	ValueNow    float64
	ValueMin    float64
	ValueMax    float64
	HasValueNow bool
	HasValueMin bool
	HasValueMax bool

	ValueText       string
	RoleDescription string
	Placeholder     string
	KeyShortcuts    string

	ActiveDescendant Element
	LabelledBy       []Element
	DescribedBy      []Element
	Controls         []Element
	ErrorMessage     []Element
	Owns             []Element
}

// AriaOf snapshots explicit aria-* attributes, falling back to implicit
// control state, on the element's document loop.
func AriaOf(el Element) AriaState {
	if el == nil {
		return AriaState{}
	}

	state := AriaState{Role: RoleOf(el)}
	if el.HasAttributes() {
		readAriaFlags(el, &state)
		readAriaEnums(el, &state)
		readAriaNumbers(el, &state)
		readAriaText(el, &state)
		readAriaRefs(el, &state)
	}
	applyImplicitAria(el, &state)

	return state
}

func readAriaFlags(el Element, state *AriaState) {
	state.Hidden = ariaBool(el, "aria-hidden")
	state.Disabled = ariaBool(el, "aria-disabled")
	state.ReadOnly = ariaBool(el, "aria-readonly")
	state.Required = ariaBool(el, "aria-required")
	state.Modal = ariaBool(el, "aria-modal")
	state.Busy = ariaBool(el, "aria-busy")
	state.Multiline = ariaBool(el, "aria-multiline")
	state.Multiselectable = ariaBool(el, "aria-multiselectable")
	state.Atomic = ariaBool(el, "aria-atomic")
}

func readAriaEnums(el Element, state *AriaState) {
	switch ariaToken(el, "aria-checked") {
	case "true":
		state.Checked = CheckedTrue
	case "false":
		state.Checked = CheckedFalse
	case "mixed":
		state.Checked = CheckedMixed
	}

	switch ariaToken(el, "aria-pressed") {
	case "true":
		state.Pressed = PressedTrue
	case "false":
		state.Pressed = PressedFalse
	case "mixed":
		state.Pressed = PressedMixed
	}

	switch ariaToken(el, "aria-expanded") {
	case "true":
		state.Expanded = ExpandedTrue
	case "false":
		state.Expanded = ExpandedFalse
	}

	switch ariaToken(el, "aria-selected") {
	case "true":
		state.Selected = SelectedTrue
	case "false":
		state.Selected = SelectedFalse
	}

	state.Live = liveModes[ariaToken(el, "aria-live")]
	state.Orientation = orientations[ariaToken(el, "aria-orientation")]
	state.HasPopup = popups[ariaToken(el, "aria-haspopup")]
	state.Invalid = invalids[ariaToken(el, "aria-invalid")]
	state.Sort = sorts[ariaToken(el, "aria-sort")]

	current := ariaToken(el, "aria-current")
	if value, ok := currents[current]; ok {
		state.Current = value
	} else if current != "" {
		state.Current = AriaCurrentTrue
	}
}

func readAriaNumbers(el Element, state *AriaState) {
	state.Level = ariaInt(el, "aria-level")
	state.PosInSet = ariaInt(el, "aria-posinset")
	state.SetSize = ariaInt(el, "aria-setsize")
	state.RowCount = ariaInt(el, "aria-rowcount")
	state.ColCount = ariaInt(el, "aria-colcount")
	state.RowIndex = ariaInt(el, "aria-rowindex")
	state.ColIndex = ariaInt(el, "aria-colindex")

	state.ValueNow, state.HasValueNow = ariaFloat(el, "aria-valuenow")
	state.ValueMin, state.HasValueMin = ariaFloat(el, "aria-valuemin")
	state.ValueMax, state.HasValueMax = ariaFloat(el, "aria-valuemax")
}

func readAriaText(el Element, state *AriaState) {
	state.ValueText = ariaText(el, "aria-valuetext")
	state.RoleDescription = ariaText(el, "aria-roledescription")
	state.Placeholder = ariaText(el, "aria-placeholder")
	state.KeyShortcuts = ariaText(el, "aria-keyshortcuts")
}

func readAriaRefs(el Element, state *AriaState) {
	if refs := resolveIDRefs(el, "aria-activedescendant"); len(refs) > 0 {
		state.ActiveDescendant = refs[0]
	}

	state.LabelledBy = resolveIDRefs(el, "aria-labelledby")
	state.DescribedBy = resolveIDRefs(el, "aria-describedby")
	state.Controls = resolveIDRefs(el, "aria-controls")
	state.ErrorMessage = resolveIDRefs(el, "aria-errormessage")
	state.Owns = resolveIDRefs(el, "aria-owns")
}

// applyImplicitAria fills unset states from control semantics and role.
func applyImplicitAria(el Element, state *AriaState) {
	if state.Checked == CheckedUnset {
		if checkable, ok := el.(Checkable); ok {
			state.Checked = CheckedFalse
			if checkable.Checked() {
				state.Checked = CheckedTrue
			}
		}
	}

	if disabled, ok := el.(DisabledState); ok && disabled.IsDisabled() {
		state.Disabled = true
	}

	if ariaToken(el, "aria-live") != "" {
		return
	}

	switch state.Role {
	case RoleAlert:
		state.Live = LiveAssertive
	case RoleStatus, RoleLog:
		state.Live = LivePolite
	}
}

var liveModes = map[string]LiveMode{
	"polite":    LivePolite,
	"assertive": LiveAssertive,
}

var orientations = map[string]AriaOrientation{
	"horizontal": AriaOrientationHorizontal,
	"vertical":   AriaOrientationVertical,
}

var popups = map[string]AriaHasPopup{
	"true":    AriaHasPopupMenu,
	"menu":    AriaHasPopupMenu,
	"listbox": AriaHasPopupListbox,
	"tree":    AriaHasPopupTree,
	"grid":    AriaHasPopupGrid,
	"dialog":  AriaHasPopupDialog,
}

var invalids = map[string]AriaInvalid{
	"true":     AriaInvalidTrue,
	"grammar":  AriaInvalidGrammar,
	"spelling": AriaInvalidSpelling,
}

var currents = map[string]AriaCurrent{
	"false":    AriaCurrentFalse,
	"true":     AriaCurrentTrue,
	"page":     AriaCurrentPage,
	"step":     AriaCurrentStep,
	"location": AriaCurrentLocation,
	"date":     AriaCurrentDate,
	"time":     AriaCurrentTime,
}

var sorts = map[string]AriaSort{
	"ascending":  AriaSortAscending,
	"descending": AriaSortDescending,
	"other":      AriaSortOther,
}

// token trims and lowercases an attribute token.
func token(v string) string { return strings.ToLower(strings.TrimSpace(v)) }

func ariaToken(el Element, name string) string {
	v, _ := el.Attribute(name)

	return token(v)
}

func ariaBool(el Element, name string) bool { return ariaToken(el, name) == "true" }

func ariaText(el Element, name string) string {
	v, _ := el.Attribute(name)

	return strings.TrimSpace(v)
}

func ariaInt(el Element, name string) int {
	n, err := strconv.Atoi(ariaToken(el, name))
	if err != nil {
		return 0
	}

	return n
}

func ariaFloat(el Element, name string) (float64, bool) {
	f, err := strconv.ParseFloat(ariaToken(el, name), 64)
	if err != nil {
		return 0, false
	}

	return f, true
}

// resolveIDRefs resolves a space-separated ID list against the owner
// document, skipping missing IDs and repeats while keeping order.
func resolveIDRefs(el Element, attr string) []Element {
	value, _ := el.Attribute(attr)
	ids := strings.Fields(value)
	if len(ids) == 0 {
		return nil
	}

	doc := el.OwnerDocument()
	if doc == nil {
		return nil
	}

	var refs []Element
	seen := make(map[Element]bool, len(ids))
	for _, id := range ids {
		ref := doc.GetElementByID(id)
		if ref == nil || seen[ref] {
			continue
		}
		seen[ref] = true
		refs = append(refs, ref)
	}

	return refs
}
