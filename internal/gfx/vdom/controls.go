package vdom

import (
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/gfx/element"
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/kitex"
)

// applyAs applies p, keeping the element's own role when p sets none.
func applyAs(el element.Element, p ElementProps, role string) {
	if p.Role == "" {
		p.Role = role
	}
	apply(el, p)
}

// Elements whose props are exactly [ElementProps].
type (
	SpanProps       ElementProps
	BrProps         ElementProps
	ULProps         ElementProps
	OLProps         ElementProps
	LIProps         ElementProps
	TableProps      ElementProps
	TableGroupProps ElementProps
	TableRowProps   ElementProps
)

func NewSpan(doc dom.Document, _ *SpanProps) dom.Node { return element.NewSpan(doc) }

func ApplySpan(n dom.Node, _, p *SpanProps) {
	apply(n.(*element.SpanElement), ElementProps(*p))
}

func NewBr(doc dom.Document, _ *BrProps) dom.Node { return element.NewBr(doc) }

func ApplyBr(n dom.Node, _, p *BrProps) {
	apply(n.(*element.BrElement), ElementProps(*p))
}

func NewUL(doc dom.Document, _ *ULProps) dom.Node { return element.NewUnorderedList(doc) }

func ApplyUL(n dom.Node, _, p *ULProps) {
	apply(n.(*element.UnorderedListElement), ElementProps(*p))
}

func NewOL(doc dom.Document, _ *OLProps) dom.Node { return element.NewOrderedList(doc) }

func ApplyOL(n dom.Node, _, p *OLProps) {
	apply(n.(*element.OrderedListElement), ElementProps(*p))
}

func NewLI(doc dom.Document, _ *LIProps) dom.Node { return element.NewListItem(doc) }

func ApplyLI(n dom.Node, _, p *LIProps) {
	apply(n.(*element.ListItemElement), ElementProps(*p))
}

func NewTable(doc dom.Document, _ *TableProps) dom.Node { return element.NewTable(doc) }

func ApplyTable(n dom.Node, _, p *TableProps) {
	apply(n.(*element.TableElement), ElementProps(*p))
}

func NewTHead(doc dom.Document, _ *TableGroupProps) dom.Node { return element.NewTableHeader(doc) }
func NewTBody(doc dom.Document, _ *TableGroupProps) dom.Node { return element.NewTableBody(doc) }
func NewTFoot(doc dom.Document, _ *TableGroupProps) dom.Node { return element.NewTableFooter(doc) }

func ApplyTableGroup(n dom.Node, _, p *TableGroupProps) {
	apply(n.(*element.TableSectionElement), ElementProps(*p))
}

func NewTR(doc dom.Document, _ *TableRowProps) dom.Node { return element.NewTableRow(doc) }

func ApplyTR(n dom.Node, _, p *TableRowProps) {
	apply(n.(*element.TableRowElement), ElementProps(*p))
}

type TableCellProps struct {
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
	ColSpan, RowSpan                      int
}

func NewTD(doc dom.Document, _ *TableCellProps) dom.Node { return element.NewTableCell(doc) }
func NewTH(doc dom.Document, _ *TableCellProps) dom.Node { return element.NewTableHeaderCell(doc) }

func ApplyTableCell(n dom.Node, _, p *TableCellProps) {
	el := n.(*element.TableCellElement)
	apply(el, ElementProps{
		Key: p.Key, ID: p.ID, Class: p.Class, Role: p.Role, AccessibleLabel: p.AccessibleLabel,
		Style: p.Style, Hidden: p.Hidden, Disabled: p.Disabled, Ref: p.Ref,
		OnClick: p.OnClick, OnKeyDown: p.OnKeyDown, OnMouseDown: p.OnMouseDown, OnMouseUp: p.OnMouseUp,
		OnWheel: p.OnWheel, OnFocus: p.OnFocus, OnBlur: p.OnBlur, OnInput: p.OnInput, OnScroll: p.OnScroll,
	})
	if el.ColSpan() != max(1, p.ColSpan) {
		el.SetColSpan(p.ColSpan)
	}
	if el.RowSpan() != max(1, p.RowSpan) {
		el.SetRowSpan(p.RowSpan)
	}
}

type LabelProps struct {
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
	For                                   string
}

func NewLabel(doc dom.Document, _ *LabelProps) dom.Node { return element.NewLabel(doc) }

func ApplyLabel(n dom.Node, _, p *LabelProps) {
	el := n.(*element.LabelElement)
	apply(el, ElementProps{
		Key: p.Key, ID: p.ID, Class: p.Class, Role: p.Role, AccessibleLabel: p.AccessibleLabel,
		Style: p.Style, Hidden: p.Hidden, Disabled: p.Disabled, Ref: p.Ref,
		OnClick: p.OnClick, OnKeyDown: p.OnKeyDown, OnMouseDown: p.OnMouseDown, OnMouseUp: p.OnMouseUp,
		OnWheel: p.OnWheel, OnFocus: p.OnFocus, OnBlur: p.OnBlur, OnInput: p.OnInput, OnScroll: p.OnScroll,
	})
	el.SetFor(p.For)
}

type CheckboxProps struct {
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
	Checked                               bool
	Name                                  string
	OnChange                              func(bool)
}

func NewCheckbox(doc dom.Document, p *CheckboxProps) dom.Node {
	return element.NewCheckbox(doc, p.Checked)
}

func ApplyCheckbox(n dom.Node, old, p *CheckboxProps) {
	el := n.(*element.CheckboxElement)
	applyAs(el, ElementProps{
		Key: p.Key, ID: p.ID, Class: p.Class, Role: p.Role, AccessibleLabel: p.AccessibleLabel,
		Style: p.Style, Hidden: p.Hidden, Disabled: p.Disabled, Ref: p.Ref,
		OnClick: p.OnClick, OnKeyDown: p.OnKeyDown, OnMouseDown: p.OnMouseDown, OnMouseUp: p.OnMouseUp,
		OnWheel: p.OnWheel, OnFocus: p.OnFocus, OnBlur: p.OnBlur, OnInput: p.OnInput, OnScroll: p.OnScroll,
	}, "checkbox")
	if old != nil && old.Checked != p.Checked {
		el.SetChecked(p.Checked)
	}
	el.WithName(p.Name).OnChange(p.OnChange)
}

type RadioGroupProps struct {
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
	Value, Name                           string
	OnChange                              func(string)
}

func NewRadioGroup(doc dom.Document, p *RadioGroupProps) dom.Node {
	g := element.NewRadioGroup(doc)
	g.SetValue(p.Value)
	return g
}

func ApplyRadioGroup(n dom.Node, old, p *RadioGroupProps) {
	el := n.(*element.RadioGroupElement)
	applyAs(el, ElementProps{
		Key: p.Key, ID: p.ID, Class: p.Class, Role: p.Role, AccessibleLabel: p.AccessibleLabel,
		Style: p.Style, Hidden: p.Hidden, Disabled: p.Disabled, Ref: p.Ref,
		OnClick: p.OnClick, OnKeyDown: p.OnKeyDown, OnMouseDown: p.OnMouseDown, OnMouseUp: p.OnMouseUp,
		OnWheel: p.OnWheel, OnFocus: p.OnFocus, OnBlur: p.OnBlur, OnInput: p.OnInput, OnScroll: p.OnScroll,
	}, "radiogroup")
	if old != nil && old.Value != p.Value {
		el.SetValue(p.Value)
	}
	el.WithName(p.Name).OnChange(p.OnChange)
}

type RadioProps struct {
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
	Value, Name                           string
}

func NewRadio(doc dom.Document, p *RadioProps) dom.Node {
	return element.NewRadio(doc, p.Value)
}

func ApplyRadio(n dom.Node, old, p *RadioProps) {
	el := n.(*element.RadioElement)
	applyAs(el, ElementProps{
		Key: p.Key, ID: p.ID, Class: p.Class, Role: p.Role, AccessibleLabel: p.AccessibleLabel,
		Style: p.Style, Hidden: p.Hidden, Disabled: p.Disabled, Ref: p.Ref,
		OnClick: p.OnClick, OnKeyDown: p.OnKeyDown, OnMouseDown: p.OnMouseDown, OnMouseUp: p.OnMouseUp,
		OnWheel: p.OnWheel, OnFocus: p.OnFocus, OnBlur: p.OnBlur, OnInput: p.OnInput, OnScroll: p.OnScroll,
	}, "radio")
	if old != nil && old.Value != p.Value {
		el.SetValue(p.Value)
	}
	el.WithName(p.Name)
}

type ProgressProps struct {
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
	Value, Max                            float32
	Indeterminate                         bool
	FillStyle                             style.Style
}

func NewProgress(doc dom.Document, p *ProgressProps) dom.Node {
	return element.NewProgress(doc, p.Value)
}

func ApplyProgress(n dom.Node, old, p *ProgressProps) {
	el := n.(*element.ProgressElement)
	applyAs(el, ElementProps{
		Key: p.Key, ID: p.ID, Class: p.Class, Role: p.Role, AccessibleLabel: p.AccessibleLabel,
		Style: p.Style, Hidden: p.Hidden, Disabled: p.Disabled, Ref: p.Ref,
		OnClick: p.OnClick, OnKeyDown: p.OnKeyDown, OnMouseDown: p.OnMouseDown, OnMouseUp: p.OnMouseUp,
		OnWheel: p.OnWheel, OnFocus: p.OnFocus, OnBlur: p.OnBlur, OnInput: p.OnInput, OnScroll: p.OnScroll,
	}, "progressbar")
	el.FillStyle(p.FillStyle)
	maxValue := p.Max
	if maxValue <= 0 {
		maxValue = 1
	}
	if el.Max() != maxValue {
		el.SetMax(maxValue)
	}
	switch {
	case p.Indeterminate:
		if !el.Indeterminate() {
			el.SetIndeterminate(true)
		}
	case el.Indeterminate() || el.Value() != p.Value:
		el.SetValue(p.Value)
	}
}

type DialogProps struct {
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
	ZIndex                                int
	OnCancel                              func()
}

func NewDialog(doc dom.Document, _ *DialogProps) dom.Node { return element.NewDialog(doc) }

func ApplyDialog(n dom.Node, _, p *DialogProps) {
	el := n.(*element.DialogElement)
	applyAs(el, ElementProps{
		Key: p.Key, ID: p.ID, Class: p.Class, Role: p.Role, AccessibleLabel: p.AccessibleLabel,
		Style: p.Style, Hidden: p.Hidden, Disabled: p.Disabled, Ref: p.Ref,
		OnClick: p.OnClick, OnKeyDown: p.OnKeyDown, OnMouseDown: p.OnMouseDown, OnMouseUp: p.OnMouseUp,
		OnWheel: p.OnWheel, OnFocus: p.OnFocus, OnBlur: p.OnBlur, OnInput: p.OnInput, OnScroll: p.OnScroll,
	}, "dialog")
	if p.ZIndex > 0 {
		el.SetZIndex(p.ZIndex)
	}
	el.OnCancel(p.OnCancel)
}

type TextAreaProps struct {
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

func NewTextArea(doc dom.Document, p *TextAreaProps) dom.Node {
	return element.NewTextArea(doc, p.Value)
}

func ApplyTextArea(n dom.Node, old, p *TextAreaProps) {
	el := n.(*element.TextAreaElement)
	apply(el, ElementProps{
		Key: p.Key, ID: p.ID, Class: p.Class, Role: p.Role, AccessibleLabel: p.AccessibleLabel,
		Style: p.Style, Hidden: p.Hidden, Disabled: p.Disabled, Ref: p.Ref,
		OnClick: p.OnClick, OnKeyDown: p.OnKeyDown, OnMouseDown: p.OnMouseDown, OnMouseUp: p.OnMouseUp,
		OnWheel: p.OnWheel, OnFocus: p.OnFocus, OnBlur: p.OnBlur, OnInput: p.OnInput, OnScroll: p.OnScroll,
	})
	if old != nil && p.Value != old.Value && el.Value() != p.Value {
		el.SetValue(p.Value)
	}
	if old == nil || old.Placeholder != p.Placeholder {
		el.Placeholder(p.Placeholder)
	}
	el.WithName(p.Name).OnChange(p.OnChange)
}
