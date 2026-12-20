package chrome

import (
	"unicode"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/key"
	"github.com/masterkeysrd/kite/core/menu"
)

// BindBarItem wires entry el to item i: the dropdown, click-again-to-close,
// hover switching, keyboard navigation and the accessibility role.
func (b *MenuBar) BindBarItem(el dom.Element, i int) {
	if el == nil || i < 0 || i >= len(b.items) {
		return
	}
	for len(b.entries) < len(b.items) {
		b.entries = append(b.entries, nil)
		b.triggers = append(b.triggers, nil)
	}
	it := b.items[i]
	if it.Kind == menu.KindSeparator {
		el.SetAttribute("role", "separator")
		return
	}
	b.entries[i] = el
	el.SetAttribute("role", "menuitem")
	if !el.HasAttribute("aria-label") {
		el.SetAttribute("aria-label", b.itemProps(i).Label)
	}
	if it.Kind == menu.KindSubmenu {
		b.triggers[i] = NewMenuTrigger(el, it.Submenu, b.triggerOptions(i))
	} else {
		el.AddEventListener(event.EventClick, func(event.Event) {
			if !it.Disabled && it.OnClick != nil {
				it.OnClick()
			}
		})
	}
	el.AddEventListener(event.EventMouseEnter, func(event.Event) {
		if b.openIdx >= 0 && b.openIdx != i {
			b.openEntry(i, false)
		}
	})
	el.AddEventListener(event.EventFocus, func(event.Event) { b.setFocus(i) })
	el.AddEventListener(event.EventBlur, func(event.Event) {
		if b.focusIdx == i {
			b.setFocus(-1)
		}
	})
	el.AddEventListener(event.EventKeyDown, func(ev event.Event) {
		if ke, ok := ev.(*event.KeyEvent); ok && b.entryKey(i, ke) {
			ke.PreventDefault()
			ke.StopPropagation()
		}
	})
}

func (b *MenuBar) triggerOptions(i int) MenuTriggerOptions {
	return MenuTriggerOptions{
		Renderer:  b.opts.Menu,
		Placement: b.placement(),
		OnOpen: func() {
			prev := b.openIdx
			b.openIdx = i
			b.refresh(prev)
			b.refresh(i)
		},
		OnClose: func() {
			if b.openIdx == i {
				b.openIdx = -1
				b.refresh(i)
			}
		},
		OnSibling: func(delta int) {
			if next := b.nextEnabled(i, delta); next >= 0 {
				b.openEntry(next, true)
			}
		},
	}
}

func (b *MenuBar) setFocus(i int) {
	prev := b.focusIdx
	b.focusIdx = i
	b.refresh(prev)
	b.refresh(i)
	if prev >= 0 && i < 0 {
		b.refreshAll()
	}
}

// nextEnabled returns the closest enabled top-level menu from index from in
// direction step (1 or -1), wrapping around, or -1 when there is none.
func (b *MenuBar) nextEnabled(from, step int) int {
	n := len(b.items)
	for k := 1; k <= n; k++ {
		i := ((from+step*k)%n + n) % n
		it := b.items[i]
		if !it.Disabled && it.Kind != menu.KindSeparator && b.entries[i] != nil {
			return i
		}
	}
	return -1
}

func (b *MenuBar) openEntry(i int, focus bool) {
	if i < 0 || i >= len(b.items) || b.entries[i] == nil {
		return
	}
	it := b.items[i]
	if it.Disabled || it.Kind != menu.KindSubmenu {
		return
	}
	if focus {
		b.entries[i].Focus()
	}
	if t := b.triggers[i]; t != nil {
		t.Open()
	}
}

func (b *MenuBar) entryKey(i int, ke *event.KeyEvent) bool {
	switch {
	case ke.MatchString("down"):
		b.openEntry(i, false)
	case ke.MatchString("right"):
		b.focusEntry(b.nextEnabled(i, 1))
	case ke.MatchString("left"):
		b.focusEntry(b.nextEnabled(i, -1))
	case ke.MatchString("escape"):
		b.restoreFocus()
	default:
		if idx := b.byAccessKey(ke); idx >= 0 && ke.Mod&^key.ModShift == 0 {
			b.openEntry(idx, true)
			return true
		}
		return false
	}
	return true
}

func (b *MenuBar) focusEntry(i int) {
	if i >= 0 && b.entries[i] != nil {
		b.entries[i].Focus()
	}
}

func (b *MenuBar) byAccessKey(ke *event.KeyEvent) int {
	if !b.accessKeysOn() {
		return -1
	}
	r := unicode.ToLower(ke.Code)
	if ke.Text != "" {
		if tr := []rune(ke.Text); len(tr) == 1 {
			r = unicode.ToLower(tr[0])
		}
	}
	if r == 0 || !unicode.IsPrint(r) {
		return -1
	}
	for i, it := range b.items {
		if _, k, _ := ParseAccessKey(it.Label); k == r && !it.Disabled {
			return i
		}
	}
	return -1
}

func (b *MenuBar) toggleFocus() {
	if b.focusIdx >= 0 {
		b.restoreFocus()
		return
	}
	doc := b.doc()
	b.prevFocus = doc.ActiveElement()
	if !doc.IsElementFocused(b.prevFocus) {
		b.prevFocus = nil
	}
	b.focusEntry(b.nextEnabled(-1, 1))
}

func (b *MenuBar) restoreFocus() {
	cur := b.focusIdx
	prev := b.prevFocus
	b.prevFocus = nil
	if prev != nil && prev.IsConnected() {
		prev.Focus()

		return
	}
	if cur >= 0 && b.entries[cur] != nil {
		b.entries[cur].Blur()
	}
}

func inMenuFace(n dom.Node) bool {
	for ; n != nil; n = n.Parent() {
		if el, ok := n.(dom.Element); ok {
			if role, _ := el.Attribute("role"); role == "menu" || role == "menuitem" {
				return true
			}
		}
	}
	return false
}

func isAlt(code rune) bool { return code == key.KeyLeftAlt || code == key.KeyRightAlt }

func (b *MenuBar) listen() {
	doc := b.doc()
	if doc == nil {
		return
	}
	b.subs = append(b.subs,
		doc.AddEventListener(event.EventKeyDown, func(ev event.Event) {
			if ke, ok := ev.(*event.KeyEvent); ok && b.docKeyDown(ke) {
				ke.PreventDefault()
				ke.StopPropagation()
			}
		}, event.Capture()),
		doc.AddEventListener(event.EventMouseDown, func(ev event.Event) {
			target, _ := ev.Target().(dom.Node)
			if b.openIdx < 0 || target == nil || b.root.Contains(target) || inMenuFace(target) {
				return
			}
			if t := b.triggers[b.openIdx]; t != nil {
				t.Close()
			}
		}, event.Capture()),
		doc.AddEventListener(event.EventKeyUp, func(ev event.Event) {
			if ke, ok := ev.(*event.KeyEvent); ok {
				b.docKeyUp(ke)
			}
		}, event.Capture()),
	)
}

func (b *MenuBar) docKeyDown(ke *event.KeyEvent) bool {
	if !b.accessKeysOn() || !b.root.IsConnected() {
		return false
	}
	switch {
	case isAlt(ke.Code):
		if !b.altHeld {
			b.altHeld, b.altUsed = true, false
			b.refreshAll()
		}
		return false
	case ke.MatchString("f10"):
		b.toggleFocus()
		return true
	}
	b.altUsed = true
	if ke.Mod&key.ModAlt != 0 && ke.Mod&^(key.ModAlt|key.ModShift) == 0 {
		if idx := b.byAccessKey(ke); idx >= 0 {
			b.openEntry(idx, true)
			return true
		}
	}
	return false
}

func (b *MenuBar) docKeyUp(ke *event.KeyEvent) {
	if !isAlt(ke.Code) || !b.altHeld {
		return
	}
	tapped := !b.altUsed
	b.altHeld = false
	b.refreshAll()
	if tapped && b.accessKeysOn() && b.root.IsConnected() {
		b.toggleFocus()
	}
}
