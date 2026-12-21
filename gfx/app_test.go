package gfx_test

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/masterkeysrd/kite/core/a11y"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/key"
	"github.com/masterkeysrd/kite/core/menu"
	"github.com/masterkeysrd/kite/core/mouse"
	"github.com/masterkeysrd/kite/core/theme"
	"github.com/masterkeysrd/kite/core/tray"
	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/gfx/backend/headless"
	"github.com/masterkeysrd/kite/gfx/chrome"
	"github.com/masterkeysrd/kite/gfx/element"
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/internal/gfx/platform"
	"github.com/masterkeysrd/kite/internal/gfx/present"
	"github.com/masterkeysrd/kite/internal/gfx/runtime"
	"github.com/masterkeysrd/kite/internal/gfx/shell"
	"github.com/masterkeysrd/kite/internal/gpu"
	"github.com/masterkeysrd/kite/internal/gpu/gputest"
)

func TestAppMultiSurfaceMainWindowTrayAndAutoHeightPanel(t *testing.T) {
	d := headless.NewDriver(headless.DriverConfig{})
	b := headless.New(headless.Config{Driver: d, Caps: backend.CapPanel | backend.CapWindowSize})
	app := newMockApp(t, gfx.AppConfig{Accessory: false}, b)
	app.ObserveLoops(d.Observer(nil))
	rig := managedMenuRig{driver: d, app: app}
	mainWin := app.TestWindow(gfx.WindowConfig{
		Title:       "Main",
		Width:       640,
		Height:      480,
		Menu:        menu.New(menu.Submenu("File", menu.Item{ID: "new", Label: "New"})),
		CloseAction: gfx.CloseHide,
	})

	doc := mainWin.Document()
	body := mainWin.Body()
	var retained bool
	mainWin.AddEventListener(event.EventClose, func(event.Event) {
		retained = body != nil && mainWin.Body() == body
	})
	panel := app.TestPanel(gfx.PanelConfig{
		Hidden:     true,
		Width:      300,
		Height:     200,
		AutoHeight: gfx.HeightRange{Min: 100, Max: 250},
	})
	content := element.Box(style.S().Display(style.DisplayFlex).FlexDirection(style.FlexColumn))
	panel.Body().AppendChild(content)
	setItems := func(count int) {
		for child := content.FirstChild(); child != nil; child = content.FirstChild() {
			content.RemoveChild(child)
		}
		for range count {
			content.AppendChild(element.Box(style.S().Height(style.Px(60))))
		}
	}
	setItems(1)

	rightDelivered := make(chan struct{})
	var rightHits atomic.Int32
	tr := app.CreateTray(gfx.TrayConfig{Title: "Status"})
	toggle := tr.TogglePanel(panel)
	tr.OnClick(func(ev tray.ClickEvent) {
		toggle(ev)
		if ev.Button == mouse.ButtonRight && rightHits.Add(1) == 1 {
			close(rightDelivered)
		}
	})

	done := make(chan error, 1)
	go func() { done <- app.Run(t.Context()) }()

	for range 2 {
		select {
		case <-d.Opened():
		case <-time.After(2 * time.Second):
			t.Fatal("windows did not open")
		}
	}
	if err := d.Settle(); err != nil {
		t.Fatal(err)
	}

	// Panel starts hidden.
	if panel.State().Visible {
		t.Fatal("expected panel to start hidden")
	}

	// Left-click tray shows panel anchored at ev.Anchor and clamps auto-height to minH=100.
	memTray := tr.Tray().(*tray.MemoryTray)
	anchor := geom.Rect{Origin: geom.Point{X: 800, Y: 0}, Size: geom.Size{Width: 24, Height: 22}}
	synced := make(chan struct{})
	panel.Post(func() {
		memTray.Click(tray.ClickEvent{Button: mouse.ButtonLeft, Anchor: anchor, HasAnchor: true})
		close(synced)
	})
	<-synced

	rig.check(t, func() bool { return panel.State().Visible },
		"panel visible after tray left-click")
	mockPanelWin := d.Windows()[1]
	rig.check(t, func() bool {
		_, height := mockPanelWin.Dimensions()

		return mockPanelWin.AnchorCount() == 1 && height == 100
	}, "panel anchored and auto-sized to 100")
	if got, ok := mockPanelWin.Anchor(); !ok || got != anchor {
		t.Fatalf("expected anchor %v, got %v", anchor, got)
	}
	_, ph := mockPanelWin.Dimensions()
	if ph != 100 {
		t.Fatalf("auto-height clamped = %v, want 100", ph)
	}

	// Grow content to 3 items (180px) -> resizes panel to 180.
	resized := make(chan struct{})
	panel.Post(func() {
		setItems(3)
		close(resized)
	})
	<-resized
	rig.check(t, func() bool {
		_, h, _ := mockPanelWin.Size()
		return h == 180
	}, "panel resize to 180")

	// Grow content to 6 items (360px) -> clamps to maxH=250.
	resizedMax := make(chan struct{})
	panel.Post(func() {
		setItems(6)
		close(resizedMax)
	})
	<-resizedMax
	rig.check(t, func() bool {
		_, h, _ := mockPanelWin.Size()
		return h == 250
	}, "panel resize clamped to 250")

	sizeCallsCount := mockPanelWin.SizeCount()
	panel.RequestAnimationFrame(func(time.Time) {})
	if err := d.Settle(); err != nil {
		t.Fatal(err)
	}
	if got := mockPanelWin.SizeCount(); got != sizeCallsCount {
		t.Fatalf("expected no duplicate SetSize calls, had %d then %d", sizeCallsCount, got)
	}
	// Escape hides panel when unpinned; stays open when pinned.
	escDone := make(chan struct{})
	panel.Post(func() {
		testHost(panel).SendKey(gfx.Key{Code: 0x1b}) // Escape
		close(escDone)
	})
	<-escDone
	rig.check(t, func() bool {
		return !mockPanelWin.Visible() && !panel.State().Visible
	}, "panel hidden on Escape")

	// Pin panel and show again -> Escape must NOT hide.
	panel.SetPinned(true)
	panel.Show()
	rig.check(t, func() bool {
		shown := mockPanelWin.Pinned() && mockPanelWin.Visible()
		return shown && panel.State().Visible
	}, "pinned panel shown")
	pinDone := make(chan struct{})
	panel.Post(func() {
		testHost(panel).SendKey(gfx.Key{Code: 0x1b})
		close(pinDone)
	})
	<-pinDone
	if !panel.State().Visible {
		t.Fatal("pinned panel should not hide on Escape")
	}

	// Right-click forwards to user click handler when no tray menu is set.
	memTray.Click(tray.ClickEvent{Button: mouse.ButtonRight})
	<-rightDelivered
	if rightHits.Load() != 1 {
		t.Fatalf("rightHits = %d, want 1", rightHits.Load())
	}

	// Main window CloseHide intercepts close and hides instead.
	mockMainWin := d.Windows()[0]
	closeAttempted := make(chan bool, 1)
	panel.Post(func() {
		mockMainWin.Inject(&backend.RawCloseRequestEvent{})
		closeAttempted <- mockMainWin.Closed()
	})
	if <-closeAttempted {
		t.Fatal("expected the close request to leave the window open when CloseHides is true")
	}
	rig.check(t, func() bool { return !mockMainWin.Visible() },
		"main window hidden by the CloseHide action")

	app.Quit()
	if err := <-done; err != nil {
		t.Fatalf("App.Run error: %v", err)
	}
	if !memTray.Closed() {
		t.Fatal("expected tray to be closed on shutdown")
	}
	if !d.Windows()[0].Closed() || !d.Windows()[1].Closed() ||
		!retained || mainWin.Document() != doc {
		t.Fatal("shutdown must close both native windows and retain the window document")
	}
}

// TestFloatingPopupNonActivatingKeyboardNavigation verifies that floating menu
// popups open with NonActivating window options and that navigation keys sent
// to the parent engine are forwarded into the popup stack (Down/Enter activate,
// Right/Left cascade submenus, Escape dismisses).
func TestFloatingPopupNonActivatingKeyboardNavigation(t *testing.T) {
	rig, wins := startManagedMenuApp(t, 1)
	win := wins[0]
	rig.check(t, func() bool { return rig.windowCount() == 1 }, "main window open")

	var clicked atomic.Int32
	ctxMenu := menu.New(
		menu.Item{ID: "nav-a", Label: "Alpha"},
		menu.Item{
			ID:    "nav-sub",
			Label: "Submenu",
			Submenu: menu.New(
				menu.Item{ID: "nav-sub-a", Label: "Sub Alpha"},
			),
		},
		menu.Item{ID: "nav-b", Label: "Beta", OnClick: func() { clicked.Add(1) }},
	)
	win.Post(func() {
		win.ShowContextMenu(ctxMenu, gfx.Point{X: 100, Y: 100}, gfx.ContextMenuOptions{})
	})
	rig.check(t, func() bool {
		return rig.windowCount() == 2 && rig.window(1).Visible()
	}, "floating popup to open")

	popupWin := rig.window(1)

	if !popupWin.NonActivating() {
		t.Fatal("expected floating popup window options to set NonActivating")
	}
	if popupWin.Role() != backend.WindowRolePanel {
		t.Fatalf("popup role = %v, want WindowRolePanel", popupWin.Role())
	}

	// Down moves focus to the first item; Enter activates it (opens submenu).
	win.Post(func() {
		testHost(win).HandleBackendInput(&backend.RawKeyEvent{Key: key.Key{Code: key.KeyDown}})
	})
	if err := rig.driver.Settle(); err != nil {
		t.Fatal(err)
	}
	win.Post(func() {
		testHost(win).HandleBackendInput(&backend.RawKeyEvent{Key: key.Key{Code: key.KeyEnter}})
	})
	rig.check(t, func() bool {
		return rig.windowCount() == 3 && rig.window(2).Visible()
	}, "submenu popup to open via forwarded Enter")

	// Escape forwarded through the parent engine closes the whole stack.
	for range 2 {
		rig.window(0).Inject(&backend.RawKeyEvent{Key: key.Key{Code: key.KeyEscape}})
		if err := rig.driver.Settle(); err != nil {
			t.Fatal(err)
		}
		if !popupWin.Visible() {
			break
		}
	}
	navVisible := rig.window(1).Visible()

	if navVisible {
		t.Fatal("expected popup stack to close on forwarded Escape")
	}

	rig.stop(t)
}

// TestFloatingPopupNonActivatingDismiss verifies that a click inside the
// parent window and a parent blur both dismiss the non-activating floating
// popup stack cleanly.
func TestFloatingPopupNonActivatingDismiss(t *testing.T) {
	rig, wins := startManagedMenuApp(t, 1)
	win := wins[0]
	rig.check(t, func() bool { return rig.windowCount() == 1 }, "main window open")

	ctxMenu := menu.New(
		menu.Item{ID: "dismiss-a", Label: "Alpha"},
		menu.Item{ID: "dismiss-b", Label: "Beta"},
	)
	win.Post(func() {
		win.ShowContextMenu(ctxMenu, gfx.Point{X: 100, Y: 100}, gfx.ContextMenuOptions{})
	})
	rig.check(t, func() bool {
		return rig.windowCount() == 2 && rig.window(1).Visible()
	}, "floating popup to open")

	popupWin := rig.window(1)
	mainWin := rig.window(0)

	// Clicking inside the parent window dismisses the popup stack.
	win.Post(func() {
		testHost(win).HandleBackendInput(&backend.RawMouseEvent{
			X: 50, Y: 50, Button: mouse.ButtonLeft,
		})
	})
	rig.check(t, func() bool { return !popupWin.Visible() }, "popup to dismiss on parent click")

	// Reopen, then blur the parent window: the popup stack must dismiss.
	win.Post(func() {
		win.ShowContextMenu(ctxMenu, gfx.Point{X: 100, Y: 100}, gfx.ContextMenuOptions{})
	})
	rig.check(t, func() bool {
		return rig.window(1).Visible()
	}, "floating popup to reopen")

	win.Post(func() {
		mainWin.Inject(&backend.RawFocusEvent{Focused: false})
	})
	rig.check(t, func() bool { return !popupWin.Visible() }, "popup to dismiss on parent blur")

	rig.stop(t)
}

func TestFloatingPopupWindowForCustomContextMenu(t *testing.T) {
	rig, wins := startManagedMenuApp(t, 1)
	win := wins[0]
	rig.check(t, func() bool { return rig.windowCount() == 1 }, "main window open")

	// First open a same-length menu with NO submenus on level 0, then reuse level 0
	// for a menu WITH a submenu to verify hover listeners rebind cleanly.
	firstMenu := menu.New(
		menu.Item{ID: "first-a", Label: "First A"},
		menu.Item{ID: "first-b", Label: "First B"},
	)
	win.Post(func() {
		win.ShowContextMenu(firstMenu, gfx.Point{X: 350, Y: 260}, gfx.ContextMenuOptions{})
	})
	rig.check(t, func() bool {
		return rig.windowCount() == 2 && rig.window(1).Visible()
	}, "initial floating popup window to open")

	var clicked atomic.Int32
	ctxMenu := menu.New(
		menu.Item{ID: "float-act", Label: "Floating Action", Shortcut: "primary+k", OnClick: func() { clicked.Add(1) }},
		menu.Item{
			ID:    "more-sub",
			Label: "More",
			Submenu: menu.New(
				menu.Item{ID: "sub-act", Label: "Sub Action"},
			),
		},
	)

	popupWin := rig.window(1)

	showsBefore := popupWin.ShowCount()
	win.Post(func() {
		win.ShowContextMenu(ctxMenu, gfx.Point{X: 350, Y: 260}, gfx.ContextMenuOptions{})
	})
	rig.check(t, func() bool { return popupWin.ShowCount() > showsBefore },
		"the reused level to be placed with the second menu")

	if popupWin.Role() != backend.WindowRolePanel {
		t.Fatalf("popup role = %v, want WindowRolePanel", popupWin.Role())
	}
	pw, ph, _ := popupWin.Size()
	if pw < 220 || ph < 32 {
		t.Fatalf("unexpected popup dimensions: %.0fx%.0f", pw, ph)
	}

	// Engine's in-DOM overlay should NOT be opened when the floating popup window handles it.
	opened := make(chan bool, 1)
	win.Post(func() {
		_, _, open := runtime.ContextMenu(testHost(win))
		opened <- open
	})
	if <-opened {
		t.Fatal("expected floating popup window to handle context menu without opening in-DOM overlay")
	}

	// Hovering (move without clicking) the "More" submenu row must open level 1 popup
	// even after reusing level 0 from a same-length menu with no submenus.
	select {
	case next := <-rig.driver.Opened():
		if next != popupWin {
			t.Fatal("unexpected first popup")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("missing first popup")
	}
	popupWin.Inject(&backend.RawMouseEvent{
		X: 40, Y: 52, Button: mouse.ButtonNone, Action: mouse.ActionMove,
	})
	select {
	case <-rig.driver.Opened():
	case <-time.After(2 * time.Second):
		t.Fatal("hover did not open a submenu")
	}
	rig.check(t, func() bool {
		return rig.windowCount() == 3 && rig.window(2).Visible()
	}, "nested submenu floating popup window to open")

	subWin := rig.window(2)

	// Emulate macOS key transfer: level 0 lost key when level 1 opened.
	win.Post(func() {
		popupWin.Inject(&backend.RawFocusEvent{Focused: false})
		subWin.Inject(&backend.RawFocusEvent{Focused: true})
	})

	// Close the submenu via Escape; parent popupWin must stay open.
	win.Post(func() {
		subWin.Inject(&backend.RawKeyEvent{Key: key.Key{Code: key.KeyEscape}})
	})
	rig.check(t, func() bool { return !subWin.Visible() }, "submenu to hide on Escape")
	if err := rig.driver.Settle(); err != nil {
		t.Fatal(err)
	}
	if !popupWin.Visible() {
		t.Fatal("expected parent popup menu to remain visible after submenu closed")
	}

	// Focusing/dragging the parent main window must synchronously dismiss the floating popup.

	mainWin := rig.window(0)

	win.Post(func() {
		mainWin.Inject(&backend.RawFocusEvent{Focused: true})
	})
	rig.check(
		t,
		func() bool { return !popupWin.Visible() },
		"floating popup to close when parent regains focus",
	)

	rig.stop(t)
}

type mockWaylandWindow struct {
	base         *mockPlatformWindow
	app          *mockWaylandApp
	popupMu      sync.Mutex
	popups       []*mockWaylandPopup
	closeOrderMu *sync.Mutex
	closeOrder   *[]string
	label        string
}

// Note: mockWaylandWindow intentionally reports neither CapContextMenu nor
// CapScreenCoords, matching real Wayland windows.
var (
	_ backend.Window   = (*mockWaylandWindow)(nil)
	_ backend.Anchorer = (*mockWaylandWindow)(nil)
)

func (*mockWaylandWindow) Capabilities() backend.Caps {
	return backend.CapChildPopupWindow | backend.CapPanel
}
func (w *mockWaylandWindow) MapPoint(p geom.Point, done func(geom.Point, bool)) {
	w.base.MapPoint(p, done)
}
func (*mockWaylandWindow) ShowAtScreen(geom.Point)      {}
func (*mockWaylandWindow) SetCanvasColor(backend.Color) {}
func (w *mockWaylandWindow) PlaceChild(_ backend.ChildPlacement, done func(bool)) {
	w.base.enqueue(func() { done(false) })
}
func (w *mockWaylandWindow) ShowContextMenu(_ menu.Menu, _ geom.Point, done func(bool)) {
	w.base.enqueue(func() { done(false) })
}
func (w *mockWaylandWindow) ShowWindowMenu(_ geom.Point, done func(bool)) {
	w.base.enqueue(func() { done(false) })
}
func (w *mockWaylandWindow) SetTransparency(_ float32, done func(bool)) {
	w.base.enqueue(func() { done(false) })
}
func (w *mockWaylandWindow) SetTitleBarStyle(_ backend.TitleBarStyle, done func(bool)) {
	w.base.enqueue(func() { done(false) })
}
func (w *mockWaylandWindow) SetBackdrop(_ theme.Backdrop, done func(bool)) {
	w.base.enqueue(func() { done(false) })
}
func (w *mockWaylandWindow) StartOutboundDrag(
	_ backend.OutboundDrag,
	done func(backend.DragEffect),
) {
	w.base.enqueue(func() { done(backend.DragEffectNone) })
}
func (w *mockWaylandWindow) UpdateAccessibility(a11y.Tree)           {}
func (w *mockWaylandWindow) AnnounceAccessibility(a11y.Announcement) {}

func (w *mockWaylandWindow) ID() backend.WindowID              { return w.base.ID() }
func (w *mockWaylandWindow) Size() (float32, float32, float32) { return w.base.Size() }
func (w *mockWaylandWindow) SetTitle(t string)                 { w.base.SetTitle(t) }
func (*mockWaylandWindow) SetIMECaretRect(backend.IMECaret)    {}
func (w *mockWaylandWindow) SetCursor(c backend.Cursor)        { w.base.SetCursor(c) }
func (w *mockWaylandWindow) ColorScheme() theme.Scheme         { return w.base.ColorScheme() }
func (w *mockWaylandWindow) BeginFrame() backend.Surface       { return w.base.BeginFrame() }
func (w *mockWaylandWindow) EndFrame() (backend.FrameOutcome, error) {
	return w.base.EndFrame()
}
func (w *mockWaylandWindow) Maximize(done func(bool)) { w.base.Maximize(done) }
func (w *mockWaylandWindow) Minimize(done func(bool)) { w.base.Minimize(done) }
func (w *mockWaylandWindow) Restore(done func(bool))  { w.base.Restore(done) }
func (w *mockWaylandWindow) SetFullscreen(on bool, done func(bool)) {
	w.base.SetFullscreen(on, done)
}
func (w *mockWaylandWindow) Show()                         { w.base.Show() }
func (w *mockWaylandWindow) Hide()                         { w.base.Hide() }
func (w *mockWaylandWindow) Visible() bool                 { return w.base.Visible() }
func (w *mockWaylandWindow) SetSize(width, height float32) { w.base.SetSize(width, height) }
func (w *mockWaylandWindow) ShowAnchored(anchor geom.Rect, has bool) {
	w.base.ShowAnchored(anchor, has)
}
func (w *mockWaylandWindow) SetContentSize(x, y float32) { w.base.SetContentSize(x, y) }
func (w *mockWaylandWindow) SetAppMenu(m menu.Menu)      { w.base.SetAppMenu(m) }
func (w *mockWaylandWindow) SetPinned(p bool)            { w.base.SetPinned(p) }

func (w *mockWaylandWindow) Close() {
	w.closeOrderMu.Lock()
	*w.closeOrder = append(*w.closeOrder, w.label)
	w.closeOrderMu.Unlock()
	w.base.Close()
}

func (w *mockWaylandWindow) openChildPopup(
	opts backend.WindowOptions,
	in backend.Inbox,
) (backend.Window, error) {
	base := &mockPlatformWindow{
		calls:   &w.app.calls,
		id:      backend.NewWindowID(),
		opts:    opts,
		in:      in,
		width:   opts.Width,
		height:  opts.Height,
		scale:   1,
		visible: false,
		wakeCh:  w.app.wakeCh,
	}
	w.popupMu.Lock()
	idx := len(w.popups)
	p := &mockWaylandPopup{
		mockPlatformWindow: base,
		root:               w,
		closeOrderMu:       w.closeOrderMu,
		closeOrder:         w.closeOrder,
		label:              "popup-" + string(rune('0'+idx)),
		parent:             opts.Parent,
		sc:                 w.app.renderer().NewSwapchain(),
	}
	p.sc.Attach(p, p.emit)
	w.popups = append(w.popups, p)
	w.popupMu.Unlock()

	w.app.mu.Lock()
	w.app.windows = append(w.app.windows, base)
	w.app.mu.Unlock()
	return p, nil
}

type mockWaylandPopup struct {
	*mockPlatformWindow
	root         *mockWaylandWindow
	closeOrderMu *sync.Mutex
	closeOrder   *[]string
	label        string

	relMu     sync.Mutex
	parent    backend.Window
	anchor    geom.Rect
	grab      bool
	showCalls int

	sc         *present.Swapchain
	configured atomic.Bool
	drawn      atomic.Int32
}

var (
	_ backend.Window   = (*mockWaylandPopup)(nil)
	_ backend.Anchorer = (*mockWaylandPopup)(nil)
)

func (p *mockWaylandPopup) BeginFrame() backend.Surface { return p.sc.BeginFrame() }

func (p *mockWaylandPopup) EndFrame() (backend.FrameOutcome, error) { return p.sc.EndFrame() }

func (p *mockWaylandPopup) Capabilities() backend.Caps {
	return backend.CapChildPopupWindow | backend.CapPanel
}

func (p *mockWaylandPopup) PlaceChild(c backend.ChildPlacement, done func(bool)) {
	p.enqueue(func() {
		p.relMu.Lock()
		p.anchor = c.Anchor
		p.grab = c.Depth == 0 && c.Grab == backend.GrabAuto
		if p.grab && p.root.app.refuseGrab.Load() {
			p.grab = false
			if c.GrabRefused != nil {
				c.GrabRefused()
			}
		}
		p.showCalls++
		p.relMu.Unlock()

		p.mu.Lock()
		p.width = c.Size.Width
		p.height = c.Size.Height
		p.mu.Unlock()
		p.sc.Request(present.Show, popupChange{p, present.Show})
		done(true)
	})
}

type popupChange struct {
	win  *mockWaylandPopup
	kind present.Change
}

func (c popupChange) Apply() {
	p := c.win
	if c.kind == present.Hide {
		p.configured.Store(false)
		p.mockPlatformWindow.Hide()
	} else {
		p.mu.Lock()
		p.visible = true
		p.mu.Unlock()
		p.configured.Store(true)
	}
	p.sc.Changed(c.kind)
	p.root.app.signal()
	p.Wake()
}

func (p *mockWaylandPopup) Hide() {
	p.sc.Request(present.Hide, popupChange{p, present.Hide})
}

func (p *mockWaylandPopup) Close() {
	p.closeOrderMu.Lock()
	*p.closeOrder = append(*p.closeOrder, p.label)
	p.closeOrderMu.Unlock()
	p.sc.Release()
	p.mockPlatformWindow.Close()
}

// roleSurface is the GPU surface of a mock Wayland popup. Drawing to a popup
// that has no configured role is the protocol error that made the compositor
// drop the connection.
type roleSurface struct {
	gpu.NopSurface
	app *mockWaylandApp
	win *mockWaylandPopup
}

func (s roleSurface) Resize(int, int, float32) error { return nil }

func (*mockWaylandPopup) DisplayTicks(target platform.TickTarget) platform.TickSource {
	ticks := new(platform.Demand)
	ticks.Bind(target)
	return ticks
}

func (p *mockWaylandPopup) Present(f platform.Frame, done func(error)) {
	done(f.Present())
	p.sc.Tick()
}

func (s roleSurface) Draw(*backend.DisplayList) (gpu.DrawnFrame, error) {
	if !s.win.configured.Load() {
		s.app.violations.Add(1)
	}
	s.win.drawn.Add(1)
	s.app.signal()
	return gpu.NopSurface{}, nil
}

func (s roleSurface) Close() error { return nil }

type mockWaylandApp struct {
	refuseGrab atomic.Bool
	*mockPlatformApp
	closeOrderMu sync.Mutex
	closeOrder   []string
	mainWin      *mockWaylandWindow

	rendMu     sync.Mutex
	rend       *present.Renderer
	violations atomic.Int32
}

func (a *mockWaylandApp) renderer() *present.Renderer {
	a.rendMu.Lock()
	defer a.rendMu.Unlock()
	if a.rend == nil {
		a.rend = present.NewRenderer()
		a.rend.Bind(new(gputest.Recorder), func(win backend.Window) (gpu.Surface, error) {
			popup, ok := win.(*mockWaylandPopup)
			if !ok {
				return nil, errors.New("not a mock popup")
			}
			return roleSurface{app: a, win: popup}, nil
		})
	}
	return a.rend
}

func (a *mockWaylandApp) Close() error {
	a.rendMu.Lock()
	r := a.rend
	a.rendMu.Unlock()
	if r == nil {
		return nil
	}
	return r.Close()
}

func (a *mockWaylandApp) CreateWindow(
	opts backend.WindowOptions,
	in backend.Inbox,
) (backend.Window, error) {
	if opts.Parent != nil {
		a.mu.Lock()
		root := a.mainWin
		a.mu.Unlock()
		return root.openChildPopup(opts, in)
	}
	w, err := a.mockPlatformApp.CreateWindow(opts, in)
	if err != nil {
		return nil, err
	}
	mw := &mockWaylandWindow{
		base:         w.(*mockPlatformWindow),
		app:          a,
		closeOrderMu: &a.closeOrderMu,
		closeOrder:   &a.closeOrder,
		label:        "main",
	}
	a.mu.Lock()
	a.mainWin = mw
	a.mu.Unlock()
	return mw, nil
}

func TestWaylandChildPopupContextMenuSubmenuAndLIFOTeardown(t *testing.T) {
	baseApp := newMockPlatformApp()
	pApp := &mockWaylandApp{mockPlatformApp: baseApp}
	app := newMockApp(t, gfx.AppConfig{}, pApp)
	app.ObserveLoops(baseApp.driver.Observer(nil))

	// Default PresentAuto on Wayland (no ContextMenuTarget, no ScreenCoordsTarget)
	// must route context menus and cascading submenus through ChildPopupTarget.
	win := app.TestWindow(gfx.WindowConfig{
		Title:  "Wayland Popup",
		Width:  400,
		Height: 300,
	})

	baseApp.hostOn(testHost(win))

	done := make(chan error, 1)
	go func() {
		done <- app.Run(context.Background())
	}()
	<-baseApp.ready

	m := menu.New(
		menu.Item{ID: "act-one", Label: "First Item"},
		menu.Submenu("More", menu.Item{ID: "sub-one", Label: "Nested Child"}),
	)

	pApp.post(func() {
		testHost(win).ShowContextMenu(m, 64, 48)
	})

	baseApp.check(t, func() bool {
		pApp.mu.Lock()
		mw := pApp.mainWin
		pApp.mu.Unlock()
		if mw == nil {
			return false
		}
		mw.popupMu.Lock()
		defer mw.popupMu.Unlock()
		return len(mw.popups) == 1 && mw.popups[0].Visible()
	}, "level 0 Wayland child popup to open")

	pApp.mu.Lock()
	mw := pApp.mainWin
	pApp.mu.Unlock()
	mw.popupMu.Lock()
	lvl0 := mw.popups[0]
	mw.popupMu.Unlock()

	lvl0.relMu.Lock()
	if lvl0.parent != mw || !lvl0.grab || lvl0.anchor.Origin.X != 64 || lvl0.anchor.Origin.Y != 48 {
		t.Fatalf("lvl0 popup = (parentMatch=%v grab=%v anchor=%+v), want parent=main grab=true anchor=(64,48)",
			lvl0.parent == mw, lvl0.grab, lvl0.anchor)
	}
	lvl0.relMu.Unlock()

	// Hover the "More" submenu row on level 0 to open level 1 child popup parented to lvl0.
	pApp.post(func() {
		lvl0.emit(&backend.RawMouseEvent{
			X: 40, Y: 52, Button: mouse.ButtonNone, Action: mouse.ActionMove,
		})
	})

	baseApp.check(t, func() bool {
		mw.popupMu.Lock()
		defer mw.popupMu.Unlock()
		return len(mw.popups) == 2 && mw.popups[1].Visible()
	}, "level 1 Wayland submenu child popup to open")

	mw.popupMu.Lock()
	lvl1 := mw.popups[1]
	mw.popupMu.Unlock()

	lvl1.relMu.Lock()
	if lvl1.parent != lvl0 || lvl1.grab || lvl1.anchor.Size.Width <= 1 {
		t.Fatalf("lvl1 submenu = (parentMatch=%v grab=%v anchor=%+v), want parent=lvl0 grab=false wide row anchor",
			lvl1.parent == lvl0, lvl1.grab, lvl1.anchor)
	}
	lvl1.relMu.Unlock()

	// Simulate compositor xdg_popup::popup_done dismissing level 0 -> level 1 must hide too.
	pApp.post(func() {
		lvl0.Hide()
	})
	baseApp.check(t, func() bool {
		return !lvl0.Visible() && !lvl1.Visible()
	}, "popup_done to dismiss both popup levels")

	// Now render an in-window MenuBar and verify left mouse-down opens the Wayland
	// child popup immediately (so Wayland's implicit press grab is active) and
	// clicking outside on the parent window closes it.
	barMenu := menu.New(
		menu.Item{ID: "file", Label: "File", Submenu: menu.New(menu.Item{ID: "mb-new", Label: "New"})},
		menu.Item{ID: "edit", Label: "Edit", Submenu: menu.New(menu.Item{ID: "mb-copy", Label: "Copy"})},
	)
	var barMounted atomic.Bool
	pApp.post(func() {
		bar := chrome.NewMenuBar(win, barMenu, chrome.MenuBarOptions{})
		win.Body().AppendChild(element.Box(bar.Element()).WithID("wl-bar"))
		testHost(win).Flush()
		barMounted.Store(
			testHost(win).Document().GetElementByID("kite-menubar-item-file") != nil &&
				testHost(win).Document().GetElementByID("kite-menubar-item-edit") != nil,
		)
	})
	baseApp.check(t, barMounted.Load, "MenuBar File and Edit buttons mounted")

	pApp.post(func() {
		fileBtn := testHost(win).Document().GetElementByID("kite-menubar-item-file")
		r, ok := fileBtn.GetBoundingClientRect()
		if !ok {
			return
		}
		cx, cy := r.Origin.X+r.Size.Width/2, r.Origin.Y+r.Size.Height/2
		mw.base.emit(&backend.RawMouseEvent{X: cx, Y: cy, Button: mouse.ButtonLeft})
		mw.base.emit(&backend.RawMouseEvent{
			X: cx, Y: cy, Button: mouse.ButtonLeft, Action: mouse.ActionUp,
		})
	})
	baseApp.check(t, func() bool {
		return lvl0.Visible()
	}, "MenuBar dropdown to open as Wayland child popup on mouse down")
	baseApp.check(t, func() bool {
		return onLoop(t, win, func() bool {
			owner, open := runtime.MenuOwner(testHost(win))
			return open && owner != nil
		})
	}, "the popup menu to be tracked as open")

	lvl0.relMu.Lock()
	fileAnchorX := lvl0.anchor.Origin.X
	prevShows := lvl0.showCalls
	lvl0.relMu.Unlock()

	// Hovering "Edit" while "File" is open must switch the dropdown to "Edit" without clicking.
	pApp.post(func() {
		editBtn := testHost(win).Document().GetElementByID("kite-menubar-item-edit")
		r, ok := editBtn.GetBoundingClientRect()
		if !ok {
			return
		}
		cx, cy := r.Origin.X+r.Size.Width/2, r.Origin.Y+r.Size.Height/2
		mw.base.emit(&backend.RawMouseEvent{
			X: cx, Y: cy, Button: mouse.ButtonNone, Action: mouse.ActionMove,
		})
	})
	baseApp.check(t, func() bool {
		lvl0.relMu.Lock()
		defer lvl0.relMu.Unlock()
		return lvl0.Visible() && lvl0.showCalls > prevShows && lvl0.anchor.Origin.X > fileAnchorX
	}, "MenuBar hover switch from File to Edit")

	// Clicking outside the MenuBar on the parent window must dismiss the floating popup.
	pApp.post(func() {
		mw.base.emit(&backend.RawMouseEvent{X: 300, Y: 220, Button: mouse.ButtonLeft})
	})
	baseApp.check(t, func() bool {
		return !lvl0.Visible()
	}, "MenuBar popup to close on outside click")

	app.Quit()
	if err := <-done; err != nil {
		t.Fatalf("app.Run error: %v", err)
	}

	// Teardown must close child popups strictly in LIFO order BEFORE the parent window.
	pApp.closeOrderMu.Lock()
	order := append([]string(nil), pApp.closeOrder...)
	pApp.closeOrderMu.Unlock()
	if len(order) != 3 || order[0] != "popup-1" || order[1] != "popup-0" || order[2] != "main" {
		t.Fatalf("close order = %v, want [popup-1 popup-0 main]", order)
	}
}

func TestWaylandPopupsNeverDrawBeforeTheyHaveARole(t *testing.T) {
	baseApp := newMockPlatformApp()
	pApp := &mockWaylandApp{mockPlatformApp: baseApp}
	app := newMockApp(t, gfx.AppConfig{}, pApp)
	app.ObserveLoops(baseApp.driver.Observer(nil))
	win := app.TestWindow(gfx.WindowConfig{Title: "Wayland Popup", Width: 400, Height: 300})
	baseApp.hostOn(testHost(win))

	done := make(chan error, 1)
	go func() { done <- app.Run(context.Background()) }()
	<-baseApp.ready

	m := menu.New(
		menu.Item{ID: "act-one", Label: "First Item"},
		menu.Submenu("More", menu.Item{ID: "sub-one", Label: "Nested Child"}),
	)
	popup := func(i int) *mockWaylandPopup {
		pApp.mu.Lock()
		mw := pApp.mainWin
		pApp.mu.Unlock()
		if mw == nil {
			return nil
		}
		mw.popupMu.Lock()
		defer mw.popupMu.Unlock()
		if i >= len(mw.popups) {
			return nil
		}
		return mw.popups[i]
	}
	drawn := func(i int) int32 {
		if p := popup(i); p != nil {
			return p.drawn.Load()
		}
		return 0
	}
	visible := func(i int) bool {
		p := popup(i)
		return p != nil && p.Visible() && p.drawn.Load() > 0
	}

	for _, tc := range []struct {
		name string
		do   func()
		want func() bool
	}{
		{
			"context menu",
			func() { pApp.post(func() { testHost(win).ShowContextMenu(m, 64, 48) }) },
			func() bool { return visible(0) },
		},
		{
			"submenu",
			func() {
				pApp.post(func() {
					popup(0).emit(&backend.RawMouseEvent{
						X: 40, Y: 52, Button: mouse.ButtonNone, Action: mouse.ActionMove,
					})
				})
			},
			func() bool { return visible(1) },
		},
		{
			"menu dismissed",
			func() { pApp.post(func() { popup(0).Hide() }) },
			func() bool { return !popup(0).Visible() && !popup(1).Visible() },
		},
	} {
		tc.do()
		baseApp.check(t, tc.want, tc.name)
	}

	before := drawn(0)
	pApp.post(func() { testHost(win).ShowContextMenu(m, 64, 48) })
	baseApp.check(t, func() bool {
		return popup(0).Visible() && drawn(0) > before
	}, "reused level to draw its new content after it was mapped again")

	app.Quit()
	if err := <-done; err != nil {
		t.Fatalf("app.Run error: %v", err)
	}
	if got := pApp.violations.Load(); got != 0 {
		t.Errorf("%d frames were drawn to a popup without a configured role", got)
	}
}

func (r *managedMenuRig) hiddenDraws() int {
	var n int
	for _, w := range r.driver.Windows() {
		n += w.HiddenFrameCount()
	}

	return n
}
func (r *managedMenuRig) closeEvents() []string {
	var events []string
	for _, w := range r.driver.ClosedWindows() {
		label := "main"
		if w.NonActivating() {
			label = "popup"
		} else if w.Panel() {
			label = "panel"
		}
		events = append(events, "window.Close:"+label)
	}

	return events
}

func TestSubmenuLevelsAreNotPresentedBeforeTheyAreShown(t *testing.T) {
	pApp, handles := startManagedMenuApp(t, 1)
	win := handles[0]

	m := menu.New(
		menu.Item{ID: "act-one", Label: "First Item"},
		menu.Submenu("More", menu.Item{ID: "sub-one", Label: "Nested Child"}),
	)
	shown := func(i int) bool {
		return pApp.windowCount() > i && pApp.window(i).Visible() && pApp.window(i).FrameCount() > 0
	}

	for _, tc := range []struct {
		name string
		do   func()
		want func() bool
	}{
		{
			"main window draws once shown",
			func() {},
			func() bool { return shown(0) },
		},
		{
			"context menu level draws after it is shown",
			func() {
				win.Post(func() {
					win.ShowContextMenu(m, gfx.Point{X: 64, Y: 48}, gfx.ContextMenuOptions{})
				})
				select {
				case <-pApp.driver.Opened():
				case <-time.After(2 * time.Second):
					t.Fatal("menu did not open")
				}
			},
			func() bool { return shown(1) },
		},
		{
			"submenu level draws after it is shown",
			func() {
				win.Post(func() {
					pApp.window(1).Inject(&backend.RawMouseEvent{
						X: 40, Y: 52, Button: mouse.ButtonNone, Action: mouse.ActionMove,
					})
				})
				select {
				case <-pApp.driver.Opened():
				case <-time.After(2 * time.Second):
					t.Fatal("submenu did not open")
				}
			},
			func() bool { return shown(2) },
		},
	} {
		tc.do()
		pApp.check(t, tc.want, tc.name)
	}

	pApp.stop(t)

	if got := pApp.hiddenDraws(); got != 0 {
		t.Errorf("%d frames were presented to a window that was not shown yet", got)
	}
}

func TestHiddenWindowsRedrawWhenShownAgain(t *testing.T) {
	pApp := newRig(t, gfx.AppConfig{}, backend.CapWindowSize)
	app := pApp.app

	win := app.TestWindow(gfx.WindowConfig{Title: "Main", Width: 400, Height: 300})
	panel := app.TestPanel(gfx.PanelConfig{Hidden: true, Width: 240, Height: 160})
	tr := app.CreateTray(gfx.TrayConfig{Title: "Status"})
	tr.OnClick(tr.TogglePanel(panel))
	pApp.start(t, 2)

	memTray := tr.Tray().(*tray.MemoryTray)
	anchor := geom.Rect{Origin: geom.Point{X: 800}, Size: geom.Size{Width: 24, Height: 22}}
	drawnMore := func(i int, after int) func() bool {
		return func() bool { return pApp.window(i).FrameCount() > after }
	}
	var before int

	for _, tc := range []struct {
		name string
		do   func()
		want func() bool
	}{
		{
			"panel is not presented to while hidden",
			func() {},
			func() bool { return pApp.window(1) != nil && pApp.window(1).ShowCount() == 0 },
		},
		{
			"hidden panel shown from the tray draws",
			func() {
				win.Post(func() {
					memTray.Click(tray.ClickEvent{
						Button: mouse.ButtonLeft, Anchor: anchor, HasAnchor: true,
					})
				})
			},
			drawnMore(1, 0),
		},
		{
			"panel hidden",
			func() { panel.Hide() },
			func() bool { return !pApp.window(1).Visible() },
		},
		{
			"panel shown again redraws",
			func() {
				before = pApp.window(1).FrameCount()
				panel.Show()
			},
			func() bool { return pApp.window(1).Visible() && pApp.window(1).FrameCount() > before },
		},
		{
			"window hidden",
			func() { win.Hide() },
			func() bool { return !pApp.window(0).Visible() },
		},
		{
			"window shown again redraws",
			func() {
				before = pApp.window(0).FrameCount()
				win.Show()
			},
			func() bool { return pApp.window(0).Visible() && pApp.window(0).FrameCount() > before },
		},
	} {
		tc.do()
		pApp.check(t, tc.want, tc.name)
	}

	pApp.stop(t)

	if got := pApp.hiddenDraws(); got != 0 {
		t.Errorf("%d frames were presented to a window that was not shown yet", got)
	}
}

func TestAppSharedAtlasAndStrictTeardownOrder(t *testing.T) {
	pApp := newRig(t, gfx.AppConfig{}, backend.CapScreenCoords|backend.CapWindowSize)
	app := pApp.app

	mainWin := app.TestWindow(gfx.WindowConfig{
		Title:       "Main",
		Width:       400,
		Height:      300,
		ContextMenu: gfx.ContextMenuConfig{Presentation: gfx.PresentManaged},
	})

	mainWin.Body().AppendChild(element.Box("SharedGlyphText"))

	panel := app.TestPanel(gfx.PanelConfig{
		Width:  240,
		Height: 160,
		Hidden: false,
	})
	panel.Body().AppendChild(element.Box("SharedGlyphText"))
	pApp.start(t, 2)
	pApp.check(t, func() bool {
		return pApp.window(0).FrameCount() > 0 && pApp.window(1).FrameCount() > 0
	}, "main and panel windows to draw")

	uploadsBeforePopup := len(pApp.driver.Uploads())

	if uploadsBeforePopup == 0 {
		t.Fatal("expected initial atlas uploads from main/panel")
	}

	mainWin.Post(func() {
		m := menu.New(menu.Item{ID: "shared", Label: "SharedGlyphText"})
		mainWin.ShowContextMenu(m, gfx.Point{X: 40, Y: 40}, gfx.ContextMenuOptions{})
	})
	pApp.check(
		t,
		func() bool { return pApp.windowCount() == 3 && pApp.window(2).FrameCount() > 0 },
		"popup window to draw",
	)

	// With a single shared device atlas, every upload across all surfaces occupies a
	// unique (Format, Page, X, Y) slot (separate atlases would collide at (0,0)).
	type slotKey struct {
		format uint8
		page   uint16
		x, y   uint16
	}
	seenSlots := make(map[slotKey]bool)
	for _, u := range pApp.driver.Uploads() {
		k := slotKey{uint8(u.Format), u.Page, u.X, u.Y}
		if seenSlots[k] {
			t.Fatalf("duplicate atlas slot %+v across windows sharing one device", k)
		}
		seenSlots[k] = true
	}
	pApp.stop(t)
	events := pApp.closeEvents()

	idxOf := make(map[string]int)
	for i, ev := range events {
		idxOf[ev] = i
	}
	for _, label := range []string{"popup", "main", "panel"} {
		if _, ok := idxOf["window.Close:"+label]; !ok {
			t.Fatalf("missing window.Close:%s in %v", label, events)
		}
	}
}

type managedMenuRig struct {
	driver headless.Driver
	app    *gfx.App
	done   chan error
}

func startManagedMenuApp(
	t *testing.T,
	windows int,
) (*managedMenuRig, []*gfx.WindowHandle) {
	t.Helper()
	rig := newRig(t, gfx.AppConfig{}, backend.CapScreenCoords|backend.CapWindowSize)
	app := rig.app

	var handles []*gfx.WindowHandle
	for range windows {
		handles = append(handles, app.TestWindow(gfx.WindowConfig{
			Title:       "Main",
			Width:       400,
			Height:      300,
			ContextMenu: gfx.ContextMenuConfig{Presentation: gfx.PresentManaged},
		}))
	}
	rig.start(t, windows)
	return rig, handles
}
func newRig(t *testing.T, cfg gfx.AppConfig, caps backend.Caps) *managedMenuRig {
	t.Helper()
	d := headless.NewDriver(headless.DriverConfig{})
	b := headless.New(headless.Config{Driver: d, GPU: headless.GPURecord, Caps: caps})
	app := newMockApp(t, cfg, b)
	app.ObserveLoops(d.Observer(nil))

	return &managedMenuRig{driver: d, app: app, done: make(chan error, 1)}
}

func (r *managedMenuRig) start(t *testing.T, windows int) {
	t.Helper()
	go func() { r.done <- r.app.Run(t.Context()) }()
	for range windows {
		select {
		case <-r.driver.Opened():
		case <-time.After(2 * time.Second):
			t.Fatal("windows open")
		}
	}
	r.check(t, func() bool { return r.windowCount() == windows }, "windows open")
}

func (r *managedMenuRig) stop(t *testing.T) {
	t.Helper()
	r.app.Quit()
	if err := <-r.done; err != nil {
		t.Fatalf("app.Run error: %v", err)
	}
}

func (r *managedMenuRig) window(i int) *headless.Window { return r.driver.Windows()[i] }
func (r *managedMenuRig) windowCount() int              { return len(r.driver.Windows()) }
func (r *managedMenuRig) check(t *testing.T, cond func() bool, desc string) {
	t.Helper()
	if err := r.driver.Settle(); err != nil {
		t.Fatal(err)
	}
	if !cond() {
		t.Fatal(desc)
	}
}
func (r *managedMenuRig) hold(t *testing.T) func() {
	t.Helper()
	gate := make(chan struct{})
	release := sync.OnceFunc(func() { close(gate) })
	t.Cleanup(release)
	select {
	case <-r.driver.HoldPump(gate):
	case <-time.After(2 * time.Second):
		t.Fatal("app thread did not pick up block")
	}

	return release
}

func rigMenu() menu.Menu {
	return menu.New(
		menu.Item{ID: "one", Label: "One"},
		menu.Item{ID: "two", Label: "Two"},
	)
}

func TestMenuKeysReachTheStackWithoutTheAppThread(t *testing.T) {
	rig, wins := startManagedMenuApp(t, 1)
	win := wins[0]
	owner := new(int)
	wins[0].Post(func() {
		testHost(win).ShowContextMenuWith(rigMenu(), 100, 100, shell.Options{Owner: owner})
	})
	rig.check(t, func() bool { return rig.windowCount() == 2 && rig.window(1).Visible() },
		"floating popup to open")
	popupWin := rig.window(1)
	menuOpen := func() bool {
		var result bool
		ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
		defer cancel()
		_, err := win.Update(
			ctx,
			func() {
				got, open := runtime.MenuOwner(testHost(win))
				result = open && got == any(owner)
			},
		).Await(ctx)
		if err != nil {
			t.Fatal(err)
		}

		return result
	}
	if !menuOpen() {
		t.Fatal("the menu is not tracked as open")
	}

	release := rig.hold(t)
	rig.window(0).Inject(&backend.RawKeyEvent{Key: key.Key{Code: key.KeyEscape}})
	select {
	case <-rig.window(0).Idle():
	case <-time.After(2 * time.Second):
		t.Fatal("window did not process Escape")
	}
	if menuOpen() {
		t.Fatal("Escape did not close the stack with the app thread blocked")
	}
	if !popupWin.Visible() {
		t.Fatal("the popup window hid without the app thread")
	}
	release()
	rig.check(t, func() bool { return !popupWin.Visible() },
		"popup window to hide once the app thread runs")
	rig.stop(t)
}

func TestEveryWindowDrawsWhileMainBlocked(t *testing.T) {
	for _, tc := range []struct {
		name  string
		count int
	}{
		{"two", 2},
		{"four", 4},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rig, handles := startManagedMenuApp(t, tc.count)
			release := rig.hold(t)
			defer rig.stop(t)
			defer release()
			for range 2 {
				for i, handle := range handles {
					win := rig.window(i)
					before := win.FrameCount()
					frame := win.NextFrame()
					rendered := make(chan struct{}, 1)
					handle.OnFrameRendered(func() {
						select {
						case rendered <- struct{}{}:
						default:
						}
					})
					win.Inject(&backend.RawBeginFrameEvent{Repaint: true})
					select {
					case <-frame:
						if win.FrameCount() <= before {
							t.Fatalf("window %d stalled", i)
						}
						select {
						case <-rendered:
						case <-time.After(2 * time.Second):
							t.Fatal("missing frame callback")
						}
					case <-time.After(2 * time.Second):
						t.Fatalf("window %d stalled", i)
					}
				}
			}
		})
	}
}

func TestPopupWindowKeepsDrawingWhileTheAppThreadIsBlocked(t *testing.T) {
	rig, wins := startManagedMenuApp(t, 1)
	wins[0].Post(func() {
		wins[0].ShowContextMenu(rigMenu(), gfx.Point{X: 100, Y: 100}, gfx.ContextMenuOptions{})
	})
	rig.check(t, func() bool { return rig.windowCount() == 2 && rig.window(1).Visible() },
		"floating popup to open")
	popupWin := rig.window(1)
	rig.check(t, func() bool { return popupWin.FrameCount() > 0 },
		"popup to draw its first frame")

	release := rig.hold(t)
	drawn := popupWin.FrameCount()
	for _, size := range []float32{230, 240, 250} {
		frame := popupWin.NextFrame()
		popupWin.Inject(&backend.RawResizeEvent{Width: size, Height: size, Scale: 1})
		select {
		case <-frame:
		case <-time.After(2 * time.Second):
			t.Fatal("popup stalled")
		}
		if popupWin.FrameCount() <= drawn {
			t.Fatal("popup failed to draw with app thread blocked")
		}
		drawn = popupWin.FrameCount()
	}
	release()
	rig.stop(t)
}

func TestOpeningAMenuInOneWindowClosesTheOthers(t *testing.T) {
	rig, wins := startManagedMenuApp(t, 2)
	wins[0].Post(func() {
		wins[0].ShowContextMenu(rigMenu(), gfx.Point{X: 50, Y: 50}, gfx.ContextMenuOptions{})
	})
	rig.check(t, func() bool { return rig.windowCount() == 3 && rig.window(2).Visible() },
		"first window's popup to open")
	first := rig.window(2)

	wins[1].Post(func() {
		wins[1].ShowContextMenu(rigMenu(), gfx.Point{X: 60, Y: 60}, gfx.ContextMenuOptions{})
	})
	rig.check(t, func() bool { return rig.windowCount() == 4 && rig.window(3).Visible() },
		"second window's popup to open")
	second := rig.window(3)
	if !first.Visible() {
		t.Fatal("opening a menu in another window closed this window's menu without focus moving")
	}

	rig.window(0).Inject(&backend.RawFocusEvent{Focused: false})
	rig.check(t, func() bool { return !first.Visible() },
		"the first window's menu to close on blur")
	if !second.Visible() {
		t.Fatal("the second window's menu closed with the first window's")
	}
	rig.stop(t)
}

func TestClosingAWindowClosesItsPopupsFirst(t *testing.T) {
	base := newRig(t, gfx.AppConfig{}, backend.CapScreenCoords|backend.CapWindowSize)
	app := base.app

	win := app.TestWindow(gfx.WindowConfig{
		Title:       "Main",
		Width:       400,
		Height:      300,
		ContextMenu: gfx.ContextMenuConfig{Presentation: gfx.PresentManaged},
	})

	other := app.TestWindow(gfx.WindowConfig{Title: "Other", Width: 200, Height: 100})
	otherHost := testHost(other)
	base.start(t, 2)
	win.Post(func() {
		win.ShowContextMenu(rigMenu(), gfx.Point{X: 50, Y: 50}, gfx.ContextMenuOptions{})
	})
	base.check(
		t,
		func() bool { return base.windowCount() == 3 && base.window(2).Visible() },
		"popup to open",
	)

	win.Close()
	base.check(
		t,
		func() bool { return len(base.closeEvents()) >= 2 },
		"the window and its popup to close",
	)
	order := base.closeEvents()

	if len(order) != 2 || order[0] != "window.Close:popup" || order[1] != "window.Close:main" {
		t.Fatalf("close order = %v, want popup before main", order)
	}
	if otherHost.IsClosed() {
		t.Fatal("closing one window closed another")
	}
	base.stop(t)
}

func TestNativeContextMenuIsSentWithoutWaitingForTheAppThread(t *testing.T) {
	base := newRig(t, gfx.AppConfig{}, backend.CapContextMenu)
	app := base.app

	win := app.TestWindow(gfx.WindowConfig{
		Title:       "Main",
		Width:       400,
		Height:      300,
		ContextMenu: gfx.ContextMenuConfig{Presentation: gfx.PresentNative},
	})

	base.start(t, 1)
	native := base.window(0)
	release := base.hold(t)

	returned := make(chan struct{})
	win.Post(func() {
		win.ShowContextMenu(rigMenu(), gfx.Point{X: 10, Y: 10}, gfx.ContextMenuOptions{})
		close(returned)
	})
	select {
	case <-returned:
	case <-time.After(2 * time.Second):
		t.Fatal("ShowContextMenu waited for the app thread")
	}
	if got := native.ContextMenuCount(); got != 0 {
		t.Fatalf("native menu calls = %d before the app thread ran, want 0", got)
	}
	release()
	base.check(t, func() bool { return native.ContextMenuCount() == 1 }, "the native menu call")
	base.stop(t)
}

func TestSettersReportThroughStateEventsWhileTheAppThreadIsBlocked(t *testing.T) {
	base := newRig(t, gfx.AppConfig{}, 0)
	app := base.app

	win := app.TestWindow(gfx.WindowConfig{Title: "Main", Width: 400, Height: 300})
	base.start(t, 1)

	var changed atomic.Uint64
	win.Post(func() {
		win.AddEventListener(event.EventStateChange, func(ev event.Event) {
			change, ok := ev.(*gfx.WindowStateEvent)
			if !ok {
				t.Errorf("unexpected state event %T", ev)

				return
			}
			changed.Store(uint64(change.Changed))
		})
	})
	release := base.hold(t)
	for _, tc := range []struct {
		name string
		set  func()
		got  func() bool
	}{
		{
			"opacity",
			func() { win.SetOpacity(0.5) },
			func() bool { return win.State().Opacity == 0.5 },
		},
		{
			"backdrop request",
			func() { win.SetBackdrop(gfx.BackdropTransparent) },
			func() bool { return win.Config().Backdrop == gfx.BackdropTransparent },
		},
	} {
		tc.set()
		flushMacros(t, win)
		if !tc.got() {
			t.Fatal(tc.name + " not visible in State or Config with the app thread blocked")
		}
	}
	flushMacros(t, win)
	if changed.Load() == 0 {
		t.Fatal("no state change event arrived while the app thread was blocked")
	}
	release()
	base.stop(t)
}

func TestClickHitsTheNewLayoutAfterAResize(t *testing.T) {
	tests := []struct {
		name         string
		waitForFrame bool
	}{
		{"click after the resized frame", true},
		{"click right after the resize", false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			base := newRig(t, gfx.AppConfig{}, backend.CapWindowSize)
			app := base.app

			win := app.TestWindow(gfx.WindowConfig{Title: "Main", Width: 400, Height: 300})
			half := style.S().Height(style.Pct(50))
			win.Body().AppendChild(element.Box(style.S().Width(style.Pct(100)).Height(style.Pct(100)),
				element.Box(half), element.Box(half).WithID("target"),
			))
			windowEngine := testHost(win)
			base.start(t, 1)
			defer base.stop(t)
			mw := base.window(0)

			var hits atomic.Int32
			var bound atomic.Bool
			win.Post(func() {
				target := testHost(win).Document().GetElementByID("target")
				if target == nil {
					return
				}
				target.AddEventListener(event.EventMouseDown, func(event.Event) { hits.Add(1) })
				bound.Store(true)
			})
			base.check(t, bound.Load, "listener on the target")

			before := runtime.PresentCount(windowEngine)
			mw.Resize(400, 600, 1)
			if tc.waitForFrame {
				base.check(t, func() bool {
					return runtime.PresentCount(windowEngine) > before
				}, "a frame at the new size")
			}
			mw.Inject(&backend.RawMouseEvent{X: 200, Y: 400, Button: mouse.ButtonLeft})
			mw.Inject(&backend.RawMouseEvent{
				X: 200, Y: 400, Button: mouse.ButtonLeft, Action: mouse.ActionUp,
			})
			base.check(t, func() bool { return hits.Load() > 0 },
				"the click at y=400, outside the old 300 px window, to hit the target")
		})
	}
}
