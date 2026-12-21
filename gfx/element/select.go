package element

import (
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/gfx/style"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
	"github.com/masterkeysrd/kite/internal/validity"
)

const (
	selectDefaultPlaceholder = "Select…"
	selectMenuMaxHeight      = 240
)

// OptionElement is one choice of a [SelectElement]. It is never drawn itself:
// the select shows its label in the trigger and in the open menu.
type OptionElement struct {
	elementBase[OptionElement]
	value    string
	label    string
	disabled bool
}

var (
	_ Element         = (*OptionElement)(nil)
	_ dom.Option      = (*OptionElement)(nil)
	_ dom.Disableable = (*OptionElement)(nil)
)

// NewOption creates a detached option in doc.
func NewOption(doc dom.Document, value, label string) *OptionElement {
	o := &OptionElement{value: value, label: label}
	o.initBase(newStorage(doc, "option", o), o, elementStyles{Intrinsic: &displayNoneStyle})
	o.SetRole("option")
	return o
}

// Option creates a detached option with the given value and label.
func Option(value, label string) *OptionElement {
	return NewOption(orphanDocument, value, label)
}

// Value returns the value the option selects.
func (o *OptionElement) Value() string { return o.value }

// Label returns the text shown for the option.
func (o *OptionElement) Label() string { return o.label }

// SetValue sets the value the option selects.
func (o *OptionElement) SetValue(value string) {
	o.assertMutable()
	if o.value != value {
		o.value = value
		o.changed()
	}
}

// SetLabel sets the text shown for the option.
func (o *OptionElement) SetLabel(label string) {
	o.assertMutable()
	if o.label != label {
		o.label = label
		o.changed()
	}
}

// IsDisabled reports whether the option can be chosen.
func (o *OptionElement) IsDisabled() bool { return o.disabled }

// SetDisabled sets whether the option can be chosen.
func (o *OptionElement) SetDisabled(v bool) {
	o.assertMutable()
	if o.disabled != v {
		o.disabled = v
		o.changed()
	}
}

// Disabled sets the disabled state and returns the option.
func (o *OptionElement) Disabled(v bool) *OptionElement {
	o.SetDisabled(v)
	return o
}

func (o *OptionElement) changed() {
	if s := o.selectParent(); s != nil {
		s.syncLabel()
	}
}

func (o *OptionElement) selectParent() *SelectElement {
	if p := o.Parent(); p != nil {
		s, _ := p.(*SelectElement)
		return s
	}
	return nil
}

// SelectElement lets the user pick one of several options from a menu that
// opens below it, or above it when there is no room.
//
// The trigger lives in a UA subtree (ADR-009). Clicking it, or pressing Enter,
// Space, or an arrow key while it has focus, opens the menu. The menu is an
// manual popover appended to the document with its own focus scope: Up, Down, Home and
// End move through the options, Enter or Space chooses one, and Escape, a click
// outside, or choosing closes it. OnChange runs only for choices the user makes.
type SelectElement struct {
	elementBase[SelectElement]
	validityState
	value       string
	name        string
	placeholder string
	disabled    bool
	onChange    func(string)

	label     *BoxElement
	labelNode dom.TextNode

	menu     *BoxElement
	items    []*ButtonElement
	options  []*OptionElement
	menuOpts []*OptionElement
	keySub   event.Subscription
	clickSub event.Subscription
}

var (
	_ Element         = (*SelectElement)(nil)
	_ dom.FormControl = (*SelectElement)(nil)
	_ dom.Focusable   = (*SelectElement)(nil)
	_ dom.Disableable = (*SelectElement)(nil)
	_ dom.Lifecycle   = (*SelectElement)(nil)
)

// selectStyle is the author-overridable look of a select. Each call returns a
// style with its own state overrides, so selects never share them.
func selectStyle() style.Style {
	ring, disabled := controlFocusRing, controlDisabled
	darkRing := uaDarkFocusRing
	return style.S().
		Display(style.DisplayInlineFlex).
		AlignItems(style.AlignCenter).
		JustifyContent(style.JustifyBetween).
		Width(style.Px(220)).
		Padding(7, 10).
		Background(uaFieldBg).
		Color(uaFieldText).
		Border(uaControlBorder6).
		Cursor(style.CursorPointer).
		FocusVisible(&ring).
		Disabled(&disabled).
		Media(uaDarkQuery, style.S().
			Background(uaDarkFieldBg).
			Color(uaDarkFieldText).
			Border(uaDarkControlBorder6).
			FocusVisible(&darkRing))
}

// NewSelect creates a detached select in doc. Children are [OptionElement]s.
func NewSelect(doc dom.Document, children ...any) *SelectElement {
	s := &SelectElement{}
	s.initBase(newStorage(doc, "select", s), s, elementStyles{Default: new(selectStyle())})
	validity.Bind(&s.validityState, s, s.validityControl)
	validity.Watch(&s.validityState)

	s.label = newUABox(doc, "ua-select-label", style.S().
		Flex(1))
	s.labelNode = NewTextNode(doc, "")
	s.label.AppendChild(s.labelNode)
	chevron := newUABox(doc, "ua-select-chevron", uaPlaceholderStyle.
		FontSize(10).
		MarginLeft(8))
	chevron.AppendChild(NewTextNode(doc, "▼"))
	root := doc.CreateElement("ua-select-root")
	root.AppendChild(s.label)
	root.AppendChild(chevron)
	internaldom.AttachUARoot(s, root)

	s.SetRole("combobox")
	s.SetAttribute("aria-haspopup", "listbox")
	s.SetAttribute("aria-expanded", "false")
	s.SetTabIndex(0)
	processChildren(s, children)
	s.wireEvents()
	s.syncLabel()
	return s
}

// Select creates a detached select with the given options.
func Select(children ...any) *SelectElement {
	return NewSelect(orphanDocument, children...)
}

func (s *SelectElement) wireEvents() {
	s.OnEvent(event.EventMouseDown, func(e event.Event) {
		if !s.disabled {
			focusOnMouseDown(s, e)
		}
	})
	s.OnEvent(event.EventClick, func(event.Event) {
		if s.disabled {
			return
		}
		if s.isOpen() {
			s.close(true)
		} else {
			s.open()
		}
	})
	s.OnEvent(event.EventKeyDown, func(e event.Event) {
		ke, ok := e.(*event.KeyEvent)
		if !ok || s.disabled || s.isOpen() {
			return
		}
		if ke.MatchString("down") || ke.MatchString("up") || ke.MatchString("enter") || ke.MatchString(" ") {
			s.open()
			e.PreventDefault()
			e.StopPropagation()
		}
	})
}

// AppendChild adds a child and refreshes the trigger when it is an option.
func (s *SelectElement) AppendChild(child dom.Node) dom.Node {
	res := s.elementStorage.AppendChild(child)
	s.syncLabel()
	return res
}

// InsertBefore inserts a child and refreshes the trigger when it is an option.
func (s *SelectElement) InsertBefore(newChild, ref dom.Node) dom.Node {
	res := s.elementStorage.InsertBefore(newChild, ref)
	s.syncLabel()
	return res
}

// RemoveChild removes a child and refreshes the trigger when it is an option.
func (s *SelectElement) RemoveChild(child dom.Node) dom.Node {
	res := s.elementStorage.RemoveChild(child)
	s.syncLabel()
	return res
}

func (s *SelectElement) currentOptions() []*OptionElement {
	s.options = s.options[:0]
	for c := range s.ChildNodes() {
		if o, ok := c.(*OptionElement); ok {
			s.options = append(s.options, o)
		}
	}
	return s.options
}

func (s *SelectElement) syncLabel() {
	text, placeholder := "", true
	for _, o := range s.currentOptions() {
		if o.value == s.value {
			text, placeholder = o.label, false
			break
		}
	}
	if placeholder {
		text = s.placeholder
		if text == "" {
			text = selectDefaultPlaceholder
		}
	}
	if s.labelNode.Data() != text {
		s.labelNode.SetData(text)
	}
	if placeholder {
		s.label.SetStyle(uaPlaceholderStyle)
	} else {
		s.label.SetStyle(style.S())
	}
	markDirty(s)
}

// Value returns the selected option's value, or "" when none is selected, for
// [dom.FormControl].
func (s *SelectElement) Value() any { return s.value }

// Selected returns the selected option's value, or "" when none is selected.
func (s *SelectElement) Selected() string { return s.value }

// Label returns the text the trigger shows: the selected option's label, or the
// placeholder when none is selected.
func (s *SelectElement) Label() string { return s.labelNode.Data() }

// Name returns the form control name.
func (s *SelectElement) Name() string { return s.name }

// WithName sets the form control name and returns the select.
func (s *SelectElement) WithName(name string) *SelectElement {
	s.assertMutable()
	s.name = name
	return s
}

// SetPlaceholder sets the text shown while no option is selected. An empty
// string restores the default.
func (s *SelectElement) SetPlaceholder(text string) *SelectElement {
	s.assertMutable()
	s.placeholder = text
	s.syncLabel()
	return s
}

// SetValue selects the option with the given value from code. It dispatches a
// change event but does not call the OnChange callback, which is reserved for
// the user's choices.
func (s *SelectElement) SetValue(value string) *SelectElement {
	s.assertMutable()
	if s.value == value {
		return s
	}
	s.value = value
	s.syncLabel()
	s.fire(event.NewChange(value))
	return s
}

// OnChange registers a callback that receives the value of the option the user
// chooses.
func (s *SelectElement) OnChange(fn func(string)) *SelectElement {
	s.onChange = fn
	return s
}

// IsFocusable reports whether the select can receive focus.
func (s *SelectElement) IsFocusable() bool { return !s.disabled }

// IsDisabled reports whether the select ignores input.
func (s *SelectElement) IsDisabled() bool { return s.disabled }

// SetDisabled sets whether the select ignores input. Disabling closes the menu.
func (s *SelectElement) SetDisabled(v bool) {
	s.assertMutable()
	if s.disabled == v {
		return
	}
	s.disabled = v
	if v {
		s.close(false)
	}
	markDirty(s)
}

// Disabled sets the disabled state and returns the select.
func (s *SelectElement) Disabled(v bool) *SelectElement {
	s.SetDisabled(v)
	return s
}

// IsOpen reports whether the menu is showing.
func (s *SelectElement) IsOpen() bool { return s.isOpen() }

func (s *SelectElement) isOpen() bool { return s.menu != nil }

// OnConnected is part of [dom.Lifecycle]; a select has nothing to do when it joins the tree.
func (s *SelectElement) OnConnected() {}

// OnDisconnected closes the menu when the select leaves the tree.
func (s *SelectElement) OnDisconnected() { s.close(false) }

func within(root dom.Element, n dom.Node) bool {
	return root != nil && n != nil && (dom.Node(root) == n || root.Contains(n))
}

func menuStyle(width float32) style.Style {
	return style.S().
		Display(style.DisplayFlex).
		FlexDirection(style.FlexColumn).
		Width(style.Px(width)).
		MaxHeight(style.Px(selectMenuMaxHeight)).
		OverflowY(style.OverflowAuto).
		OverflowX(style.OverflowHidden).
		Padding(4).
		Background(uaFieldBg).
		Color(uaFieldText).
		Border(style.BorderRounded(1, uaMenuBorderColor, 10)).
		BoxShadow(uaMenuShadow).
		Media(uaDarkQuery, style.S().
			Background(uaDarkFieldBg).
			Color(uaDarkFieldText).
			Border(style.BorderRounded(1, uaDarkMenuBorderColor, 10)).
			BoxShadow(uaDarkMenuShadow)).
		PositionArea(style.PositionAreaBottomStart).
		PositionTryFallbacks(style.AnchorFallbackFlipBlock)
}

func optionStyle(selected bool) style.Style {
	hover := style.S().Background(uaMenuHoverBg)
	focus := style.S().Background(uaMenuFocusBg)
	darkHover := style.S().Background(uaDarkMenuHoverBg)
	darkFocus := style.S().Background(uaDarkMenuFocusBg)
	disabled := controlDisabled
	s := style.S().
		Display(style.DisplayBlock).
		Width(style.Pct(100)).
		Flex(0, 0).
		TextAlign(style.TextAlignLeft).
		Padding(7, 10).
		Color(uaFieldText).
		Border(style.BorderRounded(0, style.Transparent, 6)).
		Hover(&hover).
		Focus(&focus).
		Disabled(&disabled)
	dark := style.S().
		Color(uaDarkFieldText).
		Hover(&darkHover).
		Focus(&darkFocus)
	if selected {
		s = s.FontWeight(style.FontWeightBold).Color(controlAccent)
		dark = dark.Color(uaDarkAccent)
	}
	return s.Media(uaDarkQuery, dark)
}

func (s *SelectElement) open() {
	doc := s.OwnerDocument()
	if doc == nil || s.isOpen() || s.disabled || !s.IsConnected() {
		return
	}
	options := s.currentOptions()
	if len(options) == 0 {
		return
	}
	options = append([]*OptionElement(nil), options...)
	s.menuOpts = options

	width := float32(220)
	if rect, ok := s.GetBoundingClientRect(); ok {
		width = rect.Size.Width
	}
	menu := newUABox(doc, "ua-select-menu", menuStyle(width))
	menu.SetRole("listbox")

	s.items = make([]*ButtonElement, len(options))
	selected := -1
	for i, option := range options {
		isSelected := option.value == s.value
		if isSelected && selected < 0 {
			selected = i
		}
		item := NewButton(doc, option.label)
		item.SetStyle(optionStyle(isSelected))
		item.SetRole("option")
		item.SetDisabled(option.disabled)
		if isSelected {
			item.SetAttribute("aria-selected", "true")
		}
		if id := s.ID(); id != "" {
			item.SetID(id + "-option-" + option.value)
		}
		item.OnEvent(event.EventClick, func(event.Event) { s.choose(option) })
		s.items[i] = item
		menu.AppendChild(item)
	}

	s.menu = menu
	if id := s.ID(); id != "" {
		menu.SetID(id + "-menu")
	}
	menu.SetPopover(dom.PopoverManual)
	s.SetAttribute("aria-expanded", "true")
	doc.AppendChild(menu)
	_ = menu.ShowPopover(dom.PopoverOptions{Source: s})

	first := s.firstEnabled(selected, 1)
	var autofocus dom.Element
	if first >= 0 {
		autofocus = s.items[first]
	}
	doc.PushScope(&dom.FocusScope{Root: s.menu, Autofocus: autofocus})

	s.keySub = doc.AddEventListener(event.EventKeyDown, s.handleMenuKey, event.Capture())
	s.clickSub = doc.AddEventListener(event.EventMouseDown, func(e event.Event) {
		n, ok := e.Target().(dom.Node)
		if ok && !within(s, n) && !within(s.menu, n) {
			s.close(false)
		}
	}, event.Capture())
}

// firstEnabled returns the index of the first enabled item at or after start,
// walking in direction step (1 or -1) and wrapping. It returns -1 when every
// item is disabled.
func (s *SelectElement) firstEnabled(start, step int) int {
	n := len(s.items)
	if n == 0 {
		return -1
	}
	if start < 0 {
		start = 0
		if step < 0 {
			start = n - 1
		}
	}
	for k := range n {
		i := ((start+step*k)%n + n) % n
		if !s.items[i].IsDisabled() {
			return i
		}
	}
	return -1
}

func (s *SelectElement) focusedIndex() int {
	doc := s.OwnerDocument()
	if doc == nil {
		return -1
	}
	current := doc.ActiveElement()
	for i, item := range s.items {
		if dom.Element(item) == current {
			return i
		}
	}
	return -1
}

func (s *SelectElement) moveFocus(index int) {
	if index >= 0 && index < len(s.items) {
		s.items[index].Focus()
	}
}

func (s *SelectElement) handleMenuKey(e event.Event) {
	ke, ok := e.(*event.KeyEvent)
	if !ok || !s.isOpen() {
		return
	}
	current := s.focusedIndex()
	handled := true
	switch {
	case ke.MatchString("escape"):
		s.close(true)
	case ke.MatchString("tab"):
		s.close(false)
		return
	case ke.MatchString("down"):
		s.moveFocus(s.firstEnabled(current+1, 1))
	case ke.MatchString("up"):
		if current < 0 {
			current = 0
		}
		s.moveFocus(s.firstEnabled(current-1, -1))
	case ke.MatchString("home"):
		s.moveFocus(s.firstEnabled(0, 1))
	case ke.MatchString("end"):
		s.moveFocus(s.firstEnabled(len(s.items)-1, -1))
	case ke.MatchString("enter"), ke.MatchString(" "):
		if current >= 0 && current < len(s.menuOpts) {
			s.choose(s.menuOpts[current])
		}
	default:
		handled = false
	}
	if handled {
		e.PreventDefault()
		e.StopPropagation()
	}
}

func (s *SelectElement) choose(option *OptionElement) {
	if option.disabled {
		return
	}
	changed := s.value != option.value
	s.value = option.value
	s.syncLabel()
	s.close(true)
	if changed {
		if s.onChange != nil {
			s.onChange(s.value)
		}
		s.fire(event.NewInput(s.value))
		s.fire(event.NewChange(s.value))
	}
}

func (s *SelectElement) close(refocus bool) {
	if !s.isOpen() {
		return
	}
	if s.keySub != nil {
		s.keySub.Cancel()
		s.keySub = nil
	}
	if s.clickSub != nil {
		s.clickSub.Cancel()
		s.clickSub = nil
	}
	menu := s.menu
	s.menu, s.items, s.menuOpts = nil, nil, nil
	s.SetAttribute("aria-expanded", "false")
	doc := s.OwnerDocument()
	if doc == nil {
		return
	}
	doc.RemoveChild(menu)
	doc.PopScope()
	if refocus {
		s.Focus()
	}
}
