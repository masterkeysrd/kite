package vdom

import (
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/gfx/element"
)

func NewSelect(doc dom.Document, p *SelectProps) dom.Node {
	s := element.NewSelect(doc)
	s.SetValue(p.Value)
	return s
}

func ApplySelect(n dom.Node, old, p *SelectProps) {
	el := n.(*element.SelectElement)
	applyAs(el, p.elementProps(), "combobox")
	if old != nil && old.Value != p.Value {
		el.SetValue(p.Value)
	}
	if old == nil || old.Placeholder != p.Placeholder {
		el.SetPlaceholder(p.Placeholder)
	}
	el.WithName(p.Name).OnChange(p.OnChange)
}

func NewOption(doc dom.Document, p *OptionProps) dom.Node {
	return element.NewOption(doc, p.Value, p.Label)
}

func ApplyOption(n dom.Node, _, p *OptionProps) {
	el := n.(*element.OptionElement)
	applyAs(el, p.elementProps(), "option")
	el.SetValue(p.Value)
	el.SetLabel(p.Label)
}
