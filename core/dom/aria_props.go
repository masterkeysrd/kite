package dom

import "strconv"

// AriaRange declares aria-valuenow, aria-valuemin and aria-valuemax
// together. The zero value declares none.
type AriaRange struct {
	// Set writes all three attributes from Now, Min and Max.
	Set bool
	// Now is the current value.
	Now float64
	// Min is the lowest allowed value.
	Min float64
	// Max is the highest allowed value.
	Max float64
}

// AriaProps declares ARIA attributes for a declarative element. The zero
// value declares nothing, and the struct is comparable.
type AriaProps struct {
	// LabelledBy lists IDs of elements that name this one.
	LabelledBy string
	// DescribedBy lists IDs of elements that describe this one.
	DescribedBy string
	// Controls lists IDs of elements this one controls.
	Controls string
	// ActiveDescendant is the ID of the focused descendant in a composite.
	ActiveDescendant string
	// ValueText is the human-readable text of the current value.
	ValueText string
	// Checked is the aria-checked state.
	Checked CheckedState
	// Pressed is the aria-pressed state.
	Pressed PressedState
	// Expanded is the aria-expanded state.
	Expanded ExpandedState
	// Selected is the aria-selected state.
	Selected SelectedState
	// Live is the aria-live politeness.
	Live LiveMode
	// Value declares the numeric range.
	Value AriaRange
	// Hidden sets aria-hidden, removing the subtree from assistive technology.
	Hidden bool
	// Modal sets aria-modal.
	Modal bool
	// Busy sets aria-busy.
	Busy bool
	// Disabled sets aria-disabled on elements that are not controls.
	Disabled bool
}

const (
	ariaLabelledBy = iota
	ariaDescribedBy
	ariaControls
	ariaActiveDescendant
	ariaValueText
	ariaChecked
	ariaPressed
	ariaExpanded
	ariaSelected
	ariaLive
	ariaValueNow
	ariaValueMin
	ariaValueMax
	ariaHidden
	ariaModal
	ariaBusy
	ariaDisabled
	ariaAttrCount
)

var ariaAttrNames = [ariaAttrCount]string{
	ariaLabelledBy:       "aria-labelledby",
	ariaDescribedBy:      "aria-describedby",
	ariaControls:         "aria-controls",
	ariaActiveDescendant: "aria-activedescendant",
	ariaValueText:        "aria-valuetext",
	ariaChecked:          "aria-checked",
	ariaPressed:          "aria-pressed",
	ariaExpanded:         "aria-expanded",
	ariaSelected:         "aria-selected",
	ariaLive:             "aria-live",
	ariaValueNow:         "aria-valuenow",
	ariaValueMin:         "aria-valuemin",
	ariaValueMax:         "aria-valuemax",
	ariaHidden:           "aria-hidden",
	ariaModal:            "aria-modal",
	ariaBusy:             "aria-busy",
	ariaDisabled:         "aria-disabled",
}

var (
	checkedTokens  = [...]string{"", "false", "true", "mixed"}
	pressedTokens  = [...]string{"", "false", "true", "mixed"}
	expandedTokens = [...]string{"", "false", "true"}
	selectedTokens = [...]string{"", "false", "true"}
	liveTokens     = [...]string{"", "polite", "assertive"}
)

// WriteAria writes the declared attributes to el and removes the ones left
// undeclared, so a prop that is dropped stops applying.
func WriteAria(el Element, p AriaProps) {
	values := p.attributeValues()
	for i, name := range ariaAttrNames {
		if values[i] == "" {
			if el.HasAttribute(name) {
				el.RemoveAttribute(name)
			}

			continue
		}

		if current, ok := el.Attribute(name); !ok || current != values[i] {
			el.SetAttribute(name, values[i])
		}
	}
}

// attributeValues renders each declared attribute, or "" when undeclared.
func (p AriaProps) attributeValues() [ariaAttrCount]string {
	var values [ariaAttrCount]string
	values[ariaLabelledBy] = p.LabelledBy
	values[ariaDescribedBy] = p.DescribedBy
	values[ariaControls] = p.Controls
	values[ariaActiveDescendant] = p.ActiveDescendant
	values[ariaValueText] = p.ValueText
	values[ariaChecked] = tokenAt(checkedTokens[:], uint8(p.Checked))
	values[ariaPressed] = tokenAt(pressedTokens[:], uint8(p.Pressed))
	values[ariaExpanded] = tokenAt(expandedTokens[:], uint8(p.Expanded))
	values[ariaSelected] = tokenAt(selectedTokens[:], uint8(p.Selected))
	values[ariaLive] = tokenAt(liveTokens[:], uint8(p.Live))

	if p.Value.Set {
		values[ariaValueNow] = formatAriaNumber(p.Value.Now)
		values[ariaValueMin] = formatAriaNumber(p.Value.Min)
		values[ariaValueMax] = formatAriaNumber(p.Value.Max)
	}

	if p.Hidden {
		values[ariaHidden] = "true"
	}

	if p.Modal {
		values[ariaModal] = "true"
	}

	if p.Busy {
		values[ariaBusy] = "true"
	}

	if p.Disabled {
		values[ariaDisabled] = "true"
	}

	return values
}

func tokenAt(tokens []string, index uint8) string {
	if int(index) >= len(tokens) {
		return ""
	}

	return tokens[index]
}

func formatAriaNumber(v float64) string { return strconv.FormatFloat(v, 'g', -1, 64) }
