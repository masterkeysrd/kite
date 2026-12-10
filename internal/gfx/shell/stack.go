package shell

import (
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/key"
	"github.com/masterkeysrd/kite/core/menu"
)

const (
	// SubmenuHoverDelay is how long the pointer rests on a submenu row
	// before its submenu opens.
	SubmenuHoverDelay = 150 * time.Millisecond
	// typeAheadWindow is how long typed characters keep extending the
	// type-ahead prefix.
	typeAheadWindow = time.Second
	roleMenuItem    = "menuitem"
	roleSeparator   = "separator"
	noIndex         = -1
)

type level struct {
	menu        menu.Menu
	surface     Surface
	face        dom.Element
	rows        []dom.Element
	cols        Columns
	highlighted int
	openIdx     int
	ctl         *levelCtl
}

type docHooks struct {
	keySub   event.Subscription
	mouseSub event.Subscription
}

// Stack is the menu controller: it owns one surface per menu level, the hover
// delay, keyboard navigation, type-ahead and dismissal, and asks a [Renderer]
// to draw every level and row. The same stack serves context menus, menu bars
// and menu buttons.
type Stack struct {
	p       Presenter
	r       Renderer
	onClose func()
	sibling func(delta int)

	hoverSeq atomic.Uint64

	mu      sync.Mutex
	levels  []*level
	docs    map[dom.Document]*docHooks
	typed   string
	typedAt time.Time
}

// NewStack returns a stack that draws with r on the surfaces of p. onClose
// runs once each time the whole stack closes.
func NewStack(p Presenter, r Renderer, onClose func()) *Stack {
	return &Stack{p: p, r: r, onClose: onClose, docs: make(map[dom.Document]*docHooks)}
}

// SetSibling sets the function the stack calls when left or right is pressed
// with no submenu to enter or leave. It receives -1 for left and +1 for right.
func (s *Stack) SetSibling(fn func(delta int)) { s.sibling = fn }

// IsOpen reports whether any level is showing.
func (s *Stack) IsOpen() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.levels) > 0
}

// Depth returns the number of showing levels.
func (s *Stack) Depth() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.levels)
}

// Open closes any showing levels and opens m as the root level from anchor.
func (s *Stack) Open(m menu.Menu, anchor geom.Rect, pl Placement) bool {
	s.closeFrom(0, false)
	return s.openLevel(0, m, anchor, pl)
}

// Close closes every level and runs the close callback.
func (s *Stack) Close() { s.closeFrom(0, true) }

// CloseSilently closes every level without running the close callback, for
// owners that already know the menu is going away.
func (s *Stack) CloseSilently() { s.closeFrom(0, false) }

// CloseFrom closes the levels at depth and above. Closing depth 0 closes the
// whole stack and runs the close callback.
func (s *Stack) CloseFrom(depth int) { s.closeFrom(depth, true) }

// Contains reports whether n is inside any showing level.
func (s *Stack) Contains(n dom.Node) bool {
	for _, l := range s.snapshot() {
		if within(l.face, n) {
			return true
		}
	}
	return false
}

func (s *Stack) snapshot() []*level {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]*level(nil), s.levels...)
}

func (s *Stack) openLevel(depth int, m menu.Menu, anchor geom.Rect, pl Placement) bool {
	if m.IsEmpty() {
		return false
	}
	surf, ok := s.p.Surface(depth)
	if !ok {
		return false
	}
	env := surf.Env()
	l := &level{menu: m, surface: surf, highlighted: noIndex, openIdx: noIndex}
	l.rows = make([]dom.Element, len(m.Items))
	var measure func(string, float32) float32
	if tm, ok := surf.(TextMeasurer); ok {
		measure = tm.MeasureText
	}
	l.cols = ColumnsOf(m, env.Traits.ShortcutOS, measure)
	l.ctl = &levelCtl{s: s, l: l, depth: depth}
	l.face = s.r.CreateFace(FaceProps{
		Items:      m.Items,
		Level:      depth,
		Shadow:     surf.ClientShadow(),
		Env:        env,
		Columns:    l.cols,
		Controller: l.ctl,
	})
	if l.face == nil {
		return false
	}
	s.mu.Lock()
	s.levels = append(s.levels[:min(depth, len(s.levels))], l)
	s.mu.Unlock()
	if !surf.Show(l.face, anchor, pl) {
		s.mu.Lock()
		s.levels = s.levels[:depth]
		s.mu.Unlock()
		return false
	}
	s.attach(env.Document)
	s.setHighlight(l, firstEnabled(l.menu, 0, 1))
	return true
}

func (s *Stack) attach(doc dom.Document) {
	if doc == nil {
		return
	}
	s.mu.Lock()
	if _, ok := s.docs[doc]; ok {
		s.mu.Unlock()
		return
	}
	h := &docHooks{}
	s.docs[doc] = h
	s.mu.Unlock()
	h.keySub = doc.AddEventListener(event.EventKeyDown, func(ev event.Event) {
		ke, ok := ev.(*event.KeyEvent)
		if !ok || !s.HandleKey(ke) {
			return
		}
		ke.PreventDefault()
		ke.StopPropagation()
	}, event.Capture())
	h.mouseSub = doc.AddEventListener(event.EventMouseDown, func(ev event.Event) {
		n, ok := ev.Target().(dom.Node)
		if ok && s.Contains(n) {
			return
		}
		s.Close()
	}, event.Capture())
}

func (s *Stack) detachAll() {
	s.mu.Lock()
	docs := s.docs
	s.docs = make(map[dom.Document]*docHooks)
	s.mu.Unlock()
	for _, h := range docs {
		if h.keySub != nil {
			h.keySub.Cancel()
		}
		if h.mouseSub != nil {
			h.mouseSub.Cancel()
		}
	}
}

func (s *Stack) closeFrom(depth int, notify bool) {
	s.mu.Lock()
	if depth >= len(s.levels) {
		wasEmpty := len(s.levels) == 0
		s.mu.Unlock()
		if depth == 0 && notify && !wasEmpty {
			s.finish()
		}
		return
	}
	closed := append([]*level(nil), s.levels[depth:]...)
	s.levels = s.levels[:depth]
	var parent *level
	if depth > 0 {
		parent = s.levels[depth-1]
	}
	s.mu.Unlock()
	s.hoverSeq.Add(1)
	for _, l := range slices.Backward(closed) {
		l.surface.Hide()
	}
	if parent != nil {
		idx := parent.openIdx
		parent.openIdx = noIndex
		s.refresh(parent, idx)
		s.p.Reveal(depth - 1)
		return
	}
	s.detachAll()
	if notify {
		s.finish()
	}
}

func (s *Stack) finish() {
	if s.onClose != nil {
		s.onClose()
	}
}

func (s *Stack) setHighlight(l *level, idx int) {
	prev := l.highlighted
	if prev == idx {
		return
	}
	l.highlighted = idx
	s.refresh(l, prev)
	s.refresh(l, idx)
}

func (s *Stack) refresh(l *level, idx int) {
	if idx < 0 || idx >= len(l.rows) || l.rows[idx] == nil {
		return
	}
	s.r.UpdateItem(l.rows[idx], l.ctl.ItemProps(idx))
}

func (s *Stack) hover(l *level, idx int) {
	depth := l.ctl.depth
	it := l.menu.Items[idx]
	if !it.Disabled {
		s.setHighlight(l, idx)
	}
	if it.Kind != menu.KindSubmenu || it.Disabled {
		s.hoverSeq.Add(1)
		s.closeFrom(depth+1, false)
		return
	}
	seq := s.hoverSeq.Add(1)
	time.AfterFunc(SubmenuHoverDelay, func() {
		s.p.Post(func() {
			if s.hoverSeq.Load() == seq && l.highlighted == idx {
				s.openSubmenu(l, idx)
			}
		})
	})
}

func (s *Stack) openSubmenu(l *level, idx int) {
	depth := l.ctl.depth
	s.mu.Lock()
	current := len(s.levels) > depth && s.levels[depth] == l
	showing := len(s.levels) > depth+1
	s.mu.Unlock()
	it := l.menu.Items[idx]
	if !current || it.Disabled || it.Kind != menu.KindSubmenu {
		return
	}
	if l.openIdx == idx && showing {
		return
	}
	s.closeFrom(depth+1, false)
	var anchor geom.Rect
	if row := l.rows[idx]; row != nil {
		if r, ok := row.GetBoundingClientRect(); ok {
			anchor = r
		}
	}
	prev := l.openIdx
	l.openIdx = idx
	if !s.openLevel(depth+1, it.Submenu, anchor, PlaceRight) {
		l.openIdx = noIndex
	}
	s.refresh(l, prev)
	s.refresh(l, idx)
}

func (s *Stack) activate(l *level, idx int) {
	it := l.menu.Items[idx]
	if it.Disabled || it.Kind == menu.KindSeparator {
		return
	}
	if it.Kind == menu.KindSubmenu {
		s.openSubmenu(l, idx)
		return
	}
	cb := it.OnClick
	s.Close()
	if cb != nil {
		s.p.Activate(cb)
	}
}

// HandleKey applies a navigation key to the top level and reports whether it
// consumed the key.
func (s *Stack) HandleKey(ke *event.KeyEvent) bool {
	levels := s.snapshot()
	if len(levels) == 0 {
		return false
	}
	top := levels[len(levels)-1]
	depth := len(levels) - 1
	n := len(top.menu.Items)
	switch {
	case ke.MatchString("escape"):
		if depth > 0 {
			s.closeFrom(depth, false)
		} else {
			s.Close()
		}
	case ke.MatchString("down"):
		s.setHighlight(top, firstEnabled(top.menu, top.highlighted+1, 1))
	case ke.MatchString("up"):
		start := top.highlighted - 1
		if top.highlighted < 0 {
			start = n - 1
		}
		s.setHighlight(top, firstEnabled(top.menu, start, -1))
	case ke.MatchString("home"):
		s.setHighlight(top, firstEnabled(top.menu, 0, 1))
	case ke.MatchString("end"):
		s.setHighlight(top, firstEnabled(top.menu, n-1, -1))
	case ke.MatchString("right"):
		if i := top.highlighted; i >= 0 && top.menu.Items[i].Kind == menu.KindSubmenu {
			s.openSubmenu(top, i)
		} else if s.sibling != nil {
			s.sibling(1)
		}
	case ke.MatchString("left"):
		if depth > 0 {
			s.closeFrom(depth, false)
		} else if s.sibling != nil {
			s.sibling(-1)
		}
	case ke.MatchString("enter"), ke.MatchString(" "):
		if i := top.highlighted; i >= 0 {
			s.activate(top, i)
		}
	case ke.MatchString("tab"):
	default:
		return s.typeAhead(top, ke)
	}
	return true
}

func (s *Stack) typeAhead(l *level, ke *event.KeyEvent) bool {
	if ke.Mod&(key.ModCtrl|key.ModAlt|key.ModSuper) != 0 || ke.Text == "" {
		return false
	}
	r := []rune(ke.Text)
	if len(r) != 1 || !unicode.IsPrint(r[0]) {
		return false
	}
	now := time.Now()
	if now.Sub(s.typedAt) > typeAheadWindow {
		s.typed = ""
	}
	s.typedAt = now
	s.typed += strings.ToLower(ke.Text)
	n := len(l.menu.Items)
	start := max(l.highlighted, 0)
	if len(s.typed) == 1 {
		start = (start + 1) % max(n, 1)
	}
	for k := range n {
		idx := (start + k) % n
		it := l.menu.Items[idx]
		if it.Kind == menu.KindSeparator || it.Disabled {
			continue
		}
		if strings.HasPrefix(strings.ToLower(it.Label), s.typed) {
			s.setHighlight(l, idx)
			return true
		}
	}
	return true
}

func firstEnabled(m menu.Menu, start, step int) int {
	n := len(m.Items)
	if n == 0 {
		return noIndex
	}
	if start < 0 || start >= n {
		if step < 0 {
			start = n - 1
		} else {
			start = 0
		}
	}
	for k := range n {
		idx := ((start+step*k)%n + n) % n
		it := m.Items[idx]
		if !it.Disabled && it.Kind != menu.KindSeparator {
			return idx
		}
	}
	return noIndex
}

func within(root dom.Element, n dom.Node) bool {
	return root != nil && n != nil && (dom.Node(root) == n || root.Contains(n))
}

type levelCtl struct {
	s     *Stack
	l     *level
	depth int
}

var _ Controller = (*levelCtl)(nil)

func (c *levelCtl) ItemProps(i int) ItemProps {
	l := c.l
	it := l.menu.Items[i]
	var st ItemState
	if l.highlighted == i {
		st |= ItemHighlighted
	}
	if l.openIdx == i {
		st |= ItemOpen
	}
	if it.Disabled {
		st |= ItemDisabled
	}
	if it.Checked {
		st |= ItemChecked
	}
	env := l.surface.Env()
	var shortcut string
	if it.Kind == menu.KindAction && it.Shortcut != "" {
		shortcut = menu.FormatShortcut(it.Shortcut, env.Traits.ShortcutOS)
	}
	return ItemProps{
		Item:       it,
		Index:      i,
		Shortcut:   shortcut,
		Level:      c.depth,
		State:      st,
		Env:        env,
		Columns:    l.cols,
		Controller: c,
	}
}

func (c *levelCtl) CreateItem(i int) dom.Element {
	el := c.s.r.CreateItem(c.ItemProps(i))
	if el != nil {
		c.BindItem(el, i)
	}
	return el
}

func (c *levelCtl) BindItem(el dom.Element, i int) {
	l := c.l
	if el == nil || i < 0 || i >= len(l.menu.Items) {
		return
	}
	if l.menu.Items[i].Kind == menu.KindSeparator {
		el.SetAttribute("role", roleSeparator)
		return
	}
	l.rows[i] = el
	el.SetAttribute("role", roleMenuItem)
	el.AddEventListener(event.EventMouseEnter, func(event.Event) {
		c.s.hover(l, i)
	})
	el.AddEventListener(event.EventClick, func(event.Event) {
		c.s.activate(l, i)
	})
}
