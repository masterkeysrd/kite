package dom

import "strings"

// Role describes an element's semantics. The zero value means no role.
// Role values may be used on any loop.
type Role string

const (
	// RoleButton activates a command.
	RoleButton Role = "button"
	// RoleCheckbox toggles a choice.
	RoleCheckbox Role = "checkbox"
	// RoleRadio selects one choice in a group.
	RoleRadio Role = "radio"
	// RoleRadioGroup groups exclusive choices.
	RoleRadioGroup Role = "radiogroup"
	// RoleTextbox accepts text input.
	RoleTextbox Role = "textbox"
	// RoleCombobox opens a list of choices.
	RoleCombobox Role = "combobox"
	// RoleListbox contains selectable options.
	RoleListbox Role = "listbox"
	// RoleOption represents one selectable option.
	RoleOption Role = "option"
	// RoleMenu groups commands.
	RoleMenu Role = "menu"
	// RoleMenuItem identifies a menu command or submenu.
	RoleMenuItem Role = "menuitem"
	// RoleMenuBar identifies a menu bar.
	RoleMenuBar Role = "menubar"
	// RoleTab selects a tab panel.
	RoleTab Role = "tab"
	// RoleTabList groups tabs.
	RoleTabList Role = "tablist"
	// RoleTabPanel contains a tab's content.
	RoleTabPanel Role = "tabpanel"
	// RoleDialog identifies a dialog.
	RoleDialog Role = "dialog"
	// RoleLog identifies a sequence of updates.
	RoleLog Role = "log"
	// RoleList identifies an ordered or unordered list.
	RoleList Role = "list"
	// RoleListItem identifies one entry in a list.
	RoleListItem Role = "listitem"
	// RoleTable identifies a table.
	RoleTable Role = "table"
	// RoleRowGroup identifies a table section.
	RoleRowGroup Role = "rowgroup"
	// RoleRow identifies a table row.
	RoleRow Role = "row"
	// RoleCell identifies a data cell.
	RoleCell Role = "cell"
	// RoleColumnHeader identifies a column heading.
	RoleColumnHeader Role = "columnheader"
	// RoleProgressBar identifies a progress indicator.
	RoleProgressBar Role = "progressbar"
	// RoleRegion identifies a named section.
	RoleRegion Role = "region"
	// RoleForm groups form controls.
	RoleForm Role = "form"
	// RoleImage identifies an image or bitmap.
	RoleImage Role = "img"
	// RoleGeneric identifies a non-semantic container.
	RoleGeneric Role = "generic"
	// RolePresentation suppresses implicit semantics.
	RolePresentation Role = "presentation"
	// RoleBanner identifies site-oriented header content.
	RoleBanner Role = "banner"
	// RoleComplementary identifies supporting content.
	RoleComplementary Role = "complementary"
	// RoleContentInfo identifies footer information.
	RoleContentInfo Role = "contentinfo"
	// RoleMain identifies the primary content.
	RoleMain Role = "main"
	// RoleNavigation identifies a navigation landmark.
	RoleNavigation Role = "navigation"
	// RoleSearch identifies a search landmark.
	RoleSearch Role = "search"
	// RoleAlert identifies an urgent, assertive message.
	RoleAlert Role = "alert"
	// RoleAlertDialog identifies a dialog demanding a response.
	RoleAlertDialog Role = "alertdialog"
	// RoleLink identifies a navigation reference.
	RoleLink Role = "link"
	// RoleHeading identifies a section heading.
	RoleHeading Role = "heading"
	// RoleSlider selects a value in a range.
	RoleSlider Role = "slider"
	// RoleSpinButton selects a value by stepping.
	RoleSpinButton Role = "spinbutton"
	// RoleSwitch toggles between on and off.
	RoleSwitch Role = "switch"
	// RoleTree identifies a hierarchical list.
	RoleTree Role = "tree"
	// RoleTreeItem identifies one entry in a tree.
	RoleTreeItem Role = "treeitem"
	// RoleGrid identifies an interactive tabular widget.
	RoleGrid Role = "grid"
	// RoleGridCell identifies a cell in a grid.
	RoleGridCell Role = "gridcell"
	// RoleMenuItemCheckbox identifies a checkable menu command.
	RoleMenuItemCheckbox Role = "menuitemcheckbox"
	// RoleMenuItemRadio identifies an exclusive menu command.
	RoleMenuItemRadio Role = "menuitemradio"
	// RoleSeparator divides content or menu groups.
	RoleSeparator Role = "separator"
	// RoleStatus identifies an advisory, polite message.
	RoleStatus Role = "status"
	// RoleTimer identifies a numeric counter.
	RoleTimer Role = "timer"
	// RoleToolbar groups commands.
	RoleToolbar Role = "toolbar"
	// RoleTooltip identifies contextual popup text.
	RoleTooltip Role = "tooltip"
	// RoleMeter identifies a scalar measurement.
	RoleMeter Role = "meter"
	// RoleScrollBar controls scrolling of a viewport.
	RoleScrollBar Role = "scrollbar"
	// RoleSearchBox accepts search text.
	RoleSearchBox Role = "searchbox"
	// RoleNone suppresses implicit semantics.
	RoleNone Role = "none"
	// RoleGroup groups related content.
	RoleGroup Role = "group"
	// RoleArticle identifies a self-contained composition.
	RoleArticle Role = "article"
	// RoleFeed identifies a scrollable stream of articles.
	RoleFeed Role = "feed"
	// RoleFigure identifies content with an optional caption.
	RoleFigure Role = "figure"
	// RoleMath identifies a mathematical expression.
	RoleMath Role = "math"
	// RoleNote identifies parenthetical content.
	RoleNote Role = "note"
	// RoleDocument identifies static document content.
	RoleDocument Role = "document"
	// RoleApplication identifies an application-managed region.
	RoleApplication Role = "application"
	// RoleRowHeader identifies a row heading.
	RoleRowHeader Role = "rowheader"
)

// Label associates a caption with a control on the document loop.
type Label interface {
	Element
	// LabeledControl returns the associated control or nil on the document loop.
	LabeledControl() Element
}

// Option exposes a choice's caption on the document loop, not its private nodes.
type Option interface {
	Element
	// Label returns the displayed option text on the document loop.
	Label() string
}

// RoleOf reads the explicit or implicit role on the element's document loop.
func RoleOf(el Element) Role {
	if el == nil {
		return ""
	}
	if el.HasAttributes() {
		if role, _ := el.Attribute("role"); strings.TrimSpace(role) != "" {
			return Role(strings.ToLower(strings.TrimSpace(role)))
		}
	}

	return implicitRoles[el.TagName()]
}

var implicitRoles = map[string]Role{
	"body":       RoleGeneric,
	"box":        RoleGeneric,
	"span":       RoleGeneric,
	"text":       RoleGeneric,
	"overlay":    RoleGeneric,
	"br":         RolePresentation,
	"label":      RoleGeneric,
	"form":       RoleForm,
	"button":     RoleButton,
	"checkbox":   RoleCheckbox,
	"radio":      RoleRadio,
	"radiogroup": RoleRadioGroup,
	"input":      RoleTextbox,
	"text-input": RoleTextbox,
	"textarea":   RoleTextbox,
	"select":     RoleCombobox,
	"option":     RoleOption,
	"dialog":     RoleDialog,
	"progress":   RoleProgressBar,
	"image":      RoleImage,
	"canvas":     RoleImage,
	"ul":         RoleList,
	"ol":         RoleList,
	"li":         RoleListItem,
	"table":      RoleTable,
	"thead":      RoleRowGroup,
	"tbody":      RoleRowGroup,
	"tfoot":      RoleRowGroup,
	"tr":         RoleRow,
	"td":         RoleCell,
	"th":         RoleColumnHeader,
}

func normalized(s string) string { return strings.Join(strings.Fields(s), " ") }

// LabelText reads the explicit label or associated captions on the document loop.
func LabelText(el Element) string {
	if el == nil {
		return ""
	}

	if v, _ := el.Attribute("aria-label"); normalized(v) != "" {
		return normalized(v)
	}

	var root Node = el
	for root.Parent() != nil {
		root = root.Parent()
	}

	var names []string
	var visit func(Node)
	visit = func(n Node) {
		if label, ok := n.(Label); ok && label.LabeledControl() == el {
			var caption strings.Builder
			captionText(&caption, label, el)
			names = append(names, caption.String())
		}

		for child := range n.ChildNodes() {
			visit(child)
		}
	}
	visit(root)

	return normalized(strings.Join(names, " "))
}

func captionText(out *strings.Builder, n Node, control Element) {
	if n == control {
		return
	}

	if n.Kind() == KindText {
		out.WriteString(n.TextContent())
	}

	for child := range n.ChildNodes() {
		captionText(out, child, control)
	}
}

// AccessibleName computes the AccName 1.2 name on the element's document
// loop: aria-labelledby, aria-label, associated labels, then role content.
func AccessibleName(el Element) string {
	if el == nil {
		return ""
	}

	return nameOf(el, map[Element]bool{}, false)
}

// AccessibleDescription resolves aria-describedby, then aria-description,
// on the element's document loop.
func AccessibleDescription(el Element) string {
	if el == nil || !el.HasAttributes() {
		return ""
	}

	if el.HasAttribute("aria-describedby") {
		visited := map[Element]bool{el: true}
		if text := referencedText(el, "aria-describedby", visited); text != "" {
			return text
		}
	}

	description, _ := el.Attribute("aria-description")

	return normalized(description)
}

// IsInert reports whether el or an ancestor has the inert attribute. It does
// not include inertness a modal dialog imposes on the rest of the document.
func IsInert(el Element) bool {
	for cur := el; cur != nil; cur = cur.ParentElement() {
		if cur.Inert() {
			return true
		}
	}

	return false
}

// IsAriaHidden reports whether el or an ancestor has aria-hidden="true".
func IsAriaHidden(el Element) bool {
	for cur := el; cur != nil; cur = cur.ParentElement() {
		if v, _ := cur.Attribute("aria-hidden"); token(v) == "true" {
			return true
		}
	}

	return false
}

// nameOf computes one element's name. referenced is true while visiting an
// aria-labelledby target, where nested aria-labelledby is ignored.
func nameOf(el Element, visited map[Element]bool, referenced bool) string {
	if !referenced {
		if text := referencedText(el, "aria-labelledby", visited); text != "" {
			return text
		}
	}

	if name := LabelText(el); name != "" {
		return name
	}

	if name := roleContent(el); name != "" {
		return name
	}

	if referenced {
		return normalized(el.TextContent())
	}

	return ""
}

// referencedText joins the names of the elements listed in an ID-reference
// attribute. visited prevents the same element contributing twice.
func referencedText(el Element, attr string, visited map[Element]bool) string {
	var parts []string
	for _, ref := range resolveIDRefs(el, attr) {
		if visited[ref] {
			continue
		}
		visited[ref] = true

		if name := nameOf(ref, visited, true); name != "" {
			parts = append(parts, name)
		}
	}

	return normalized(strings.Join(parts, " "))
}

// roleContent returns the name a role takes from its own content.
func roleContent(el Element) string {
	switch RoleOf(el) {
	case RoleOption:
		if option, ok := el.(Option); ok {
			return normalized(option.Label())
		}

		return normalized(el.TextContent())
	case RoleButton, RoleCheckbox, RoleRadio, RoleMenuItem, RoleMenuItemCheckbox,
		RoleMenuItemRadio, RoleTab, RoleLink, RoleHeading, RoleSwitch, RoleTreeItem,
		RoleCell, RoleGridCell, RoleColumnHeader, RoleRowHeader, RoleRow, RoleTooltip:
		return normalized(el.TextContent())
	}

	return ""
}
