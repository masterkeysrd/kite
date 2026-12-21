package element

import (
	"image/color"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/internal/collections"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
	"github.com/masterkeysrd/kite/internal/validity"
	"github.com/masterkeysrd/kite/term/style"
)

// OptionElement represents a single option in a Select component.
// It is a metadata-only element that does not participate in the main render tree.
type OptionElement struct {
	elementBase[OptionElement]
	value    string
	text     string
	disabled bool
}

var _ Element = (*OptionElement)(nil)
var _ dom.Option = (*OptionElement)(nil)

// Label returns the text displayed by the select.
func (o *OptionElement) Label() string { return o.text }

// NewOption creates a new OptionElement owned by doc.
func NewOption(doc dom.Document, text, value string) *OptionElement {
	o := &OptionElement{value: value, text: text}
	o.initBase(newStorage(doc, "option", o), o, elementStyles{})
	return o
}

var intrinsicOptionStyle = style.S().
	Display(style.DisplayNone)

func (o *OptionElement) IntrinsicStyle() style.Style {
	// Options are metadata-only; they should never produce render objects.
	return intrinsicOptionStyle
}

// Option creates a new OptionElement with the given text and value.
func Option(text, value string) *OptionElement {
	return NewOption(orphanDocument, text, value)
}

// SetText sets the display text of the option.
func (o *OptionElement) SetText(text string) *OptionElement {
	o.assertMutable()
	o.text = text
	return o
}

// SetValue sets the value of the option.
func (o *OptionElement) SetValue(value string) *OptionElement {
	o.assertMutable()
	o.value = value
	return o
}

func (o *OptionElement) IsDisabled() bool { return o.disabled }
func (o *OptionElement) SetDisabled(v bool) {
	o.assertMutable()
	if o.disabled == v {
		return
	}
	o.disabled = v
	if d := internaldom.AsDirtyElement(o); d != nil {
		d.MarkStyleDirty()
	}
}
func (o *OptionElement) Disabled(v bool) *OptionElement {
	o.SetDisabled(v)
	return o
}

type uaSelectRoot struct{ elementStorage }

var defaultSelectStyle = style.S().
	Width(style.Cells(20)).
	Border(style.SingleBorder()).
	Background(style.TerminalDefault).
	PaddingHorizontal(1)

var intrinsicSelectStyle = style.S().
	Display(style.DisplayInlineBlock).
	AlignSelf(style.AlignStart)

var selectButtonStyle = style.S().
	Display(style.DisplayFlex).
	FlexDirection(style.FlexRow).
	JustifyContent(style.JustifyBetween).
	AlignItems(style.AlignCenter).
	Width(style.Pct(100)).
	Height(style.Auto).
	Border(style.EmptyBorder()).
	Background(color.Transparent).
	PaddingHorizontal(0)

var selectDropdownBaseStyle = style.S().
	Display(style.DisplayFlex).
	FlexDirection(style.FlexColumn).
	MaxHeight(style.Cells(10)).
	Border(style.SingleBorder(), color.RGBA{R: 100, G: 100, B: 150, A: 255}).
	Background(color.RGBA{R: 25, G: 25, B: 35, A: 255}).
	OverflowY(style.OverflowAuto)

var selectOptionButtonStyle = style.S().
	Display(style.DisplayBlock).
	Width(style.Pct(100)).
	TextAlign(style.TextAlignLeft).
	PaddingHorizontal(1).
	Border(style.EmptyBorder()).
	Background(style.RGB(25, 25, 35)).
	Hover(style.S().Background(style.RGB(40, 48, 70))).
	Focus(style.S().
		Background(style.RGB(55, 65, 95)).
		Foreground(style.RGB(255, 215, 0)).
		Bold(true))

func (s *SelectElement) DefaultValue(value string) *SelectElement {
	s.initialValue = value
	return s.SetValue(value)
}

// SelectElement implements a dropdown selection component.
type SelectElement struct {
	initialValue string
	elementBase[SelectElement]
	value    string
	options  []*OptionElement
	uaButton *ButtonElement
	uaText   *TextElement
	menu     *BoxElement
	isOpen   bool
	onChange func(string)
	escSub   event.Subscription
	clickSub event.Subscription

	validityState

	name     string
	disabled bool
}

var (
	_ Element         = (*SelectElement)(nil)
	_ dom.FormControl = (*SelectElement)(nil)
)

// NewSelect creates a new SelectElement owned by doc.
func NewSelect(doc dom.Document, children ...any) *SelectElement {
	s := &SelectElement{}
	el := newStorage(doc, "select", s)
	s.initBase(
		el,
		s,
		elementStyles{
			Default:   &defaultSelectStyle,
			Intrinsic: &intrinsicSelectStyle,
		},
	)
	validity.Bind(&s.validityState, s, s.validityControl)
	validity.Watch(&s.validityState)

	// UA Shadow Subtree: Trigger Button. We force DisplayFlex here via selectButtonStyle
	// so that the text is left-aligned and the chevron is right-aligned.
	s.uaText = NewText(doc, "Select...")
	textContainer := NewBox(doc)
	textContainer.AppendChild(s.uaText)

	chevron := NewBox(doc)
	chevron.AppendChild(NewText(doc, "▼"))
	chevron.Style(style.S().Flex(0, 0))

	s.uaButton = NewButton(doc, textContainer, chevron).Style(selectButtonStyle)
	uaRoot := &uaSelectRoot{}
	uaRoot.elementStorage = internaldom.NewElement(doc, "ua-select-root", uaRoot)
	uaRoot.AppendChild(s.uaButton)
	internaldom.AttachUARoot(el, uaRoot)

	s.processSelectChildren(children)

	s.wireEvents()
	s.syncValue()

	return s
}

// AppendChild overrides dom.Element.AppendChild to sync select options.
func (s *SelectElement) AppendChild(child dom.Node) dom.Node {
	res := s.elementStorage.AppendChild(child)
	if opt, ok := child.(*OptionElement); ok {
		s.options = append(s.options, opt)
		s.syncValue()
	}
	return res
}

// RemoveChild overrides dom.Element.RemoveChild to sync select options.
func (s *SelectElement) RemoveChild(child dom.Node) dom.Node {
	res := s.elementStorage.RemoveChild(child)
	if opt, ok := child.(*OptionElement); ok {
		for i, o := range s.options {
			if o == opt {
				s.options = collections.DeleteAt(s.options, i)
				break
			}
		}
		s.syncValue()
	}
	return res
}

func (s *SelectElement) processSelectChildren(children []any) {
	for _, child := range children {
		if child == nil {
			continue
		}
		switch v := child.(type) {
		case *OptionElement:
			s.options = append(s.options, v)
		case []*OptionElement:
			s.options = append(s.options, v...)
		case []any:
			s.processSelectChildren(v)
		case style.Style:
			s.SetStyle(s.RawStyle().Merge(v))
		case dom.Node:
			// If it's a node but not an OptionElement, add it to the group's metadata
			// if it wraps one, otherwise ignore or handle as public child.
			//
			// We do NOT add options to the public children list to avoid
			// rendering them in the main flow.
			if opt, ok := v.(*OptionElement); ok {
				s.options = append(s.options, opt)
			}
		default:
			// Strings and other types are ignored for Select unless they are options.
		}
	}
}

// Select creates a new SelectElement with the given children.
func Select(children ...any) *SelectElement {
	return NewSelect(orphanDocument, children...)
}

// Value returns the currently selected value.
func (s *SelectElement) Value() any {
	return s.value
}

// WithName sets the form control name and returns the SelectElement.
func (s *SelectElement) WithName(name string) *SelectElement {
	s.assertMutable()
	s.name = name
	return s
}

// Name returns the form control name.
func (s *SelectElement) Name() string {
	return s.name
}

// SetValue updates the selected value and updates the trigger button text.
func (s *SelectElement) SetValue(value string) *SelectElement {
	return s.setValue(value, false)
}

// setValue selects value. A user choice dispatches input before change.
func (s *SelectElement) setValue(value string, user bool) *SelectElement {
	s.assertMutable()
	if s.value == value {
		return s
	}
	s.value = value
	s.syncValue()
	s.emitChange(user)
	return s
}

// SetOptions updates the list of options available in the dropdown.
func (s *SelectElement) SetOptions(options []*OptionElement) *SelectElement {
	s.assertMutable()
	s.options = options
	s.syncValue()
	return s
}

// OnChange sets a callback to be invoked when the selection changes.
func (s *SelectElement) OnChange(fn func(string)) *SelectElement {
	s.onChange = fn
	return s
}

func (s *SelectElement) wireEvents() {
	s.OnEvent(event.EventClick, func(e event.Event) {
		if s.IsDisabled() {
			return
		}
		if s.isOpen {
			s.closeDropdown()
		} else {
			s.openDropdown(e)
		}
	})
	s.OnEvent(event.EventMouseDown, func(e event.Event) {
		if s.IsDisabled() {
			return
		}
		if me, ok := e.(*event.MouseEvent); ok && me.Button == event.ButtonLeft {
			s.uaButton.SetActive(true)
			s.Focus()
			if doc := s.OwnerDocument(); doc != nil {
				doc.Selection().RemoveAllRanges()
			}
			e.PreventDefault()
		}
	})
	s.OnEvent(event.EventMouseUp, func(e event.Event) {
		if s.IsDisabled() {
			return
		}
		s.uaButton.SetActive(false)
	})
	s.OnEvent(event.EventKeyDown, func(e event.Event) {
		if s.IsDisabled() {
			return
		}
		if ke, ok := e.(*event.KeyEvent); ok {
			if ke.MatchString("up") || ke.MatchString("down") {
				s.openDropdown(e)
				e.PreventDefault()
				e.StopPropagation()
			} else if ke.MatchString(" ") || ke.MatchString("enter") {
				s.openDropdown(e)
				e.PreventDefault()
				e.StopPropagation()
			}
		}
	})
}

func (s *SelectElement) syncValue() {
	text := ""
	found := false
	for _, opt := range s.options {
		if opt.value == s.value {
			text = opt.text
			found = true
			break
		}
	}
	if !found {
		if s.value == "" {
			text = "Select..."
		} else {
			text = s.value
		}
	}
	s.uaText.SetData(text)
}

func (s *SelectElement) openDropdown(trigger event.Event) {
	if s.isOpen {
		return
	}

	doc := s.OwnerDocument()
	if doc == nil {
		return
	}

	// Calculate width from Select element
	width := style.Cells(25)
	if rect, ok := s.GetBoundingClientRect(); ok {
		width = style.Cells(int(max(25, rect.Size.Width)))
	}

	// Create menu content
	content := Box().Style(selectDropdownBaseStyle.
		Width(width).
		PositionArea(style.PositionAreaBottomStart).
		PositionTryFallbacks(style.AnchorFallbackFlipBlock))
	content.ScrollbarY(true)

	for _, opt := range s.options {
		btn := Button(" " + opt.text).WithClass("select-option").Style(selectOptionButtonStyle)
		btn.OnEvent(event.EventClick, func(e event.Event) {
			s.selectOption(opt)
		})
		content.AddChild(btn)
	}

	s.menu = content
	s.isOpen = true
	content.SetPopover(dom.PopoverManual)
	doc.AppendChild(content)
	_ = content.ShowPopover(dom.PopoverOptions{Source: s})

	autofocus := content.FirstChild()
	if s.value != "" {
		i := 0
		for child := range content.ChildNodes() {
			if s.options[i].value == s.value {
				autofocus = child

				break
			}
			i++
		}
	}

	doc.PushScope(&dom.FocusScope{
		Root:      s.menu,
		Autofocus: autofocus.(dom.Element),
	})

	// Handle initial navigation if opened via arrow keys
	if ke, ok := trigger.(*event.KeyEvent); ok {
		if ke.MatchString("down") {
			if s.value != "" {
				doc.FocusNext()
			}
		} else if ke.MatchString("up") {
			doc.FocusPrev()
		}
	}

	s.watchDropdown(doc)
}

func (s *SelectElement) watchDropdown(doc dom.Document) {
	// Add global escape listener to close dropdown
	s.escSub = doc.AddEventListener(event.EventKeyDown, func(e event.Event) {
		ke, ok := e.(*event.KeyEvent)
		if !ok {
			return
		}
		switch {
		case ke.MatchString("esc"):
			s.closeDropdown()
			e.PreventDefault()
			e.StopPropagation()
		case ke.MatchString("up"):
			doc.FocusPrev()
			e.PreventDefault()
			e.StopPropagation()
		case ke.MatchString("down"):
			doc.FocusNext()
			e.PreventDefault()
			e.StopPropagation()
		case ke.MatchString("enter") || ke.MatchString(" "):
			btn, ok := doc.ActiveElement().(*ButtonElement)
			if ok && doc.IsElementFocused(btn) {
				click := event.NewMouseEvent(event.EventClick, geom.Point{}, event.ButtonLeft, 0)
				btn.fire(click)
				e.PreventDefault()
				e.StopPropagation()
			}
		}
	}, event.Capture())

	// Add global click listener to close dropdown
	s.clickSub = doc.AddEventListener(event.EventMouseDown, func(e event.Event) {
		me := e.(*event.MouseEvent)
		target, ok := me.Target().(dom.Node)
		if !ok {
			return
		}
		// If click is outside the overlay and not on the select itself, close.
		if !s.Contains(target) && !s.menu.Contains(target) {
			s.closeDropdown()
		}
	}, event.Capture())
}

func (s *SelectElement) selectOption(opt *OptionElement) {
	s.setValue(opt.value, true)
	s.closeDropdown()
}

func (s *SelectElement) closeDropdown() {
	if !s.isOpen {
		return
	}
	s.isOpen = false
	if s.escSub != nil {
		s.escSub.Cancel()
		s.escSub = nil
	}
	if s.clickSub != nil {
		s.clickSub.Cancel()
		s.clickSub = nil
	}

	doc := s.OwnerDocument()
	if doc == nil {
		return
	}

	doc.RemoveChild(s.menu)
	s.menu = nil

	doc.PopScope()
	s.uaButton.Focus()
}

// emitChange dispatches change. User choices dispatch input first.
func (s *SelectElement) emitChange(user bool) {
	if s.onChange != nil {
		s.onChange(s.value)
	}
	if user {
		s.fire(event.NewInput(s.value))
	}
	s.fire(event.NewChange(s.value))
	if d := internaldom.AsDirty(s); d != nil {
		d.MarkNeedsSync()
	}
}

func (s *SelectElement) SetData(data string) {
	s.uaText.SetData(data)
}

func (s *SelectElement) IsDisabled() bool { return s.disabled }
func (s *SelectElement) SetDisabled(v bool) {
	s.assertMutable()
	if s.disabled == v {
		return
	}
	s.disabled = v
	if d := internaldom.AsDirtyElement(s.elementStorage); d != nil {
		d.MarkStyleDirty()
	}
}
func (s *SelectElement) Disabled(v bool) *SelectElement {
	s.SetDisabled(v)
	return s
}
