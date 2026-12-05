package vdom

import (
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/gfx/element"
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/kitex"
)

type SelectProps struct {
	Key, ID, Class, Role, AccessibleLabel string
	Style                                 style.Style
	Hidden, Disabled                      bool
	Ref                                   kitex.RefSetter
	OnClick                               func(*event.MouseEvent)
	OnKeyDown                             func(*event.KeyEvent)
	OnMouseDown                           func(*event.MouseEvent)
	OnMouseUp                             func(*event.MouseEvent)
	OnWheel                               func(*event.WheelEvent)
	OnFocus                               func(*event.FocusEvent)
	OnBlur                                func(*event.FocusEvent)
	OnInput                               func(*event.InputEvent)
	OnScroll                              func(*event.ScrollEvent)
	Value, Placeholder, Name              string
	OnChange                              func(string)
}

func NewSelect(doc dom.Document, p *SelectProps) dom.Node {
	s := element.NewSelect(doc)
	s.SetValue(p.Value)
	return s
}

func ApplySelect(n dom.Node, old, p *SelectProps) {
	el := n.(*element.SelectElement)
	applyAs(el, ElementProps{
		Key: p.Key, ID: p.ID, Class: p.Class, Role: p.Role, AccessibleLabel: p.AccessibleLabel,
		Style: p.Style, Hidden: p.Hidden, Disabled: p.Disabled, Ref: p.Ref,
		OnClick: p.OnClick, OnKeyDown: p.OnKeyDown, OnMouseDown: p.OnMouseDown, OnMouseUp: p.OnMouseUp,
		OnWheel: p.OnWheel, OnFocus: p.OnFocus, OnBlur: p.OnBlur, OnInput: p.OnInput, OnScroll: p.OnScroll,
	}, "combobox")
	if old != nil && old.Value != p.Value {
		el.SetValue(p.Value)
	}
	if old == nil || old.Placeholder != p.Placeholder {
		el.SetPlaceholder(p.Placeholder)
	}
	el.WithName(p.Name).OnChange(p.OnChange)
}

type OptionProps struct {
	Key, ID, Class, Role, AccessibleLabel string
	Style                                 style.Style
	Hidden, Disabled                      bool
	Ref                                   kitex.RefSetter
	OnClick                               func(*event.MouseEvent)
	OnKeyDown                             func(*event.KeyEvent)
	OnMouseDown                           func(*event.MouseEvent)
	OnMouseUp                             func(*event.MouseEvent)
	OnWheel                               func(*event.WheelEvent)
	OnFocus                               func(*event.FocusEvent)
	OnBlur                                func(*event.FocusEvent)
	OnInput                               func(*event.InputEvent)
	OnScroll                              func(*event.ScrollEvent)
	Value, Label                          string
}

func NewOption(doc dom.Document, p *OptionProps) dom.Node {
	return element.NewOption(doc, p.Value, p.Label)
}

func ApplyOption(n dom.Node, _, p *OptionProps) {
	el := n.(*element.OptionElement)
	applyAs(el, ElementProps{
		Key: p.Key, ID: p.ID, Class: p.Class, Role: p.Role, AccessibleLabel: p.AccessibleLabel,
		Style: p.Style, Hidden: p.Hidden, Disabled: p.Disabled, Ref: p.Ref,
		OnClick: p.OnClick, OnKeyDown: p.OnKeyDown, OnMouseDown: p.OnMouseDown, OnMouseUp: p.OnMouseUp,
		OnWheel: p.OnWheel, OnFocus: p.OnFocus, OnBlur: p.OnBlur, OnInput: p.OnInput, OnScroll: p.OnScroll,
	}, "option")
	el.SetValue(p.Value)
	el.SetLabel(p.Label)
}
