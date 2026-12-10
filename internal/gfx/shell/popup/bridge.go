package popup

import (
	"time"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/key"
	"github.com/masterkeysrd/kite/internal/gfx/engine"
)

// parentBridge holds the capture-phase listeners attached to the parent
// engine's document while a screen-coordinate popup stack is open. They keep
// keyboard navigation working and dismiss the popup stack on click-outside or
// parent blur even though the popup windows never take OS activation.
type parentBridge struct {
	eng      *engine.Engine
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

func (h *Host) scheduleBlurCheck() {
	h.mu.Lock()
	if h.closed {
		h.mu.Unlock()
		return
	}
	h.blurSeq++
	seq := h.blurSeq
	var targetEng *engine.Engine
	if len(h.trayLevels) > 0 && h.trayLevels[0] != nil && h.trayLevels[0].open.Load() {
		targetEng = h.trayLevels[0].eng
	} else if len(h.levels) > 0 && h.levels[0] != nil {
		targetEng = h.levels[0].eng
	}
	h.mu.Unlock()

	if targetEng == nil {
		return
	}
	time.AfterFunc(blurCheckDelay, func() {
		targetEng.PostMacro(func() {
			h.mu.Lock()
			if h.closed || h.blurSeq != seq {
				h.mu.Unlock()
				return
			}
			anyOpen, anyFocused := false, false
			for _, pool := range [][]*popupLevel{h.levels, h.trayLevels} {
				for _, lvl := range pool {
					if lvl == nil || !lvl.open.Load() {
						continue
					}
					anyOpen = true
					anyFocused = anyFocused || lvl.focused.Load()
				}
			}
			h.mu.Unlock()
			if anyOpen && !anyFocused {
				h.CloseAll()
			}
		})
	})
}

// attachParentBridge installs capture-phase key/mouse listeners on the parent
// engine's document while a screen-coordinate popup stack is open. The popup
// windows never take OS activation, so the parent keeps keyboard focus and
// menu keys are routed to the stack. Mouse presses inside the parent dismiss
// the stack (click-outside). Calling this again for the same engine rebinds
// cleanly.
func (h *Host) attachParentBridge(eng *engine.Engine) {
	if h == nil || eng == nil {
		return
	}
	h.mu.Lock()
	if h.closed || (h.bridge != nil && h.bridge.eng == eng) {
		h.mu.Unlock()
		return
	}
	old := h.bridge
	bridge := &parentBridge{eng: eng}
	h.bridge = bridge
	h.mu.Unlock()
	if old != nil {
		old.keySub.Cancel()
		old.mouseSub.Cancel()
	}

	doc := eng.Document()
	bridge.keySub = doc.AddEventListener(event.EventKeyDown, func(ev event.Event) {
		ke, ok := ev.(*event.KeyEvent)
		if !ok || ke.DefaultPrevented() || !menuKeyForwarded(ke) {
			return
		}
		if !h.forwardParentKey(ke, bridge) {
			return
		}
		ke.PreventDefault()
		ke.StopPropagation()
	}, event.Capture())

	bridge.mouseSub = doc.AddEventListener(event.EventMouseDown, func(ev event.Event) {
		if !h.parentMouseDownDismisses(ev, bridge) {
			return
		}
		h.CloseAll()
	}, event.Capture())
}

// menuKeyForwarded reports whether a parent key belongs to an open menu:
// navigation keys and printable characters for type-ahead.
func menuKeyForwarded(ke *event.KeyEvent) bool {
	if popupNavKeys[ke.Code] {
		return true
	}
	return ke.Text != "" && ke.Mod&(key.ModCtrl|key.ModAlt|key.ModSuper) == 0
}

// forwardParentKey routes a key from the parent document to the open menu
// stack. It reports whether the stack consumed the event.
func (h *Host) forwardParentKey(ke *event.KeyEvent, bridge *parentBridge) bool {
	h.mu.Lock()
	current := !h.closed && h.bridge == bridge
	st := h.stack
	h.mu.Unlock()
	return current && st != nil && st.HandleKey(ke)
}

// parentMouseDownDismisses reports whether a captured mousedown inside the
// parent engine should dismiss the popup stack. MenuBar top-level buttons are
// exempt: pressing a menu button while its floating dropdown is open must not
// immediately close the popup (the button's own toggle logic decides).
func (h *Host) parentMouseDownDismisses(ev event.Event, bridge *parentBridge) bool {
	h.mu.Lock()
	current := !h.closed && h.bridge == bridge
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

func (h *Host) detachParentBridge() {
	h.mu.Lock()
	bridge := h.bridge
	h.bridge = nil
	h.mu.Unlock()
	if bridge == nil {
		return
	}
	bridge.keySub.Cancel()
	bridge.mouseSub.Cancel()
}
