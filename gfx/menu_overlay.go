package gfx

import (
	"runtime"
	"strconv"
	"time"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/menu"
	"github.com/masterkeysrd/kite/gfx/element"
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/internal/gfx/engine"
	"github.com/masterkeysrd/kite/kitex"
)

const contextMenuBaseZIndex = 3000

type menuOverlayPalette struct {
	barBg       style.Color
	barBorder   style.Color
	popupBg     style.Color
	popupBorder style.Border
	shadow      style.BoxShadow
	text        style.Color
	hoverStyle  style.Style
	focusStyle  style.Style
	disabledInk style.Color
	disabled    style.Style
	shortcutInk style.Color
	dividerBg   style.Color
}

func menuOverlayTheme(scheme event.ColorScheme) menuOverlayPalette {
	if scheme == event.ColorSchemeDark {
		disabledInk := style.Hex("#647c85")
		return menuOverlayPalette{
			barBg:       style.Hex("#16262d"),
			barBorder:   style.Hex("#2a4048"),
			popupBg:     style.Hex("#16262d"),
			popupBorder: style.BorderRounded(1, style.Hex("#2a4048"), 8),
			shadow:      style.BoxShadow{OffsetY: 6, Blur: 18, Color: style.RGBA(0, 0, 0, 140)},
			text:        style.Hex("#e8f1f3"),
			hoverStyle:  style.S().Background(style.Hex("#233a43")),
			focusStyle:  style.S().Background(style.Hex("#2a4954")),
			disabledInk: disabledInk,
			disabled:    style.S().Color(disabledInk).Cursor(style.CursorDefault),
			shortcutInk: style.Hex("#93aeb6"),
			dividerBg:   style.Hex("#2a4048"),
		}
	}
	disabledInk := style.Hex("#8a9ba3")
	return menuOverlayPalette{
		barBg:       style.Hex("#e5eef1"),
		barBorder:   style.Hex("#bdd0d8"),
		popupBg:     style.White,
		popupBorder: style.BorderRounded(1, style.Hex("#c9d9df"), 8),
		shadow:      style.BoxShadow{OffsetY: 6, Blur: 18, Color: style.RGBA(23, 52, 64, 64)},
		text:        style.Hex("#111827"),
		hoverStyle:  style.S().Background(style.Hex("#d5e5ea")),
		focusStyle:  style.S().Background(style.Hex("#c6dce3")),
		disabledInk: disabledInk,
		disabled:    style.S().Color(disabledInk).Cursor(style.CursorDefault),
		shortcutInk: style.Hex("#556b74"),
		dividerBg:   style.Hex("#d6e0e4"),
	}
}

type menuRowEntry struct {
	item menu.Item
	btn  *element.ButtonElement
}

type menuPopupLevel struct {
	overlay    *element.ViewElement
	entries    []menuRowEntry
	focused    int
	openSubIdx int
	anchorX    float32
	anchorY    float32
}

type contextMenuSession struct {
	eng      *Engine
	doc      dom.Document
	levels   []*menuPopupLevel
	keySub   event.Subscription
	clickSub event.Subscription
	closed   bool
}

// AttachContextMenuFallback registers Kite's built-in overlay popup renderer as
// the context menu fallback handler on eng.
//
// [Window], [TrayPanel], and [App] attach this fallback automatically; call
// AttachContextMenuFallback directly only when building a [Headless] or [Custom]
// host that should render context menus with Kite's overlay UI.
func AttachContextMenuFallback(eng *Engine) {
	if eng == nil {
		return
	}
	var active *contextMenuSession
	engine.ConfigureMenuHost(eng, func(h *engine.MenuHost) {
		h.OnContextMenuFallback = func(m menu.Menu, x, y float32) {
			if active != nil {
				active.closeUIOnly()
				active = nil
			}
			if len(m.Items) == 0 {
				eng.CloseContextMenu()
				return
			}
			active = openContextMenuSession(eng, m, x, y)
		}
		h.OnContextMenuClose = func() {
			if active != nil {
				active.closeUIOnly()
				active = nil
			}
		}
	})
}

func openContextMenuSession(eng *Engine, m menu.Menu, x, y float32) *contextMenuSession {
	doc := eng.Document()
	s := &contextMenuSession{
		eng: eng,
		doc: doc,
	}
	s.pushLevel(m, max(0, x), max(0, y))
	s.keySub = doc.AddEventListener(event.EventKeyDown, s.handleKeyDown, event.Capture())
	s.clickSub = doc.AddEventListener(event.EventMouseDown, s.handleMouseDown, event.Capture())
	return s
}

func (s *contextMenuSession) pushLevel(m menu.Menu, x, y float32) {
	levelIdx := len(s.levels)
	pal := menuOverlayTheme(s.eng.ColorScheme())
	popupStyle := style.S().
		Display(style.DisplayFlex).
		FlexDirection(style.FlexColumn).
		MinWidth(style.Px(220)).
		Padding(4).
		MarginLeft(max(0, x)).
		MarginTop(max(0, y)).
		Background(pal.popupBg).
		Color(pal.text).
		Border(pal.popupBorder).
		BoxShadow(pal.shadow)

	popup := element.NewView(s.doc)
	popup.SetStyle(popupStyle)
	popup.SetRole("menu")
	if levelIdx == 0 {
		popup.SetID("kite-context-menu")
	} else {
		popup.SetID("kite-context-submenu-" + strconv.Itoa(levelIdx))
	}

	level := &menuPopupLevel{
		overlay:    popup,
		focused:    -1,
		openSubIdx: -1,
		anchorX:    x,
		anchorY:    y,
	}

	hasIcons := menuHasIcons(m)
	hasChecks := menuHasChecks(m)
	rightColW := menuRightColumnWidth(m)
	for _, rawItem := range m.Items {
		it := rawItem
		if it.Kind == menu.KindSeparator {
			sep := element.NewView(s.doc)
			sep.SetStyle(style.S().
				Height(style.Px(1)).
				Margin(4, 0).
				Background(pal.dividerBg))
			sep.SetRole("separator")
			popup.AppendChild(sep)
			continue
		}

		entryIdx := len(level.entries)
		row := buildMenuItemButton(s.doc, it, pal, hasChecks, hasIcons, rightColW)
		row.OnEvent(event.EventClick, func(e event.Event) {
			if it.Disabled {
				return
			}
			if it.Kind == menu.KindSubmenu {
				s.openSubmenu(levelIdx, entryIdx, row, it.Submenu)
				return
			}
			cb := it.OnClick
			s.close()
			if cb != nil {
				cb()
			}
		})
		row.OnEvent(event.EventMouseEnter, func(event.Event) {
			level.focused = entryIdx
			row.Focus()
			if it.Kind == menu.KindSubmenu && !it.Disabled {
				s.openSubmenu(levelIdx, entryIdx, row, it.Submenu)
			} else {
				s.popTo(levelIdx)
			}
		})

		level.entries = append(level.entries, menuRowEntry{item: it, btn: row})
		popup.AppendChild(row)
	}

	s.levels = append(s.levels, level)
	s.doc.ShowOverlay(popup, contextMenuBaseZIndex+levelIdx)
	s.doc.AppendChild(popup)

	first := level.firstEnabled(0, 1)
	level.focused = first
	var autofocus dom.Element
	if first >= 0 {
		autofocus = level.entries[first].btn
	}
	s.doc.PushScope(&dom.FocusScope{Root: popup, Autofocus: autofocus})
	if first >= 0 {
		level.entries[first].btn.Focus()
	}
}

func menuHasIcons(m menu.Menu) bool {
	for _, it := range m.Items {
		if it.Kind != menu.KindSeparator && it.Icon.Image != nil {
			return true
		}
	}
	return false
}

func menuHasChecks(m menu.Menu) bool {
	for _, it := range m.Items {
		if it.Kind != menu.KindSeparator && it.Checked {
			return true
		}
	}
	return false
}

func estimateShortcutWidth(s string) float32 {
	var est float32
	for _, r := range s {
		switch r {
		case '⌘', '⇧', '⌥', '⌃':
			est += 10.5
		case 'i', 'l', 'I', 'j', 't', 'r', 'f', '!', '.', ',', ':', ';', '|', ' ':
			est += 3.6
		case 'c', 's', 'z', 'v', 'x', 'k', '1', '-', '/':
			est += 5.6
		case 'M', 'W':
			est += 9.5
		default:
			if r >= 'A' && r <= 'Z' {
				est += 7.2
			} else {
				est += 6.4
			}
		}
	}
	return est + 2
}

// menuRightColumnWidth returns the reserved right-column width (in logical px)
// for a menu's shortcuts and submenu chevrons so all shortcuts left-align in
// their own column and long titles never intrude into it. Returns 0 when no
// item in m has a shortcut or submenu.
func menuRightColumnWidth(m menu.Menu) float32 {
	var maxW float32
	for _, it := range m.Items {
		if it.Kind == menu.KindSeparator {
			continue
		}
		if it.Kind == menu.KindSubmenu {
			maxW = max(maxW, 12)
			continue
		}
		if it.Shortcut != "" {
			if formatted := menu.FormatShortcut(it.Shortcut, runtime.GOOS); formatted != "" {
				maxW = max(maxW, estimateShortcutWidth(formatted))
			}
		}
	}
	return maxW
}

func buildMenuItemButton(doc dom.Document, it menu.Item, pal menuOverlayPalette, reserveCheck, reserveIcon bool, rightColW float32) *element.ButtonElement {
	row := element.NewButton(doc)
	row.SetRole("menuitem")
	row.SetDisabled(it.Disabled)
	if it.ID != "" {
		row.SetID("kite-ctx-item-" + it.ID)
	}

	hover := pal.hoverStyle
	focus := pal.focusStyle
	disabled := pal.disabled
	rowStyle := style.S().
		Display(style.DisplayFlex).
		FlexDirection(style.FlexRow).
		AlignItems(style.AlignCenter).
		JustifyContent(style.JustifyBetween).
		Gap(24).
		Width(style.Percent(100)).
		Padding(7, 12).
		FontSize(13).
		Color(pal.text).
		Border(style.BorderRounded(0, style.Transparent, 5)).
		Cursor(style.CursorPointer).
		Hover(&hover).
		Focus(&focus).
		Disabled(&disabled)
	if it.Disabled {
		rowStyle = rowStyle.Color(pal.disabledInk).Cursor(style.CursorDefault)
	}
	row.SetStyle(rowStyle)

	left := element.NewView(doc)
	left.SetStyle(style.S().
		Display(style.DisplayFlex).
		FlexDirection(style.FlexRow).
		AlignItems(style.AlignCenter).
		Flex(1, 0, style.Auto()).
		Gap(6))

	if reserveCheck {
		check := element.NewView(doc)
		check.SetStyle(style.S().Width(style.Px(14)))
		if it.Checked {
			check.AppendChild(element.NewText(doc, "✓"))
		}
		left.AppendChild(check)
	}

	if reserveIcon {
		if it.Icon.Image != nil {
			img := element.NewImage(doc, it.Icon.Image)
			img.SetStyle(style.S().Width(style.Px(14)).Height(style.Px(14)))
			left.AppendChild(img)
		} else {
			spacer := element.NewView(doc)
			spacer.SetStyle(style.S().Width(style.Px(14)).Height(style.Px(14)))
			left.AppendChild(spacer)
		}
	}

	label := element.NewText(doc, it.Label)
	label.SetStyle(style.S().WhiteSpace(style.WhiteSpaceNoWrap))
	left.AppendChild(label)
	row.AppendChild(left)

	if rightColW > 0 {
		right := element.NewView(doc)
		rightStyle := style.S().
			Display(style.DisplayFlex).
			FlexDirection(style.FlexRow).
			AlignItems(style.AlignCenter).
			MinWidth(style.Px(rightColW)).
			WhiteSpace(style.WhiteSpaceNoWrap)
		if it.Kind == menu.KindSubmenu {
			rightStyle = rightStyle.JustifyContent(style.JustifyEnd)
			arrow := element.NewText(doc, "›")
			arrow.SetStyle(style.S().Color(pal.shortcutInk).FontSize(14))
			right.AppendChild(arrow)
		} else if it.Shortcut != "" {
			rightStyle = rightStyle.JustifyContent(style.JustifyStart)
			if formatted := menu.FormatShortcut(it.Shortcut, runtime.GOOS); formatted != "" {
				sc := element.NewText(doc, formatted)
				sc.SetStyle(style.S().Color(pal.shortcutInk).FontSize(12))
				right.AppendChild(sc)
			}
		}
		right.SetStyle(rightStyle)
		row.AppendChild(right)
	}

	return row
}

func (s *contextMenuSession) openSubmenu(parentLevelIdx, entryIdx int, row *element.ButtonElement, sub menu.Menu) {
	if parentLevelIdx < 0 || parentLevelIdx >= len(s.levels) {
		return
	}
	parent := s.levels[parentLevelIdx]
	if parent.openSubIdx == entryIdx && len(s.levels) > parentLevelIdx+1 {
		return
	}
	s.popTo(parentLevelIdx)
	if len(sub.Items) == 0 {
		return
	}
	parent.openSubIdx = entryIdx

	x := parent.anchorX + 180
	y := parent.anchorY + float32(entryIdx)*28
	if rect, ok := row.GetBoundingClientRect(); ok && rect.Size.Width > 0 {
		x = rect.Origin.X + rect.Size.Width - 2
		y = rect.Origin.Y
	}
	s.pushLevel(sub, x, y)
}

func (s *contextMenuSession) popTo(levelIdx int) {
	for len(s.levels)-1 > levelIdx {
		s.popTopLevel()
	}
	if levelIdx >= 0 && levelIdx < len(s.levels) {
		s.levels[levelIdx].openSubIdx = -1
	}
}

func (s *contextMenuSession) popTopLevel() {
	if len(s.levels) == 0 {
		return
	}
	top := s.levels[len(s.levels)-1]
	s.levels = s.levels[:len(s.levels)-1]
	s.doc.HideOverlay(top.overlay)
	if parent := top.overlay.Parent(); parent != nil {
		parent.RemoveChild(top.overlay)
	}
	s.doc.PopScope()
	if len(s.levels) > 0 {
		parent := s.levels[len(s.levels)-1]
		parent.openSubIdx = -1
		if parent.focused >= 0 && parent.focused < len(parent.entries) {
			parent.entries[parent.focused].btn.Focus()
		}
	}
}

func (s *contextMenuSession) closeUIOnly() {
	if s.closed {
		return
	}
	s.closed = true
	if s.keySub != nil {
		s.keySub.Cancel()
		s.keySub = nil
	}
	if s.clickSub != nil {
		s.clickSub.Cancel()
		s.clickSub = nil
	}
	for len(s.levels) > 0 {
		s.popTopLevel()
	}
	s.eng.RequestFrame()
}

func (s *contextMenuSession) close() {
	s.closeUIOnly()
	s.eng.CloseContextMenu()
}

func (s *contextMenuSession) handleMouseDown(e event.Event) {
	if s.closed {
		return
	}
	target, ok := e.Target().(dom.Node)
	if !ok {
		s.close()
		return
	}
	for _, lvl := range s.levels {
		if withinNode(lvl.overlay, target) {
			return
		}
	}
	s.close()
}

func (s *contextMenuSession) handleKeyDown(e event.Event) {
	if s.closed || len(s.levels) == 0 {
		return
	}
	ke, ok := e.(*event.KeyEvent)
	if !ok {
		return
	}
	topIdx := len(s.levels) - 1
	top := s.levels[topIdx]
	handled := true

	switch {
	case ke.MatchString("escape"):
		s.close()
	case ke.MatchString("down"):
		next := top.firstEnabled(top.focused+1, 1)
		top.moveFocus(next)
	case ke.MatchString("up"):
		start := top.focused - 1
		if top.focused < 0 {
			start = len(top.entries) - 1
		}
		prev := top.firstEnabled(start, -1)
		top.moveFocus(prev)
	case ke.MatchString("home"):
		top.moveFocus(top.firstEnabled(0, 1))
	case ke.MatchString("end"):
		top.moveFocus(top.firstEnabled(len(top.entries)-1, -1))
	case ke.MatchString("right"):
		if top.focused >= 0 && top.focused < len(top.entries) {
			entry := top.entries[top.focused]
			if entry.item.Kind == menu.KindSubmenu && !entry.item.Disabled {
				s.openSubmenu(topIdx, top.focused, entry.btn, entry.item.Submenu)
			}
		}
	case ke.MatchString("left"):
		if len(s.levels) > 1 {
			s.popTopLevel()
		}
	case ke.MatchString("enter"), ke.MatchString(" "):
		if top.focused >= 0 && top.focused < len(top.entries) {
			entry := top.entries[top.focused]
			if !entry.item.Disabled {
				switch entry.item.Kind {
				case menu.KindSubmenu:
					s.openSubmenu(topIdx, top.focused, entry.btn, entry.item.Submenu)
				case menu.KindAction:
					cb := entry.item.OnClick
					s.close()
					if cb != nil {
						cb()
					}
				}
			}
		}
	default:
		handled = false
	}

	if handled {
		ke.PreventDefault()
		ke.StopPropagation()
	}
}

func (l *menuPopupLevel) firstEnabled(start, step int) int {
	n := len(l.entries)
	if n == 0 {
		return -1
	}
	if start < 0 {
		if step < 0 {
			start = n - 1
		} else {
			start = 0
		}
	}
	for k := range n {
		idx := ((start+step*k)%n + n) % n
		if !l.entries[idx].item.Disabled {
			return idx
		}
	}
	return -1
}

func (l *menuPopupLevel) moveFocus(idx int) {
	if idx >= 0 && idx < len(l.entries) {
		l.focused = idx
		l.entries[idx].btn.Focus()
	}
}

func withinNode(root dom.Element, n dom.Node) bool {
	return root != nil && n != nil && (dom.Node(root) == n || root.Contains(n))
}

// MenuBarProps configures the declarative in-window [MenuBar] component.
type MenuBarProps struct {
	ID    string
	Menu  menu.Menu
	Style style.Style
}

type refCallback func(kitex.HostNode)

func (fn refCallback) SetHostRef(n kitex.HostNode) { fn(n) }

type menuBarInteractionState struct {
	mouseDownHandled bool
	mouseDownAt      time.Time
	lastDismissIdx   int
	lastDismissAt    time.Time
}

// MenuBar renders an in-viewport horizontal menu bar with dropdown overlays for
// top-level submenus (useful on Linux, Web, and headless environments).
var MenuBar = kitex.FC("MenuBar", func(props MenuBarProps) kitex.Node {
	openIdx, setOpenIdx := kitex.UseState(-1)
	floatingActive, setFloatingActive := kitex.UseState(false)
	getDoc := UseDocument()
	barRef := kitex.UseRef[*element.ViewElement](nil)
	btnRefs := kitex.UseRef[*map[int]*element.ButtonElement](nil)
	if btnRefs.Current == nil {
		m := make(map[int]*element.ButtonElement)
		btnRefs.Current = &m
	}
	interactRef := kitex.UseRef[*menuBarInteractionState](nil)
	if interactRef.Current == nil {
		interactRef.Current = &menuBarInteractionState{lastDismissIdx: -1}
	}

	openSubmenuItem := func(idx int, it menu.Item) {
		if it.Disabled || it.Kind != menu.KindSubmenu {
			return
		}
		doc := getDoc()
		floatingEntry, hasFloating := lookupFloatingDropdown(doc)
		if hasFloating {
			anchor := (*btnRefs.Current)[idx]
			if anchor != nil {
				if ar, okA := anchor.GetBoundingClientRect(); okA {
					y := ar.Origin.Y + ar.Size.Height + 5
					if barRef.Current != nil {
						if br, okB := barRef.Current.GetBoundingClientRect(); okB {
							y = br.Origin.Y + br.Size.Height + 2
						}
					}
					dismissIdx := idx
					if floatingEntry.open(it.Submenu, ar.Origin.X, y, func() {
						interactRef.Current.mouseDownHandled = false
						interactRef.Current.lastDismissIdx = dismissIdx
						interactRef.Current.lastDismissAt = time.Now()
						setOpenIdx(-1)
						setFloatingActive(false)
					}) {
						setFloatingActive(true)
						setOpenIdx(idx)
						return
					}
				}
			}
			setFloatingActive(false)
		}
		setOpenIdx(idx)
	}

	kitex.UseEffectCleanup(func() func() {
		if openIdx() < 0 {
			return nil
		}
		doc := getDoc()
		if doc == nil {
			return nil
		}
		keySub := doc.AddEventListener(event.EventKeyDown, func(ev event.Event) {
			if ke, ok := ev.(*event.KeyEvent); ok && ke.MatchString("escape") {
				setOpenIdx(-1)
				setFloatingActive(false)
				if fe, ok := lookupFloatingDropdown(doc); ok && fe.close != nil {
					fe.close()
				}
				ke.PreventDefault()
				ke.StopPropagation()
			}
		}, event.Capture())
		clickSub := doc.AddEventListener(event.EventMouseDown, func(ev event.Event) {
			target, ok := ev.Target().(dom.Node)
			if !ok || !withinNode(barRef.Current, target) {
				setOpenIdx(-1)
				setFloatingActive(false)
				if fe, ok := lookupFloatingDropdown(doc); ok && fe.close != nil {
					fe.close()
				}
			}
		}, event.Capture())

		var hoverSubs []event.Subscription
		for i, rawItem := range props.Menu.Items {
			idx := i
			it := rawItem
			if it.Kind != menu.KindSubmenu || it.Disabled {
				continue
			}
			btn := (*btnRefs.Current)[idx]
			if btn == nil {
				continue
			}
			hoverSubs = append(hoverSubs, btn.AddEventListener(event.EventMouseEnter, func(event.Event) {
				if openIdx() < 0 || openIdx() == idx {
					return
				}
				openSubmenuItem(idx, it)
			}))
		}

		return func() {
			keySub.Cancel()
			clickSub.Cancel()
			for _, sub := range hoverSubs {
				sub.Cancel()
			}
		}
	}, openIdx(), len(props.Menu.Items))

	scheme := UseColorScheme()
	pal := menuOverlayTheme(scheme)

	barStyle := style.S().
		Display(style.DisplayFlex).
		FlexDirection(style.FlexRow).
		AlignItems(style.AlignCenter).
		Gap(4).
		Width(style.Percent(100)).
		Padding(2, 6).
		Background(pal.barBg).
		Color(pal.text).
		Border(style.Border{
			Widths: style.Edges{Bottom: 1},
			Color:  pal.barBorder,
		}).
		Merge(props.Style)

	items := make([]kitex.Node, 0, len(props.Menu.Items))
	for i, rawItem := range props.Menu.Items {
		idx := i
		it := rawItem
		if it.Kind == menu.KindSeparator {
			items = append(items, View(ViewProps{
				Role:  "separator",
				Style: style.S().Width(style.Px(1)).Height(style.Px(16)).Background(pal.dividerBg).Margin(0, 3),
			}))
			continue
		}

		hover := pal.hoverStyle
		btnStyle := style.S().
			Padding(5, 11).
			Color(pal.text).
			FontSize(13).
			Border(style.BorderRounded(0, style.Transparent, 5)).
			Hover(&hover)
		if openIdx() == idx {
			btnStyle = btnStyle.Merge(pal.focusStyle)
		}

		floatingEntry, hasFloating := lookupFloatingDropdown(getDoc())

		var dropdown kitex.Node
		if !floatingActive() && it.Kind == menu.KindSubmenu && openIdx() == idx {
			if anchor := (*btnRefs.Current)[idx]; anchor != nil {
				offsetY := float32(3)
				if barRef.Current != nil {
					if br, okB := barRef.Current.GetBoundingClientRect(); okB {
						if ar, okA := anchor.GetBoundingClientRect(); okA {
							if d := (br.Origin.Y + br.Size.Height) - (ar.Origin.Y + ar.Size.Height); d > 0 {
								offsetY = d
							}
						}
					}
				}
				dropdown = Overlay(
					OverlayProps{
						Config: element.OverlayConfig{
							Anchor:    anchor,
							Placement: geom.PlacementBottom,
							Flip:      true,
							ZIndex:    contextMenuBaseZIndex,
						},
					},
					menuBarDropdown.Props(menuBarDropdownProps{
						Menu:      it.Submenu,
						Palette:   pal,
						ZIndex:    contextMenuBaseZIndex,
						MarginTop: offsetY + 2,
						OnClose:   func() { setOpenIdx(-1) },
					}),
				)
			}
		}

		activateItem := func() {
			if it.Disabled {
				return
			}
			if it.Kind == menu.KindSubmenu {
				if openIdx() == idx {
					setOpenIdx(-1)
					setFloatingActive(false)
					if hasFloating && floatingEntry.close != nil {
						floatingEntry.close()
					}
					return
				}
				st := interactRef.Current
				if hasFloating && st.lastDismissIdx == idx && time.Since(st.lastDismissAt) < 120*time.Millisecond {
					st.lastDismissIdx = -1
					return
				}
				openSubmenuItem(idx, it)
				return
			}
			setOpenIdx(-1)
			setFloatingActive(false)
			if it.OnClick != nil {
				it.OnClick()
			}
		}

		var itemID string
		if it.ID != "" {
			itemID = "kite-menubar-item-" + it.ID
		}
		items = append(items, View(
			ViewProps{Style: style.S().Display(style.DisplayInlineBlock)},
			Button(
				ButtonProps{
					ID:       itemID,
					Role:     "menuitem",
					Disabled: it.Disabled,
					Ref: refCallback(func(n kitex.HostNode) {
						if btn, ok := n.(*element.ButtonElement); ok {
							(*btnRefs.Current)[idx] = btn
						} else if n == nil {
							delete(*btnRefs.Current, idx)
						}
					}),
					Style: btnStyle,
					OnMouseDown: func(ev *event.MouseEvent) {
						if ev.Button != event.ButtonLeft || it.Disabled || it.Kind != menu.KindSubmenu || !hasFloating {
							return
						}
						interactRef.Current.mouseDownHandled = true
						interactRef.Current.mouseDownAt = time.Now()
						activateItem()
					},
					OnPress: func() {
						if interactRef.Current.mouseDownHandled {
							recent := time.Since(interactRef.Current.mouseDownAt) < 500*time.Millisecond
							interactRef.Current.mouseDownHandled = false
							if recent {
								return
							}
						}
						activateItem()
					},
				},
				kitex.Text(it.Label),
			),
			dropdown,
		))
	}

	return View(ViewProps{
		ID:    props.ID,
		Role:  "menubar",
		Ref:   barRef,
		Style: barStyle,
	}, items...)
})

type menuBarDropdownProps struct {
	Menu       menu.Menu
	Palette    menuOverlayPalette
	ZIndex     int
	MarginTop  float32
	MarginLeft float32
	OnClose    func()
}

var menuBarDropdown kitex.Component[menuBarDropdownProps]

func init() {
	menuBarDropdown = kitex.FC("MenuBarDropdown", renderMenuBarDropdownComponent)
}

func renderMenuBarDropdownComponent(p menuBarDropdownProps) kitex.Node {
	openSubIdx, setOpenSubIdx := kitex.UseState(-1)
	rowRefs := kitex.UseRef[*map[int]*element.ButtonElement](nil)
	if rowRefs.Current == nil {
		m := make(map[int]*element.ButtonElement)
		rowRefs.Current = &m
	}

	kitex.UseEffectCleanup(func() func() {
		var subs []event.Subscription
		for i, rawItem := range p.Menu.Items {
			idx := i
			it := rawItem
			btn := (*rowRefs.Current)[idx]
			if btn == nil {
				continue
			}
			subs = append(subs, btn.AddEventListener(event.EventMouseEnter, func(event.Event) {
				if it.Kind == menu.KindSubmenu && !it.Disabled {
					setOpenSubIdx(idx)
				} else {
					setOpenSubIdx(-1)
				}
			}))
		}
		return func() {
			for _, sub := range subs {
				sub.Cancel()
			}
		}
	}, len(p.Menu.Items))

	pal := p.Palette
	panelStyle := style.S().
		Display(style.DisplayFlex).
		FlexDirection(style.FlexColumn).
		MinWidth(style.Px(220)).
		Padding(4).
		MarginTop(p.MarginTop).
		MarginLeft(p.MarginLeft).
		Background(pal.popupBg).
		Color(pal.text).
		Border(pal.popupBorder).
		BoxShadow(pal.shadow)

	hasIcons := menuHasIcons(p.Menu)
	hasChecks := menuHasChecks(p.Menu)
	rightColW := menuRightColumnWidth(p.Menu)
	children := make([]kitex.Node, 0, len(p.Menu.Items))
	for i, rawItem := range p.Menu.Items {
		idx := i
		it := rawItem
		if it.Kind == menu.KindSeparator {
			children = append(children, View(ViewProps{
				Role:  "separator",
				Style: style.S().Height(style.Px(1)).Margin(4, 0).Background(pal.dividerBg),
			}))
			continue
		}
		hover := pal.hoverStyle
		disabled := pal.disabled
		rowStyle := style.S().
			Display(style.DisplayFlex).
			FlexDirection(style.FlexRow).
			AlignItems(style.AlignCenter).
			JustifyContent(style.JustifyBetween).
			Gap(24).
			Width(style.Percent(100)).
			Padding(7, 12).
			FontSize(13).
			Color(pal.text).
			Border(style.BorderRounded(0, style.Transparent, 5)).
			Hover(&hover).
			Disabled(&disabled)
		if openSubIdx() == idx {
			rowStyle = rowStyle.Merge(pal.focusStyle)
		}

		var rowID string
		if it.ID != "" {
			rowID = "kite-menubar-item-" + it.ID
		}

		leftChildren := make([]kitex.Node, 0, 3)
		if hasChecks {
			var checkContent kitex.Node = kitex.Empty()
			if it.Checked {
				checkContent = kitex.Text("✓")
			}
			leftChildren = append(leftChildren, View(ViewProps{Style: style.S().Width(style.Px(14))}, checkContent))
		}
		if hasIcons {
			if it.Icon.Image != nil {
				leftChildren = append(leftChildren, Image(ImageProps{
					Source: it.Icon.Image,
					Style:  style.S().Width(style.Px(14)).Height(style.Px(14)),
				}))
			} else {
				leftChildren = append(leftChildren, View(ViewProps{
					Style: style.S().Width(style.Px(14)).Height(style.Px(14)),
				}))
			}
		}
		leftChildren = append(leftChildren, Text(TextProps{
			Style: style.S().WhiteSpace(style.WhiteSpaceNoWrap),
		}, kitex.Text(it.Label)))
		leftNode := View(ViewProps{
			Style: style.S().
				Display(style.DisplayFlex).
				FlexDirection(style.FlexRow).
				AlignItems(style.AlignCenter).
				Flex(1, 0, style.Auto()).
				Gap(6),
		}, leftChildren...)

		var rightNode kitex.Node
		if rightColW > 0 {
			rightStyle := style.S().
				Display(style.DisplayFlex).
				FlexDirection(style.FlexRow).
				AlignItems(style.AlignCenter).
				MinWidth(style.Px(rightColW)).
				WhiteSpace(style.WhiteSpaceNoWrap)
			var rightContent kitex.Node = kitex.Empty()
			if it.Kind == menu.KindSubmenu {
				rightStyle = rightStyle.JustifyContent(style.JustifyEnd)
				rightContent = Text(TextProps{Style: style.S().Color(pal.shortcutInk).FontSize(14)}, kitex.Text("›"))
			} else if it.Shortcut != "" {
				rightStyle = rightStyle.JustifyContent(style.JustifyStart)
				if formatted := menu.FormatShortcut(it.Shortcut, runtime.GOOS); formatted != "" {
					rightContent = Text(TextProps{Style: style.S().Color(pal.shortcutInk).FontSize(12)}, kitex.Text(formatted))
				}
			}
			rightNode = View(ViewProps{Style: rightStyle}, rightContent)
		}

		var subOverlay kitex.Node
		if it.Kind == menu.KindSubmenu && openSubIdx() == idx {
			if anchor := (*rowRefs.Current)[idx]; anchor != nil {
				subOverlay = Overlay(
					OverlayProps{
						Config: element.OverlayConfig{
							Anchor:    anchor,
							Placement: geom.PlacementRight,
							Flip:      true,
							ZIndex:    p.ZIndex + 1,
						},
					},
					menuBarDropdown.Props(menuBarDropdownProps{
						Menu:       it.Submenu,
						Palette:    pal,
						ZIndex:     p.ZIndex + 1,
						MarginLeft: -4,
						OnClose:    p.OnClose,
					}),
				)
			}
		}

		children = append(children, View(
			ViewProps{Style: style.S().Width(style.Percent(100))},
			Button(
				ButtonProps{
					ID:       rowID,
					Role:     "menuitem",
					Disabled: it.Disabled,
					Ref: refCallback(func(n kitex.HostNode) {
						if btn, ok := n.(*element.ButtonElement); ok {
							(*rowRefs.Current)[idx] = btn
						} else if n == nil {
							delete(*rowRefs.Current, idx)
						}
					}),
					Style: rowStyle,
					OnPress: func() {
						if it.Disabled {
							return
						}
						if it.Kind == menu.KindSubmenu {
							setOpenSubIdx(idx)
							return
						}
						if p.OnClose != nil {
							p.OnClose()
						}
						if it.OnClick != nil {
							it.OnClick()
						}
					},
				},
				leftNode,
				rightNode,
			),
			subOverlay,
		))
	}

	return View(ViewProps{Role: "menu", Style: panelStyle}, children...)
}
