package element

import (
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
	"github.com/masterkeysrd/kite/internal/validity"
)

// RadioGroupElement manages a set of RadioElements and ensures only one is selected at a time.
type RadioGroupElement struct {
	elementBase[RadioGroupElement]
	initialValue string
	value        string
	onChange     func(string)
	disabled     bool
}

var (
	_ Element         = (*RadioGroupElement)(nil)
	_ dom.Disableable = (*RadioGroupElement)(nil)
)

// NewRadioGroup creates a new RadioGroupElement owned by doc.
func NewRadioGroup(doc dom.Document, children ...any) *RadioGroupElement {
	rg := &RadioGroupElement{}
	el := newStorage(doc, "radiogroup", rg)
	rg.initBase(el, rg, elementStyles{})
	processChildren(rg, children)
	rg.syncRadios()
	return rg
}

// RadioGroup creates a new RadioGroupElement with the given children.
func RadioGroup(children ...any) *RadioGroupElement {
	return NewRadioGroup(orphanDocument, children...)
}

// Value returns the currently selected value in the group.
func (rg *RadioGroupElement) Value() string {
	return rg.value
}

func (rg *RadioGroupElement) DefaultValue(value string) *RadioGroupElement {
	rg.initialValue = value
	return rg.SetValue(value)
}

// SetValue updates the selected value and synchronizes all child radio buttons.
func (rg *RadioGroupElement) SetValue(value string) *RadioGroupElement {
	return rg.setValue(value, false)
}

// setValue selects value. A user choice dispatches input before change.
func (rg *RadioGroupElement) setValue(value string, user bool) *RadioGroupElement {
	rg.assertMutable()
	if rg.value == value {
		return rg
	}
	rg.value = value
	rg.syncRadios()
	rg.emitChange(user)
	return rg
}

// OnChange sets a callback to be invoked when the selected value changes.
func (rg *RadioGroupElement) OnChange(fn func(string)) *RadioGroupElement {
	rg.onChange = fn
	return rg
}

func (rg *RadioGroupElement) syncRadios() {
	rg.walkRadios(rg, func(r *RadioElement) {
		r.updateVisual()
	})
}

func (rg *RadioGroupElement) walkRadios(n dom.Node, fn func(*RadioElement)) {
	for child := range n.ChildNodes() {
		if r, ok := child.(*RadioElement); ok {
			fn(r)
		}
		rg.walkRadios(child, fn)
	}
}

func (rg *RadioGroupElement) radios() []*RadioElement {
	var list []*RadioElement
	rg.walkRadios(rg, func(r *RadioElement) {
		list = append(list, r)
	})
	return list
}

func (rg *RadioGroupElement) notifySelected(value string) {
	rg.setValue(value, true)
}

// emitChange dispatches change. User choices dispatch input first.
func (rg *RadioGroupElement) emitChange(user bool) {
	if rg.onChange != nil {
		rg.onChange(rg.value)
	}
	if user {
		rg.fire(event.NewInput(rg.value))
	}
	rg.fire(event.NewChange(rg.value))
}

// AddChild overrides elementBase.AddChild to sync new radio children.
func (rg *RadioGroupElement) AddChild(child dom.Node) *RadioGroupElement {
	rg.elementBase.AddChild(child)
	rg.syncRadios()
	return rg
}

// AppendChild overrides dom.Element.AppendChild to sync new radio children.
func (rg *RadioGroupElement) AppendChild(child dom.Node) dom.Node {
	res := rg.elementStorage.AppendChild(child)
	rg.syncRadios()
	return res
}

func (rg *RadioGroupElement) IsDisabled() bool { return rg.disabled }
func (rg *RadioGroupElement) SetDisabled(v bool) {
	rg.assertMutable()
	if rg.disabled == v {
		return
	}
	rg.disabled = v
	if d := internaldom.AsDirtyElement(rg.elementStorage); d != nil {
		d.MarkStyleDirty()
	}
}
func (rg *RadioGroupElement) Disabled(v bool) *RadioGroupElement {
	rg.SetDisabled(v)
	return rg
}

// RadioElement represents a single radio button within a RadioGroup.
type RadioElement struct {
	elementBase[RadioElement]
	value          string
	uncheckedGlyph string
	checkedGlyph   string
	uaText         dom.TextNode
	validityState

	disabled bool
	name     string
}

var (
	_ Element         = (*RadioElement)(nil)
	_ dom.FormControl = (*RadioElement)(nil)
)

// NewRadio creates a new RadioElement owned by doc with the given value.
func NewRadio(doc dom.Document, value string) *RadioElement {
	r := &RadioElement{
		value:          value,
		uncheckedGlyph: "( )",
		checkedGlyph:   "(•)",
	}

	el := newStorage(doc, "radio", r)
	r.initBase(el, r, elementStyles{
		Default:   &userSelectNoneStyle,
		Intrinsic: &displayInlineBlockStyle,
	})

	validity.Bind(&r.validityState, r, r.validityControl)
	validity.Watch(&r.validityState, event.EventClick)

	// UA Shadow Subtree: a box containing the glyph text.
	r.uaText = doc.CreateTextNode("")
	uaBox := doc.CreateElement("ua-radio-box")
	uaBox.AppendChild(r.uaText)
	internaldom.AttachUARoot(el, uaBox)

	r.wireEvents()
	r.updateVisual()

	return r
}

// Radio creates a new RadioElement with the given value.
func Radio(value string) *RadioElement {
	return NewRadio(orphanDocument, value)
}

// Checked reports whether the radio button is selected.
func (r *RadioElement) Checked() bool {
	if rg := r.findGroup(); rg != nil {
		return rg.Value() == r.value
	}
	return false
}

// Value returns the value associated with this radio button.
func (r *RadioElement) Value() any {
	return r.value
}

// WithName sets the form control name and returns the RadioElement.
func (r *RadioElement) WithName(name string) *RadioElement {
	r.assertMutable()
	r.name = name
	return r
}

// Name returns the form control name.
func (r *RadioElement) Name() string {
	return r.name
}

// SetValue updates the radio button's value.
func (r *RadioElement) SetValue(value string) *RadioElement {
	r.assertMutable()
	r.value = value
	r.updateVisual()
	return r
}

// SetGlyphs customizes the strings used for unchecked and checked states.
func (r *RadioElement) SetGlyphs(unchecked, checked string) *RadioElement {
	r.assertMutable()
	r.uncheckedGlyph = unchecked
	r.checkedGlyph = checked
	r.updateVisual()
	return r
}

func (r *RadioElement) updateVisual() {
	checked := false
	if rg := r.findGroup(); rg != nil {
		checked = rg.Value() == r.value
	}
	glyph := r.uncheckedGlyph
	if checked {
		glyph = r.checkedGlyph
	}
	r.uaText.SetData(glyph)
	if d := internaldom.AsDirty(r); d != nil {
		d.MarkNeedsSync()
	}
}

func (r *RadioElement) findGroup() *RadioGroupElement {
	for p := r.Parent(); p != nil; p = p.Parent() {
		if rg, ok := p.(*RadioGroupElement); ok {
			return rg
		}
	}
	return nil
}

func (r *RadioElement) wireEvents() {
	internaldom.SetDefaultAction(r, r.handleDefaultAction)
	internaldom.SetActivation(r, r.handleClick)
}

func (r *RadioElement) handleClick(e event.Event) {
	if r.IsDisabled() {
		return
	}
	if rg := r.findGroup(); rg != nil && rg.IsDisabled() {
		return
	}
	r.selectSelf()
}

func (r *RadioElement) handleDefaultAction(e dom.Event) {
	ke := activationKey(e)
	if ke == nil || r.IsDisabled() {
		return
	}
	if rg := r.findGroup(); rg != nil && rg.IsDisabled() {
		return
	}
	if ke.MatchString(" ") {
		r.fire(event.NewMouseEvent(event.EventClick, geom.Point{}, event.ButtonNone, ke.Mod))

		return
	}

	backward := ke.MatchString("up") || ke.MatchString("left")
	if !backward && !ke.MatchString("down") && !ke.MatchString("right") {
		return
	}
	rg := r.findGroup()
	if rg == nil {
		return
	}
	radios := rg.radios()
	if len(radios) <= 1 {
		return
	}

	idx := -1
	for i, item := range radios {
		if item == r {
			idx = i

			break
		}
	}
	if idx == -1 {
		return
	}

	var nextIdx int
	if ke.MatchString("down") || ke.MatchString("right") {
		nextIdx = (idx + 1) % len(radios)
	} else { // "up" or "left"
		nextIdx = (idx - 1 + len(radios)) % len(radios)
	}

	nextRadio := radios[nextIdx]
	nextRadio.selectSelf()
	nextRadio.Focus()

	e.PreventDefault()
}

func (r *RadioElement) selectSelf() {
	if rg := r.findGroup(); rg != nil {
		rg.notifySelected(r.value)
	}
}

func (r *RadioElement) IsDisabled() bool { return r.disabled }
func (r *RadioElement) SetDisabled(v bool) {
	r.assertMutable()
	if r.disabled == v {
		return
	}
	r.disabled = v
	if d := internaldom.AsDirtyElement(r); d != nil {
		d.MarkStyleDirty()
	}
}
func (r *RadioElement) Disabled(v bool) *RadioElement {
	r.SetDisabled(v)
	return r
}
