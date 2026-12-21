package element

import (
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
	"github.com/masterkeysrd/kite/internal/validity"
)

// CheckboxElement implements a toggleable checkbox component.
type CheckboxElement struct {
	elementBase[CheckboxElement]
	initialChecked bool
	checked        bool
	uncheckedGlyph string
	checkedGlyph   string
	uaText         dom.TextNode

	validityState

	name     string
	disabled bool
	onChange func(bool)
}

var (
	_ Element         = (*CheckboxElement)(nil)
	_ dom.FormControl = (*CheckboxElement)(nil)
)

// NewCheckbox creates a new CheckboxElement owned by doc.
func NewCheckbox(doc dom.Document, checked bool) *CheckboxElement {
	c := &CheckboxElement{
		initialChecked: checked,
		checked:        checked,
		uncheckedGlyph: "[ ]",
		checkedGlyph:   "[X]",
	}

	el := newStorage(doc, "checkbox", c)
	c.initBase(el, c, elementStyles{
		Default:   &userSelectNoneStyle,
		Intrinsic: &displayInlineBlockStyle,
	})

	validity.Bind(&c.validityState, c, c.validityControl)
	validity.Watch(&c.validityState)

	// UA Shadow Subtree: a box containing the glyph text.
	c.uaText = doc.CreateTextNode(c.currentGlyph())
	uaBox := doc.CreateElement("ua-checkbox-box")
	uaBox.AppendChild(c.uaText)
	internaldom.AttachUARoot(el, uaBox)

	c.wireEvents()

	return c
}

// Checkbox creates a new CheckboxElement with the given checked state.
func Checkbox(checked bool) *CheckboxElement {
	return NewCheckbox(orphanDocument, checked)
}

// Checked reports whether the checkbox is checked.
func (c *CheckboxElement) Checked() bool {
	return c.checked
}

// Value returns the checked state of the checkbox.
func (c *CheckboxElement) Value() any {
	return c.checked
}

// WithName sets the form control name and returns the CheckboxElement.
func (c *CheckboxElement) WithName(name string) *CheckboxElement {
	c.assertMutable()
	c.name = name
	return c
}

// Name returns the form control name.
func (c *CheckboxElement) Name() string {
	return c.name
}

// SetChecked sets the checked state and updates the UI.
func (c *CheckboxElement) SetChecked(checked bool) *CheckboxElement {
	c.assertMutable()
	if c.checked == checked {
		return c
	}
	c.checked = checked
	c.uaText.SetData(c.currentGlyph())
	c.emitChange(false)
	return c
}

// SetGlyphs customizes the strings used for unchecked and checked states.
func (c *CheckboxElement) SetGlyphs(unchecked, checked string) *CheckboxElement {
	c.assertMutable()
	c.uncheckedGlyph = unchecked
	c.checkedGlyph = checked
	c.uaText.SetData(c.currentGlyph())
	return c
}

func (c *CheckboxElement) currentGlyph() string {
	if c.checked {
		return c.checkedGlyph
	}
	return c.uncheckedGlyph
}

func (c *CheckboxElement) wireEvents() {
	internaldom.SetDefaultAction(c, c.handleDefaultAction)
	internaldom.SetActivation(c, c.handleClick)
}

func (c *CheckboxElement) handleClick(e event.Event) {
	if c.IsDisabled() {
		return
	}
	c.toggle()
}

func (c *CheckboxElement) handleDefaultAction(e dom.Event) {
	if ke := activationKey(e); ke != nil && !c.IsDisabled() && ke.MatchString(" ") {
		c.fire(event.NewMouseEvent(event.EventClick, geom.Point{}, event.ButtonNone, ke.Mod))
	}
}

// OnChange registers a callback invoked with the new checked state on user
// toggle (click or Space), never on programmatic SetChecked calls.
func (c *CheckboxElement) OnChange(fn func(bool)) *CheckboxElement {
	c.onChange = fn
	return c
}

func (c *CheckboxElement) toggle() {
	c.checked = !c.checked
	c.uaText.SetData(c.currentGlyph())
	if c.onChange != nil {
		c.onChange(c.checked)
	}
	c.emitChange(true)
}

// emitChange dispatches change. User activation dispatches input first.
func (c *CheckboxElement) emitChange(user bool) {
	val := "false"
	if c.checked {
		val = "true"
	}
	if user {
		c.fire(event.NewInput(val))
	}
	c.fire(event.NewChange(val))
	if d := internaldom.AsDirty(c); d != nil {
		d.MarkNeedsSync()
	}
}

func (c *CheckboxElement) IsDisabled() bool { return c.disabled }
func (c *CheckboxElement) SetDisabled(v bool) {
	c.assertMutable()
	if c.disabled == v {
		return
	}
	c.disabled = v
	if d := internaldom.AsDirtyElement(c); d != nil {
		d.MarkStyleDirty()
	}
}
func (c *CheckboxElement) Disabled(v bool) *CheckboxElement {
	c.SetDisabled(v)
	return c
}
