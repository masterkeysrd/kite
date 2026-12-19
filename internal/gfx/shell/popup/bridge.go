package popup

import (
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/key"
)

// parentBridge holds the capture-phase listeners attached to the owning
// window's document while a screen-coordinate popup stack is open. They keep
// keyboard navigation working and dismiss the popup stack on click-outside
// even though the popup windows never take OS activation: keys arrive in the
// owning window, and its loop hands them straight to the stack.
type parentBridge struct {
	eng      interface{ PostMacro(func()) }
	keySub   event.Subscription
	mouseSub event.Subscription
}

var popupNavKeys = map[rune]bool{
	key.KeyUp:     true,
	key.KeyDown:   true,
	key.KeyLeft:   true,
	key.KeyRight:  true,
	key.KeyEnter:  true,
	key.KeySpace:  true,
	key.KeyEscape: true,
	key.KeyHome:   true,
	key.KeyEnd:    true,
	key.KeyTab:    true,
}

// attachParentBridge installs capture-phase key and mouse listeners on the
// owning window's document while a screen-coordinate popup stack is open. Mouse
// presses inside the window dismiss the stack (click-outside). It must run on
// the window's loop.
func (h *Manager) attachParentBridge() {
	h.mu.Lock()
	if h.closed || h.bridge != nil {
		h.mu.Unlock()
		return
	}
	bridge := &parentBridge{eng: h.p.Engine}
	h.bridge = bridge
	h.mu.Unlock()

	doc := h.p.Engine.Document()
	bridge.keySub = doc.AddEventListener(event.EventKeyDown, func(ev event.Event) {
		ke, ok := ev.(*event.KeyEvent)
		if !ok || ke.IsComposing || ke.DefaultPrevented() || !menuKeyForwarded(ke) {
			return
		}
		st := h.currentStack()
		if st == nil || !st.HandleKey(ke) {
			return
		}
		ke.PreventDefault()
		ke.StopPropagation()
	}, event.Capture())

	bridge.mouseSub = doc.AddEventListener(event.EventMouseDown, func(ev event.Event) {
		if h.parentMouseDownDismisses(ev) {
			h.CloseAll()
		}
	}, event.Capture())
}

// cancel removes the bridge's listeners on the owning window's loop, after the
// event that closed the stack finished dispatching.
func (b *parentBridge) cancel() {
	b.eng.PostMacro(func() {
		if b.keySub != nil {
			b.keySub.Cancel()
		}
		if b.mouseSub != nil {
			b.mouseSub.Cancel()
		}
	})
}

// menuKeyForwarded reports whether a key of the owning window belongs to an
// open menu: navigation keys and printable characters for type-ahead.
func menuKeyForwarded(ke *event.KeyEvent) bool {
	if popupNavKeys[ke.Code] {
		return true
	}
	return ke.Text != "" && ke.Mod&(key.ModCtrl|key.ModAlt|key.ModSuper) == 0
}

// parentMouseDownDismisses reports whether a captured mousedown inside the
// owning window should dismiss the popup stack. MenuBar top-level buttons are
// exempt: pressing a menu button while its floating dropdown is open must not
// immediately close the popup (the button's own toggle logic decides).
func (h *Manager) parentMouseDownDismisses(ev event.Event) bool {
	h.mu.Lock()
	current := !h.closed && h.bridge != nil
	h.mu.Unlock()
	if !current {
		return false
	}
	target, ok := ev.Target().(dom.Node)
	if !ok || target == nil {
		return true
	}
	for n := target; n != nil; n = n.Parent() {
		if role := nodeRole(n); role == "menubar" || role == "menuitem" {
			return false
		}
	}
	return true
}

func nodeRole(n dom.Node) string {
	if el, ok := n.(dom.Element); ok {
		role, _ := el.Attribute("role")
		return role
	}
	return ""
}

func (h *Manager) detachParentBridge() {
	h.mu.Lock()
	bridge := h.bridge
	h.bridge = nil
	h.mu.Unlock()
	if bridge != nil {
		bridge.cancel()
	}
}
