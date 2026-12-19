//go:build darwin

package appkit

import (
	"errors"
	"sync"
	"sync/atomic"

	"github.com/ebitengine/purego/objc"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/menu"
	"github.com/masterkeysrd/kite/core/mouse"
	"github.com/masterkeysrd/kite/core/tray"
	"github.com/masterkeysrd/kite/internal/darwin/foundation"
)

const statusBarIconLogicalHeight = 18.0

func SystemStatusBar() StatusBar {
	if EnsureInitialized() != nil {
		return StatusBar{}
	}
	return StatusBar{foundation.Send0(clsNSStatusBar, selSystemStatusBar)}
}

func (s StatusBarButton) SetTargetID(target objc.ID) {
	foundation.Send1(s.id, selSetTarget, uintptr(target))
}

// AppKitScreenRectToTopLeft converts a Cocoa screen-space rectangle
// (bottom-left primary-screen origin, +Y up) into Kite logical screen-space
// coordinates (top-left primary-screen origin, +Y down).
func AppKitScreenRectToTopLeft(r foundation.Rect, primaryScreenHeight float64) geom.Rect {
	return geom.Rect{
		Origin: geom.Point{
			X: float32(r.Origin.X),
			Y: float32(primaryScreenHeight - (r.Origin.Y + r.Size.Height)),
		},
		Size: geom.Size{
			Width:  float32(r.Size.Width),
			Height: float32(r.Size.Height),
		},
	}
}

// StatusItem implements [tray.Tray] backed by an AppKit NSStatusItem.
type StatusItem struct {
	mu      sync.Mutex
	handle  StatusItemHandle
	tag     int
	icon    tray.Icon
	title   string
	tooltip string
	menu    menu.Menu
	onClick func(tray.ClickEvent)
	closed  atomic.Bool
}

var _ tray.Tray = (*StatusItem)(nil)

// NewStatusItem creates a system menu bar status item on the main thread.
func NewStatusItem() (*StatusItem, error) {
	if err := EnsureInitialized(); err != nil {
		return nil, err
	}
	if !foundation.IsMainThread() {
		return nil, errors.New("appkit: NewStatusItem requires the main thread")
	}
	defer foundation.NewAutoreleasePool().Drain()

	bar := SystemStatusBar()
	if bar.IsNil() {
		return nil, errors.New("appkit: NSStatusBar.systemStatusBar unavailable")
	}
	handle := bar.StatusItemWithLength(VariableStatusItemLength)
	if handle.IsNil() {
		return nil, errors.New("appkit: failed to create NSStatusItem")
	}
	foundation.Retain(handle.ID())

	s := &StatusItem{handle: handle}
	s.tag = registerStatusItemCallback(s.handleClick)

	btn := handle.Button()
	if !btn.IsNil() {
		btn.SetTag(s.tag)
		btn.SetTargetID(menuTargetInst)
		btn.SetAction(selStatusItemClicked)
		btn.SendActionOn(EventMaskLeftMouseUp | EventMaskRightMouseUp)
	}
	return s, nil
}

func (s *StatusItem) SetIcon(icon tray.Icon) {
	s.mu.Lock()
	if s.closed.Load() {
		s.mu.Unlock()
		return
	}
	s.icon = icon
	s.mu.Unlock()
	s.requestSyncIcon()
}

func (s *StatusItem) SetTitle(title string) {
	s.mu.Lock()
	if s.closed.Load() {
		s.mu.Unlock()
		return
	}
	s.title = title
	s.mu.Unlock()
	s.requestSyncTitle()
}

func (s *StatusItem) SetTooltip(tooltip string) {
	s.mu.Lock()
	if s.closed.Load() {
		s.mu.Unlock()
		return
	}
	s.tooltip = tooltip
	s.mu.Unlock()
	s.requestSyncTooltip()
}

func (s *StatusItem) SetMenu(m menu.Menu) {
	cloned := m.Clone()
	s.mu.Lock()
	if s.closed.Load() {
		s.mu.Unlock()
		return
	}
	s.menu = cloned
	s.mu.Unlock()
}

func (s *StatusItem) OnClick(fn func(tray.ClickEvent)) {
	s.mu.Lock()
	if s.closed.Load() {
		s.mu.Unlock()
		return
	}
	s.onClick = fn
	s.mu.Unlock()
}

// Closed reports whether Close has been called.
func (s *StatusItem) Closed() bool {
	return s.closed.Load()
}

func (s *StatusItem) Close() error {
	if s.closed.Swap(true) {
		return nil
	}
	s.mu.Lock()
	s.onClick = nil
	s.menu = menu.Menu{}
	tag := s.tag
	s.tag = 0
	s.mu.Unlock()

	unregisterStatusItemCallback(tag)
	dispatchMain(s.destroyOnMainThread)
	return nil
}

func (s *StatusItem) destroyOnMainThread() {
	s.mu.Lock()
	handle := s.handle
	s.handle = StatusItemHandle{}
	s.mu.Unlock()

	if handle.IsNil() {
		return
	}
	defer foundation.NewAutoreleasePool().Drain()
	if bar := SystemStatusBar(); !bar.IsNil() {
		bar.RemoveStatusItem(handle)
	}
	handle.Release()
}

func (s *StatusItem) requestSyncIcon() {
	dispatchMain(func() {
		if s.closed.Load() {
			return
		}
		s.mu.Lock()
		icon := s.icon
		handle := s.handle
		s.mu.Unlock()
		if handle.IsNil() {
			return
		}
		btn := handle.Button()
		if btn.IsNil() {
			return
		}
		defer foundation.NewAutoreleasePool().Drain()
		if icon.Image == nil {
			btn.SetImage(Image{})
			return
		}
		b := icon.Image.Bounds()
		logicalW, logicalH := statusBarIconLogicalHeight, statusBarIconLogicalHeight
		if !b.Empty() && b.Dy() > 0 {
			logicalW = statusBarIconLogicalHeight * float64(b.Dx()) / float64(b.Dy())
		}
		nsImg := NewImageFromGoImage(icon.Image, logicalW, logicalH, icon.Template)
		if nsImg.IsNil() {
			return
		}
		btn.SetImage(nsImg)
		nsImg.Release()
	})
}

func (s *StatusItem) requestSyncTitle() {
	dispatchMain(func() {
		if s.closed.Load() {
			return
		}
		s.mu.Lock()
		title := s.title
		handle := s.handle
		s.mu.Unlock()
		if handle.IsNil() {
			return
		}
		btn := handle.Button()
		if btn.IsNil() {
			return
		}
		defer foundation.NewAutoreleasePool().Drain()
		btn.SetTitle(title)
	})
}

func (s *StatusItem) requestSyncTooltip() {
	dispatchMain(func() {
		if s.closed.Load() {
			return
		}
		s.mu.Lock()
		tooltip := s.tooltip
		handle := s.handle
		s.mu.Unlock()
		if handle.IsNil() {
			return
		}
		btn := handle.Button()
		if btn.IsNil() {
			return
		}
		defer foundation.NewAutoreleasePool().Drain()
		btn.SetToolTip(tooltip)
	})
}

func (s *StatusItem) handleClick() {
	if s.closed.Load() {
		return
	}

	btn := mouse.ButtonLeft
	if ev := SharedApplication().CurrentEvent(); !ev.IsNil() {
		switch ev.Type() {
		case EventTypeRightMouseDown, EventTypeRightMouseUp:
			btn = mouse.ButtonRight
		case EventTypeOtherMouseDown, EventTypeOtherMouseUp:
			btn = mouse.ButtonMiddle
		}
	}

	s.mu.Lock()
	onClick := s.onClick
	m := s.menu.Clone()
	s.mu.Unlock()

	if onClick != nil {
		anchor, hasAnchor := s.anchorRect()
		if btn == mouse.ButtonRight && !m.IsEmpty() {
			onClick(tray.ClickEvent{
				Button:    btn,
				Anchor:    anchor,
				HasAnchor: hasAnchor,
			})
			s.popUpMenu(m)
			return
		}
		onClick(tray.ClickEvent{
			Button:    btn,
			Anchor:    anchor,
			HasAnchor: hasAnchor,
		})
		return
	}

	if !m.IsEmpty() {
		s.popUpMenu(m)
	}
}

var (
	selSetMenu      = objc.RegisterName("setMenu:")
	selPerformClick = objc.RegisterName("performClick:")
)

func (s *StatusItem) popUpMenu(m menu.Menu) {
	if s.closed.Load() || m.IsEmpty() {
		return
	}
	s.mu.Lock()
	handle := s.handle
	s.mu.Unlock()
	if handle.IsNil() {
		return
	}
	btn := handle.Button()
	if btn.IsNil() {
		return
	}
	nsMenu, cleanup := BuildNSMenu(m, nil)
	if nsMenu.IsNil() {
		if cleanup != nil {
			cleanup()
		}
		return
	}
	defer nsMenu.Release()
	defer cleanup()

	// Temporarily attach the NSMenu to the NSStatusItem and trigger performClick:
	// so AppKit positions it natively below the menu bar (standard and notched)
	// with button highlighting and zero icon overlap, then detach so left-clicks
	// continue routing to handleClick.
	foundation.Send1(handle.ID(), selSetMenu, uintptr(nsMenu.ID()))
	foundation.Send1(btn.ID(), selPerformClick, 0)
	foundation.Send1(handle.ID(), selSetMenu, 0)
}

// AnchorRect returns the status item's current logical screen bounds in Kite
// top-left coordinates when called on the main thread.
func (s *StatusItem) AnchorRect() (geom.Rect, bool) {
	if s.closed.Load() || !foundation.IsMainThread() {
		return geom.Rect{}, false
	}
	return s.anchorRect()
}

func (s *StatusItem) anchorRect() (geom.Rect, bool) {
	s.mu.Lock()
	handle := s.handle
	s.mu.Unlock()
	if handle.IsNil() {
		return geom.Rect{}, false
	}
	btn := handle.Button()
	if btn.IsNil() {
		return geom.Rect{}, false
	}
	win := btn.Window()
	if win.IsNil() {
		return geom.Rect{}, false
	}
	screens := Screens()
	if len(screens) == 0 {
		return geom.Rect{}, false
	}
	primaryH := screens[0].Frame().Size.Height
	bounds := btn.Bounds()
	winRect := View{btn.ID()}.ConvertRectToWindow(bounds)
	screenRect := win.ConvertRectToScreen(winRect)
	return AppKitScreenRectToTopLeft(screenRect, primaryH), true
}
