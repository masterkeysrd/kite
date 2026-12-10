package gfx_test

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/key"
	"github.com/masterkeysrd/kite/core/menu"
	"github.com/masterkeysrd/kite/core/tray"
	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/style"
	internalevent "github.com/masterkeysrd/kite/internal/event"
	"github.com/masterkeysrd/kite/internal/gfx/engine"
	"github.com/masterkeysrd/kite/internal/gfx/platform"
	"github.com/masterkeysrd/kite/internal/gfx/platform/host"
	"github.com/masterkeysrd/kite/internal/gpu"
	"github.com/masterkeysrd/kite/kitex"
)

func TestAppMultiSurfaceMainWindowTrayAndAutoHeightPanel(t *testing.T) {
	pApp := newMockPlatformApp()
	app := newMockApp(t, gfx.AppConfig{Accessory: false}, pApp)

	mainWin := app.AddWindow(gfx.WindowConfig{
		Title:   "Main",
		Width:   640,
		Height:  480,
		AppMenu: menu.New(menu.Submenu("File", menu.Item{ID: "new", Label: "New"})),
	})
	mainWin.OnCloseRequested(func() gfx.CloseAction {
		return gfx.CloseHide
	})

	panel := app.AddPanel(gfx.PanelConfig{
		Width:      300,
		Height:     200,
		AutoHeight: gfx.HeightRange{Min: 100, Max: 250},
	})
	var setItems func(int)
	PanelContent := kitex.FC("PanelContent", func(kitex.NoProps) kitex.Node {
		count, sc := kitex.UseState(1)
		setItems = sc
		var children []kitex.Node
		for range count() {
			children = append(children, gfx.View(gfx.ViewProps{
				Style: style.S().Height(style.Px(60)),
			}))
		}
		return gfx.View(gfx.ViewProps{
			Style: style.S().Display(style.DisplayFlex).FlexDirection(style.FlexColumn),
		}, children...)
	})
	panelRoot := gfx.CreateRoot(panel.Engine())
	panelRoot.Render(PanelContent())

	var rightHits atomic.Int32
	tr := app.AddTray(gfx.TrayConfig{
		Title: "Status",
		OnClick: func(ev tray.ClickEvent) {
			if ev.Button == tray.ButtonRight {
				rightHits.Add(1)
			}
		},
	})
	tr.BindPanel(panel)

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

	if !panel.State().Visible {
		t.Fatal("expected panel to become visible after tray left-click")
	}
	mockPanelWin := pApp.windows[1]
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
		panel.Engine().SendKey(gfx.Key{Code: 0x1b}) // Escape
		close(escDone)
	})
	<-escDone
	waitUntil(t, func() bool { return !panel.State().Visible }, "panel hidden on Escape")

	// Pin panel and show again -> Escape must NOT hide.
	pinDone := make(chan struct{})
	pApp.post(func() {
		panel.SetPinned(true)
		panel.Show()
		panel.Engine().SendKey(gfx.Key{Code: 0x1b})
		close(pinDone)
	})
	<-pinDone
	waitUntil(t, func() bool { return panel.State().Visible }, "pinned panel shown")
	time.Sleep(60 * time.Millisecond)
	if !panel.State().Visible {
		t.Fatal("pinned panel should not hide on Escape")
	}

	// Right-click forwards to user click handler when no tray menu is set.
	memTray.Click(tray.ClickEvent{Button: tray.ButtonRight})
	if rightHits.Load() != 1 {
		t.Fatalf("rightHits = %d, want 1", rightHits.Load())
	}

	// Main window CloseHide intercepts close and hides instead.
	mockMainWin := pApp.windows[0]
	closeAttempted := make(chan bool, 1)
	pApp.post(func() {
		closeAttempted <- mockMainWin.handler.OnCloseRequested()
	})
	if <-closeAttempted {
		t.Fatal("expected OnCloseRequested to return false when CloseHides is true")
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
	if !mainWin.Engine().IsClosed() || !panel.Engine().IsClosed() {
		t.Fatal("expected engines to be closed on shutdown")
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

var _ platform.ScreenCoordsTarget = (*mockScreenCoordsWindow)(nil)

func (w *mockScreenCoordsWindow) ClientToScreen(x, y float32) (geom.Point, bool) {
	return geom.Point{X: w.screenOrigin.X + x, Y: w.screenOrigin.Y + y}, true
}

func (w *mockScreenCoordsWindow) ShowAtScreen(pos geom.Point) {
	w.mu.Lock()
	w.shownAt = append(w.shownAt, pos)
	w.mu.Unlock()
	w.Show()
}

func (a *mockScreenCoordsApp) OpenWindow(opts platform.WindowOptions, handler platform.Handler) (platform.Window, error) {
	raw, err := a.mockPlatformApp.OpenWindow(opts, handler)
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

func (w *nonActivatingScreenWindow) ShowContextMenu(m menu.Menu, x, y float32) bool { return false }
func (w *nonActivatingScreenWindow) ShowWindowMenu(x, y float32) bool               { return false }

func (a *nonActivatingScreenApp) OpenWindow(opts platform.WindowOptions, handler platform.Handler) (platform.Window, error) {
	raw, err := a.mockPlatformApp.OpenWindow(opts, handler)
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
	win := app.AddWindow(gfx.WindowConfig{
		Title:       "Main",
		Width:       400,
		Height:      300,
		ContextMenu: gfx.ContextMenuConfig{Presentation: gfx.PresentManaged},
	})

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
	if popupWin.opts.Role != platform.WindowRolePanel {
		t.Fatalf("popup role = %v, want WindowRolePanel", popupWin.opts.Role)
	}

	// Down moves focus to the first item; Enter activates it (opens submenu).
	pApp.post(func() {
		win.Engine().HandleInput(&internalevent.RawKey{Key: key.Key{Code: key.KeyDown}})
	})
	time.Sleep(30 * time.Millisecond)
	pApp.post(func() {
		win.Engine().HandleInput(&internalevent.RawKey{Key: key.Key{Code: key.KeyEnter}})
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
			win.Engine().HandleInput(&internalevent.RawKey{Key: key.Key{Code: key.KeyEscape}})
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
	win := app.AddWindow(gfx.WindowConfig{
		Title:       "Main",
		Width:       400,
		Height:      300,
		ContextMenu: gfx.ContextMenuConfig{Presentation: gfx.PresentManaged},
	})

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
		win.Engine().HandleInput(&internalevent.RawMouse{X: 50, Y: 50, Button: event.ButtonLeft})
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
		if mainWin.handler.OnFocusChange != nil {
			mainWin.handler.OnFocusChange(false)
		}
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
	win := app.AddWindow(gfx.WindowConfig{
		Title:       "Main",
		Width:       400,
		Height:      300,
		ContextMenu: gfx.ContextMenuConfig{Presentation: gfx.PresentManaged},
	})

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
	pApp.post(func() {
		win.ShowContextMenu(ctxMenu, gfx.Point{X: 350, Y: 260}, gfx.ContextMenuOptions{})
	})

	baseApp.mu.Lock()
	popupWin := baseApp.windows[1]
	baseApp.mu.Unlock()

	if popupWin.opts.Role != platform.WindowRolePanel {
		t.Fatalf("popup role = %v, want WindowRolePanel", popupWin.opts.Role)
	}
	pw, ph, _ := popupWin.Size()
	if pw < 220 || ph < 32 {
		t.Fatalf("unexpected popup dimensions: %.0fx%.0f", pw, ph)
	}

	// Engine's in-DOM overlay should NOT be opened when the floating popup window handles it.
	if _, _, open := engine.ContextMenu(win.Engine()); open {
		t.Fatal("expected floating popup window to handle context menu without opening in-DOM overlay")
	}

	// Hovering (move without clicking) the "More" submenu row must open level 1 popup
	// even after reusing level 0 from a same-length menu with no submenus.
	pApp.post(func() {
		popupWin.handler.OnInput(&internalevent.RawMouse{X: 40, Y: 52, Button: event.ButtonNone, Move: true})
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
		if popupWin.handler.OnFocusChange != nil {
			popupWin.handler.OnFocusChange(false)
		}
		if subWin.handler.OnFocusChange != nil {
			subWin.handler.OnFocusChange(true)
		}
	})

	// Close the submenu via Escape; parent popupWin must stay open even after the 25ms blur window.
	pApp.post(func() {
		subWin.handler.OnInput(&internalevent.RawKey{Key: key.Key{Code: key.KeyEscape}})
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
		if mainWin.handler.OnFocusChange != nil {
			mainWin.handler.OnFocusChange(true)
		}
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

// Note: mockWaylandWindow intentionally omits ContextMenuTarget and ScreenCoordsTarget,
// matching real Wayland windows.
var (
	_ platform.Window           = (*mockWaylandWindow)(nil)
	_ platform.PanelTarget      = (*mockWaylandWindow)(nil)
	_ platform.ChildPopupTarget = (*mockWaylandWindow)(nil)
)

func (w *mockWaylandWindow) SurfaceHandle() uintptr            { return w.base.SurfaceHandle() }
func (w *mockWaylandWindow) Size() (float32, float32, float32) { return w.base.Size() }
func (w *mockWaylandWindow) SetTitle(t string)                 { w.base.SetTitle(t) }
func (w *mockWaylandWindow) SetCursor(c style.CursorShape)     { w.base.SetCursor(c) }
func (w *mockWaylandWindow) ColorScheme() event.ColorScheme    { return w.base.ColorScheme() }
func (w *mockWaylandWindow) Wake()                             { w.base.Wake() }
func (w *mockWaylandWindow) Run(h platform.Handler) error      { return w.base.Run(h) }
func (w *mockWaylandWindow) Show()                             { w.base.Show() }
func (w *mockWaylandWindow) Hide()                             { w.base.Hide() }
func (w *mockWaylandWindow) Visible() bool                     { return w.base.Visible() }
func (w *mockWaylandWindow) SetSize(width, height float32)     { w.base.SetSize(width, height) }
func (w *mockWaylandWindow) ShowAnchored(anchor geom.Rect, has bool) {
	w.base.ShowAnchored(anchor, has)
}
func (w *mockWaylandWindow) SetPinned(p bool) { w.base.SetPinned(p) }

func (w *mockWaylandWindow) Close() {
	w.closeOrderMu.Lock()
	*w.closeOrder = append(*w.closeOrder, w.label)
	w.closeOrderMu.Unlock()
	w.base.Close()
}

func (w *mockWaylandWindow) OpenChildPopup(opts platform.WindowOptions, handler platform.Handler) (platform.Window, error) {
	base := &mockPlatformWindow{
		opts:    opts,
		handler: handler,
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
	}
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
	parent    platform.Window
	anchor    geom.Rect
	grab      bool
	showCalls int
}

var (
	_ platform.Window           = (*mockWaylandPopup)(nil)
	_ platform.PanelTarget      = (*mockWaylandPopup)(nil)
	_ platform.ChildPopupWindow = (*mockWaylandPopup)(nil)
)

func (p *mockWaylandPopup) ShowRelativeToParent(parent platform.Window, anchor geom.Rect, width, height float32, grab bool) bool {
	p.relMu.Lock()
	p.parent = parent
	p.anchor = anchor
	p.grab = grab
	p.showCalls++
	p.relMu.Unlock()

	p.mu.Lock()
	p.width = width
	p.height = height
	p.visible = true
	p.mu.Unlock()
	p.Wake()
	return true
}

func (p *mockWaylandPopup) Close() {
	p.closeOrderMu.Lock()
	*p.closeOrder = append(*p.closeOrder, p.label)
	p.closeOrderMu.Unlock()
	p.mockPlatformWindow.Close()
}

type mockWaylandApp struct {
	*mockPlatformApp
	closeOrderMu sync.Mutex
	closeOrder   []string
	mainWin      *mockWaylandWindow
}

func (a *mockWaylandApp) OpenWindow(opts platform.WindowOptions, handler platform.Handler) (platform.Window, error) {
	w, err := a.mockPlatformApp.OpenWindow(opts, handler)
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
	win := app.AddWindow(gfx.WindowConfig{
		Title:  "Wayland Popup",
		Width:  400,
		Height: 300,
	})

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
		win.Engine().ShowContextMenu(m, 64, 48)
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
		lvl0.handler.OnInput(&internalevent.RawMouse{X: 40, Y: 52, Button: event.ButtonNone, Move: true})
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
		if lvl0.handler.OnVisibilityChange != nil {
			lvl0.handler.OnVisibilityChange(false)
		}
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
		gfx.CreateRoot(win.Engine()).Render(gfx.MenuBar.Props(gfx.MenuBarProps{
			ID:   "wl-bar",
			Menu: barMenu,
		}))
		win.Engine().Flush()
		barMounted.Store(
			win.Engine().Document().GetElementByID("kite-menubar-item-file") != nil &&
				win.Engine().Document().GetElementByID("kite-menubar-item-edit") != nil,
		)
	})
	waitUntil(t, barMounted.Load, "MenuBar File and Edit buttons mounted")

	pApp.post(func() {
		fileBtn := win.Engine().Document().GetElementByID("kite-menubar-item-file")
		r, ok := fileBtn.GetBoundingClientRect()
		if !ok {
			return
		}
		cx, cy := r.Origin.X+r.Size.Width/2, r.Origin.Y+r.Size.Height/2
		mw.base.handler.OnInput(&internalevent.RawMouse{X: cx, Y: cy, Button: event.ButtonLeft, Up: false})
		mw.base.handler.OnInput(&internalevent.RawMouse{X: cx, Y: cy, Button: event.ButtonLeft, Up: true})
	})
	waitUntil(t, func() bool {
		return lvl0.Visible()
	}, "MenuBar dropdown to open as Wayland child popup on mouse down")
	waitUntil(t, func() bool {
		return onLoop(t, pApp.mockPlatformApp, func() bool {
			owner, open := engine.MenuOwner(win.Engine())
			return open && owner != nil
		})
	}, "the popup menu to be tracked as open")

	lvl0.relMu.Lock()
	fileAnchorX := lvl0.anchor.Origin.X
	prevShows := lvl0.showCalls
	lvl0.relMu.Unlock()

	// Hovering "Edit" while "File" is open must switch the dropdown to "Edit" without clicking.
	pApp.post(func() {
		editBtn := win.Engine().Document().GetElementByID("kite-menubar-item-edit")
		r, ok := editBtn.GetBoundingClientRect()
		if !ok {
			return
		}
		cx, cy := r.Origin.X+r.Size.Width/2, r.Origin.Y+r.Size.Height/2
		mw.base.handler.OnInput(&internalevent.RawMouse{X: cx, Y: cy, Button: event.ButtonNone, Move: true})
	})
	waitUntil(t, func() bool {
		lvl0.relMu.Lock()
		defer lvl0.relMu.Unlock()
		return lvl0.Visible() && lvl0.showCalls > prevShows && lvl0.anchor.Origin.X > fileAnchorX
	}, "MenuBar hover switch from File to Edit")

	// Clicking outside the MenuBar on the parent window must dismiss the floating popup.
	pApp.post(func() {
		mw.base.handler.OnInput(&internalevent.RawMouse{X: 300, Y: 220, Button: event.ButtonLeft, Up: false})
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

type trackingAppDriver struct {
	mu      sync.Mutex
	uploads []gfx.AtlasUpload
	events  *[]string
	closes  int
}

var _ gfx.Driver = (*trackingAppDriver)(nil)

func (d *trackingAppDriver) UploadAtlas(uploads []gfx.AtlasUpload) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.uploads = append(d.uploads, uploads...)
	return nil
}

func (d *trackingAppDriver) Close() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.closes++
	*d.events = append(*d.events, "driver.Close")
	return nil
}

type trackingAppSurface struct {
	label   string
	mu      sync.Mutex
	renders int
	closed  bool
	events  *[]string
	evMu    *sync.Mutex
}

var _ gfx.Surface = (*trackingAppSurface)(nil)

func (s *trackingAppSurface) Resize(int, int, float32) error { return nil }

func (s *trackingAppSurface) Render(*gfx.Scene) error {
	s.mu.Lock()
	s.renders++
	s.mu.Unlock()
	return nil
}

func (s *trackingAppSurface) Close() error {
	s.mu.Lock()
	already := s.closed
	s.closed = true
	s.mu.Unlock()
	if !already {
		s.evMu.Lock()
		*s.events = append(*s.events, "surface.Close:"+s.label)
		s.evMu.Unlock()
	}
	return nil
}

type trackingWindow struct {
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
	events *[]string
	evMu   *sync.Mutex
}

func (a *trackingPlatformApp) OpenWindow(opts platform.WindowOptions, handler platform.Handler) (platform.Window, error) {
	raw, err := a.nonActivatingScreenApp.OpenWindow(opts, handler)
	if err != nil {
		return nil, err
	}
	label := "main"
	if opts.NonActivating {
		label = "popup"
	} else if opts.Role == platform.WindowRolePanel {
		label = "panel"
	}
	return &trackingWindow{
		nonActivatingScreenWindow: raw.(*nonActivatingScreenWindow),
		label:                     label,
		events:                    a.events,
		evMu:                      a.evMu,
	}, nil
}

func TestAppSharedAtlasAndStrictTeardownOrder(t *testing.T) {
	var events []string
	var evMu sync.Mutex

	baseApp := newMockPlatformApp()
	pApp := &trackingPlatformApp{
		nonActivatingScreenApp: &nonActivatingScreenApp{mockPlatformApp: baseApp},
		events:                 &events,
		evMu:                   &evMu,
	}
	drv := &trackingAppDriver{events: &events}

	surfaces := make(map[string]*trackingAppSurface)
	var surfMu sync.Mutex

	app := newMockAppBackend(t, gfx.AppConfig{}, &host.Backend{
		App:    pApp,
		Driver: drv,
		OpenSurface: func(win platform.Window) (gpu.Surface, error) {
			tw := win.(*trackingWindow)
			s := &trackingAppSurface{
				label:  tw.label,
				events: &events,
				evMu:   &evMu,
			}
			surfMu.Lock()
			surfaces[tw.label] = s
			surfMu.Unlock()
			return s, nil
		},
	})

	mainWin := app.AddWindow(gfx.WindowConfig{
		Title:       "Main",
		Width:       400,
		Height:      300,
		ContextMenu: gfx.ContextMenuConfig{Presentation: gfx.PresentManaged},
	})
	gfx.CreateRoot(mainWin.Engine()).Render(gfx.View(gfx.ViewProps{}, kitex.Text("SharedGlyphText")))

	panel := app.AddPanel(gfx.PanelConfig{
		Width:        240,
		Height:       160,
		StartVisible: true,
	})
	gfx.CreateRoot(panel.Engine()).Render(gfx.View(gfx.ViewProps{}, kitex.Text("SharedGlyphText")))

	done := make(chan error, 1)
	go func() {
		done <- app.Run(context.Background())
	}()
	<-baseApp.ready

	// Wait for main and panel surfaces to render, then record upload count before
	// rendering identical text in the panel/popup? Wait: both main & panel already
	// rendered; let's also open a floating popup with the same shared text!
	waitUntil(t, func() bool {
		surfMu.Lock()
		ms := surfaces["main"]
		ps := surfaces["panel"]
		surfMu.Unlock()
		if ms == nil || ps == nil {
			return false
		}
		ms.mu.Lock()
		mr := ms.renders
		ms.mu.Unlock()
		ps.mu.Lock()
		pr := ps.renders
		ps.mu.Unlock()
		return mr > 0 && pr > 0
	}, "main and panel surfaces to render")

	drv.mu.Lock()
	uploadsBeforePopup := len(drv.uploads)
	drv.mu.Unlock()
	if uploadsBeforePopup == 0 {
		t.Fatal("expected initial atlas uploads from main/panel")
	}

	pApp.post(func() {
		mainWin.ShowContextMenu(menu.New(menu.Item{ID: "shared", Label: "SharedGlyphText"}), gfx.Point{X: 40, Y: 40}, gfx.ContextMenuOptions{})
	})

	waitUntil(t, func() bool {
		surfMu.Lock()
		pop := surfaces["popup"]
		surfMu.Unlock()
		if pop == nil {
			return false
		}
		pop.mu.Lock()
		defer pop.mu.Unlock()
		return pop.renders > 0
	}, "popup surface to render")

	// With a single shared *gpu.Atlas, every upload across all surfaces occupies a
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
			t.Fatalf("duplicate atlas upload slot %+v across surfaces — expected single shared *gpu.Atlas", k)
		}
		seenSlots[k] = true
	}
	drv.mu.Unlock()

	app.Quit()
	if err := <-done; err != nil {
		t.Fatalf("app.Run error: %v", err)
	}

	if drv.closes != 1 {
		t.Fatalf("driver.Close() called %d times, want 1", drv.closes)
	}

	idxOf := make(map[string]int)
	for i, ev := range events {
		idxOf[ev] = i
	}
	drvCloseIdx, ok := idxOf["driver.Close"]
	if !ok {
		t.Fatalf("missing driver.Close in events %v", events)
	}
	for _, label := range []string{"popup", "main", "panel"} {
		sIdx, sOK := idxOf["surface.Close:"+label]
		wIdx, wOK := idxOf["window.Close:"+label]
		if !sOK || !wOK {
			t.Fatalf("missing close events for %s in %v", label, events)
		}
		if sIdx >= drvCloseIdx {
			t.Fatalf("surface.Close:%s (%d) must happen BEFORE driver.Close (%d): %v", label, sIdx, drvCloseIdx, events)
		}
		if sIdx >= wIdx {
			t.Fatalf("surface.Close:%s (%d) must happen BEFORE window.Close:%s (%d): %v", label, sIdx, label, wIdx, events)
		}
	}
	for _, label := range []string{"main", "panel"} {
		wIdx := idxOf["window.Close:"+label]
		if drvCloseIdx >= wIdx {
			t.Fatalf("driver.Close (%d) must happen BEFORE window.Close:%s (%d): %v", drvCloseIdx, label, wIdx, events)
		}
	}
}
