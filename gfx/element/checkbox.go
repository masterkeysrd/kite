package element

import (
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/gfx/style"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
)

// newUABox creates a box for a control's UA subtree. UA nodes are never
// exposed through the public traversal APIs.
func newUABox(doc dom.Document, tag string, s style.Style) *BoxElement {
	v := &BoxElement{}
	v.initBase(doc.CreateElement(tag, v), v, elementStyles{Default: new(s)})
	return v
}

// Colors and styles shared by checkboxes, radios and progress bars.
var (
	controlAccent    = uaAccent
	controlRestEdge  = uaFieldBorder
	controlFocusRing = style.S().Outline(style.Outline{Width: 2, Offset: 1, Color: controlAccent})
	controlDisabled  = style.S().Opacity(0.5).Cursor(style.CursorNotAllowed)
)

const choiceSize = 18

// choiceStyle is the author-overridable look of a checkbox or radio. Each call
// returns a style with its own state overrides, so controls never share them.
func choiceStyle(checked bool, radius float32) style.Style {
	fill, edge := uaFieldBg, controlRestEdge
	darkFill, darkEdge := uaDarkFieldBg, uaDarkFieldBorder
	if checked {
		fill, edge = controlAccent, controlAccent
		darkFill, darkEdge = uaDarkAccent, uaDarkAccent
	}
	ring, disabled := controlFocusRing, controlDisabled
	darkRing := uaDarkFocusRing
	return style.S().
		Display(style.DisplayInlineFlex).
		AlignItems(style.AlignCenter).
		JustifyContent(style.JustifyCenter).
		Width(style.Px(choiceSize)).
		Height(style.Px(choiceSize)).
		Flex(0, 0).
		Background(fill).
		Border(style.BorderRounded(1.5, edge, radius)).
		Cursor(style.CursorPointer).
		FocusVisible(&ring).
		Disabled(&disabled).
		Media(uaDarkQuery, style.S().
			Background(darkFill).
			Border(style.BorderRounded(1.5, darkEdge, radius)).
			FocusVisible(&darkRing))
}

func choiceMark(doc dom.Document, tag string, radius float32) *BoxElement {
	return newUABox(doc, tag, style.S().
		Width(style.Px(8)).
		Height(style.Px(8)).
		Background(style.White).
		Border(style.BorderRounded(0, style.Transparent, radius)))
}

func markDirty(el dom.Element) {
	if d := internaldom.AsDirtyElement(el); d != nil {
		d.MarkStyleDirty()
	}
}

// pressOnKey turns Space on a focused control into a click, as buttons do.
func pressOnKey(el Element, e event.Event) {
	ke, ok := e.(*event.KeyEvent)
	if !ok || !ke.MatchString(" ") {
		return
	}
	el.DispatchEvent(event.NewMouseEvent(event.EventClick, geom.Point{}, event.ButtonNone, ke.Mod))
	e.PreventDefault()
	e.StopPropagation()
}

// focusOnMouseDown focuses a control when the left button goes down, without
// starting a text selection.
func focusOnMouseDown(el Element, e event.Event) {
	me, ok := e.(*event.MouseEvent)
	if !ok || me.Button != event.ButtonLeft {
		return
	}
	el.Focus()
	if doc := el.OwnerDocument(); doc != nil {
		doc.Selection().RemoveAllRanges()
	}
	e.PreventDefault()
}

// CheckboxElement is a control with an on and an off state.
type CheckboxElement struct {
	elementBase[CheckboxElement]
	checked  bool
	mark     *BoxElement
	name     string
	disabled bool
	onChange func(bool)
}

var (
	_ Element         = (*CheckboxElement)(nil)
	_ dom.FormControl = (*CheckboxElement)(nil)
	_ dom.Focusable   = (*CheckboxElement)(nil)
	_ dom.Disableable = (*CheckboxElement)(nil)
)

// NewCheckbox creates a detached checkbox in doc with the given initial state.
func NewCheckbox(doc dom.Document, checked bool) *CheckboxElement {
	c := &CheckboxElement{checked: checked}
	c.initBase(
		doc.CreateElement("checkbox", c),
		c,
		elementStyles{Default: new(choiceStyle(checked, 5))},
	)
	c.mark = choiceMark(doc, "ua-checkbox-mark", 2)
	root := doc.CreateElement("ua-checkbox-root", nil)
	root.AppendChild(c.mark)
	internaldom.AttachUARoot(c, root)
	c.SetRole("checkbox")
	c.SetTabIndex(0)
	c.OnEvent(event.EventMouseDown, func(e event.Event) {
		if !c.disabled {
			focusOnMouseDown(c, e)
		}
	})
	c.OnEvent(event.EventClick, func(event.Event) {
		if !c.disabled {
			c.toggle()
		}
	})
	c.OnEvent(event.EventKeyDown, func(e event.Event) {
		if !c.disabled {
			pressOnKey(c, e)
		}
	})
	c.sync()
	return c
}

// Checkbox creates a detached checkbox with the given initial state.
func Checkbox(checked bool) *CheckboxElement {
	return NewCheckbox(orphanDocument, checked)
}

func (c *CheckboxElement) sync() {
	c.defaultStyle = new(choiceStyle(c.checked, 5))
	c.mark.SetHidden(!c.checked)
	if c.checked {
		c.SetAttribute("aria-checked", "true")
	} else {
		c.SetAttribute("aria-checked", "false")
	}
	markDirty(c.Element)
}

// Checked reports whether the checkbox is on.
func (c *CheckboxElement) Checked() bool { return c.checked }

// Value returns the checked state as a bool, for [dom.FormControl].
func (c *CheckboxElement) Value() any { return c.checked }

// Name returns the form control name.
func (c *CheckboxElement) Name() string { return c.name }

// WithName sets the form control name and returns the checkbox.
func (c *CheckboxElement) WithName(name string) *CheckboxElement {
	c.assertMutable()
	c.name = name
	return c
}

// SetChecked sets the state from code. It dispatches a change event but does
// not call the OnChange callback, which is reserved for user input.
func (c *CheckboxElement) SetChecked(checked bool) *CheckboxElement {
	c.assertMutable()
	if c.checked == checked {
		return c
	}
	c.checked = checked
	c.sync()
	c.emitChange()
	return c
}

// OnChange registers a callback that receives the new state when the user
// toggles the checkbox with a click or Space.
func (c *CheckboxElement) OnChange(fn func(bool)) *CheckboxElement {
	c.onChange = fn
	return c
}

func (c *CheckboxElement) toggle() {
	c.checked = !c.checked
	c.sync()
	if c.onChange != nil {
		c.onChange(c.checked)
	}
	c.emitChange()
}

func (c *CheckboxElement) emitChange() {
	value := "false"
	if c.checked {
		value = "true"
	}
	c.DispatchEvent(event.NewChange(value))
}

// IsFocusable reports whether the checkbox can receive focus.
func (c *CheckboxElement) IsFocusable() bool { return !c.disabled }

// IsDisabled reports whether the checkbox ignores input.
func (c *CheckboxElement) IsDisabled() bool { return c.disabled }

// SetDisabled sets whether the checkbox ignores input.
func (c *CheckboxElement) SetDisabled(v bool) {
	c.assertMutable()
	if c.disabled == v {
		return
	}
	c.disabled = v
	markDirty(c.Element)
}

// Disabled sets the disabled state and returns the checkbox.
func (c *CheckboxElement) Disabled(v bool) *CheckboxElement {
	c.SetDisabled(v)
	return c
}

// RadioGroupElement owns a set of radios and keeps exactly one of them selected.
type RadioGroupElement struct {
	elementBase[RadioGroupElement]
	value    string
	name     string
	onChange func(string)
	disabled bool
}

var (
	_ Element         = (*RadioGroupElement)(nil)
	_ dom.Disableable = (*RadioGroupElement)(nil)
)

// NewRadioGroup creates a detached radio group in doc with the given children.
func NewRadioGroup(doc dom.Document, children ...any) *RadioGroupElement {
	g := &RadioGroupElement{}
	g.initBase(doc.CreateElement("radiogroup", g), g, elementStyles{})
	g.SetRole("radiogroup")
	processChildren(g, children)
	g.syncRadios()
	return g
}

// RadioGroup creates a detached radio group with the given children.
func RadioGroup(children ...any) *RadioGroupElement {
	return NewRadioGroup(orphanDocument, children...)
}

// Value returns the value of the selected radio, or "" when none is selected.
func (g *RadioGroupElement) Value() string { return g.value }

// Name returns the name shared by the group's radios.
func (g *RadioGroupElement) Name() string { return g.name }

// WithName sets the group's form control name and returns the group.
func (g *RadioGroupElement) WithName(name string) *RadioGroupElement {
	g.assertMutable()
	g.name = name
	return g
}

// SetValue selects the radio whose value is v. It dispatches a change event but
// does not call the OnChange callback, which is reserved for user input.
func (g *RadioGroupElement) SetValue(v string) *RadioGroupElement {
	g.assertMutable()
	if g.value == v {
		return g
	}
	g.value = v
	g.syncRadios()
	g.DispatchEvent(event.NewChange(v))
	return g
}

// OnChange registers a callback that receives the value the user selects.
func (g *RadioGroupElement) OnChange(fn func(string)) *RadioGroupElement {
	g.onChange = fn
	return g
}

func (g *RadioGroupElement) walkRadios(n dom.Node, fn func(*RadioElement)) {
	for child := range n.ChildNodes() {
		if r, ok := child.EventTarget().(*RadioElement); ok {
			fn(r)
		}
		g.walkRadios(child, fn)
	}
}

func (g *RadioGroupElement) radios() []*RadioElement {
	var list []*RadioElement
	g.walkRadios(g, func(r *RadioElement) { list = append(list, r) })
	return list
}

func (g *RadioGroupElement) syncRadios() {
	g.walkRadios(g, func(r *RadioElement) { r.updateVisual() })
}

func (g *RadioGroupElement) selectFromUser(value string) {
	if g.value == value {
		return
	}
	g.SetValue(value)
	if g.onChange != nil {
		g.onChange(value)
	}
}

// AddChild appends children and refreshes the radios inside them.
func (g *RadioGroupElement) AddChild(children ...any) *RadioGroupElement {
	g.elementBase.AddChild(children...)
	g.syncRadios()
	return g
}

// IsDisabled reports whether the whole group ignores input.
func (g *RadioGroupElement) IsDisabled() bool { return g.disabled }

// SetDisabled sets whether the whole group ignores input.
func (g *RadioGroupElement) SetDisabled(v bool) {
	g.assertMutable()
	if g.disabled == v {
		return
	}
	g.disabled = v
	markDirty(g.Element)
}

// Disabled sets the disabled state and returns the group.
func (g *RadioGroupElement) Disabled(v bool) *RadioGroupElement {
	g.SetDisabled(v)
	return g
}

// RadioElement is one choice in a [RadioGroupElement].
type RadioElement struct {
	elementBase[RadioElement]
	value    string
	name     string
	mark     *BoxElement
	disabled bool
	checked  bool
}

var (
	_ Element         = (*RadioElement)(nil)
	_ dom.FormControl = (*RadioElement)(nil)
	_ dom.Focusable   = (*RadioElement)(nil)
	_ dom.Disableable = (*RadioElement)(nil)
	_ dom.Lifecycle   = (*RadioElement)(nil)
)

// NewRadio creates a detached radio with the given value in doc.
func NewRadio(doc dom.Document, value string) *RadioElement {
	r := &RadioElement{value: value}
	r.initBase(
		doc.CreateElement("radio", r),
		r,
		elementStyles{Default: new(choiceStyle(false, choiceSize/2))},
	)
	r.mark = choiceMark(doc, "ua-radio-mark", 4)
	root := doc.CreateElement("ua-radio-root", nil)
	root.AppendChild(r.mark)
	internaldom.AttachUARoot(r, root)
	r.SetRole("radio")
	r.SetTabIndex(0)
	r.OnEvent(event.EventMouseDown, func(e event.Event) {
		if r.usable() {
			focusOnMouseDown(r, e)
		}
	})
	r.OnEvent(event.EventClick, func(event.Event) {
		if r.usable() {
			r.selectSelf()
		}
	})
	r.OnEvent(event.EventKeyDown, r.handleKeyDown)
	r.updateVisual()
	return r
}

// Radio creates a detached radio with the given value.
func Radio(value string) *RadioElement {
	return NewRadio(orphanDocument, value)
}

func (r *RadioElement) findGroup() *RadioGroupElement {
	for p := r.Parent(); p != nil; p = p.Parent() {
		if g, ok := p.EventTarget().(*RadioGroupElement); ok {
			return g
		}
	}
	return nil
}

// usable reports whether neither the radio nor its group is disabled.
func (r *RadioElement) usable() bool {
	if r.disabled {
		return false
	}
	g := r.findGroup()
	return g == nil || !g.disabled
}

func (r *RadioElement) updateVisual() {
	checked := false
	if g := r.findGroup(); g != nil {
		checked = g.value == r.value
	}
	r.checked = checked
	r.defaultStyle = new(choiceStyle(checked, choiceSize/2))
	r.mark.SetHidden(!checked)
	if checked {
		r.SetAttribute("aria-checked", "true")
	} else {
		r.SetAttribute("aria-checked", "false")
	}
	markDirty(r.Element)
}

func (r *RadioElement) selectSelf() {
	if g := r.findGroup(); g != nil {
		g.selectFromUser(r.value)
	}
}

// handleKeyDown selects with Space and moves the selection with the arrow keys,
// wrapping around the group.
func (r *RadioElement) handleKeyDown(e event.Event) {
	if !r.usable() {
		return
	}
	ke, ok := e.(*event.KeyEvent)
	if !ok {
		return
	}
	if ke.MatchString(" ") {
		pressOnKey(r, e)
		return
	}
	forward := ke.MatchString("down") || ke.MatchString("right")
	if !forward && !ke.MatchString("up") && !ke.MatchString("left") {
		return
	}
	g := r.findGroup()
	if g == nil {
		return
	}
	radios := g.radios()
	at := -1
	for i, item := range radios {
		if item == r {
			at = i
		}
	}
	if at < 0 || len(radios) < 2 {
		return
	}
	step := len(radios) - 1
	if forward {
		step = 1
	}
	next := radios[(at+step)%len(radios)]
	next.selectSelf()
	next.Focus()
	e.PreventDefault()
	e.StopPropagation()
}

// OnConnected refreshes the radio once it has a group to read its state from.
func (r *RadioElement) OnConnected() { r.updateVisual() }

// OnDisconnected does nothing; the radio keeps its last state.
func (r *RadioElement) OnDisconnected() {}

// Checked reports whether this radio is the selected one in its group.
func (r *RadioElement) Checked() bool { return r.checked }

// Value returns the value this radio selects, for [dom.FormControl].
func (r *RadioElement) Value() any { return r.value }

// SetValue changes the value this radio selects and returns the radio.
func (r *RadioElement) SetValue(v string) *RadioElement {
	r.assertMutable()
	r.value = v
	r.updateVisual()
	return r
}

// Name returns the form control name.
func (r *RadioElement) Name() string { return r.name }

// WithName sets the form control name and returns the radio.
func (r *RadioElement) WithName(name string) *RadioElement {
	r.assertMutable()
	r.name = name
	return r
}

// IsFocusable reports whether the radio can receive focus.
func (r *RadioElement) IsFocusable() bool { return r.usable() }

// IsDisabled reports whether this radio ignores input.
func (r *RadioElement) IsDisabled() bool { return r.disabled }

// SetDisabled sets whether this radio ignores input.
func (r *RadioElement) SetDisabled(v bool) {
	r.assertMutable()
	if r.disabled == v {
		return
	}
	r.disabled = v
	markDirty(r.Element)
}

// Disabled sets the disabled state and returns the radio.
func (r *RadioElement) Disabled(v bool) *RadioElement {
	r.SetDisabled(v)
	return r
}
