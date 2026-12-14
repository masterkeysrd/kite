package vdom

import (
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/term/element"
)

// --- VDOM Factories -----------------------------------------------------------

type BoxProps = ElementProps
type SpanProps = ElementProps
type BrProps = ElementProps
type ULProps = ElementProps
type OLProps = ElementProps
type LIProps = ElementProps
type TableProps = ElementProps
type THeadProps = ElementProps
type TBodyProps = ElementProps
type TFootProps = ElementProps
type TRProps = ElementProps

// Canvas mounts a retained bitmap and keeps it across unrelated prop changes.
var Canvas = newTag("canvas", canvasInstantiate, canvasUpdate)

func canvasInstantiate(doc dom.Document, p *CanvasProps) dom.Node {
	return element.NewCanvas(doc, p.Width, p.Height, p.Mode)
}

func canvasUpdate(node dom.Node, old, next *CanvasProps) {
	canvas := node.(*element.CanvasElement)
	var prev ElementProps
	if old != nil {
		prev = old.elementProps()
	}
	base := next.elementProps()
	updateElementBase(canvas, &prev, &base)
	if old == nil {
		return
	}
	if old.Width != next.Width || old.Height != next.Height || old.Mode != next.Mode {
		canvas.Resize(next.Width, next.Height, next.Mode)
	}
}

func boxInstantiate(doc dom.Document) dom.Node {
	return element.NewBox(doc)
}

func boxUpdate(el dom.Node, old, new *BoxProps) {
	updateElementBase(el.(element.Element), old, new)
}

// Box creates a VDOM representation of a BoxElement container.
var Box = newTag("box", func(doc dom.Document, _ *BoxProps) dom.Node { return boxInstantiate(doc) }, boxUpdate)

// Div creates a VDOM representation of a BoxElement container (web div alias).
var Div = newTag("div", func(doc dom.Document, _ *BoxProps) dom.Node { return boxInstantiate(doc) }, boxUpdate)

func spanInstantiate(doc dom.Document) dom.Node {
	return element.NewSpan(doc)
}

func spanUpdate(el dom.Node, old, new *SpanProps) {
	updateElementBase(el.(element.Element), old, new)
}

// Span creates a VDOM representation of a SpanElement container.
var Span = newTag("span", func(doc dom.Document, _ *SpanProps) dom.Node { return spanInstantiate(doc) }, spanUpdate)

var Label = newTag("label", func(doc dom.Document, props *LabelProps) dom.Node { return element.NewLabel(doc) }, labelUpdate)

func labelUpdate(el dom.Node, old, new *LabelProps) {
	lbl := el.(*element.LabelElement)
	var oldEp ElementProps
	if old != nil {
		oldEp = old.elementProps()
	}
	newEp := new.elementProps()
	updateElementBase(lbl, &oldEp, &newEp)
	if old == nil || old.For != new.For {
		lbl.SetFor(new.For)
	}
}

func buttonInstantiate(doc dom.Document) dom.Node {
	return element.NewButton(doc)
}

func buttonUpdate(el dom.Node, old, new *ButtonProps) {
	btn := el.(*element.ButtonElement)
	var oldEp ElementProps
	var oldPress func()
	if old != nil {
		oldEp = old.elementProps()
		oldPress = old.OnPress
	}
	newEp := new.elementProps()
	updateElementBase(btn, &oldEp, &newEp)
	updatePressListener(btn, oldPress, new.OnPress)
	if old != nil && old.Disabled != new.Disabled {
		btn.Disabled(new.Disabled)
	} else if old == nil {
		btn.Disabled(new.Disabled)
	}
	if old != nil && old.Active != new.Active {
		btn.SetActive(new.Active)
	} else if old == nil {
		btn.SetActive(new.Active)
	}
	if old != nil && old.Type != new.Type {
		btn.Type(new.Type)
	} else if old == nil {
		btn.Type(new.Type)
	}
}

// Button creates a VDOM representation of a ButtonElement.
var Button = newTag("button", func(doc dom.Document, _ *ButtonProps) dom.Node { return buttonInstantiate(doc) }, buttonUpdate)

func checkboxUpdate(el dom.Node, old, new *CheckboxProps) {
	cb := el.(*element.CheckboxElement)
	var oldEp ElementProps
	if old != nil {
		oldEp = old.elementProps()
	}
	newEp := new.elementProps()
	updateElementBase(cb, &oldEp, &newEp)
	if old != nil && old.Checked != new.Checked {
		cb.SetChecked(new.Checked)
	} else if old == nil {
		cb.SetChecked(new.Checked)
	}
	if old == nil || !funcEquals(old.OnCheckedChange, new.OnCheckedChange) {
		cb.OnChange(new.OnCheckedChange)
	}
	if old == nil || (old.UncheckedGlyph != new.UncheckedGlyph || old.CheckedGlyph != new.CheckedGlyph) {
		un := "[ ]"
		ch := "[X]"
		if new.UncheckedGlyph != "" {
			un = new.UncheckedGlyph
		}
		if new.CheckedGlyph != "" {
			ch = new.CheckedGlyph
		}
		cb.SetGlyphs(un, ch)
	}
	if old != nil && old.Name != new.Name {
		cb.WithName(new.Name)
	} else if old == nil {
		cb.WithName(new.Name)
	}
}

// Checkbox creates a VDOM representation of a CheckboxElement.
var Checkbox = newTag("checkbox", func(doc dom.Document, props *CheckboxProps) dom.Node { return element.NewCheckbox(doc, props.Checked) }, checkboxUpdate)

func radioGroupInstantiate(doc dom.Document) dom.Node {
	return element.NewRadioGroup(doc)
}

func radioGroupUpdate(el dom.Node, old, new *RadioGroupProps) {
	rg := el.(*element.RadioGroupElement)
	var oldEp ElementProps
	if old != nil {
		oldEp = old.elementProps()
	}
	newEp := new.elementProps()
	updateElementBase(rg, &oldEp, &newEp)
	if old != nil && old.Value != new.Value {
		rg.SetValue(new.Value)
	} else if old == nil {
		rg.DefaultValue(new.Value)
	}
	if old == nil || !funcEquals(old.OnValueChange, new.OnValueChange) {
		rg.OnChange(new.OnValueChange)
	}
}

// RadioGroup creates a VDOM representation of a RadioGroupElement.
var RadioGroup = newTag("radiogroup", func(doc dom.Document, _ *RadioGroupProps) dom.Node { return radioGroupInstantiate(doc) }, radioGroupUpdate)

func radioInstantiate(doc dom.Document) dom.Node {
	return element.NewRadio(doc, "")
}

func radioUpdate(el dom.Node, old, new *RadioProps) {
	r := el.(*element.RadioElement)
	var oldEp ElementProps
	if old != nil {
		oldEp = old.elementProps()
	}
	newEp := new.elementProps()
	updateElementBase(r, &oldEp, &newEp)
	if (old == nil || old.Value != new.Value) && new.Value != "" {
		r.SetValue(new.Value)
	}
	if old == nil || (old.UncheckedGlyph != new.UncheckedGlyph || old.CheckedGlyph != new.CheckedGlyph) {
		un := "( )"
		ch := "(•)"
		if new.UncheckedGlyph != "" {
			un = new.UncheckedGlyph
		}
		if new.CheckedGlyph != "" {
			ch = new.CheckedGlyph
		}
		r.SetGlyphs(un, ch)
	}
	if old != nil && old.Name != new.Name {
		r.WithName(new.Name)
	} else if old == nil {
		r.WithName(new.Name)
	}
}

// Radio creates a VDOM representation of a RadioElement.
var Radio = newTag("radio", func(doc dom.Document, _ *RadioProps) dom.Node { return radioInstantiate(doc) }, radioUpdate)

// Select creates a VDOM representation of a SelectElement.
var Select = newTag("select", func(doc dom.Document, props *SelectProps) dom.Node {
	return element.NewSelect(doc)
}, func(el dom.Node, old, new *SelectProps) {
	s := el.(*element.SelectElement)
	var oldEp ElementProps
	if old != nil {
		oldEp = old.elementProps()
	}
	newEp := new.elementProps()
	updateElementBase(s, &oldEp, &newEp)
	if old != nil && old.Value != new.Value {
		s.SetValue(new.Value)
	} else if old == nil {
		s.DefaultValue(new.Value)
	}
	if old == nil || !funcEquals(old.OnValueChange, new.OnValueChange) {
		s.OnChange(new.OnValueChange)
	}
	// Synchronize options slice from DOM children list
	var opts []*element.OptionElement
	for child := range s.ChildNodes() {
		if opt, ok := child.EventTarget().(*element.OptionElement); ok {
			opts = append(opts, opt)
		}
	}
	s.SetOptions(opts)
	if old != nil && old.Name != new.Name {
		s.WithName(new.Name)
	} else if old == nil {
		s.WithName(new.Name)
	}
})

// Option creates a VDOM representation of an OptionElement metadata node.
var Option = newTag("option", func(doc dom.Document, props *OptionProps) dom.Node {
	return element.NewOption(doc, props.Text, props.Value)
}, func(el dom.Node, old, new *OptionProps) {
	opt := el.(*element.OptionElement)
	var oldEp ElementProps
	if old != nil {
		oldEp = old.elementProps()
	}
	newEp := new.elementProps()
	updateElementBase(opt, &oldEp, &newEp)
	if old != nil && old.Text != new.Text {
		opt.SetText(new.Text)
	} else if old == nil {
		opt.SetText(new.Text)
	}
	if old != nil && old.Value != new.Value {
		opt.SetValue(new.Value)
	} else if old == nil {
		opt.SetValue(new.Value)
	}
})

// Input creates a VDOM representation of an InputElement.
var Input = newTag("input", func(doc dom.Document, props *InputProps) dom.Node {
	return element.NewInput(doc, props.Value).
		WithPlaceholder(props.Placeholder).
		WithPlaceholderStyle(props.PlaceholderStyle).
		WithMask(props.Mask).
		WithPassword(props.Password)
}, func(el dom.Node, old, new *InputProps) {
	inp := el.(*element.InputElement)
	var oldEp ElementProps
	if old != nil {
		oldEp = old.elementProps()
	}
	newEp := new.elementProps()
	updateElementBase(inp, &oldEp, &newEp)

	if old == nil || !funcEquals(old.OnValueChange, new.OnValueChange) {
		inp.OnChange(new.OnValueChange)
	}

	if old != nil && old.Value != new.Value && inp.Text() != new.Value {
		inp.SetValue(new.Value)
	}
	if old != nil && old.Name != new.Name {
		inp.WithName(new.Name)
	} else if old == nil {
		inp.WithName(new.Name)
	}
	if old != nil && old.Placeholder != new.Placeholder {
		inp.WithPlaceholder(new.Placeholder)
	} else if old == nil {
		inp.WithPlaceholder(new.Placeholder)
	}
	inp.WithPlaceholderStyle(new.PlaceholderStyle)
	if old != nil && old.Mask != new.Mask {
		inp.WithMask(new.Mask)
	} else if old == nil {
		inp.WithMask(new.Mask)
	}
	if old != nil && old.Password != new.Password {
		inp.WithPassword(new.Password)
	} else if old == nil {
		inp.WithPassword(new.Password)
	}
})

// TextArea creates a VDOM representation of a TextAreaElement.
var TextArea = newTag("textarea", func(doc dom.Document, props *TextAreaProps) dom.Node {
	return element.NewTextArea(doc, props.Value).
		WithPlaceholder(props.Placeholder).
		WithPlaceholderStyle(props.PlaceholderStyle)
}, func(el dom.Node, old, new *TextAreaProps) {
	txa := el.(*element.TextAreaElement)
	var oldEp ElementProps
	if old != nil {
		oldEp = old.elementProps()
	}
	newEp := new.elementProps()
	updateElementBase(txa, &oldEp, &newEp)

	if old == nil || !funcEquals(old.OnValueChange, new.OnValueChange) {
		txa.OnChange(new.OnValueChange)
	}

	if old != nil && old.Value != new.Value && txa.Text() != new.Value {
		txa.SetValue(new.Value)
	}
	if old != nil && old.Name != new.Name {
		txa.WithName(new.Name)
	} else if old == nil {
		txa.WithName(new.Name)
	}
	if old != nil && old.Placeholder != new.Placeholder {
		txa.WithPlaceholder(new.Placeholder)
	} else if old == nil {
		txa.WithPlaceholder(new.Placeholder)
	}
	txa.WithPlaceholderStyle(new.PlaceholderStyle)
})

// Table creates a VDOM representation of a TableElement.
var Table = newTag("table", func(doc dom.Document, props *TableProps) dom.Node {
	return element.NewTable(doc)
}, func(el dom.Node, old, new *TableProps) {
	updateElementBase(el.(element.Element), old, new)
})

// UL creates a VDOM representation of an UnorderedListElement (ul).
var UL = newTag("ul", func(doc dom.Document, props *ULProps) dom.Node {
	return element.NewUnorderedList(doc)
}, func(el dom.Node, old, new *ULProps) {
	updateElementBase(el.(element.Element), old, new)
})

// OL creates a VDOM representation of an OrderedListElement (ol).
var OL = newTag("ol", func(doc dom.Document, props *OLProps) dom.Node {
	return element.NewOrderedList(doc)
}, func(el dom.Node, old, new *OLProps) {
	updateElementBase(el.(element.Element), old, new)
})

// LI creates a VDOM representation of a ListItemElement (li).
var LI = newTag("li", func(doc dom.Document, props *LIProps) dom.Node {
	return element.NewListItem(doc)
}, func(el dom.Node, old, new *LIProps) {
	updateElementBase(el.(element.Element), old, new)
})

// THead creates a VDOM representation of a TableHeaderElement (thead).
var THead = newTag("thead", func(doc dom.Document, props *THeadProps) dom.Node {
	return element.NewTableHeader(doc)
}, func(el dom.Node, old, new *THeadProps) {
	updateElementBase(el.(element.Element), old, new)
})

// TBody creates a VDOM representation of a TableBodyElement (tbody).
var TBody = newTag("tbody", func(doc dom.Document, props *TBodyProps) dom.Node {
	return element.NewTableBody(doc)
}, func(el dom.Node, old, new *TBodyProps) {
	updateElementBase(el.(element.Element), old, new)
})

// TFoot creates a VDOM representation of a TableFooterElement (tfoot).
var TFoot = newTag("tfoot", func(doc dom.Document, props *TFootProps) dom.Node {
	return element.NewTableFooter(doc)
}, func(el dom.Node, old, new *TFootProps) {
	updateElementBase(el.(element.Element), old, new)
})

// TR creates a VDOM representation of a TableRowElement (tr).
var TR = newTag("tr", func(doc dom.Document, props *TRProps) dom.Node {
	return element.NewTableRow(doc)
}, func(el dom.Node, old, new *TRProps) {
	updateElementBase(el.(element.Element), old, new)
})

// TD creates a VDOM representation of a TableCellElement (td).
var TD = newTag("td", func(doc dom.Document, props *TDProps) dom.Node {
	return element.NewTableCell(doc)
}, updateTableCell)

type THProps = TDProps

var TH = newTag("th", func(doc dom.Document, _ *THProps) dom.Node { return element.NewTableHeaderCell(doc) }, updateTableCell)

func updateTableCell(el dom.Node, old, new *TDProps) {
	td := el.(*element.TableCellElement)
	var oldEp ElementProps
	if old != nil {
		oldEp = old.elementProps()
	}
	newEp := new.elementProps()
	updateElementBase(td, &oldEp, &newEp)
	if old == nil || old.ColSpan != new.ColSpan {
		td.SetColSpan(new.ColSpan)
	}
	if old == nil || old.RowSpan != new.RowSpan {
		td.SetRowSpan(new.RowSpan)
	}
}

// Br creates a VDOM representation of a BrElement.
var Br = newTag("br", func(doc dom.Document, props *BrProps) dom.Node {
	return element.NewBr(doc)
}, func(el dom.Node, old, new *BrProps) {
	updateElementBase(el.(element.Element), old, new)
})

// Overlay creates a VDOM representation of an OverlayElement.
var Overlay = newTag("overlay", func(doc dom.Document, props *OverlayProps) dom.Node {
	return element.NewOverlay(doc, props.Anchor).
		WithZIndex(props.ZIndex).
		WithPlacement(props.Placement).
		WithFlip(props.Flip)
}, func(el dom.Node, old, new *OverlayProps) {
	o := el.(*element.OverlayElement)
	var oldEp ElementProps
	if old != nil {
		oldEp = old.elementProps()
	}
	newEp := new.elementProps()
	updateElementBase(o, &oldEp, &newEp)
	if old == nil || (old.Anchor != new.Anchor || old.ZIndex != new.ZIndex || old.Placement != new.Placement || old.Flip != new.Flip) {
		config := element.OverlayConfig{
			Anchor:    new.Anchor,
			ZIndex:    new.ZIndex,
			Placement: new.Placement,
			Flip:      new.Flip,
		}
		o.SetConfig(config)
	}
})

// Dialog creates a VDOM representation of a DialogElement.
var Dialog = newTag("dialog", func(doc dom.Document, props *DialogProps) dom.Node {
	return element.NewDialog(doc).ZIndex(props.ZIndex)
}, func(el dom.Node, old, new *DialogProps) {
	d := el.(*element.DialogElement)
	var oldEp ElementProps
	if old != nil {
		oldEp = old.elementProps()
	}
	newEp := new.elementProps()
	updateElementBase(d, &oldEp, &newEp)
	if old == nil || old.ZIndex != new.ZIndex {
		d.SetZIndex(new.ZIndex)
	}
})

// Form creates a VDOM representation of a FormElement.
var Form = newTag("form", func(doc dom.Document, props *FormProps) dom.Node {
	f := element.NewForm(doc)
	if props.OnSubmit != nil {
		sub := f.AddEventListener(event.EventSubmit, func(e event.Event) {
			if se, ok := e.(*event.SubmitEvent); ok {
				props.OnSubmit(se.FormData)
			}
		})
		setSubscription(f, subKey{typ: event.EventSubmit}, sub)
	}
	return f
}, func(el dom.Node, old, new *FormProps) {
	f := el.(*element.FormElement)
	var oldEp ElementProps
	if old != nil {
		oldEp = old.elementProps()
	}
	newEp := new.elementProps()
	updateElementBase(f, &oldEp, &newEp)

	if old == nil || !funcEquals(old.OnSubmit, new.OnSubmit) {
		submitKey := subKey{typ: event.EventSubmit}
		clearSubscription(f, submitKey)
		if new.OnSubmit != nil {
			sub := f.AddEventListener(event.EventSubmit, func(e event.Event) {
				if se, ok := e.(*event.SubmitEvent); ok {
					new.OnSubmit(se.FormData)
				}
			})
			setSubscription(f, submitKey, sub)
		}
	}
})
