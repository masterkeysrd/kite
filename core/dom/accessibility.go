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
	if role, _ := el.Attribute("role"); strings.TrimSpace(role) != "" {
		return Role(strings.ToLower(strings.TrimSpace(role)))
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

// AccessibleName resolves aria-label, associated labels, then role-specific
// content on the element's document loop.
func AccessibleName(el Element) string {
	if name := LabelText(el); name != "" {
		return name
	}
	switch RoleOf(el) {
	case RoleOption:
		if option, ok := el.(Option); ok {
			return normalized(option.Label())
		}
		return normalized(el.TextContent())
	case RoleButton, RoleCheckbox, RoleRadio, RoleMenuItem, RoleTab, RoleCell,
		RoleColumnHeader, RoleRow:
		return normalized(el.TextContent())
	}
	return ""
}
