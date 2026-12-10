package gfx_test

import (
	"context"
	"go/parser"
	"go/token"
	"image"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/key"
	"github.com/masterkeysrd/kite/core/menu"
	"github.com/masterkeysrd/kite/core/tray"
	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/gfxtest"
	"github.com/masterkeysrd/kite/gfx/style"
	internalevent "github.com/masterkeysrd/kite/internal/event"
	"github.com/masterkeysrd/kite/internal/gfx/engine"
	"github.com/masterkeysrd/kite/internal/gfx/platform"
	"github.com/masterkeysrd/kite/internal/gfx/platform/host"
	"github.com/masterkeysrd/kite/internal/gpu"
	"github.com/masterkeysrd/kite/kitex"
)

// --- Hooks Tests --------------------------------------------------------------

func TestUseWindowStateVisible(t *testing.T) {
	env := gfxtest.NewTrayPanel(t, 240, 120)
	Probe := kitex.FC("VisibleProbe", func(kitex.NoProps) kitex.Node {
		vis := gfx.UseWindowState(func(s gfx.WindowState) bool {
			return s.Visible
		})
		txt := "hidden"
		if vis {
			txt = "visible"
		}
		return gfx.View(gfx.ViewProps{ID: "vis-state"}, kitex.Text(txt))
	})
	env.Render(Probe())
	gfxtest.Expect(t, env.GetNodeByID("vis-state")).ToHaveTextContent("hidden")

	env.SetVisible(true)
	gfxtest.Expect(t, env.GetNodeByID("vis-state")).ToHaveTextContent("visible")

	env.SetVisible(false)
	gfxtest.Expect(t, env.GetNodeByID("vis-state")).ToHaveTextContent("hidden")
}

func TestUseAppMenuMountUpdateUnmount(t *testing.T) {
	env := gfxtest.New(t, 300, 200)
	var setShowMenu func(bool)
	var setLabel func(string)

	MenuOwner := kitex.FC("MenuOwner", func(p struct{ Label string }) kitex.Node {
		gfx.UseAppMenu(menu.New(
			menu.Submenu("App", menu.Item{ID: "act", Label: p.Label}),
		))
		return gfx.View(gfx.ViewProps{ID: "owner"})
	})
	App := kitex.FC("App", func(kitex.NoProps) kitex.Node {
		show, ss := kitex.UseState(true)
		lbl, sl := kitex.UseState("First")
		setShowMenu = ss
		setLabel = sl
		if !show() {
			return gfx.View(gfx.ViewProps{ID: "empty"})
		}
		return MenuOwner.Props(struct{ Label string }{Label: lbl()})
	})

	env.Render(App())
	if it, ok := env.AppMenu().FindByID("act"); !ok || it.Label != "First" {
		t.Fatalf("expected initial menu item First, got %+v (ok=%v)", it, ok)
	}

	setLabel("Second")
	env.Flush()
	if it, ok := env.AppMenu().FindByID("act"); !ok || it.Label != "Second" {
		t.Fatalf("expected updated menu item Second, got %+v (ok=%v)", it, ok)
	}

	setShowMenu(false)
	env.Flush()
	if !env.AppMenu().IsEmpty() {
		t.Fatalf("expected app menu cleared on unmount, got %+v", env.AppMenu())
	}
}

func TestUseTrayHooksAndNilSafety(t *testing.T) {
	// With nil tray: all hooks must safely no-op.
	envNil := gfxtest.New(t, 200, 100, gfxtest.WithTray(nil))
	img := image.NewRGBA(image.Rect(0, 0, 16, 16))
	TrayConsumer := kitex.FC("TrayConsumer", func(p struct{ Title string }) kitex.Node {
		tr := gfx.UseTray()
		gfx.UseTrayIcon(tray.Icon{Image: img, Template: true})
		gfx.UseTrayTitle(p.Title)
		gfx.UseTrayTooltip("Tip: " + p.Title)
		gfx.UseTrayMenu(menu.New(menu.Item{ID: "q", Label: "Quit"}))
		label := "none"
		if tr != nil {
			label = "bound"
		}
		return gfx.View(gfx.ViewProps{ID: "tray-status"}, kitex.Text(label))
	})

	envNil.Render(TrayConsumer.Props(struct{ Title string }{Title: "0"}))
	gfxtest.Expect(t, envNil.GetNodeByID("tray-status")).ToHaveTextContent("none")

	// Attaching a tray after mount notifies UseTray* hooks.
	lateTray := tray.NewMemoryTray()
	envNil.Engine.SetTray(lateTray)
	envNil.Flush()
	gfxtest.Expect(t, envNil.GetNodeByID("tray-status")).ToHaveTextContent("bound")
	if lateTray.Title() != "0" || lateTray.Tooltip() != "Tip: 0" || lateTray.Icon().Image != img {
		t.Fatalf("late-bound tray mismatch: title=%q tooltip=%q icon=%v", lateTray.Title(), lateTray.Tooltip(), lateTray.Icon())
	}
	if _, ok := lateTray.Menu().FindByID("q"); !ok {
		t.Fatal("expected late-bound tray menu item 'q'")
	}

	// Normal MemoryTray auto-wired by gfxtest.New.
	env := gfxtest.New(t, 200, 100)
	env.Render(TrayConsumer.Props(struct{ Title string }{Title: "42"}))
	mt := env.Tray()
	if mt.Title() != "42" || mt.Tooltip() != "Tip: 42" {
		t.Fatalf("tray mismatch: title=%q tooltip=%q", mt.Title(), mt.Tooltip())
	}
}

// --- Overlay Context Menu & MenuBar Tests -------------------------------------

func TestOverlayContextMenuClickKeyboardSubmenuAndDismiss(t *testing.T) {
	env := gfxtest.New(t, 500, 400)
	env.Render(gfx.View(gfx.ViewProps{ID: "root", Style: style.S().Width(style.Px(500)).Height(style.Px(400))}))

	var copyHits, disabledHits, subHits int
	ic := image.NewRGBA(image.Rect(0, 0, 12, 12))
	ctxMenu := menu.New(
		menu.Item{
			ID:       "copy",
			Label:    "Copy",
			Icon:     menu.ImageIcon(ic),
			Checked:  true,
			Shortcut: "primary+c",
			OnClick:  func() { copyHits++ },
		},
		menu.Separator(),
		menu.Item{
			ID:       "off",
			Label:    "Disabled Item",
			Disabled: true,
			OnClick:  func() { disabledHits++ },
		},
		menu.Submenu("More",
			menu.Item{ID: "sub1", Label: "Sub Action", OnClick: func() { subHits++ }},
		),
	)

	env.ShowContextMenu(ctxMenu, 20, 20)
	if _, _, open := env.ContextMenu(); !open {
		t.Fatal("expected context menu open")
	}

	popup := env.GetNodeByID("kite-menu")
	if popup == nil {
		t.Fatal("expected kite-menu overlay element")
	}

	copyBtn := env.GetNodeByID("kite-menu-item-copy")
	if copyBtn == nil {
		t.Fatal("expected kite-menu-item-copy")
	}
	// Verify checkmark attribute/icon, label, and formatted shortcut are rendered inside copyBtn.
	wantShortcut := menu.FormatShortcut("primary+c", runtime.GOOS)
	txt := copyBtn.TextContent()
	if !strings.Contains(txt, "Copy") || !strings.Contains(txt, wantShortcut) {
		t.Fatalf("copy button text = %q, expected Copy and %q", txt, wantShortcut)
	}

	// Verify ImageElement was created for checkmark and item icon.
	if !hasElementTag(copyBtn, "image") {
		t.Fatal("expected image element inside menu item with icon")
	}

	// Clicking disabled item does not trigger or close.
	offBtn := env.GetNodeByID("kite-menu-item-off")
	gfxtest.Expect(t, offBtn).ToBeDisabled(true)
	if rect, ok := offBtn.(interface{ GetBoundingClientRect() (geom.Rect, bool) }); ok {
		r, found := rect.GetBoundingClientRect()
		if !found {
			t.Fatal("missing bounds for disabled item")
		}
		env.Click(r.Origin.X+r.Size.Width/2, r.Origin.Y+r.Size.Height/2)
	}
	if disabledHits != 0 {
		t.Fatal("disabled item should not fire OnClick")
	}
	if _, _, open := env.ContextMenu(); !open {
		t.Fatal("clicking disabled item should not close menu")
	}

	// Click Copy item -> invokes OnClick and closes overlay.
	if r, ok := copyBtn.(interface{ GetBoundingClientRect() (geom.Rect, bool) }).GetBoundingClientRect(); ok {
		env.Click(r.Origin.X+r.Size.Width/2, r.Origin.Y+r.Size.Height/2)
	}
	if copyHits != 1 {
		t.Fatalf("copyHits = %d, want 1", copyHits)
	}
	if _, _, open := env.ContextMenu(); open {
		t.Fatal("expected context menu to close after clicking item")
	}

	// Keyboard navigation: Down -> skips disabled -> More submenu -> Right -> Enter.
	env.ShowContextMenu(ctxMenu, 20, 20)
	env.Play("<Down>", "<Right>", "<Enter>")
	if subHits != 1 {
		t.Fatalf("subHits = %d, want 1 via keyboard submenu navigation", subHits)
	}
	if _, _, open := env.ContextMenu(); open {
		t.Fatal("expected context menu to close after submenu Enter")
	}

	// Escape closes menu.
	env.ShowContextMenu(ctxMenu, 20, 20)
	env.Play("<Esc>")
	if _, _, open := env.ContextMenu(); open {
		t.Fatal("expected Escape to close context menu")
	}

	// Click outside closes menu.
	env.ShowContextMenu(ctxMenu, 20, 20)
	env.Click(450, 350)
	if _, _, open := env.ContextMenu(); open {
		t.Fatal("expected click outside to close context menu")
	}
}

func TestDeclarativeMenuBarComponent(t *testing.T) {
	env := gfxtest.New(t, 400, 300)
	var hits int
	m := menu.New(
		menu.Item{
			ID:    "file",
			Label: "File",
			Submenu: menu.New(
				menu.Item{ID: "open", Label: "Open", Shortcut: "primary+o", OnClick: func() { hits++ }},
			),
		},
	)

	App := kitex.FC("MenuBarApp", func(kitex.NoProps) kitex.Node {
		return gfx.View(
			gfx.ViewProps{Style: style.S().Width(style.Px(400)).Height(style.Px(300))},
			gfx.MenuBar.Props(gfx.MenuBarProps{ID: "main-bar", Menu: m}),
		)
	})
	env.Render(App())

	fileBtn := env.GetNodeByID("kite-menubar-item-file")
	if fileBtn == nil {
		t.Fatal("expected top-level menu bar button")
	}
	r, ok := fileBtn.(interface{ GetBoundingClientRect() (geom.Rect, bool) }).GetBoundingClientRect()
	if !ok {
		t.Fatal("missing bounds for File button")
	}
	env.Click(r.Origin.X+r.Size.Width/2, r.Origin.Y+r.Size.Height/2)

	openItem := env.GetNodeByID("kite-menubar-item-open")
	if openItem == nil {
		t.Fatal("expected File dropdown item 'open' to render in overlay")
	}
	ir, ok := openItem.(interface{ GetBoundingClientRect() (geom.Rect, bool) }).GetBoundingClientRect()
	if !ok {
		t.Fatal("missing bounds for Open dropdown item")
	}
	env.Click(ir.Origin.X+ir.Size.Width/2, ir.Origin.Y+ir.Size.Height/2)
	if hits != 1 {
		t.Fatalf("hits = %d, want 1", hits)
	}
	if env.GetNodeByID("kite-menubar-item-open") != nil {
		t.Fatal("expected dropdown to close after clicking item")
	}
}

func TestMenuBarSubmenusAlignmentAndBarClearance(t *testing.T) {
	env := gfxtest.New(t, 500, 360)
	var subHits int
	m := menu.New(
		menu.Item{
			ID:    "actions",
			Label: "Actions",
			Submenu: menu.New(
				menu.Item{ID: "checked-item", Label: "Checked", Checked: true, Shortcut: "primary+r"},
				menu.Item{ID: "unchecked-item", Label: "Unchecked", Shortcut: "primary+shift+c"},
				menu.Item{ID: "long-item", Label: "Experimental Feature (Disabled)"},
				menu.Item{
					ID:    "badge-sub",
					Label: "Badge",
					Submenu: menu.New(
						menu.Item{ID: "badge-active", Label: "Active", OnClick: func() { subHits++ }},
					),
				},
			),
		},
	)

	App := kitex.FC("MenuBarSubApp", func(kitex.NoProps) kitex.Node {
		return gfx.View(
			gfx.ViewProps{Style: style.S().Width(style.Px(500)).Height(style.Px(360))},
			gfx.MenuBar.Props(gfx.MenuBarProps{ID: "main-bar", Menu: m}),
		)
	})
	env.Render(App())

	bar := env.GetNodeByID("main-bar")
	br, ok := bar.(interface{ GetBoundingClientRect() (geom.Rect, bool) }).GetBoundingClientRect()
	if !ok {
		t.Fatal("missing bounds for main-bar")
	}
	actBtn := env.GetNodeByID("kite-menubar-item-actions")
	ar, ok := actBtn.(interface{ GetBoundingClientRect() (geom.Rect, bool) }).GetBoundingClientRect()
	if !ok {
		t.Fatal("missing bounds for Actions button")
	}
	env.Click(ar.Origin.X+ar.Size.Width/2, ar.Origin.Y+ar.Size.Height/2)

	checkedEl := env.GetNodeByID("kite-menubar-item-checked-item")
	uncheckedEl := env.GetNodeByID("kite-menubar-item-unchecked-item")
	if checkedEl == nil || uncheckedEl == nil {
		t.Fatal("expected dropdown items to render")
	}
	cr, _ := checkedEl.(interface{ GetBoundingClientRect() (geom.Rect, bool) }).GetBoundingClientRect()
	// Dropdown row must sit below the bottom edge of the menu bar (not overlap its border).
	if cr.Origin.Y < br.Origin.Y+br.Size.Height {
		t.Fatalf("dropdown item top (%v) overlaps menu bar bottom (%v)", cr.Origin.Y, br.Origin.Y+br.Size.Height)
	}

	// Labels of checked and unchecked items must align horizontally at the same X.
	checkedLabel := checkedEl.FirstChild().LastChild()
	uncheckedLabel := uncheckedEl.FirstChild().LastChild()
	clr, ok1 := checkedLabel.(interface{ GetBoundingClientRect() (geom.Rect, bool) }).GetBoundingClientRect()
	ulr, ok2 := uncheckedLabel.(interface{ GetBoundingClientRect() (geom.Rect, bool) }).GetBoundingClientRect()
	if !ok1 || !ok2 {
		t.Fatal("missing bounds for dropdown labels")
	}
	if clr.Origin.X != ulr.Origin.X {
		t.Fatalf("checked label X (%v) != unchecked label X (%v)", clr.Origin.X, ulr.Origin.X)
	}

	// Shortcuts must align in their own dedicated right column, and long titles
	// without shortcuts must end cleanly before the shortcut column starts.
	checkedShortcut := checkedEl.LastChild()
	uncheckedShortcut := uncheckedEl.LastChild()
	csr, okS1 := checkedShortcut.(interface{ GetBoundingClientRect() (geom.Rect, bool) }).GetBoundingClientRect()
	usr, okS2 := uncheckedShortcut.(interface{ GetBoundingClientRect() (geom.Rect, bool) }).GetBoundingClientRect()
	if !okS1 || !okS2 {
		t.Fatal("missing bounds for shortcut columns")
	}
	if csr.Origin.X != usr.Origin.X {
		t.Fatalf("shortcut column X mismatch: %v != %v", csr.Origin.X, usr.Origin.X)
	}
	longEl := env.GetNodeByID("kite-menubar-item-long-item")
	if longEl == nil {
		t.Fatal("expected long-item")
	}
	longLabel := longEl.FirstChild().LastChild()
	llr, okL := longLabel.(interface{ GetBoundingClientRect() (geom.Rect, bool) }).GetBoundingClientRect()
	if !okL {
		t.Fatal("missing bounds for long label")
	}
	if llr.Origin.X+llr.Size.Width > csr.Origin.X {
		t.Fatalf("long label right (%v) intrudes into shortcut column (%v)", llr.Origin.X+llr.Size.Width, csr.Origin.X)
	}

	// Opening nested submenu and clicking leaf item invokes its action and closes the bar.
	subBtn := env.GetNodeByID("kite-menubar-item-badge-sub")
	if subBtn == nil {
		t.Fatal("expected nested submenu item 'badge-sub'")
	}
	sr, _ := subBtn.(interface{ GetBoundingClientRect() (geom.Rect, bool) }).GetBoundingClientRect()
	env.Click(sr.Origin.X+sr.Size.Width/2, sr.Origin.Y+sr.Size.Height/2)

	leaf := env.GetNodeByID("kite-menubar-item-badge-active")
	if leaf == nil {
		t.Fatal("expected nested submenu leaf 'badge-active' to open")
	}
	lr, _ := leaf.(interface{ GetBoundingClientRect() (geom.Rect, bool) }).GetBoundingClientRect()
	env.Click(lr.Origin.X+lr.Size.Width/2, lr.Origin.Y+lr.Size.Height/2)
	if subHits != 1 {
		t.Fatalf("subHits = %d, want 1", subHits)
	}
	if env.GetNodeByID("kite-menubar-item-badge-active") != nil {
		t.Fatal("expected nested submenu to close after clicking leaf item")
	}
}

func hasElementTag(root dom.Node, tag string) bool {
	if root == nil {
		return false
	}
	if root.Kind() == dom.KindElement && root.NodeName() == tag {
		return true
	}
	for c := root.FirstChild(); c != nil; c = c.NextSibling() {
		if hasElementTag(c, tag) {
			return true
		}
	}
	return false
}

// --- Mock platform.App for App & TrayPanel Integration Tests ------------------

type mockPlatformWindow struct {
	mu             sync.Mutex
	opts           platform.WindowOptions
	handler        platform.Handler
	width          float32
	height         float32
	scale          float32
	visible        bool
	pinned         bool
	title          string
	appMenu        menu.Menu
	hasAppMenuHost bool
	nativeCtxMenu  bool
	ctxMenuCalls   atomic.Int32
	setSizeCalls   []geom.Size
	anchors        []geom.Rect
	closed         atomic.Bool
	wakeCh         chan struct{}
}

var (
	_ platform.Window               = (*mockPlatformWindow)(nil)
	_ platform.AppMenuTarget        = (*mockPlatformWindow)(nil)
	_ platform.ContextMenuTarget    = (*mockPlatformWindow)(nil)
	_ platform.WindowMenuTarget     = (*mockPlatformWindow)(nil)
	_ platform.PanelTarget          = (*mockPlatformWindow)(nil)
	_ platform.WindowControlsTarget = (*mockPlatformWindow)(nil)
)

func (w *mockPlatformWindow) SurfaceHandle() uintptr { return 0 }
func (w *mockPlatformWindow) Size() (float32, float32, float32) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.width, w.height, w.scale
}
func (w *mockPlatformWindow) SetTitle(s string) {
	w.mu.Lock()
	w.title = s
	w.mu.Unlock()
}
func (w *mockPlatformWindow) SetCursor(style.CursorShape) {}
func (w *mockPlatformWindow) ColorScheme() gfx.ColorScheme {
	return gfx.ColorSchemeLight
}
func (w *mockPlatformWindow) Wake() {
	select {
	case w.wakeCh <- struct{}{}:
	default:
	}
}
func (w *mockPlatformWindow) Run(platform.Handler) error { return nil }
func (w *mockPlatformWindow) Close() {
	w.closed.Store(true)
	w.Wake()
}
func (w *mockPlatformWindow) HasAppMenuHost() bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.hasAppMenuHost
}
func (w *mockPlatformWindow) SetAppMenu(m menu.Menu) {
	w.mu.Lock()
	w.appMenu = m.Clone()
	w.mu.Unlock()
}
func (w *mockPlatformWindow) ShowContextMenu(menu.Menu, float32, float32) bool {
	w.ctxMenuCalls.Add(1)
	w.mu.Lock()
	native := w.nativeCtxMenu
	w.mu.Unlock()
	return native
}
func (w *mockPlatformWindow) ShowWindowMenu(float32, float32) bool { return true }
func (w *mockPlatformWindow) Show() {
	w.mu.Lock()
	changed := !w.visible
	w.visible = true
	h := w.handler.OnVisibilityChange
	w.mu.Unlock()
	if changed && h != nil {
		h(true)
	}
	w.Wake()
}
func (w *mockPlatformWindow) Hide() {
	w.mu.Lock()
	changed := w.visible
	w.visible = false
	h := w.handler.OnVisibilityChange
	w.mu.Unlock()
	if changed && h != nil {
		h(false)
	}
	w.Wake()
}
func (w *mockPlatformWindow) Visible() bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.visible
}
func (w *mockPlatformWindow) SetSize(width, height float32) {
	w.mu.Lock()
	w.width = width
	w.height = height
	w.setSizeCalls = append(w.setSizeCalls, geom.Size{Width: width, Height: height})
	w.mu.Unlock()
}
func (w *mockPlatformWindow) ShowAnchored(anchor geom.Rect, hasAnchor bool) {
	w.mu.Lock()
	if hasAnchor {
		w.anchors = append(w.anchors, anchor)
	}
	w.mu.Unlock()
	w.Show()
}
func (w *mockPlatformWindow) SetPinned(pinned bool) {
	w.mu.Lock()
	w.pinned = pinned
	w.mu.Unlock()
}

func (w *mockPlatformWindow) StartDrag()                      {}
func (w *mockPlatformWindow) StartResize(platform.ResizeEdge) {}
func (w *mockPlatformWindow) Minimize()                       {}
func (w *mockPlatformWindow) ToggleMaximize()                 {}
func (w *mockPlatformWindow) Maximized() bool                 { return false }
func (w *mockPlatformWindow) ControlsOnLeft() bool            { return false }
func (w *mockPlatformWindow) SafeInset() geom.Edges           { return geom.Edges{} }

type mockPlatformApp struct {
	mu             sync.Mutex
	windows        []*mockPlatformWindow
	trays          []*tray.MemoryTray
	hasAppMenuHost bool
	wakeCh         chan struct{}
	actions        chan func()
	quit           atomic.Bool
	ready          chan struct{}
	trayFactory    func() tray.Tray
}

var _ platform.App = (*mockPlatformApp)(nil)

func newMockPlatformApp() *mockPlatformApp {
	return &mockPlatformApp{
		wakeCh:  make(chan struct{}, 16),
		actions: make(chan func(), 64),
		ready:   make(chan struct{}),
	}
}

func (a *mockPlatformApp) OpenWindow(opts platform.WindowOptions, handler platform.Handler) (platform.Window, error) {
	a.mu.Lock()
	hasHost := a.hasAppMenuHost
	a.mu.Unlock()
	w := &mockPlatformWindow{
		opts:           opts,
		handler:        handler,
		width:          opts.Width,
		height:         opts.Height,
		scale:          1,
		visible:        !opts.Hidden,
		hasAppMenuHost: hasHost,
		wakeCh:         a.wakeCh,
	}
	if hasHost && opts.AppMenu != nil {
		w.appMenu = opts.AppMenu.Clone()
	}
	a.mu.Lock()
	a.windows = append(a.windows, w)
	a.mu.Unlock()
	return w, nil
}

func (a *mockPlatformApp) OpenTray() (tray.Tray, error) {
	if a.trayFactory != nil {
		return a.trayFactory(), nil
	}
	mt := tray.NewMemoryTray()
	a.mu.Lock()
	a.trays = append(a.trays, mt)
	a.mu.Unlock()
	return mt, nil
}

func (a *mockPlatformApp) Wake() {
	select {
	case a.wakeCh <- struct{}{}:
	default:
	}
}

func (a *mockPlatformApp) post(fn func()) {
	a.actions <- fn
	a.Wake()
}

func (a *mockPlatformApp) Run() error {
	close(a.ready)
	for !a.quit.Load() {
		// Drain posted test actions on the loop thread.
		for {
			select {
			case fn := <-a.actions:
				fn()
			default:
				goto drained
			}
		}
	drained:
		a.mu.Lock()
		wins := append([]*mockPlatformWindow(nil), a.windows...)
		a.mu.Unlock()
		for _, w := range wins {
			if !w.closed.Load() && w.handler.OnFrame != nil {
				w.handler.OnFrame()
			}
		}
		if a.quit.Load() {
			break
		}
		select {
		case <-a.wakeCh:
		case <-time.After(10 * time.Millisecond):
		}
	}
	return nil
}

func (a *mockPlatformApp) Quit() {
	a.quit.Store(true)
	a.Wake()
}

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

func TestTrayPanelLifecycleOnApp(t *testing.T) {
	pApp := newMockPlatformApp()
	memTray := tray.NewMemoryTray()
	pApp.trayFactory = func() tray.Tray { return memTray }

	app := newMockApp(t, gfx.AppConfig{Accessory: true}, pApp)
	panel := app.AddPanel(gfx.PanelConfig{
		Width:      280,
		Height:     180,
		AutoHeight: gfx.HeightRange{Min: 90, Max: 300},
		ClearColor: style.White,
	})
	th := app.AddTray(gfx.TrayConfig{
		Title:   "Mini",
		Tooltip: "Mini Tooltip",
		Menu:    menu.New(menu.Item{ID: "about", Label: "About"}),
	})
	th.BindPanel(panel)

	eng := panel.Engine()
	root := gfx.CreateRoot(eng)
	root.Render(gfx.View(gfx.ViewProps{
		Style: style.S().Height(style.Px(140)),
	}))

	done := make(chan error, 1)
	go func() { done <- app.Run(t.Context()) }()

	<-pApp.ready

	if memTray.Title() != "Mini" || memTray.Tooltip() != "Mini Tooltip" {
		t.Fatalf("unexpected tray metadata: %q / %q", memTray.Title(), memTray.Tooltip())
	}
	if eng.Visible() {
		t.Fatal("expected panel engine to start hidden")
	}

	// Left click opens the panel and auto-sizes it to 140.
	showDone := make(chan struct{})
	pApp.post(func() {
		memTray.Click(tray.ClickEvent{Button: tray.ButtonLeft})
		close(showDone)
	})
	<-showDone
	if !eng.Visible() {
		t.Fatal("expected panel engine to become visible on left-click")
	}
	waitUntil(t, func() bool {
		_, h, _ := pApp.windows[0].Size()
		return h == 140
	}, "panel auto-height 140")

	app.Quit()
	if err := <-done; err != nil {
		t.Fatalf("App.Run error: %v", err)
	}
}

func TestNoPlatformTrayImportsInGFXPackages(t *testing.T) {
	dirs := []string{
		".",
		"gfxtest",
		filepath.Join("..", "internal", "gfx", "engine"),
	}
	fset := token.NewFileSet()
	for _, dir := range dirs {
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatalf("ReadDir(%q): %v", dir, err)
		}
		for _, ent := range entries {
			if ent.IsDir() || !strings.HasSuffix(ent.Name(), ".go") {
				continue
			}
			path := filepath.Join(dir, ent.Name())
			f, err := parser.ParseFile(fset, path, nil, parser.ImportsOnly)
			if err != nil {
				t.Fatalf("ParseFile(%q): %v", path, err)
			}
			for _, imp := range f.Imports {
				impPath := strings.Trim(imp.Path.Value, `"`)
				if strings.Contains(impPath, "platform/tray") {
					t.Fatalf("forbidden import %q found in %s", impPath, path)
				}
			}
		}
	}
}

func TestManagedContextMenuSkipsNativeContextMenu(t *testing.T) {
	pApp := newMockPlatformApp()
	pApp.hasAppMenuHost = true
	app := newMockApp(t, gfx.AppConfig{}, pApp)

	initialMenu := menu.New(menu.Submenu("File", menu.Item{ID: "new", Label: "New"}))
	win := app.AddWindow(gfx.WindowConfig{
		Title:       "CustomContextMenus",
		Width:       500,
		Height:      360,
		ContextMenu: gfx.ContextMenuConfig{Presentation: gfx.PresentManaged},
		AppMenu:     initialMenu,
	})

	done := make(chan error, 1)
	go func() {
		done <- app.Run(context.Background())
	}()

	waitUntil(t, func() bool {
		pApp.mu.Lock()
		defer pApp.mu.Unlock()
		return len(pApp.windows) == 1
	}, "custom-context-menu window to open")

	pApp.mu.Lock()
	mw := pApp.windows[0]
	mw.mu.Lock()
	mw.nativeCtxMenu = true
	openedWithAppMenu := mw.opts.AppMenu != nil
	mw.mu.Unlock()
	pApp.mu.Unlock()

	// A managed context menu must NEVER suppress AppMenu hosting or WindowOptions.AppMenu.
	if !openedWithAppMenu {
		t.Fatal("expected a managed context menu to still pass WindowOptions.AppMenu to native window")
	}
	if !win.State().AppMenuHosted || !engine.AppMenuHosted(win.Engine()) {
		t.Fatal("expected AppMenuHosted() to remain true under a managed context menu")
	}

	// Updating AppMenu still pushes to the native AppMenuTarget even under a managed context menu.
	pApp.post(func() {
		win.SetAppMenu(menu.New(menu.Submenu("Edit", menu.Item{ID: "copy", Label: "Copy"})))
	})
	waitUntil(t, func() bool {
		mw.mu.Lock()
		defer mw.mu.Unlock()
		_, ok := mw.appMenu.FindByID("copy")
		return ok
	}, "native AppMenuTarget updated under a managed context menu")
	if _, ok := win.Engine().AppMenu().FindByID("copy"); !ok {
		t.Fatal("expected engine AppMenu to retain items")
	}

	// Context menu must bypass native ContextMenuTarget and open Kite's overlay instead.
	var clicked atomic.Int32
	ctxMenu := menu.New(menu.Item{ID: "act", Label: "Custom Action", OnClick: func() { clicked.Add(1) }})
	pApp.post(func() {
		win.ShowContextMenu(ctxMenu, gfx.Point{X: 40, Y: 40}, gfx.ContextMenuOptions{})
	})
	waitUntil(t, func() bool {
		_, _, open := engine.ContextMenu(win.Engine())
		return open
	}, "Kite overlay context menu to open")

	if got := mw.ctxMenuCalls.Load(); got != 0 {
		t.Fatalf("native ContextMenuTarget calls = %d, want 0 under a managed context menu", got)
	}
	triggered := make(chan bool, 1)
	pApp.post(func() {
		triggered <- win.Engine().TriggerMenu("act")
	})
	if !<-triggered {
		t.Fatal("expected TriggerMenu(act) to succeed on overlay context menu")
	}
	waitUntil(t, func() bool { return clicked.Load() == 1 }, "overlay context menu callback")

	// Switching live to PresentAuto restores native ContextMenuTarget without clearing AppMenu.
	pApp.post(func() {
		win.SetContextMenuPresentation(gfx.PresentAuto)
	})
	waitUntil(t, func() bool {
		return win.Config().ContextMenu.Presentation == gfx.PresentAuto
	}, "context menu presentation updated to Auto")
	flushMacros(t, win)

	pApp.post(func() {
		win.ShowContextMenu(ctxMenu, gfx.Point{X: 40, Y: 40}, gfx.ContextMenuOptions{})
	})
	waitUntil(t, func() bool { return mw.ctxMenuCalls.Load() == 1 }, "native ContextMenuTarget invoked after switch")
	mw.mu.Lock()
	_, appMenuStillPopulated := mw.appMenu.FindByID("copy")
	mw.mu.Unlock()
	if !appMenuStillPopulated || !win.State().AppMenuHosted {
		t.Fatal("expected AppMenu hosting to remain intact after SetContextMenuPresentation")
	}

	// Switching live back to PresentManaged still keeps AppMenu hosted while bypassing native ContextMenuTarget.
	pApp.post(func() {
		win.SetContextMenuPresentation(gfx.PresentManaged)
	})
	waitUntil(t, func() bool {
		return win.Config().ContextMenu.Presentation == gfx.PresentManaged
	}, "context menu presentation updated back to Managed")
	flushMacros(t, win)
	pApp.post(func() {
		win.ShowContextMenu(ctxMenu, gfx.Point{X: 40, Y: 40}, gfx.ContextMenuOptions{})
	})
	waitUntil(t, func() bool {
		_, _, open := engine.ContextMenu(win.Engine())
		return open
	}, "overlay context menu reopened after switching back to Custom")
	if got := mw.ctxMenuCalls.Load(); got != 1 {
		t.Fatalf("native ContextMenuTarget calls = %d, want 1 after switching back to Custom", got)
	}
	if !win.State().AppMenuHosted {
		t.Fatal("expected AppMenuHosted() to remain true after switching back to PresentManaged")
	}

	app.Quit()
	if err := <-done; err != nil {
		t.Fatalf("app.Run error: %v", err)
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

type countingTray struct {
	*tray.MemoryTray
	setMenuCalls atomic.Int32
}

func (c *countingTray) SetMenu(m menu.Menu) {
	c.setMenuCalls.Add(1)
	c.MemoryTray.SetMenu(m)
}

func TestUseAppMenuAndUseTrayMenuSkipUnchangedRebuilds(t *testing.T) {
	ct := &countingTray{MemoryTray: tray.NewMemoryTray()}
	env := gfxtest.New(t, 300, 200, gfxtest.WithTray(ct))

	var barRebuildCount atomic.Int32
	engine.ConfigureMenuHost(env.Engine, func(h *engine.MenuHost) {
		h.OnAppMenu = func(m menu.Menu) {
			if !m.IsEmpty() {
				barRebuildCount.Add(1)
			}
		}
	})
	// Simulate an OS shell able to host the AppMenu so the host handler is
	// notified of menu registrations.
	env.SetAppMenuHosted(true)

	var setTick func(int)
	var setChecked func(bool)
	var lastBarTick, lastTrayTick int

	App := kitex.FC("MenuRebuildTest", func(kitex.NoProps) kitex.Node {
		tick, st := kitex.UseState(1)
		checked, sc := kitex.UseState(false)
		setTick = st
		setChecked = sc
		curTick := tick()
		curChecked := checked()

		gfx.UseAppMenu(menu.New(
			menu.Submenu("File",
				menu.Item{
					ID:      "act",
					Label:   "Run",
					Checked: curChecked,
					OnClick: func() { lastBarTick = curTick },
				},
			),
		))
		gfx.UseTrayMenu(menu.New(
			menu.Item{
				ID:      "tact",
				Label:   "Tray Run",
				Checked: curChecked,
				OnClick: func() { lastTrayTick = curTick },
			},
		))
		return gfx.View(gfx.ViewProps{ID: "tick"})
	})

	env.Render(App())
	if barRebuildCount.Load() != 1 || ct.setMenuCalls.Load() != 1 {
		t.Fatalf("initial rebuilds = bar:%d tray:%d, want 1/1", barRebuildCount.Load(), ct.setMenuCalls.Load())
	}

	// Re-rendering with new closures but identical menu structure must NOT rebuild OS menus.
	setTick(2)
	env.Flush()
	setTick(3)
	env.Flush()
	if barRebuildCount.Load() != 1 || ct.setMenuCalls.Load() != 1 {
		t.Fatalf("unchanged structure caused extra rebuilds: bar:%d tray:%d, want 1/1", barRebuildCount.Load(), ct.setMenuCalls.Load())
	}

	// Triggering items must invoke the LATEST closure (tick=3), not the initial closure (tick=1).
	if !env.TriggerMenu("act") || lastBarTick != 3 {
		t.Fatalf("AppMenu click invoked tick %d, want 3", lastBarTick)
	}
	if !ct.TriggerMenu("tact") || lastTrayTick != 3 {
		t.Fatalf("TrayMenu click invoked tick %d, want 3", lastTrayTick)
	}

	// Changing a structural/visual property (Checked) MUST trigger a rebuild.
	setChecked(true)
	env.Flush()
	if barRebuildCount.Load() != 2 || ct.setMenuCalls.Load() != 2 {
		t.Fatalf("after Checked change rebuilds = bar:%d tray:%d, want 2/2", barRebuildCount.Load(), ct.setMenuCalls.Load())
	}
}

func TestAppMenuHostedRespectsHasAppMenuHost(t *testing.T) {
	// Case 1: Platform has no external AppMenu host (e.g. Windows 11, GNOME Wayland, non-KDE X11).
	// Even with PresentNative, AppMenuHosted remains false and SetAppMenu is not called.
	pAppNoHost := newMockPlatformApp()
	pAppNoHost.hasAppMenuHost = false
	appNoHost := newMockApp(t, gfx.AppConfig{}, pAppNoHost)

	winNoHost := appNoHost.AddWindow(gfx.WindowConfig{
		Title:       "Win11NoHost",
		Width:       400,
		Height:      300,
		ContextMenu: gfx.ContextMenuConfig{Presentation: gfx.PresentNative},
		AppMenu:     menu.New(menu.Submenu("File", menu.Item{ID: "new", Label: "New"})),
	})

	done1 := make(chan error, 1)
	go func() { done1 <- appNoHost.Run(context.Background()) }()
	<-pAppNoHost.ready

	if winNoHost.State().AppMenuHosted || engine.AppMenuHosted(winNoHost.Engine()) {
		t.Fatal("expected AppMenuHosted() == false when HasAppMenuHost() == false")
	}
	mw1 := pAppNoHost.windows[0]
	mw1.mu.Lock()
	nativeEmpty := mw1.appMenu.IsEmpty()
	mw1.mu.Unlock()
	if !nativeEmpty {
		t.Fatal("expected native AppMenuTarget not to be populated when HasAppMenuHost() == false")
	}
	appNoHost.Quit()
	if err := <-done1; err != nil {
		t.Fatalf("appNoHost.Run error: %v", err)
	}

	// Case 2: Platform provides an external AppMenu host (e.g. macOS or KDE Global Menu).
	// AppMenuHosted is true and SetAppMenu is populated even if the context menu is managed.
	pAppHost := newMockPlatformApp()
	pAppHost.hasAppMenuHost = true
	appHost := newMockApp(t, gfx.AppConfig{}, pAppHost)

	winHost := appHost.AddWindow(gfx.WindowConfig{
		Title:       "MacHost",
		Width:       400,
		Height:      300,
		ContextMenu: gfx.ContextMenuConfig{Presentation: gfx.PresentManaged},
		AppMenu:     menu.New(menu.Submenu("File", menu.Item{ID: "new", Label: "New"})),
	})

	done2 := make(chan error, 1)
	go func() { done2 <- appHost.Run(context.Background()) }()
	<-pAppHost.ready

	if !winHost.State().AppMenuHosted || !engine.AppMenuHosted(winHost.Engine()) {
		t.Fatal("expected AppMenuHosted() == true when HasAppMenuHost() == true")
	}
	mw2 := pAppHost.windows[0]
	waitUntil(t, func() bool {
		mw2.mu.Lock()
		defer mw2.mu.Unlock()
		_, ok := mw2.appMenu.FindByID("new")
		return ok
	}, "AppMenuTarget populated when HasAppMenuHost() == true")
	appHost.Quit()
	if err := <-done2; err != nil {
		t.Fatalf("appHost.Run error: %v", err)
	}
}

func TestAppMenuHostedHookReactsToChanges(t *testing.T) {
	env := gfxtest.New(t, 300, 200)

	View := kitex.FC("AppMenuHostedConsumer", func(kitex.NoProps) kitex.Node {
		label := "in-window"
		hosted := gfx.UseWindowState(func(s gfx.WindowState) bool {
			return s.AppMenuHosted
		})
		if hosted {
			label = "os-hosted"
		}
		return gfx.View(gfx.ViewProps{ID: "appmenu-host-state"}, kitex.Text(label))
	})

	env.Render(View())
	gfxtest.Expect(t, env.GetNodeByID("appmenu-host-state")).ToHaveTextContent("in-window")

	env.SetAppMenuHosted(true)
	gfxtest.Expect(t, env.GetNodeByID("appmenu-host-state")).ToHaveTextContent("os-hosted")

	env.SetAppMenuHosted(false)
	gfxtest.Expect(t, env.GetNodeByID("appmenu-host-state")).ToHaveTextContent("in-window")
}

func TestInWindowMenuBarDropdownsWorkUnderPresentAuto(t *testing.T) {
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
		ContextMenu: gfx.ContextMenuConfig{Presentation: gfx.PresentAuto},
	})

	done := make(chan error, 1)
	go func() {
		done <- app.Run(context.Background())
	}()
	<-baseApp.ready

	barMenu := menu.New(
		menu.Item{ID: "file", Label: "File", Submenu: menu.New(menu.Item{ID: "mb-new", Label: "New"})},
	)
	var mounted atomic.Bool
	pApp.post(func() {
		gfx.CreateRoot(win.Engine()).Render(gfx.MenuBar.Props(gfx.MenuBarProps{
			ID:   "auto-bar",
			Menu: barMenu,
		}))
		win.Engine().Flush()
		mounted.Store(win.Engine().Document().GetElementByID("kite-menubar-item-file") != nil)
	})
	waitUntil(t, mounted.Load, "MenuBar mounted")

	pApp.post(func() {
		fileBtn := win.Engine().Document().GetElementByID("kite-menubar-item-file")
		r, ok := fileBtn.GetBoundingClientRect()
		if !ok {
			return
		}
		cx, cy := r.Origin.X+r.Size.Width/2, r.Origin.Y+r.Size.Height/2
		win.Engine().SendMouse(cx, cy, event.ButtonLeft, false, false)
	})
	waitUntil(t, func() bool {
		baseApp.mu.Lock()
		defer baseApp.mu.Unlock()
		return len(baseApp.windows) == 2 && baseApp.windows[1].Visible()
	}, "in-window MenuBar floating dropdown to open under PresentAuto")

	baseApp.mu.Lock()
	popupWin := baseApp.windows[1]
	baseApp.mu.Unlock()
	if popupWin.opts.Backdrop != gfx.BackdropPanel {
		t.Fatalf("floating MenuBar dropdown backdrop = %v, want BackdropPanel", popupWin.opts.Backdrop)
	}

	app.Quit()
	if err := <-done; err != nil {
		t.Fatalf("app.Run error: %v", err)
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

// flushMacros returns once every macro posted to win's engine before the call
// has run on the platform thread, so earlier handle setters are fully applied.
func flushMacros(t *testing.T, win *gfx.WindowHandle) {
	t.Helper()
	done := make(chan struct{})
	win.Engine().PostMacro(func() { close(done) })
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for posted setters to run")
	}
}

func waitUntil(t *testing.T, cond func() bool, desc string) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", desc)
}

// onLoop runs fn on the mock platform loop thread, which owns the DOM and
// the reconciler, and returns its result.
func onLoop[T any](t *testing.T, pApp *mockPlatformApp, fn func() T) T {
	t.Helper()
	res := make(chan T, 1)
	pApp.post(func() { res <- fn() })
	select {
	case v := <-res:
		return v
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for the platform loop")
		var zero T
		return zero
	}
}

func hasElement(t *testing.T, pApp *mockPlatformApp, win *gfx.WindowHandle, id string) bool {
	t.Helper()
	return onLoop(t, pApp, func() bool {
		return win.Engine().Document().GetElementByID(id) != nil
	})
}

// --- Framework-level AppMenu coordination ------------------------------------

// osHostedApp builds a mock app whose windows expose an external AppMenu host
// (macOS NSMenu / KDE Global Menu semantics).
func osHostedApp() *mockPlatformApp {
	pApp := newMockPlatformApp()
	pApp.hasAppMenuHost = true
	return pApp
}

// osHostedWindow runs a mock app with one OS-hosted window and an AppMenu
// carrying a "reload" item (primary+r) whose OnClick invokes onClick.
func osHostedWindow(t *testing.T, onClick func()) (*mockPlatformApp, *gfx.App, *gfx.WindowHandle, *mockPlatformWindow, func()) {
	t.Helper()
	pApp := osHostedApp()
	app := newMockApp(t, gfx.AppConfig{}, pApp)
	appMenu := menu.New(
		menu.Submenu("File", menu.Item{ID: "reload", Label: "Reload", Shortcut: "primary+r", OnClick: onClick}),
	)
	win := app.AddWindow(gfx.WindowConfig{
		Title:   "Coord",
		Width:   400,
		Height:  300,
		AppMenu: appMenu,
	})
	done := make(chan error, 1)
	go func() { done <- app.Run(context.Background()) }()
	<-pApp.ready
	cleanup := func() {
		app.Quit()
		if err := <-done; err != nil {
			t.Errorf("app.Run error: %v", err)
		}
	}
	return pApp, app, win, pApp.windows[0], cleanup
}

func TestAppMenuCoordinationOSHostedPreferenceSwitching(t *testing.T) {
	var barHits atomic.Int32
	pApp, _, win, mw, cleanup := osHostedWindow(t, func() { barHits.Add(1) })
	defer cleanup()

	pApp.post(func() {
		gfx.CreateRoot(win.Engine()).Render(gfx.MenuBar.Props(gfx.MenuBarProps{ID: "coord-bar"}))
		win.Engine().Flush()
	})

	primaryMod := key.ModCtrl
	if runtime.GOOS == "darwin" {
		primaryMod = key.ModSuper
	}

	// Initial AppMenuAuto on an OS-hosted window: the OS target receives the
	// AppMenu, hosting is on, and the in-window MenuBar renders nothing.
	waitUntil(t, func() bool {
		mw.mu.Lock()
		defer mw.mu.Unlock()
		_, ok := mw.appMenu.FindByID("reload")
		return ok
	}, "OS AppMenu target populated under AppMenuAuto")
	if !win.State().AppMenuHosted {
		t.Fatal("expected AppMenuHosted() == true under AppMenuAuto on an OS-hosted window")
	}
	if hasElement(t, pApp, win, "coord-bar") {
		t.Fatal("expected in-window MenuBar to render nothing while OS hosts the AppMenu")
	}

	// Switching to AppMenuCustom clears the OS bar, flips hosting off, renders
	// the MenuBar in-window, and keeps compiled shortcuts alive.
	pApp.post(func() {
		win.SetAppMenuPreference(gfx.AppMenuCustom)
	})
	waitUntil(t, func() bool {
		return hasElement(t, pApp, win, "coord-bar")
	}, "in-window MenuBar to appear under AppMenuCustom")
	waitUntil(t, func() bool {
		mw.mu.Lock()
		defer mw.mu.Unlock()
		return mw.appMenu.IsEmpty()
	}, "OS AppMenu target cleared under AppMenuCustom")
	if onLoop(t, pApp, func() bool { return engine.AppMenuHosted(win.Engine()) }) {
		t.Fatal("expected engine AppMenuHosted() == false under AppMenuCustom")
	}
	pApp.post(func() {
		win.Engine().SendKey(key.Key{Code: 'r', Mod: primaryMod})
	})
	waitUntil(t, func() bool { return barHits.Load() == 1 }, "menu shortcut to fire under AppMenuCustom")
	if barHits.Load() != 1 {
		t.Fatalf("barHits = %d, want 1: menu shortcut must stay active under AppMenuCustom", barHits.Load())
	}

	// Switching back to AppMenuAuto re-populates the OS bar, flips hosting on,
	// and hides the in-window MenuBar again.
	pApp.post(func() {
		win.SetAppMenuPreference(gfx.AppMenuAuto)
	})
	waitUntil(t, func() bool {
		mw.mu.Lock()
		defer mw.mu.Unlock()
		_, ok := mw.appMenu.FindByID("reload")
		return ok
	}, "OS AppMenu target restored under AppMenuAuto")
	if !win.State().AppMenuHosted {
		t.Fatal("expected AppMenuHosted() == true after switching back to AppMenuAuto")
	}
	waitUntil(t, func() bool {
		return !hasElement(t, pApp, win, "coord-bar")
	}, "in-window MenuBar to hide again under AppMenuAuto")
}

func TestAppMenuCoordinationMenuButtonAcquireRelease(t *testing.T) {
	var btnHits atomic.Int32
	pApp, _, win, mw, cleanup := osHostedWindow(t, func() { btnHits.Add(1) })
	defer cleanup()

	var mounted atomic.Bool
	var root *kitex.Root
	pApp.post(func() {
		if root == nil {
			root = gfx.CreateRoot(win.Engine())
		}
		root.Render(gfx.View(gfx.ViewProps{
			Style: style.S().Width(style.Px(400)).Height(style.Px(300)),
		},
			gfx.TitleBar.Props(gfx.TitleBarProps{
				ID:      "coord-tb",
				Title:   "Coord",
				Leading: gfx.MenuButton.Props(gfx.MenuButtonProps{ID: "coord-menu"}),
			}),
		))
		win.Engine().Flush()
		mounted.Store(win.Engine().Document().GetElementByID("coord-menu") != nil)
	})
	waitUntil(t, mounted.Load, "MenuButton to mount inside TitleBar")

	primaryMod := key.ModCtrl
	if runtime.GOOS == "darwin" {
		primaryMod = key.ModSuper
	}

	// Mounting an AppMenu-hosting MenuButton automatically clears the OS bar
	// and flips hosting off while the engine menu and shortcuts stay intact.
	waitUntil(t, func() bool {
		mw.mu.Lock()
		defer mw.mu.Unlock()
		return mw.appMenu.IsEmpty()
	}, "OS AppMenu target cleared while MenuButton hosts the AppMenu")
	if onLoop(t, pApp, func() bool { return engine.AppMenuHosted(win.Engine()) }) {
		t.Fatal("expected engine AppMenuHosted() == false while MenuButton hosts the AppMenu")
	}
	registered := onLoop(t, pApp, func() bool {
		_, ok := win.Engine().AppMenu().FindByID("reload")
		return ok
	})
	if !registered {
		t.Fatal("expected engine AppMenu to stay registered while MenuButton hosts it")
	}
	pApp.post(func() {
		win.Engine().SendKey(key.Key{Code: 'r', Mod: primaryMod})
	})
	waitUntil(t, func() bool { return btnHits.Load() == 1 }, "menu shortcut to fire while MenuButton hosts the AppMenu")
	if btnHits.Load() != 1 {
		t.Fatalf("btnHits = %d, want 1: menu shortcut must stay active while MenuButton hosts the AppMenu", btnHits.Load())
	}

	// An unconditionally mounted MenuBar must automatically yield while the
	// MenuButton hosts the AppMenu (no if guards in user code).
	pApp.post(func() {
		root.Render(gfx.View(gfx.ViewProps{
			Style: style.S().Width(style.Px(400)).Height(style.Px(300)),
		},
			gfx.TitleBar.Props(gfx.TitleBarProps{
				ID:      "coord-tb",
				Title:   "Coord",
				Leading: gfx.MenuButton.Props(gfx.MenuButtonProps{ID: "coord-menu"}),
			}),
			gfx.MenuBar.Props(gfx.MenuBarProps{ID: "coord-bar"}),
		))
		win.Engine().Flush()
	})
	waitUntil(t, func() bool {
		return hasElement(t, pApp, win, "coord-menu") &&
			!hasElement(t, pApp, win, "coord-bar")
	}, "MenuBar to yield while MenuButton hosts the AppMenu")

	// Unmounting the MenuButton restores the OS global bar automatically; the
	// co-mounted MenuBar stays empty while the OS hosts it.
	pApp.post(func() {
		root.Render(gfx.View(gfx.ViewProps{
			Style: style.S().Width(style.Px(400)).Height(style.Px(300)),
		},
			gfx.TitleBar.Props(gfx.TitleBarProps{
				ID:      "coord-tb",
				Title:   "Coord",
				Leading: kitex.Empty(),
			}),
			gfx.MenuBar.Props(gfx.MenuBarProps{ID: "coord-bar"}),
		))
		win.Engine().Flush()
	})
	waitUntil(t, func() bool {
		mw.mu.Lock()
		defer mw.mu.Unlock()
		_, ok := mw.appMenu.FindByID("reload")
		return ok
	}, "OS AppMenu target restored after MenuButton unmount")
	if !win.State().AppMenuHosted {
		t.Fatal("expected AppMenuHosted() == true after MenuButton unmount")
	}
	waitUntil(t, func() bool {
		return !hasElement(t, pApp, win, "coord-menu")
	}, "MenuButton to unmount")
	// The framework guarantees at most one active AppMenu: with the OS bar
	// hosting again, the co-mounted MenuBar stays hidden.
	if hasElement(t, pApp, win, "coord-bar") {
		t.Fatal("expected co-mounted MenuBar to stay hidden while the OS hosts the AppMenu")
	}
}
