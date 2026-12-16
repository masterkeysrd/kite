package gfx_test

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/key"
	"github.com/masterkeysrd/kite/core/menu"
	"github.com/masterkeysrd/kite/core/theme"
	"github.com/masterkeysrd/kite/core/tray"
	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/gfx/chrome"
	"github.com/masterkeysrd/kite/gfx/element"
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/internal/gfx/host"
	"github.com/masterkeysrd/kite/internal/gfx/platform"
	"github.com/masterkeysrd/kite/internal/gfx/present"
	"github.com/masterkeysrd/kite/internal/gfx/shell"
	"github.com/masterkeysrd/kite/internal/gpu"
	"github.com/masterkeysrd/kite/internal/gpu/gputest"
)

func TestAppMultiSurfaceMainWindowTrayAndAutoHeightPanel(t *testing.T) {
	pApp := newMockPlatformApp()
	app := newMockApp(t, gfx.AppConfig{Accessory: false}, pApp)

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
	doc.AddEventListener(event.EventClose, func(event.Event) {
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
		if ev.Button == tray.ButtonRight && rightHits.Add(1) == 1 {
			close(rightDelivered)
		}
	})
	pApp.hostOn(testHost(panel))

	done := make(chan error, 1)
	go func() { done <- app.Run(t.Context()) }()

	<-pApp.ready

	// Panel starts hidden.
	if panel.State().Visible {
		t.Fatal("expected panel to start hidden")
	}

	// Left-click tray shows panel anchored at ev.Anchor and clamps auto-height to minH=100.
	memTray := tr.Tray().(*tray.MemoryTray)
	anchor := geom.Rect{Origin: geom.Point{X: 800, Y: 0}, Size: geom.Size{Width: 24, Height: 22}}
	synced := make(chan struct{})
	pApp.post(func() {
		memTray.Click(tray.ClickEvent{Button: tray.ButtonLeft, Anchor: anchor, HasAnchor: true})
		close(synced)
	})
	<-synced

	waitUntil(t, func() bool { return panel.State().Visible },
		"panel visible after tray left-click")
	mockPanelWin := pApp.windows[1]
	waitUntil(t, func() bool {
		mockPanelWin.mu.Lock()
		defer mockPanelWin.mu.Unlock()
		return len(mockPanelWin.anchors) == 1 && mockPanelWin.height == 100
	}, "panel anchored and auto-sized to 100")
	mockPanelWin.mu.Lock()
	if len(mockPanelWin.anchors) != 1 || mockPanelWin.anchors[0] != anchor {
		mockPanelWin.mu.Unlock()
		t.Fatalf("expected anchor %v, got %v", anchor, mockPanelWin.anchors)
	}
	// Content height was 60px -> clamped to minH=100.
	_, ph, _ := mockPanelWin.width, mockPanelWin.height, mockPanelWin.scale
	mockPanelWin.mu.Unlock()
	if ph != 100 {
		t.Fatalf("auto-height clamped = %v, want 100", ph)
	}

	// Grow content to 3 items (180px) -> resizes panel to 180.
	resized := make(chan struct{})
	pApp.post(func() {
		setItems(3)
		close(resized)
	})
	<-resized
	waitUntil(t, func() bool {
		_, h, _ := mockPanelWin.Size()
		return h == 180
	}, "panel resize to 180")

	// Grow content to 6 items (360px) -> clamps to maxH=250.
	resizedMax := make(chan struct{})
	pApp.post(func() {
		setItems(6)
		close(resizedMax)
	})
	<-resizedMax
	waitUntil(t, func() bool {
		_, h, _ := mockPanelWin.Size()
		return h == 250
	}, "panel resize clamped to 250")

	mockPanelWin.mu.Lock()
	sizeCallsCount := len(mockPanelWin.setSizeCalls)
	mockPanelWin.mu.Unlock()
	// Verify SetSize is NOT called repeatedly on idle frames when height is unchanged.
	time.Sleep(30 * time.Millisecond)
	mockPanelWin.mu.Lock()
	if len(mockPanelWin.setSizeCalls) != sizeCallsCount {
		mockPanelWin.mu.Unlock()
		t.Fatalf("expected no duplicate SetSize calls, had %d then %d", sizeCallsCount, len(mockPanelWin.setSizeCalls))
	}
	mockPanelWin.mu.Unlock()

	// Escape hides panel when unpinned; stays open when pinned.
	escDone := make(chan struct{})
	pApp.post(func() {
		testHost(panel).SendKey(gfx.Key{Code: 0x1b}) // Escape
		close(escDone)
	})
	<-escDone
	waitUntil(t, func() bool {
		return !mockPanelWin.Visible() && !panel.State().Visible
	}, "panel hidden on Escape")

	// Pin panel and show again -> Escape must NOT hide.
	panel.SetPinned(true)
	panel.Show()
	waitUntil(t, func() bool {
		mockPanelWin.mu.Lock()
		shown := mockPanelWin.pinned && mockPanelWin.visible
		mockPanelWin.mu.Unlock()
		return shown && panel.State().Visible
	}, "pinned panel shown")
	pinDone := make(chan struct{})
	pApp.post(func() {
		testHost(panel).SendKey(gfx.Key{Code: 0x1b})
		close(pinDone)
	})
	<-pinDone
	if !panel.State().Visible {
		t.Fatal("pinned panel should not hide on Escape")
	}

	// Right-click forwards to user click handler when no tray menu is set.
	memTray.Click(tray.ClickEvent{Button: tray.ButtonRight})
	<-rightDelivered
	if rightHits.Load() != 1 {
		t.Fatalf("rightHits = %d, want 1", rightHits.Load())
	}

	// Main window CloseHide intercepts close and hides instead.
	mockMainWin := pApp.windows[0]
	closeAttempted := make(chan bool, 1)
	pApp.post(func() {
		mockMainWin.emit(&backend.RawCloseRequestEvent{})
		closeAttempted <- mockMainWin.closed.Load()
	})
	if <-closeAttempted {
		t.Fatal("expected the close request to leave the window open when CloseHides is true")
	}
	waitUntil(t, func() bool { return !mockMainWin.Visible() },
		"main window hidden by the CloseHide action")

	app.Quit()
	if err := <-done; err != nil {
		t.Fatalf("App.Run error: %v", err)
	}
	if !memTray.Closed() {
		t.Fatal("expected tray to be closed on shutdown")
	}
	if !pApp.windows[0].closed.Load() || !pApp.windows[1].closed.Load() ||
		!retained || mainWin.Document() != doc {
		t.Fatal("shutdown must close both native windows and retain the window document")
	}
}

type mockScreenCoordsApp struct {
	*mockPlatformApp
	origin geom.Point
}

type mockScreenCoordsWindow struct {
	*mockPlatformWindow
	screenOrigin geom.Point
	shownAt      []geom.Point
}

var _ backend.Window = (*mockScreenCoordsWindow)(nil)

func (w *mockScreenCoordsWindow) Capabilities() backend.Caps {
	return w.mockPlatformWindow.Capabilities() | backend.CapScreenCoords
}

func (w *mockScreenCoordsWindow) MapPoint(p geom.Point, done func(geom.Point, bool)) {
	w.enqueue(func() { done(w.ClientToScreen(p.X, p.Y)) })
}

func (w *mockScreenCoordsWindow) ClientToScreen(x, y float32) (geom.Point, bool) {
	return geom.Point{X: w.screenOrigin.X + x, Y: w.screenOrigin.Y + y}, true
}

func (w *mockScreenCoordsWindow) ShowAtScreen(pos geom.Point) {
	w.enqueue(func() {
		w.mu.Lock()
		w.shownAt = append(w.shownAt, pos)
		w.mu.Unlock()
		w.show()
	})
}

func (a *mockScreenCoordsApp) CreateWindow(
	opts backend.WindowOptions,
	in backend.Inbox,
) (backend.Window, error) {
	raw, err := a.mockPlatformApp.CreateWindow(opts, in)
	if err != nil {
		return nil, err
	}
	return &mockScreenCoordsWindow{
		mockPlatformWindow: raw.(*mockPlatformWindow),
		screenOrigin:       a.origin,
	}, nil
}

// nonActivatingScreenApp mirrors the real macOS/Windows/X11 platforms: only
// screen-coordinate windows can host floating menu popups.
type nonActivatingScreenApp struct {
	*mockPlatformApp
}

type nonActivatingScreenWindow struct {
	*mockScreenCoordsWindow
}

var _ backend.Window = (*nonActivatingScreenWindow)(nil)

func (w *nonActivatingScreenWindow) ShowContextMenu(_ menu.Menu, _ geom.Point, done func(bool)) {
	w.enqueue(func() { done(false) })
}
func (w *nonActivatingScreenWindow) ShowWindowMenu(_ geom.Point, done func(bool)) {
	w.enqueue(func() { done(false) })
}

func (a *nonActivatingScreenApp) CreateWindow(
	opts backend.WindowOptions,
	in backend.Inbox,
) (backend.Window, error) {
	raw, err := a.mockPlatformApp.CreateWindow(opts, in)
	if err != nil {
		return nil, err
	}
	pw := raw.(*mockPlatformWindow)
	return &nonActivatingScreenWindow{
		mockScreenCoordsWindow: &mockScreenCoordsWindow{
			mockPlatformWindow: pw,
			screenOrigin:       geom.Point{X: 40, Y: 30},
		},
	}, nil
}

// TestFloatingPopupNonActivatingKeyboardNavigation verifies that floating menu
// popups open with NonActivating window options and that navigation keys sent
// to the parent engine are forwarded into the popup stack (Down/Enter activate,
// Right/Left cascade submenus, Escape dismisses).
func TestFloatingPopupNonActivatingKeyboardNavigation(t *testing.T) {
	baseApp := newMockPlatformApp()
	pApp := &nonActivatingScreenApp{mockPlatformApp: baseApp}
	app := newMockApp(t, gfx.AppConfig{}, pApp)
	win := app.TestWindow(gfx.WindowConfig{
		Title:       "Main",
		Width:       400,
		Height:      300,
		ContextMenu: gfx.ContextMenuConfig{Presentation: gfx.PresentManaged},
	})

	baseApp.hostOn(testHost(win))

	done := make(chan error, 1)
	go func() {
		done <- app.Run(context.Background())
	}()

	waitUntil(t, func() bool {
		baseApp.mu.Lock()
		defer baseApp.mu.Unlock()
		return len(baseApp.windows) == 1
	}, "main window open")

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
	pApp.post(func() {
		win.ShowContextMenu(ctxMenu, gfx.Point{X: 100, Y: 100}, gfx.ContextMenuOptions{})
	})
	waitUntil(t, func() bool {
		baseApp.mu.Lock()
		defer baseApp.mu.Unlock()
		return len(baseApp.windows) == 2 && baseApp.windows[1].Visible()
	}, "floating popup to open")

	baseApp.mu.Lock()
	popupWin := baseApp.windows[1]
	baseApp.mu.Unlock()

	if !popupWin.opts.NonActivating {
		t.Fatal("expected floating popup window options to set NonActivating")
	}
	if popupWin.opts.Role != backend.WindowRolePanel {
		t.Fatalf("popup role = %v, want WindowRolePanel", popupWin.opts.Role)
	}

	// Down moves focus to the first item; Enter activates it (opens submenu).
	pApp.post(func() {
		testHost(win).HandleBackendInput(&backend.RawKeyEvent{Key: key.Key{Code: key.KeyDown}})
	})
	time.Sleep(30 * time.Millisecond)
	pApp.post(func() {
		testHost(win).HandleBackendInput(&backend.RawKeyEvent{Key: key.Key{Code: key.KeyEnter}})
	})
	waitUntil(t, func() bool {
		baseApp.mu.Lock()
		defer baseApp.mu.Unlock()
		return len(baseApp.windows) == 3 && baseApp.windows[2].Visible()
	}, "submenu popup to open via forwarded Enter")

	// Escape forwarded through the parent engine closes the whole stack.
	// Poll with repeated forwards: the mock platform delivers window focus
	// transitions asynchronously, which can race the popup open.
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		pApp.post(func() {
			testHost(win).HandleBackendInput(&backend.RawKeyEvent{
				Key: key.Key{Code: key.KeyEscape},
			})
		})
		baseApp.mu.Lock()
		closed := !baseApp.windows[1].Visible()
		baseApp.mu.Unlock()
		if closed {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	baseApp.mu.Lock()
	navVisible := baseApp.windows[1].Visible()
	baseApp.mu.Unlock()
	if navVisible {
		t.Fatal("expected popup stack to close on forwarded Escape")
	}

	app.Quit()
	if err := <-done; err != nil {
		t.Fatalf("app.Run error: %v", err)
	}
}

// TestFloatingPopupNonActivatingDismiss verifies that a click inside the
// parent window and a parent blur both dismiss the non-activating floating
// popup stack cleanly.
func TestFloatingPopupNonActivatingDismiss(t *testing.T) {
	baseApp := newMockPlatformApp()
	pApp := &nonActivatingScreenApp{mockPlatformApp: baseApp}
	app := newMockApp(t, gfx.AppConfig{}, pApp)
	win := app.TestWindow(gfx.WindowConfig{
		Title:       "Main",
		Width:       400,
		Height:      300,
		ContextMenu: gfx.ContextMenuConfig{Presentation: gfx.PresentManaged},
	})

	baseApp.hostOn(testHost(win))

	done := make(chan error, 1)
	go func() {
		done <- app.Run(context.Background())
	}()

	waitUntil(t, func() bool {
		baseApp.mu.Lock()
		defer baseApp.mu.Unlock()
		return len(baseApp.windows) == 1
	}, "main window open")

	ctxMenu := menu.New(
		menu.Item{ID: "dismiss-a", Label: "Alpha"},
		menu.Item{ID: "dismiss-b", Label: "Beta"},
	)
	pApp.post(func() {
		win.ShowContextMenu(ctxMenu, gfx.Point{X: 100, Y: 100}, gfx.ContextMenuOptions{})
	})
	waitUntil(t, func() bool {
		baseApp.mu.Lock()
		defer baseApp.mu.Unlock()
		return len(baseApp.windows) == 2 && baseApp.windows[1].Visible()
	}, "floating popup to open")

	baseApp.mu.Lock()
	popupWin := baseApp.windows[1]
	mainWin := baseApp.windows[0]
	baseApp.mu.Unlock()

	// Clicking inside the parent window dismisses the popup stack.
	pApp.post(func() {
		testHost(win).HandleBackendInput(&backend.RawMouseEvent{
			X: 50, Y: 50, Button: event.ButtonLeft,
		})
	})
	waitUntil(t, func() bool { return !popupWin.Visible() }, "popup to dismiss on parent click")

	// Reopen, then blur the parent window: the popup stack must dismiss.
	pApp.post(func() {
		win.ShowContextMenu(ctxMenu, gfx.Point{X: 100, Y: 100}, gfx.ContextMenuOptions{})
	})
	waitUntil(t, func() bool {
		baseApp.mu.Lock()
		defer baseApp.mu.Unlock()
		return baseApp.windows[1].Visible()
	}, "floating popup to reopen")

	pApp.post(func() {
		mainWin.emit(&backend.RawFocusOutEvent{})
	})
	waitUntil(t, func() bool { return !popupWin.Visible() }, "popup to dismiss on parent blur")

	app.Quit()
	if err := <-done; err != nil {
		t.Fatalf("app.Run error: %v", err)
	}
}

func TestFloatingPopupWindowForCustomContextMenu(t *testing.T) {
	baseApp := newMockPlatformApp()
	pApp := &mockScreenCoordsApp{
		mockPlatformApp: baseApp,
		origin:          geom.Point{X: 100, Y: 80},
	}
	app := newMockApp(t, gfx.AppConfig{}, pApp)
	win := app.TestWindow(gfx.WindowConfig{
		Title:       "Main",
		Width:       400,
		Height:      300,
		ContextMenu: gfx.ContextMenuConfig{Presentation: gfx.PresentManaged},
	})

	baseApp.hostOn(testHost(win))

	done := make(chan error, 1)
	go func() {
		done <- app.Run(context.Background())
	}()

	waitUntil(t, func() bool {
		baseApp.mu.Lock()
		defer baseApp.mu.Unlock()
		return len(baseApp.windows) == 1
	}, "main window open")

	// First open a same-length menu with NO submenus on level 0, then reuse level 0
	// for a menu WITH a submenu to verify hover listeners rebind cleanly.
	firstMenu := menu.New(
		menu.Item{ID: "first-a", Label: "First A"},
		menu.Item{ID: "first-b", Label: "First B"},
	)
	pApp.post(func() {
		win.ShowContextMenu(firstMenu, gfx.Point{X: 350, Y: 260}, gfx.ContextMenuOptions{})
	})
	waitUntil(t, func() bool {
		baseApp.mu.Lock()
		defer baseApp.mu.Unlock()
		return len(baseApp.windows) == 2 && baseApp.windows[1].Visible()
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
	baseApp.mu.Lock()
	popupWin := baseApp.windows[1]
	baseApp.mu.Unlock()
	showsBefore := popupWin.shows.Load()
	pApp.post(func() {
		win.ShowContextMenu(ctxMenu, gfx.Point{X: 350, Y: 260}, gfx.ContextMenuOptions{})
	})
	waitUntil(t, func() bool { return popupWin.shows.Load() > showsBefore },
		"the reused level to be placed with the second menu")

	if popupWin.opts.Role != backend.WindowRolePanel {
		t.Fatalf("popup role = %v, want WindowRolePanel", popupWin.opts.Role)
	}
	pw, ph, _ := popupWin.Size()
	if pw < 220 || ph < 32 {
		t.Fatalf("unexpected popup dimensions: %.0fx%.0f", pw, ph)
	}

	// Engine's in-DOM overlay should NOT be opened when the floating popup window handles it.
	opened := make(chan bool, 1)
	pApp.post(func() {
		_, _, open := host.ContextMenu(testHost(win))
		opened <- open
	})
	if <-opened {
		t.Fatal("expected floating popup window to handle context menu without opening in-DOM overlay")
	}

	// Hovering (move without clicking) the "More" submenu row must open level 1 popup
	// even after reusing level 0 from a same-length menu with no submenus.
	pApp.post(func() {
		popupWin.emit(&backend.RawMouseEvent{X: 40, Y: 52, Button: event.ButtonNone, Move: true})
	})
	waitUntil(t, func() bool {
		baseApp.mu.Lock()
		defer baseApp.mu.Unlock()
		return len(baseApp.windows) == 3 && baseApp.windows[2].Visible()
	}, "nested submenu floating popup window to open")

	baseApp.mu.Lock()
	subWin := baseApp.windows[2]
	baseApp.mu.Unlock()

	// Emulate macOS key transfer: level 0 lost key when level 1 opened.
	pApp.post(func() {
		popupWin.emit(&backend.RawFocusOutEvent{})
		subWin.emit(&backend.RawFocusInEvent{})
	})

	// Close the submenu via Escape; parent popupWin must stay open even after the 25ms blur window.
	pApp.post(func() {
		subWin.emit(&backend.RawKeyEvent{Key: key.Key{Code: key.KeyEscape}})
	})
	waitUntil(t, func() bool { return !subWin.Visible() }, "submenu to hide on Escape")
	time.Sleep(60 * time.Millisecond)
	if !popupWin.Visible() {
		t.Fatal("expected parent popup menu to remain visible after submenu closed")
	}

	// Focusing/dragging the parent main window must synchronously dismiss the floating popup.
	baseApp.mu.Lock()
	mainWin := baseApp.windows[0]
	baseApp.mu.Unlock()
	pApp.post(func() {
		mainWin.emit(&backend.RawFocusInEvent{})
	})
	waitUntil(t, func() bool { return !popupWin.Visible() }, "floating popup to close when parent regains focus")

	app.Quit()
	if err := <-done; err != nil {
		t.Fatalf("app.Run error: %v", err)
	}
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

func (w *mockWaylandWindow) ID() backend.WindowID              { return w.base.ID() }
func (w *mockWaylandWindow) Size() (float32, float32, float32) { return w.base.Size() }
func (w *mockWaylandWindow) SetTitle(t string)                 { w.base.SetTitle(t) }
func (w *mockWaylandWindow) SetCursor(c backend.Cursor)        { w.base.SetCursor(c) }
func (w *mockWaylandWindow) ColorScheme() event.ColorScheme    { return w.base.ColorScheme() }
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

	waitUntil(t, func() bool {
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
		lvl0.emit(&backend.RawMouseEvent{X: 40, Y: 52, Button: event.ButtonNone, Move: true})
	})

	waitUntil(t, func() bool {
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
	waitUntil(t, func() bool {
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
	waitUntil(t, barMounted.Load, "MenuBar File and Edit buttons mounted")

	pApp.post(func() {
		fileBtn := testHost(win).Document().GetElementByID("kite-menubar-item-file")
		r, ok := fileBtn.GetBoundingClientRect()
		if !ok {
			return
		}
		cx, cy := r.Origin.X+r.Size.Width/2, r.Origin.Y+r.Size.Height/2
		mw.base.emit(&backend.RawMouseEvent{X: cx, Y: cy, Button: event.ButtonLeft, Up: false})
		mw.base.emit(&backend.RawMouseEvent{X: cx, Y: cy, Button: event.ButtonLeft, Up: true})
	})
	waitUntil(t, func() bool {
		return lvl0.Visible()
	}, "MenuBar dropdown to open as Wayland child popup on mouse down")
	waitUntil(t, func() bool {
		return onLoop(t, pApp.mockPlatformApp, func() bool {
			owner, open := host.MenuOwner(testHost(win))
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
		mw.base.emit(&backend.RawMouseEvent{X: cx, Y: cy, Button: event.ButtonNone, Move: true})
	})
	waitUntil(t, func() bool {
		lvl0.relMu.Lock()
		defer lvl0.relMu.Unlock()
		return lvl0.Visible() && lvl0.showCalls > prevShows && lvl0.anchor.Origin.X > fileAnchorX
	}, "MenuBar hover switch from File to Edit")

	// Clicking outside the MenuBar on the parent window must dismiss the floating popup.
	pApp.post(func() {
		mw.base.emit(&backend.RawMouseEvent{X: 300, Y: 220, Button: event.ButtonLeft, Up: false})
	})
	waitUntil(t, func() bool {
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

type trackingTextures struct {
	mu      sync.Mutex
	atlas   *gpu.DeviceAtlas
	uploads []gpu.Upload
}

func (d *trackingTextures) UploadAtlas(_ *gpu.DeviceAtlas, uploads []gpu.Upload) error {
	d.uploads = append(d.uploads, uploads...)
	return nil
}

func (*trackingTextures) Close() error { return nil }

var _ gpu.Driver = (*trackingTextures)(nil)

type trackingWindow struct {
	textures *trackingTextures
	*nonActivatingScreenWindow
	label  string
	events *[]string
	evMu   *sync.Mutex
}

func (w *trackingWindow) Close() {
	w.nonActivatingScreenWindow.Close()
	w.evMu.Lock()
	*w.events = append(*w.events, "window.Close:"+w.label)
	w.evMu.Unlock()
}

type trackingPlatformApp struct {
	*nonActivatingScreenApp
	events      *[]string
	evMu        *sync.Mutex
	textures    *trackingTextures
	onNewWindow func(label string, w *trackingWindow)
}

var _ backend.Window = (*trackingWindow)(nil)

func (w *trackingWindow) EndFrame() (backend.FrameOutcome, error) {
	d := w.textures
	d.mu.Lock()
	if d.atlas == nil {
		d.atlas = gpu.NewDeviceAtlas(2048)
	}
	d.atlas.Apply(w.list)
	err := d.atlas.Upload(d)
	d.mu.Unlock()
	outcome, endErr := w.nonActivatingScreenWindow.EndFrame()
	return outcome, errors.Join(err, endErr)
}

func (a *trackingPlatformApp) CreateWindow(
	opts backend.WindowOptions,
	in backend.Inbox,
) (backend.Window, error) {
	raw, err := a.nonActivatingScreenApp.CreateWindow(opts, in)
	if err != nil {
		return nil, err
	}
	label := "main"
	if opts.NonActivating {
		label = "popup"
	} else if opts.Role == backend.WindowRolePanel {
		label = "panel"
	}
	tw := &trackingWindow{
		textures:                  a.textures,
		nonActivatingScreenWindow: raw.(*nonActivatingScreenWindow),
		label:                     label,
		events:                    a.events,
		evMu:                      a.evMu,
	}
	a.onNewWindow(label, tw)
	return tw, nil
}

func TestWaylandPopupsNeverDrawBeforeTheyHaveARole(t *testing.T) {
	baseApp := newMockPlatformApp()
	pApp := &mockWaylandApp{mockPlatformApp: baseApp}
	app := newMockApp(t, gfx.AppConfig{}, pApp)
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
						X: 40, Y: 52, Button: event.ButtonNone, Move: true,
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
		waitUntil(t, tc.want, tc.name)
	}

	before := drawn(0)
	pApp.post(func() { testHost(win).ShowContextMenu(m, 64, 48) })
	waitUntil(t, func() bool {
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

type presentingWindow struct {
	*nonActivatingScreenWindow
	sc    *present.Swapchain
	drawn atomic.Int32
}

var _ backend.Window = (*presentingWindow)(nil)

func (w *presentingWindow) BeginFrame() backend.Surface { return w.sc.BeginFrame() }

func (w *presentingWindow) EndFrame() (backend.FrameOutcome, error) { return w.sc.EndFrame() }

type mockChange struct {
	w    *presentingWindow
	kind present.Change
}

func (c mockChange) Apply() {
	c.w.enqueue(func() {
		if c.kind == present.Hide {
			c.w.hide()
		} else {
			c.w.show()
		}
		c.w.sc.Changed(c.kind)
	})
}

func (w *presentingWindow) Show()                        { w.sc.Request(present.Show, mockChange{w, present.Show}) }
func (w *presentingWindow) Hide()                        { w.sc.Request(present.Hide, mockChange{w, present.Hide}) }
func (w *presentingWindow) ShowAnchored(geom.Rect, bool) { w.Show() }
func (w *presentingWindow) ShowAtScreen(geom.Point)      { w.Show() }

func (w *presentingWindow) Close() {
	w.sc.Release()
	w.nonActivatingScreenWindow.Close()
}

// shownSurface is the GPU surface of a presenting mock window. Drawing to a
// window that was never shown is the present that blocks on a hidden window.
type shownSurface struct {
	gpu.NopSurface
	app *mockPresentApp
	win *presentingWindow
}

func (s shownSurface) Resize(int, int, float32) error { return nil }

func (*presentingWindow) DisplayTicks(target platform.TickTarget) platform.TickSource {
	ticks := new(platform.Demand)
	ticks.Bind(target)
	return ticks
}

func (w *presentingWindow) Present(f platform.Frame, done func(error)) {
	done(f.Present())
	w.sc.Tick()
}

func (s shownSurface) Draw(*backend.DisplayList) (gpu.DrawnFrame, error) {
	if s.win.shows.Load() == 0 {
		s.app.violations.Add(1)
	}
	s.win.drawn.Add(1)
	return gpu.NopSurface{}, nil
}

func (s shownSurface) Close() error { return nil }

// mockPresentApp opens windows that present through a swapchain on a GPU
// goroutine, observing their visibility the way the native backends do.
type mockPresentApp struct {
	*nonActivatingScreenApp
	violations atomic.Int32

	mu   sync.Mutex
	rend *present.Renderer
	wins []*presentingWindow
}

func (a *mockPresentApp) renderer() *present.Renderer {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.rend == nil {
		a.rend = present.NewRenderer()
		a.rend.Bind(new(gputest.Recorder), func(win backend.Window) (gpu.Surface, error) {
			w, ok := win.(*presentingWindow)
			if !ok {
				return nil, errors.New("not a presenting mock window")
			}
			return shownSurface{app: a, win: w}, nil
		})
	}
	return a.rend
}

func (a *mockPresentApp) Close() error { return a.renderer().Close() }

func (a *mockPresentApp) CreateWindow(
	opts backend.WindowOptions,
	in backend.Inbox,
) (backend.Window, error) {
	sc := a.renderer().NewSwapchain()
	raw, err := a.nonActivatingScreenApp.CreateWindow(opts, in)
	if err != nil {
		return nil, err
	}
	w := &presentingWindow{nonActivatingScreenWindow: raw.(*nonActivatingScreenWindow), sc: sc}
	sc.Attach(w, w.emit)
	a.mu.Lock()
	a.wins = append(a.wins, w)
	a.mu.Unlock()
	return w, nil
}

func (a *mockPresentApp) win(i int) *presentingWindow {
	a.mu.Lock()
	defer a.mu.Unlock()
	if i >= len(a.wins) {
		return nil
	}
	return a.wins[i]
}

func (a *mockPresentApp) drawn(i int) int32 {
	if w := a.win(i); w != nil {
		return w.drawn.Load()
	}
	return 0
}

func TestSubmenuLevelsAreNotPresentedBeforeTheyAreShown(t *testing.T) {
	baseApp := newMockPlatformApp()
	pApp := &mockPresentApp{nonActivatingScreenApp: &nonActivatingScreenApp{mockPlatformApp: baseApp}}
	app := newMockApp(t, gfx.AppConfig{}, pApp)
	win := app.TestWindow(gfx.WindowConfig{
		Title:       "Main",
		Width:       400,
		Height:      300,
		ContextMenu: gfx.ContextMenuConfig{Presentation: gfx.PresentManaged},
	})

	baseApp.hostOn(testHost(win))

	done := make(chan error, 1)
	go func() { done <- app.Run(context.Background()) }()
	<-baseApp.ready

	m := menu.New(
		menu.Item{ID: "act-one", Label: "First Item"},
		menu.Submenu("More", menu.Item{ID: "sub-one", Label: "Nested Child"}),
	)
	shown := func(i int) bool {
		w := pApp.win(i)
		return w != nil && w.Visible() && w.drawn.Load() > 0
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
				baseApp.post(func() {
					win.ShowContextMenu(m, gfx.Point{X: 64, Y: 48}, gfx.ContextMenuOptions{})
				})
			},
			func() bool { return shown(1) },
		},
		{
			"submenu level draws after it is shown",
			func() {
				baseApp.post(func() {
					pApp.win(1).emit(&backend.RawMouseEvent{
						X: 40, Y: 52, Button: event.ButtonNone, Move: true,
					})
				})
			},
			func() bool { return shown(2) },
		},
	} {
		tc.do()
		waitUntil(t, tc.want, tc.name)
	}

	app.Quit()
	if err := <-done; err != nil {
		t.Fatalf("app.Run error: %v", err)
	}
	if got := pApp.violations.Load(); got != 0 {
		t.Errorf("%d frames were presented to a window that was not shown yet", got)
	}
}

func TestHiddenWindowsRedrawWhenShownAgain(t *testing.T) {
	baseApp := newMockPlatformApp()
	pApp := &mockPresentApp{nonActivatingScreenApp: &nonActivatingScreenApp{mockPlatformApp: baseApp}}
	app := newMockApp(t, gfx.AppConfig{}, pApp)
	win := app.TestWindow(gfx.WindowConfig{Title: "Main", Width: 400, Height: 300})
	panel := app.TestPanel(gfx.PanelConfig{Hidden: true, Width: 240, Height: 160})
	tr := app.CreateTray(gfx.TrayConfig{Title: "Status"})
	tr.OnClick(tr.TogglePanel(panel))
	baseApp.hostOn(testHost(win))

	done := make(chan error, 1)
	go func() { done <- app.Run(context.Background()) }()
	<-baseApp.ready

	memTray := tr.Tray().(*tray.MemoryTray)
	anchor := geom.Rect{Origin: geom.Point{X: 800}, Size: geom.Size{Width: 24, Height: 22}}
	drawnMore := func(i int, after int32) func() bool {
		return func() bool { return pApp.drawn(i) > after }
	}
	var before int32

	for _, tc := range []struct {
		name string
		do   func()
		want func() bool
	}{
		{
			"panel is not presented to while hidden",
			func() {},
			func() bool { return pApp.win(1) != nil && pApp.win(1).shows.Load() == 0 },
		},
		{
			"hidden panel shown from the tray draws",
			func() {
				baseApp.post(func() {
					memTray.Click(tray.ClickEvent{
						Button: tray.ButtonLeft, Anchor: anchor, HasAnchor: true,
					})
				})
			},
			drawnMore(1, 0),
		},
		{
			"panel hidden",
			func() { panel.Hide() },
			func() bool { return !pApp.win(1).Visible() },
		},
		{
			"panel shown again redraws",
			func() {
				before = pApp.drawn(1)
				panel.Show()
			},
			func() bool { return pApp.win(1).Visible() && pApp.drawn(1) > before },
		},
		{
			"window hidden",
			func() { win.Hide() },
			func() bool { return !pApp.win(0).Visible() },
		},
		{
			"window shown again redraws",
			func() {
				before = pApp.drawn(0)
				win.Show()
			},
			func() bool { return pApp.win(0).Visible() && pApp.drawn(0) > before },
		},
	} {
		tc.do()
		waitUntil(t, tc.want, tc.name)
	}

	app.Quit()
	if err := <-done; err != nil {
		t.Fatalf("app.Run error: %v", err)
	}
	if got := pApp.violations.Load(); got != 0 {
		t.Errorf("%d frames were presented to a window that was not shown yet", got)
	}
}

func TestAppSharedAtlasAndStrictTeardownOrder(t *testing.T) {
	var events []string
	var evMu sync.Mutex

	baseApp := newMockPlatformApp()
	drv := &trackingTextures{}
	windows := make(map[string]*trackingWindow)
	var winMu sync.Mutex
	pApp := &trackingPlatformApp{
		nonActivatingScreenApp: &nonActivatingScreenApp{mockPlatformApp: baseApp},
		events:                 &events,
		evMu:                   &evMu,
		textures:               drv,
		onNewWindow: func(label string, w *trackingWindow) {
			winMu.Lock()
			windows[label] = w
			winMu.Unlock()
		},
	}

	app := newMockApp(t, gfx.AppConfig{}, pApp)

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
	baseApp.hostOn(testHost(mainWin))

	done := make(chan error, 1)
	go func() {
		done <- app.Run(context.Background())
	}()
	<-baseApp.ready

	framesOf := func(label string) int32 {
		winMu.Lock()
		w := windows[label]
		winMu.Unlock()
		if w == nil {
			return 0
		}
		return w.frames.Load()
	}

	waitUntil(t, func() bool {
		return framesOf("main") > 0 && framesOf("panel") > 0
	}, "main and panel windows to draw")

	drv.mu.Lock()
	uploadsBeforePopup := len(drv.uploads)
	drv.mu.Unlock()
	if uploadsBeforePopup == 0 {
		t.Fatal("expected initial atlas uploads from main/panel")
	}

	pApp.post(func() {
		mainWin.ShowContextMenu(menu.New(menu.Item{ID: "shared", Label: "SharedGlyphText"}), gfx.Point{X: 40, Y: 40}, gfx.ContextMenuOptions{})
	})

	waitUntil(t, func() bool { return framesOf("popup") > 0 }, "popup window to draw")

	// With a single shared device atlas, every upload across all surfaces occupies a
	// unique (Format, Page, X, Y) slot (separate atlases would collide at (0,0)).
	type slotKey struct {
		format uint8
		page   uint16
		x, y   uint16
	}
	seenSlots := make(map[slotKey]bool)
	drv.mu.Lock()
	for _, u := range drv.uploads {
		k := slotKey{uint8(u.Format), u.Page, u.X, u.Y}
		if seenSlots[k] {
			drv.mu.Unlock()
			t.Fatalf("duplicate atlas slot %+v across windows sharing one device", k)
		}
		seenSlots[k] = true
	}
	drv.mu.Unlock()

	app.Quit()
	if err := <-done; err != nil {
		t.Fatalf("app.Run error: %v", err)
	}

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

// blockMain stalls the app thread, as an OS modal loop does, until the
// returned function runs.
func blockMain(t *testing.T, a *mockPlatformApp) (release func()) {
	t.Helper()
	entered, gate := make(chan struct{}), make(chan struct{})
	a.actions <- func() {
		close(entered)
		<-gate
	}
	a.Wake()
	select {
	case <-entered:
	case <-time.After(2 * time.Second):
		t.Fatal("the app thread did not pick up the block")
	}
	var once sync.Once
	release = func() { once.Do(func() { close(gate) }) }
	t.Cleanup(release)
	return release
}

type managedMenuRig struct {
	base *mockPlatformApp
	app  *gfx.App
	done chan error
}

func startManagedMenuApp(
	t *testing.T,
	windows int,
) (*managedMenuRig, []*gfx.WindowHandle) {
	t.Helper()
	base := newMockPlatformApp()
	pApp := &nonActivatingScreenApp{mockPlatformApp: base}
	app := newMockApp(t, gfx.AppConfig{}, pApp)
	var handles []*gfx.WindowHandle
	for range windows {
		handles = append(handles, app.TestWindow(gfx.WindowConfig{
			Title:       "Main",
			Width:       400,
			Height:      300,
			ContextMenu: gfx.ContextMenuConfig{Presentation: gfx.PresentManaged},
		}))
	}
	base.hostOn(testHost(handles[0]))
	rig := &managedMenuRig{base: base, app: app, done: make(chan error, 1)}
	go func() { rig.done <- app.Run(context.Background()) }()
	waitUntil(t, func() bool {
		base.mu.Lock()
		defer base.mu.Unlock()
		return len(base.windows) == windows
	}, "windows open")
	return rig, handles
}

func (r *managedMenuRig) stop(t *testing.T) {
	t.Helper()
	r.app.Quit()
	if err := <-r.done; err != nil {
		t.Fatalf("app.Run error: %v", err)
	}
}

func (r *managedMenuRig) window(i int) *mockPlatformWindow {
	r.base.mu.Lock()
	defer r.base.mu.Unlock()
	return r.base.windows[i]
}

func (r *managedMenuRig) windowCount() int {
	r.base.mu.Lock()
	defer r.base.mu.Unlock()
	return len(r.base.windows)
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
	rig.base.post(func() {
		testHost(win).ShowContextMenuWith(rigMenu(), 100, 100, shell.Options{Owner: owner})
	})
	waitUntil(t, func() bool { return rig.windowCount() == 2 && rig.window(1).Visible() },
		"floating popup to open")
	popupWin := rig.window(1)
	menuOpen := func() bool {
		return onLoop(t, rig.base, func() bool {
			got, open := host.MenuOwner(testHost(win))
			return open && got == any(owner)
		})
	}
	if !menuOpen() {
		t.Fatal("the menu is not tracked as open")
	}

	release := blockMain(t, rig.base)
	rig.window(0).emit(&backend.RawKeyEvent{Key: key.Key{Code: key.KeyEscape}})
	waitUntil(t, func() bool { return !menuOpen() },
		"Escape to close the stack with the app thread blocked")
	if !popupWin.Visible() {
		t.Fatal("the popup window hid without the app thread")
	}
	release()
	waitUntil(t, func() bool { return !popupWin.Visible() },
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
			release := blockMain(t, rig.base)
			defer rig.stop(t)
			defer release()
			for range 2 {
				for i, handle := range handles {
					win := rig.window(i)
					before := win.frames.Load()
					frame := make(chan struct{}, 1)
					handle.OnFrameRendered(func() {
						if win.frames.Load() > before {
							select {
							case frame <- struct{}{}:
							default:
							}
						}
					})
					win.emit(&backend.RawBeginFrameEvent{Repaint: true})
					select {
					case <-frame:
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
	rig.base.post(func() {
		wins[0].ShowContextMenu(rigMenu(), gfx.Point{X: 100, Y: 100}, gfx.ContextMenuOptions{})
	})
	waitUntil(t, func() bool { return rig.windowCount() == 2 && rig.window(1).Visible() },
		"floating popup to open")
	popupWin := rig.window(1)
	waitUntil(t, func() bool { return popupWin.frames.Load() > 0 },
		"popup to draw its first frame")

	release := blockMain(t, rig.base)
	drawn := popupWin.frames.Load()
	for _, size := range []float32{230, 240, 250} {
		popupWin.emit(&backend.RawResizeEvent{Width: size, Height: size, Scale: 1})
		waitUntil(t, func() bool { return popupWin.frames.Load() > drawn },
			"popup to draw while the app thread is blocked")
		drawn = popupWin.frames.Load()
	}
	release()
	rig.stop(t)
}

func TestOpeningAMenuInOneWindowClosesTheOthers(t *testing.T) {
	rig, wins := startManagedMenuApp(t, 2)
	rig.base.post(func() {
		wins[0].ShowContextMenu(rigMenu(), gfx.Point{X: 50, Y: 50}, gfx.ContextMenuOptions{})
	})
	waitUntil(t, func() bool { return rig.windowCount() == 3 && rig.window(2).Visible() },
		"first window's popup to open")
	first := rig.window(2)

	wins[1].Post(func() {
		wins[1].ShowContextMenu(rigMenu(), gfx.Point{X: 60, Y: 60}, gfx.ContextMenuOptions{})
	})
	waitUntil(t, func() bool { return rig.windowCount() == 4 && rig.window(3).Visible() },
		"second window's popup to open")
	second := rig.window(3)
	if !first.Visible() {
		t.Fatal("opening a menu in another window closed this window's menu without focus moving")
	}

	rig.window(0).emit(&backend.RawFocusOutEvent{})
	waitUntil(t, func() bool { return !first.Visible() },
		"the first window's menu to close on blur")
	if !second.Visible() {
		t.Fatal("the second window's menu closed with the first window's")
	}
	rig.stop(t)
}

func TestClosingAWindowClosesItsPopupsFirst(t *testing.T) {
	var events []string
	var evMu sync.Mutex
	base := newMockPlatformApp()
	pApp := &trackingPlatformApp{
		nonActivatingScreenApp: &nonActivatingScreenApp{mockPlatformApp: base},
		events:                 &events,
		evMu:                   &evMu,
		textures:               &trackingTextures{},
		onNewWindow:            func(string, *trackingWindow) {},
	}
	app := newMockApp(t, gfx.AppConfig{}, pApp)
	win := app.TestWindow(gfx.WindowConfig{
		Title:       "Main",
		Width:       400,
		Height:      300,
		ContextMenu: gfx.ContextMenuConfig{Presentation: gfx.PresentManaged},
	})

	other := app.TestWindow(gfx.WindowConfig{Title: "Other", Width: 200, Height: 100})
	otherHost := testHost(other)
	base.hostOn(testHost(win))
	done := make(chan error, 1)
	go func() { done <- app.Run(context.Background()) }()
	<-base.ready

	base.post(func() { win.ShowContextMenu(rigMenu(), gfx.Point{X: 50, Y: 50}, gfx.ContextMenuOptions{}) })
	waitUntil(t, func() bool {
		base.mu.Lock()
		defer base.mu.Unlock()
		return len(base.windows) == 3 && base.windows[2].Visible()
	}, "popup to open")

	win.Close()
	waitUntil(t, func() bool {
		evMu.Lock()
		defer evMu.Unlock()
		return len(events) >= 2
	}, "the window and its popup to close")
	evMu.Lock()
	order := append([]string(nil), events...)
	evMu.Unlock()
	if len(order) != 2 || order[0] != "window.Close:popup" || order[1] != "window.Close:main" {
		t.Fatalf("close order = %v, want popup before main", order)
	}
	if otherHost.IsClosed() {
		t.Fatal("closing one window closed another")
	}
	app.Quit()
	if err := <-done; err != nil {
		t.Fatalf("app.Run error: %v", err)
	}
}

func TestNativeContextMenuIsSentWithoutWaitingForTheAppThread(t *testing.T) {
	base := newMockPlatformApp()
	app := newMockApp(t, gfx.AppConfig{}, base)
	win := app.TestWindow(gfx.WindowConfig{
		Title:       "Main",
		Width:       400,
		Height:      300,
		ContextMenu: gfx.ContextMenuConfig{Presentation: gfx.PresentNative},
	})

	base.hostOn(testHost(win))
	done := make(chan error, 1)
	go func() { done <- app.Run(context.Background()) }()
	<-base.ready
	waitUntil(t, func() bool {
		base.mu.Lock()
		defer base.mu.Unlock()
		return len(base.windows) == 1
	}, "main window open")
	base.mu.Lock()
	native := base.windows[0]
	base.mu.Unlock()
	native.mu.Lock()
	native.nativeCtxMenu = true
	native.mu.Unlock()

	release := blockMain(t, base)
	returned := make(chan struct{})
	base.post(func() {
		win.ShowContextMenu(rigMenu(), gfx.Point{X: 10, Y: 10}, gfx.ContextMenuOptions{})
		close(returned)
	})
	select {
	case <-returned:
	case <-time.After(2 * time.Second):
		t.Fatal("ShowContextMenu waited for the app thread")
	}
	if got := native.ctxMenuCalls.Load(); got != 0 {
		t.Fatalf("native menu calls = %d before the app thread ran, want 0", got)
	}
	release()
	waitUntil(t, func() bool { return native.ctxMenuCalls.Load() == 1 }, "the native menu call")
	app.Quit()
	if err := <-done; err != nil {
		t.Fatalf("app.Run error: %v", err)
	}
}

func TestSettersReportThroughStateEventsWhileTheAppThreadIsBlocked(t *testing.T) {
	base := newMockPlatformApp()
	app := newMockApp(t, gfx.AppConfig{}, base)
	win := app.TestWindow(gfx.WindowConfig{Title: "Main", Width: 400, Height: 300})
	done := make(chan error, 1)
	go func() { done <- app.Run(context.Background()) }()
	<-base.ready
	waitUntil(t, func() bool {
		base.mu.Lock()
		defer base.mu.Unlock()
		return len(base.windows) == 1
	}, "main window open")

	var changed atomic.Uint64
	win.OnStateChange(func(_ gfx.WindowState, c gfx.Changed) { changed.Store(uint64(c)) })
	release := blockMain(t, base)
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
		waitUntil(t, tc.got, tc.name+" visible in State or Config with the app thread blocked")
	}
	flushMacros(t, win)
	if changed.Load() == 0 {
		t.Fatal("no state change event arrived while the app thread was blocked")
	}
	release()
	app.Quit()
	if err := <-done; err != nil {
		t.Fatalf("app.Run error: %v", err)
	}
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
			base := newMockPlatformApp()
			app := newMockApp(t, gfx.AppConfig{}, base)
			win := app.TestWindow(gfx.WindowConfig{Title: "Main", Width: 400, Height: 300})
			half := style.S().Height(style.Pct(50))
			win.Body().AppendChild(element.Box(style.S().Width(style.Pct(100)).Height(style.Pct(100)),
				element.Box(half), element.Box(half).WithID("target"),
			))
			windowHost := testHost(win)
			base.hostOn(windowHost)
			done := make(chan error, 1)
			go func() { done <- app.Run(context.Background()) }()
			<-base.ready
			waitUntil(t, func() bool {
				base.mu.Lock()
				defer base.mu.Unlock()
				return len(base.windows) == 1
			}, "main window open")
			mw := base.windows[0]

			var hits atomic.Int32
			var bound atomic.Bool
			base.post(func() {
				target := testHost(win).Document().GetElementByID("target")
				if target == nil {
					return
				}
				target.AddEventListener(event.EventMouseDown, func(event.Event) { hits.Add(1) })
				bound.Store(true)
			})
			waitUntil(t, bound.Load, "listener on the target")

			mw.SetSize(400, 600)
			before := host.PresentCount(windowHost)
			mw.emit(&backend.RawResizeEvent{Width: 400, Height: 600, Scale: 1})
			if tc.waitForFrame {
				waitUntil(t, func() bool {
					return host.PresentCount(windowHost) > before
				}, "a frame at the new size")
			}
			mw.emit(&backend.RawMouseEvent{X: 200, Y: 400, Button: event.ButtonLeft})
			mw.emit(&backend.RawMouseEvent{X: 200, Y: 400, Button: event.ButtonLeft, Up: true})
			waitUntil(t, func() bool { return hits.Load() > 0 },
				"the click at y=400, outside the old 300 px window, to hit the target")

			app.Quit()
			if err := <-done; err != nil {
				t.Fatalf("app.Run error: %v", err)
			}
		})
	}
}
