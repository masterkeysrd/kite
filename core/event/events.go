package event

import (
	"math/big"
	"slices"

	"github.com/masterkeysrd/kite/core/datatransfer"
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/key"
	"github.com/masterkeysrd/kite/core/theme"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
)

// Standard event type constants.
const (
	// EventKeyDown bubbles from the focused node when a key is pressed.
	EventKeyDown EventType = "keydown"

	// EventKeyUp bubbles from the focused node when a key is released.
	EventKeyUp EventType = "keyup"

	// EventMouseDown bubbles from the node under a mouse button press.
	EventMouseDown EventType = "mousedown"

	// EventMouseUp bubbles when a mouse button is released.
	EventMouseUp EventType = "mouseup"

	// EventMouseMove bubbles when the pointer moves over a node.
	EventMouseMove EventType = "mousemove"

	// EventMouseEnter fires without bubbling when the pointer enters a subtree.
	EventMouseEnter EventType = "mouseenter"

	// EventMouseLeave fires without bubbling when the pointer leaves a subtree.
	EventMouseLeave EventType = "mouseleave"

	// EventMouseOver bubbles from the node the pointer moves onto.
	EventMouseOver EventType = "mouseover"

	// EventMouseOut bubbles from the node the pointer moves off.
	EventMouseOut EventType = "mouseout"

	// EventClick reports primary activation, including keyboard activation.
	EventClick EventType = "click"

	// EventDblClick follows the second primary click in a sequence.
	EventDblClick EventType = "dblclick"

	// EventAuxClick reports a click with a non-primary mouse button.
	EventAuxClick EventType = "auxclick"

	// EventContextMenu requests a context menu. PreventDefault suppresses it.
	EventContextMenu EventType = "contextmenu"

	// EventWheel bubbles on wheel input. PreventDefault suppresses scrolling.
	EventWheel EventType = "wheel"

	// EventFocus fires without bubbling when a node gains focus.
	EventFocus EventType = "focus"

	// EventBlur fires without bubbling when a node loses focus.
	EventBlur EventType = "blur"

	// EventFocusIn bubbles from a node gaining focus.
	EventFocusIn EventType = "focusin"

	// EventFocusOut bubbles from a node losing focus.
	EventFocusOut EventType = "focusout"

	// EventColorSchemeChange fires when the host's color scheme changes.
	EventColorSchemeChange EventType = "colorschemechange"

	// EventThemeChange fires when the host's theme changes.
	EventThemeChange EventType = "themechange"

	// EventBackdropChange fires when the host's effective backdrop changes.
	EventBackdropChange EventType = "backdropchange"

	// EventVisibilityChange fires when the host becomes visible or hidden.
	EventVisibilityChange EventType = "visibilitychange"

	// EventStateChange fires when the host's state snapshot changes.
	EventStateChange EventType = "statechange"

	// EventOpenError reports native window creation failure.
	EventOpenError EventType = "openerror"

	// EventLoad fires on the document when its host opens and stops there.
	EventLoad EventType = "load"

	// EventReadyToShow permits cancellation of the initial show after painting.
	EventReadyToShow EventType = "readytoshow"

	// EventCloseRequest asks the host to close. PreventDefault vetoes it.
	EventCloseRequest EventType = "closerequest"

	// EventClose fires when the host closes.
	EventClose EventType = "close"

	// EventResize reports host size or scale changes once per frame.
	EventResize EventType = "resize"

	// EventActivate reports that a host gained activation.
	EventActivate EventType = "activate"

	// EventDeactivate reports that a host lost activation.
	EventDeactivate EventType = "deactivate"

	// EventCanvasResize reports a change in a canvas bitmap's dimensions or mode.
	EventCanvasResize EventType = "canvasresize"

	// EventQuitRequest asks the application for its final quit vote. PreventDefault vetoes it.
	EventQuitRequest EventType = "quitrequest"

	// EventStop precedes the shutdown of remaining hosts.
	EventStop EventType = "stop"

	// EventTrayChange reports changes in app tray registrations or OS support.
	EventTrayChange EventType = "traychange"

	// EventAppMenuChange reports a change to the default application menu.
	EventAppMenuChange EventType = "appmenuchange"

	// EventChange bubbles when a control commits a value change.
	EventChange EventType = "change"

	// EventInput bubbles when the user edits a control's value.
	EventInput EventType = "input"

	// EventBeforeInput bubbles before an editable control changes. It is
	// cancelable unless it reports IsComposing.
	EventBeforeInput EventType = "beforeinput"

	// EventPaste bubbles from the paste target with read-only clipboardData.
	EventPaste EventType = "paste"

	// EventCopy bubbles when the user requests a copy of the selection.
	EventCopy EventType = "copy"

	// EventCut bubbles when the user requests a cut of the selection.
	EventCut EventType = "cut"

	// EventClipboardChange fires on a host's clipboard when the system
	// clipboard contents change while the host has system focus. It does not
	// bubble.
	EventClipboardChange EventType = "clipboardchange"

	// EventScroll reports a scroll offset change and bubbles only on a document.
	EventScroll EventType = "scroll"

	// EventSelectionChange reports a selection change without bubbling.
	EventSelectionChange EventType = "selectionchange"

	// EventReset bubbles before a form resets. PreventDefault cancels the reset.
	EventReset EventType = "reset"

	// EventSubmit bubbles when a form requests submission.
	EventSubmit EventType = "submit"

	// EventInvalid fires without bubbling on a control that fails its
	// constraints during CheckValidity or ReportValidity. PreventDefault stops
	// ReportValidity from moving focus to the control.
	EventInvalid EventType = "invalid"
)

// KeyLocation identifies a keyboard section under UI Events.
type KeyLocation = key.KeyLocation

const (
	// LocationStandard identifies ordinary keys.
	LocationStandard = key.LocationStandard
	// LocationLeft identifies left-hand modifiers.
	LocationLeft = key.LocationLeft
	// LocationRight identifies right-hand modifiers.
	LocationRight = key.LocationRight
	// LocationNumpad identifies numeric keypad keys.
	LocationNumpad = key.LocationNumpad
)

// KeyEvent is dispatched on keydown and keyup.
type KeyEvent struct {
	BaseEvent
	key.Key
	// Repeat reports an automatic repeat of a held key.
	Repeat bool
	// IsComposing means the input method owns the key's default action.
	IsComposing bool
}

var _ Event = (*KeyEvent)(nil)

// NewKeyEvent creates a KeyEvent of the given type.
func NewKeyEvent(typ EventType, k key.Key) *KeyEvent {
	return &KeyEvent{
		Key:    k,
		Repeat: k.IsRepeat,
		BaseEvent: newBase(typ, Init{
			Bubbles:    true,
			Cancelable: true,
			Composed:   true,
		}),
	}
}

// GetModifierState reports whether the named UI Events modifier was active.
func (e *KeyEvent) GetModifierState(keyArg string) bool {
	return e.Mod.ModifierState(keyArg)
}

// CtrlKey reports whether Control was held.
func (e *KeyEvent) CtrlKey() bool { return e.GetModifierState("Control") }

// ShiftKey reports whether Shift was held.
func (e *KeyEvent) ShiftKey() bool { return e.GetModifierState("Shift") }

// AltKey reports whether Alt was held.
func (e *KeyEvent) AltKey() bool { return e.GetModifierState("Alt") }

// MetaKey reports whether Meta, Super or Command was held.
func (e *KeyEvent) MetaKey() bool { return e.GetModifierState("Meta") }

// HitResult caches the hit-test result computed when a MouseEvent is
// synthesized. It is valid only for the lifetime of the event.
type HitResult struct {
	// Target is the deepest event target at the hit point.
	Target EventTarget
}

// MouseEvent is dispatched for mouse-button, move, and click events.
// Mouse events bubble except for mouseenter and mouseleave.
type MouseEvent struct {
	BaseEvent

	// Client holds viewport coordinates in the port's logical units.
	Client geom.Point
	// Screen holds screen coordinates, falling back to Client.
	Screen geom.Point
	// Local holds the coordinates local to the Target's render bounds.
	Local geom.Point
	// Buttons is the pressed-button bitmask (ButtonsPrimary, ButtonsSecondary, ...).
	Buttons MouseButtons
	// RelatedTarget is the opposite endpoint of a hover transition.
	RelatedTarget EventTarget
	// Hit is the cached hit-test result from when the event was synthesized.
	Hit HitResult
	// ClickCount counts consecutive nearby presses of the same button on
	// mousedown, mouseup, click, auxclick and dblclick. Keyboard activation is zero.
	ClickCount int
	// Button is the mouse button involved.
	Button MouseButton
	// Mods holds the active modifier keys.
	Mods Modifiers
}

var _ Event = (*MouseEvent)(nil)

// SetContextMenuDefault marks the first menu offered during contextmenu dispatch
// as the default. It opens after bubbling unless a listener calls PreventDefault.
func (m *MouseEvent) SetContextMenuDefault(open func()) {
	if m.Type() == EventContextMenu {
		internaldom.OfferDefault(&m.BaseEvent, open)
	}
}

// NewMouseEvent creates a MouseEvent of the given type.
func NewMouseEvent(
	typ EventType,
	screen geom.Point,
	button MouseButton,
	mods Modifiers,
) *MouseEvent {
	bubbles := typ != EventMouseEnter && typ != EventMouseLeave
	return &MouseEvent{
		Client: screen,
		Screen: screen,
		Button: button,
		Mods:   mods,
		BaseEvent: newBase(typ, Init{
			Bubbles:    bubbles,
			Cancelable: bubbles,
			Composed:   bubbles,
		}),
	}
}

// ClientX returns the horizontal viewport coordinate.
func (m *MouseEvent) ClientX() float32 { return m.Client.X }

// ClientY returns the vertical viewport coordinate.
func (m *MouseEvent) ClientY() float32 { return m.Client.Y }

// ScreenX returns the horizontal screen coordinate.
func (m *MouseEvent) ScreenX() float32 { return m.Screen.X }

// ScreenY returns the vertical screen coordinate.
func (m *MouseEvent) ScreenY() float32 { return m.Screen.Y }

// OffsetX returns the horizontal coordinate relative to the target.
func (m *MouseEvent) OffsetX() float32 { return m.Local.X }

// OffsetY returns the vertical coordinate relative to the target.
func (m *MouseEvent) OffsetY() float32 { return m.Local.Y }

// Detail returns the consecutive click count.
func (m *MouseEvent) Detail() int { return m.ClickCount }

// GetModifierState reports whether the named UI Events modifier was active.
func (m *MouseEvent) GetModifierState(keyArg string) bool {
	return m.Mods.ModifierState(keyArg)
}

// CtrlKey reports whether Control was held.
func (m *MouseEvent) CtrlKey() bool { return m.GetModifierState("Control") }

// ShiftKey reports whether Shift was held.
func (m *MouseEvent) ShiftKey() bool { return m.GetModifierState("Shift") }

// AltKey reports whether Alt was held.
func (m *MouseEvent) AltKey() bool { return m.GetModifierState("Alt") }

// MetaKey reports whether Meta, Super or Command was held.
func (m *MouseEvent) MetaKey() bool { return m.GetModifierState("Meta") }

// WheelDeltaMode indicates the units of all three wheel deltas.
type WheelDeltaMode uint8

const (
	// DeltaPixel measures scrolling in logical pixels.
	DeltaPixel WheelDeltaMode = iota
	// DeltaLine measures scrolling in lines.
	DeltaLine
	// DeltaPage measures scrolling in pages.
	DeltaPage
)

// WheelEvent bubbles from the pointer target on scroll wheel input.
type WheelEvent struct {
	MouseEvent
	// DeltaX is the horizontal scroll delta (positive = right).
	DeltaX float32
	// DeltaY is the vertical scroll delta (positive = down).
	DeltaY float32
	// DeltaZ is the depth scroll delta.
	DeltaZ float32
	// DeltaMode identifies the units of the scroll deltas.
	DeltaMode WheelDeltaMode
}

var _ Event = (*WheelEvent)(nil)

// NewWheelEvent creates a WheelEvent with pixel deltas.
func NewWheelEvent(screen geom.Point, dx, dy float32, mods Modifiers) *WheelEvent {
	return &WheelEvent{
		MouseEvent: *NewMouseEvent(EventWheel, screen, ButtonNone, mods),
		DeltaX:     dx,
		DeltaY:     dy,
	}
}

// FocusEvent is dispatched when an element gains or loses keyboard focus.
// "focus" and "blur" do not bubble; "focusin" and "focusout" do.
type FocusEvent struct {
	BaseEvent

	// RelatedTarget is the element losing focus (for focus event) or
	// gaining focus (for blur event), or nil if none.
	RelatedTarget EventTarget
}

var _ Event = (*FocusEvent)(nil)

// NewFocusEvent creates a FocusEvent of the given type.
func NewFocusEvent(typ EventType, related EventTarget) *FocusEvent {
	bubbles := typ == EventFocusIn || typ == EventFocusOut

	return &FocusEvent{
		RelatedTarget: internaldom.VisibleTarget(related),
		BaseEvent: newBase(typ, Init{
			Bubbles:  bubbles,
			Composed: true,
		}),
	}
}

// WindowFocusEvent is dispatched when the terminal window gains or loses focus.
type WindowFocusEvent struct {
	BaseEvent
}

var _ Event = (*WindowFocusEvent)(nil)

// NewWindowFocusEvent creates a new WindowFocusEvent.
func NewWindowFocusEvent(typ EventType) *WindowFocusEvent {
	return &WindowFocusEvent{BaseEvent: newBase(typ, Init{})}
}

// ColorSchemeEvent reports a change in the host's preferred appearance.
type ColorSchemeEvent struct {
	BaseEvent
	Scheme theme.Scheme
}

var _ Event = (*ColorSchemeEvent)(nil)

// NewColorSchemeEvent constructs a color scheme change event.
func NewColorSchemeEvent(scheme theme.Scheme) *ColorSchemeEvent {
	return &ColorSchemeEvent{
		BaseEvent: newBase(EventColorSchemeChange, Init{}),
		Scheme:    scheme,
	}
}

// VisibilityEvent is dispatched when the host window or page visibility changes.
type VisibilityEvent struct {
	BaseEvent
	Visible bool
}

var _ Event = (*VisibilityEvent)(nil)

// NewVisibilityEvent creates a VisibilityEvent.
func NewVisibilityEvent(visible bool) *VisibilityEvent {
	return &VisibilityEvent{
		BaseEvent: newBase(EventVisibilityChange, Init{}),
		Visible:   visible,
	}
}

// CloseReason says why a window is asked to close.
type CloseReason uint8

const (
	// CloseReasonUser is a close the user or the program asked for on this
	// window: the close button, Alt+F4 or a close call. It is the zero value.
	CloseReasonUser CloseReason = iota
	// CloseReasonQuit is a close that is part of an app quit.
	CloseReasonQuit
)

// String returns the reason's name.
func (r CloseReason) String() string {
	switch r {
	case CloseReasonUser:
		return "user"
	case CloseReasonQuit:
		return "quit"
	default:
		return "unknown"
	}
}

// CloseRequestEvent is dispatched at a host before it
// closes, like the browser's beforeunload. A listener refuses the close with
// PreventDefault. It does not bubble.
type CloseRequestEvent struct {
	BaseEvent
	// Reason says why the window is asked to close.
	Reason CloseReason
}

var _ Event = (*CloseRequestEvent)(nil)

// NewCloseRequestEvent creates a CloseRequestEvent for reason.
func NewCloseRequestEvent(reason CloseReason) *CloseRequestEvent {
	return &CloseRequestEvent{
		BaseEvent: newBase(EventCloseRequest, Init{Cancelable: true}),
		Reason:    reason,
	}
}

// ResizeEvent is dispatched when the terminal viewport dimensions change.
// ResizeEvent does not bubble.
type ResizeEvent struct {
	BaseEvent

	// Width is the new viewport width in columns.
	Width float32
	// Height is the new viewport height in rows.
	Height float32
}

var _ Event = (*ResizeEvent)(nil)

// NewResizeEvent creates a ResizeEvent.
func NewResizeEvent(width, height float32) *ResizeEvent {
	return &ResizeEvent{
		BaseEvent: newBase(EventResize, Init{}),
		Width:     width,
		Height:    height,
	}
}

// ChangeEvent is dispatched when the value of an input or textarea changes.
type ChangeEvent struct {
	BaseEvent
	Value string
}

var _ Event = (*ChangeEvent)(nil)

// NewChange creates a ChangeEvent.
func NewChange(value string) *ChangeEvent {
	return &ChangeEvent{
		BaseEvent: newBase(EventChange, Init{Bubbles: true}),
		Value:     value,
	}
}

// InputType names the edit an InputEvent describes, as defined by W3C Input
// Events Level 2.
type InputType string

// Standard input types.
const (
	// InputInsertText inserts typed text.
	InputInsertText InputType = "insertText"
	// InputInsertLineBreak inserts a soft line break.
	InputInsertLineBreak InputType = "insertLineBreak"
	// InputInsertParagraph inserts a paragraph break.
	InputInsertParagraph InputType = "insertParagraph"
	// InputInsertFromPaste inserts pasted content.
	InputInsertFromPaste InputType = "insertFromPaste"
	// InputInsertFromDrop inserts dropped content.
	InputInsertFromDrop InputType = "insertFromDrop"
	// InputInsertCompositionText replaces IME composition text.
	InputInsertCompositionText InputType = "insertCompositionText"
	// InputInsertReplacementText replaces text, for example after a
	// spelling correction.
	InputInsertReplacementText InputType = "insertReplacementText"
	// InputDeleteContentBackward deletes the content before the caret.
	InputDeleteContentBackward InputType = "deleteContentBackward"
	// InputDeleteContentForward deletes the content after the caret.
	InputDeleteContentForward InputType = "deleteContentForward"
	// InputDeleteWordBackward deletes the word before the caret.
	InputDeleteWordBackward InputType = "deleteWordBackward"
	// InputDeleteWordForward deletes the word after the caret.
	InputDeleteWordForward InputType = "deleteWordForward"
	// InputDeleteSoftLineBackward deletes to the start of the visual line.
	InputDeleteSoftLineBackward InputType = "deleteSoftLineBackward"
	// InputDeleteSoftLineForward deletes to the end of the visual line.
	InputDeleteSoftLineForward InputType = "deleteSoftLineForward"
	// InputDeleteHardLineBackward deletes to the start of the line.
	InputDeleteHardLineBackward InputType = "deleteHardLineBackward"
	// InputDeleteHardLineForward deletes to the end of the line.
	InputDeleteHardLineForward InputType = "deleteHardLineForward"
	// InputDeleteByCut deletes the selection moved to the clipboard.
	InputDeleteByCut InputType = "deleteByCut"
	// InputHistoryUndo undoes the previous edit.
	InputHistoryUndo InputType = "historyUndo"
	// InputHistoryRedo redoes the previously undone edit.
	InputHistoryRedo InputType = "historyRedo"
)

// InputEventInit configures an InputEvent created by a program.
type InputEventInit struct {
	// Bubbles delivers the event to ancestors after the target.
	Bubbles bool
	// Cancelable allows listeners to prevent the edit.
	Cancelable bool
	// Composed allows the event to cross a private control boundary.
	Composed bool
	// Detail is the UIEvent detail value.
	Detail int
	// Data is the inserted or composed text. It is empty for deletions and
	// line breaks.
	Data string
	// InputType names the edit.
	InputType InputType
	// IsComposing reports that an IME composition session is active.
	IsComposing bool
	// TargetRanges lists the ranges the edit affects. NewInputEvent copies it.
	TargetRanges []dom.StaticRange
	// Value is the control value the event carries.
	Value string
}

// InputEvent describes an edit to an input or textarea. The user agent
// dispatches a cancelable beforeinput before the edit and a non-cancelable
// input after it.
type InputEvent struct {
	BaseEvent
	// Detail is the UIEvent detail value.
	Detail int
	// Data is the inserted or composed text. It is empty for deletions and
	// line breaks.
	Data string
	// InputType names the edit.
	InputType InputType
	// IsComposing reports that an IME composition session is active.
	IsComposing bool
	// Value is the control value: the value before the edit on beforeinput
	// and the value after it on input.
	Value string

	targetRanges []dom.StaticRange
}

var _ Event = (*InputEvent)(nil)

// NewInputEvent creates an InputEvent of type typ. Without init the event does
// not bubble, matching the W3C constructor.
func NewInputEvent(typ EventType, init ...InputEventInit) *InputEvent {
	var cfg InputEventInit
	if len(init) > 0 {
		cfg = init[0]
	}

	return &InputEvent{
		BaseEvent: newBase(typ, Init{
			Bubbles:    cfg.Bubbles,
			Cancelable: cfg.Cancelable,
			Composed:   cfg.Composed,
		}),
		Detail:       cfg.Detail,
		Data:         cfg.Data,
		InputType:    cfg.InputType,
		IsComposing:  cfg.IsComposing,
		Value:        cfg.Value,
		targetRanges: slices.Clone(cfg.TargetRanges),
	}
}

// NewBeforeInput creates the beforeinput event the user agent dispatches
// before an edit. It is not cancelable while composing.
func NewBeforeInput(inputType InputType, data string, composing bool) *InputEvent {
	return NewInputEvent(EventBeforeInput, InputEventInit{
		Bubbles:     true,
		Cancelable:  !composing,
		Composed:    true,
		Data:        data,
		InputType:   inputType,
		IsComposing: composing,
	})
}

// NewInput creates an input event that carries only the new value.
func NewInput(value string) *InputEvent {
	return NewInputEvent(EventInput, InputEventInit{
		Bubbles:  true,
		Composed: true,
		Value:    value,
	})
}

// NewTypedInput creates the input event the user agent dispatches after an
// edit. value is the control value after the edit.
func NewTypedInput(inputType InputType, data, value string, composing bool) *InputEvent {
	return NewInputEvent(EventInput, InputEventInit{
		Bubbles:     true,
		Composed:    true,
		Data:        data,
		InputType:   inputType,
		IsComposing: composing,
		Value:       value,
	})
}

// GetTargetRanges returns a copy of the ranges the edit affects. User agent
// events never expose ranges inside a control's closed subtree, so it is empty
// for input and textarea edits and for every input event.
func (e *InputEvent) GetTargetRanges() []dom.StaticRange {
	if e.Type() == EventInput || len(e.targetRanges) == 0 {
		return []dom.StaticRange{}
	}

	return slices.Clone(e.targetRanges)
}

// ClipboardEventInit configures [NewClipboardEvent]. The zero value is a
// non-bubbling, non-cancelable, non-composed event with an empty
// DataTransfer, like the W3C constructor defaults.
type ClipboardEventInit struct {
	// Bubbles reports whether the event bubbles.
	Bubbles bool
	// Cancelable reports whether PreventDefault has an effect.
	Cancelable bool
	// Composed reports whether the event crosses a control's closed subtree.
	Composed bool
	// ClipboardData is the event's data. A nil value becomes a new empty
	// read-write DataTransfer.
	ClipboardData *datatransfer.DataTransfer
}

// ClipboardEvent is the W3C ClipboardEvent for copy, cut and paste. Events
// that author code constructs are untrusted: dispatching them never reads or
// writes the system clipboard and never edits a control.
type ClipboardEvent struct {
	BaseEvent
	clipboardData *datatransfer.DataTransfer
}

var _ Event = (*ClipboardEvent)(nil)

// NewClipboardEvent creates an untrusted ClipboardEvent of type typ. A nil
// init.ClipboardData becomes a new empty read-write DataTransfer.
func NewClipboardEvent(typ EventType, init ClipboardEventInit) *ClipboardEvent {
	data := init.ClipboardData
	if data == nil {
		data = datatransfer.New()
	}

	return &ClipboardEvent{
		clipboardData: data,
		BaseEvent: newBase(typ, Init{
			Bubbles:    init.Bubbles,
			Cancelable: init.Cancelable,
			Composed:   init.Composed,
		}),
	}
}

// ClipboardData returns the event's DataTransfer. Its mode follows the
// WHATWG drag data store: read-write for copy and cut, read-only for paste,
// and disabled once dispatch has finished.
func (e *ClipboardEvent) ClipboardData() *datatransfer.DataTransfer {
	return e.clipboardData
}

// ClipboardChangeEventInit configures [NewClipboardChangeEvent]. The zero
// value is a non-bubbling, non-cancelable, non-composed event with no types
// and a zero change ID, like the W3C constructor defaults.
type ClipboardChangeEventInit struct {
	// Bubbles reports whether the event bubbles.
	Bubbles bool
	// Cancelable reports whether PreventDefault has an effect.
	Cancelable bool
	// Composed reports whether the event crosses a control's closed subtree.
	Composed bool
	// Types lists the mandatory MIME types on the clipboard.
	Types []string
	// ChangeID is the 128-bit identifier of the clipboard change.
	ChangeID [16]byte
}

// ClipboardChangeEvent is the W3C ClipboardChangeEvent that clipboardchange
// delivers to a host's clipboard.
type ClipboardChangeEvent struct {
	BaseEvent
	types    []string
	changeID [16]byte
}

var _ Event = (*ClipboardChangeEvent)(nil)

// NewClipboardChangeEvent creates an untrusted clipboardchange event. It
// copies init.Types.
func NewClipboardChangeEvent(init ClipboardChangeEventInit) *ClipboardChangeEvent {
	return &ClipboardChangeEvent{
		types:    slices.Clone(init.Types),
		changeID: init.ChangeID,
		BaseEvent: newBase(EventClipboardChange, Init{
			Bubbles:    init.Bubbles,
			Cancelable: init.Cancelable,
			Composed:   init.Composed,
		}),
	}
}

// Types returns a copy of the MIME types on the clipboard at the change.
func (e *ClipboardChangeEvent) Types() []string {
	if e.types == nil {
		return []string{}
	}

	return slices.Clone(e.types)
}

// ChangeID returns the change identifier as a new unsigned 128-bit integer,
// like the bigint changeId attribute.
func (e *ClipboardChangeEvent) ChangeID() *big.Int {
	return new(big.Int).SetBytes(e.changeID[:])
}

// ChangeIDBytes returns the change identifier as big-endian bytes. Compare
// values of it instead of allocating with [ClipboardChangeEvent.ChangeID].
func (e *ClipboardChangeEvent) ChangeIDBytes() [16]byte { return e.changeID }

// Scrollable is implemented by render objects that handle wheel events.
// The host offers the event to scrollable ancestors until one consumes it.
type Scrollable interface {
	OnWheel(e *WheelEvent)
}

// SelectionProvider is implemented by elements that report an active text selection.
type SelectionProvider interface {
	// SelectedText returns the currently selected text, or "" if nothing is selected.
	SelectedText() string
}

// ScrollEvent is dispatched when an element's scroll offset changes.
// ScrollEvent bubbles only when dispatched on a document.
type ScrollEvent struct {
	BaseEvent
	X, Y           float32 // New absolute offset
	DeltaX, DeltaY float32 // Change from previous offset
}

var _ Event = (*ScrollEvent)(nil)

// NewScrollEvent creates a ScrollEvent with the given offset and delta.
func NewScrollEvent(x, y, dx, dy float32) *ScrollEvent {
	return &ScrollEvent{
		X:      x,
		Y:      y,
		DeltaX: dx,
		DeltaY: dy,
		BaseEvent: internaldom.NewEvent(EventScroll, internaldom.EventInit{
			DocumentBubbles: true,
		}),
	}
}

// SubmitEvent is dispatched when a form is submitted.
type SubmitEvent struct {
	BaseEvent
	FormData map[string]any
}

var _ Event = (*SubmitEvent)(nil)

// NewSubmitEvent creates a SubmitEvent.
func NewSubmitEvent(formData map[string]any) *SubmitEvent {
	return &SubmitEvent{
		FormData: formData,
		BaseEvent: newBase(EventSubmit, Init{
			Bubbles:    true,
			Cancelable: true,
		}),
	}
}

// SelectionChangeEvent is dispatched when a text selection or caret position changes.
// SelectionChangeEvent does not bubble.
type SelectionChangeEvent struct {
	BaseEvent
	Start int
	End   int
}

var _ Event = (*SelectionChangeEvent)(nil)

// NewSelectionChange creates a SelectionChangeEvent with the given byte offsets.
func NewSelectionChange(start, end int) *SelectionChangeEvent {
	return &SelectionChangeEvent{
		BaseEvent: newBase(EventSelectionChange, Init{}),
		Start:     start,
		End:       end,
	}
}
