package web

import (
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/masterkeysrd/kite/core/a11y"
)

// Tags of the mirror elements.
const (
	tagDiv      = "div"
	tagButton   = "button"
	tagLink     = "a"
	tagInput    = "input"
	tagTextarea = "textarea"
)

// ARIA attribute values.
const (
	ariaTrue  = "true"
	ariaFalse = "false"
	ariaMixed = "mixed"
)

// Live-region politeness values.
const (
	livePolite    = "polite"
	liveAssertive = "assertive"
)

// mirrorIDPrefix starts the DOM id of every mirror element so ARIA
// relationships such as aria-labelledby can name them.
const mirrorIDPrefix = "kite-ax-"

// mirrorSpec is the DOM an accessibility node becomes in the hidden mirror.
type mirrorSpec struct {
	// Tag is the HTML element name.
	Tag string
	// Attrs holds every attribute, including role, id and tabindex.
	Attrs map[string]string
	// Text is the element's text content.
	Text string
	// Value is the current value of an input or textarea.
	Value string
	// Left, Top, Width and Height place the element over the canvas, in CSS
	// pixels.
	Left, Top, Width, Height float64
}

// equal reports whether s and other produce the same DOM.
func (s *mirrorSpec) equal(other *mirrorSpec) bool {
	return s.Tag == other.Tag &&
		s.Text == other.Text &&
		s.Value == other.Value &&
		s.Left == other.Left &&
		s.Top == other.Top &&
		s.Width == other.Width &&
		s.Height == other.Height &&
		maps.Equal(s.Attrs, other.Attrs)
}

// toggleRoles are the roles whose checked state is aria-checked.
var toggleRoles = map[string]bool{
	"checkbox":         true,
	"switch":           true,
	"radio":            true,
	"menuitemcheckbox": true,
	"menuitemradio":    true,
}

// selectableRoles are the roles that always report aria-selected.
var selectableRoles = map[string]bool{
	"tab":          true,
	"option":       true,
	"row":          true,
	"cell":         true,
	"gridcell":     true,
	"columnheader": true,
	"rowheader":    true,
	"treeitem":     true,
}

// textRoles are the roles whose name is also their visible text.
var textRoles = map[string]bool{
	"heading":      true,
	"cell":         true,
	"gridcell":     true,
	"columnheader": true,
	"rowheader":    true,
	"listitem":     true,
	"option":       true,
	"menuitem":     true,
	"tab":          true,
	"tooltip":      true,
	"status":       true,
	"alert":        true,
	"log":          true,
	"note":         true,
}

// mirrorPrefixOf returns the id prefix of the mirror of the window numbered
// window.
func mirrorPrefixOf(window uint64) string {
	return mirrorIDPrefix + strconv.FormatUint(window, 10) + "-"
}

// mirrorSpecOf translates node into the element that represents it. idPrefix
// names the mirror, so several windows never share an id.
func mirrorSpecOf(node *a11y.Node, idPrefix string) mirrorSpec {
	spec := mirrorSpec{
		Tag:    mirrorTag(node),
		Attrs:  map[string]string{"id": idPrefix + strconv.FormatUint(uint64(node.ID), 10)},
		Left:   float64(node.Bounds.Origin.X),
		Top:    float64(node.Bounds.Origin.Y),
		Width:  float64(node.Bounds.Size.Width),
		Height: float64(node.Bounds.Size.Height),
	}

	if role := mirrorRole(node); role != "" {
		spec.Attrs["role"] = role
	}

	addTextAttrs(spec.Attrs, node)
	addStateAttrs(spec.Attrs, node)
	addRangeAttrs(spec.Attrs, node)
	addPositionAttrs(spec.Attrs, node)
	addRelationAttrs(spec.Attrs, node, idPrefix)

	if node.States.Has(a11y.StateFocusable) && !node.States.Has(a11y.StateDisabled) {
		spec.Attrs["tabindex"] = "-1"
	}

	if spec.Tag == tagInput || spec.Tag == tagTextarea {
		spec.Value = node.Value
	} else if textRoles[node.Role] {
		spec.Text = node.Name
	}

	return spec
}

// mirrorTag returns the HTML element that carries node.
func mirrorTag(node *a11y.Node) string {
	switch node.Role {
	case "button":
		return tagButton
	case "link":
		return tagLink
	case "textbox":
		if node.States.Has(a11y.StateMultiline) {
			return tagTextarea
		}

		return tagInput
	case "searchbox":
		return tagInput
	default:
		return tagDiv
	}
}

// mirrorRole returns the explicit role attribute for node, or "" when the
// element needs none.
func mirrorRole(node *a11y.Node) string {
	if node.Role == "generic" {
		return ""
	}

	return node.Role
}

// addTextAttrs sets the attributes that name and describe node.
func addTextAttrs(attrs map[string]string, node *a11y.Node) {
	setNonEmpty(attrs, "aria-label", node.Name)
	setNonEmpty(attrs, "aria-description", node.Description)
	setNonEmpty(attrs, "aria-roledescription", node.RoleDescription)
	setNonEmpty(attrs, "aria-keyshortcuts", node.KeyShortcuts)
	setNonEmpty(attrs, "aria-live", node.Live)

	if mirrorTag(node) == tagInput || mirrorTag(node) == tagTextarea {
		setNonEmpty(attrs, "placeholder", node.Placeholder)

		return
	}

	setNonEmpty(attrs, "aria-placeholder", node.Placeholder)
}

// addStateAttrs sets the attributes that follow node's state flags.
func addStateAttrs(attrs map[string]string, node *a11y.Node) {
	states := node.States

	if toggleRoles[node.Role] {
		attrs["aria-checked"] = checkedValue(states)
	}

	if states.Has(a11y.StatePressed) {
		attrs["aria-pressed"] = ariaTrue
	}

	switch {
	case states.Has(a11y.StateExpanded):
		attrs["aria-expanded"] = ariaTrue
	case states.Has(a11y.StateCollapsed):
		attrs["aria-expanded"] = ariaFalse
	}

	if selectableRoles[node.Role] || states.Has(a11y.StateSelected) {
		attrs["aria-selected"] = boolValue(states.Has(a11y.StateSelected))
	}

	flags := []struct {
		state a11y.StateMask
		name  string
	}{
		{a11y.StateDisabled, "aria-disabled"},
		{a11y.StateReadOnly, "aria-readonly"},
		{a11y.StateRequired, "aria-required"},
		{a11y.StateInvalid, "aria-invalid"},
		{a11y.StateBusy, "aria-busy"},
		{a11y.StateModal, "aria-modal"},
		{a11y.StateMultiline, "aria-multiline"},
		{a11y.StateMultiselectable, "aria-multiselectable"},
	}

	for _, flag := range flags {
		if states.Has(flag.state) {
			attrs[flag.name] = ariaTrue
		}
	}
}

// checkedValue returns the aria-checked value for states.
func checkedValue(states a11y.StateMask) string {
	switch {
	case states.Has(a11y.StateMixed):
		return ariaMixed
	case states.Has(a11y.StateChecked):
		return ariaTrue
	default:
		return ariaFalse
	}
}

// addRangeAttrs sets the numeric value attributes of node.
func addRangeAttrs(attrs map[string]string, node *a11y.Node) {
	if node.HasValueNow {
		attrs["aria-valuenow"] = formatNumber(node.ValueNow)
	}

	if node.HasValueMin {
		attrs["aria-valuemin"] = formatNumber(node.ValueMin)
	}

	if node.HasValueMax {
		attrs["aria-valuemax"] = formatNumber(node.ValueMax)
	}

	setNonEmpty(attrs, "aria-valuetext", node.ValueText)
}

// addPositionAttrs sets the heading level and the set and grid positions.
func addPositionAttrs(attrs map[string]string, node *a11y.Node) {
	positions := []struct {
		value int
		name  string
	}{
		{node.Level, "aria-level"},
		{node.PosInSet, "aria-posinset"},
		{node.SetSize, "aria-setsize"},
		{node.RowCount, "aria-rowcount"},
		{node.ColCount, "aria-colcount"},
		{node.RowIndex, "aria-rowindex"},
		{node.ColIndex, "aria-colindex"},
	}

	for _, position := range positions {
		if position.value > 0 {
			attrs[position.name] = strconv.Itoa(position.value)
		}
	}
}

// addRelationAttrs sets the attributes that point at other mirror elements.
func addRelationAttrs(attrs map[string]string, node *a11y.Node, idPrefix string) {
	if node.ActiveDescendant != 0 {
		attrs["aria-activedescendant"] = joinIDs([]a11y.NodeID{node.ActiveDescendant}, idPrefix)
	}

	setNonEmpty(attrs, "aria-labelledby", joinIDs(node.LabelledBy, idPrefix))
	setNonEmpty(attrs, "aria-describedby", joinIDs(node.DescribedBy, idPrefix))
	setNonEmpty(attrs, "aria-controls", joinIDs(node.Controls, idPrefix))
}

// joinIDs returns the space-separated mirror ids of ids.
func joinIDs(ids []a11y.NodeID, idPrefix string) string {
	parts := make([]string, len(ids))
	for i, id := range ids {
		parts[i] = idPrefix + strconv.FormatUint(uint64(id), 10)
	}

	return strings.Join(parts, " ")
}

// setNonEmpty stores value under name unless it is empty.
func setNonEmpty(attrs map[string]string, name, value string) {
	if value != "" {
		attrs[name] = value
	}
}

// boolValue returns "true" or "false".
func boolValue(set bool) string {
	if set {
		return ariaTrue
	}

	return ariaFalse
}

// formatNumber prints number without trailing zeros.
func formatNumber(number float64) string {
	return strconv.FormatFloat(number, 'f', -1, 64)
}

// attrChanges lists what turns the attributes before into after: the
// attributes to set and the names to remove, sorted.
func attrChanges(before, after map[string]string) (set map[string]string, remove []string) {
	set = map[string]string{}

	for name, value := range after {
		if old, ok := before[name]; !ok || old != value {
			set[name] = value
		}
	}

	for name := range before {
		if _, ok := after[name]; !ok {
			remove = append(remove, name)
		}
	}

	slices.Sort(remove)

	return set, remove
}

// liveRegionFor returns the politeness of the live region that speaks msg.
func liveRegionFor(msg a11y.Announcement) string {
	if msg.HighPriority {
		return liveAssertive
	}

	return livePolite
}

// liveText returns the text to put in a live region that currently holds
// previous. Setting identical text again would not be spoken, so a repeat
// gains a trailing no-break space.
func liveText(previous, text string) string {
	const repeatMarker = "\u00a0"

	if text == "" || previous != text {
		return text
	}

	return text + repeatMarker
}
