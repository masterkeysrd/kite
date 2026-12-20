package runtime_test

import (
	goruntime "runtime"
	"sync/atomic"
	"testing"
	"time"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/key"
	"github.com/masterkeysrd/kite/core/menu"
	"github.com/masterkeysrd/kite/core/tray"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/gfx/element"
	"github.com/masterkeysrd/kite/gfx/gfxtest"

	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/internal/gfx/runtime"
	"github.com/masterkeysrd/kite/internal/gfx/shell"
)

type recordingDriver struct {
	renders atomic.Int32
}

func (d *recordingDriver) BeginFrame() backend.Surface {
	return backend.NewDisplayList()
}
func (d *recordingDriver) EndFrame() error { d.renders.Add(1); return nil }

func TestOptionsDefaultsAndHidden(t *testing.T) {
	m := menu.New(menu.Submenu("File", menu.Item{ID: "new", Label: "New"}))
	tr := tray.NewMemoryTray()

	env := gfxtest.New(t, gfxtest.Config{
		Headless: gfxtest.WindowConfig{
			Width:   300,
			Height:  200,
			AppMenu: m,
			Tray:    tr,
			Hidden:  true,
		},
	})
	eng := env.Window

	if eng.Visible() {
		t.Fatal("expected Visible() = false when Hidden = true")
	}
	if env.App.TrayHandle == nil || env.App.TrayHandle.Tray() != tr {
		t.Fatal("expected app to return configured tray")
	}
	gotMenu := eng.AppMenu()
	if len(gotMenu.Items) != 1 || gotMenu.Items[0].Label != "File" {
		t.Fatalf("unexpected AppMenu: %+v", gotMenu)
	}

	eng2 := runtime.New(runtime.Options{Width: 100, Height: 100})
	defer eng2.Close()
	if !eng2.Visible() {
		t.Fatal("expected Visible() = true by default")
	}
}

func TestAppMenuCloneAndHandler(t *testing.T) {
	eng := runtime.New(runtime.Options{Width: 200, Height: 100})
	defer eng.Close()

	var notified menu.Menu
	runtime.ConfigureMenuDriver(eng, func(h *runtime.MenuDriver) {
		h.OnAppMenu = func(m menu.Menu) {
			notified = m
		}
	})

	// The host handler is only notified while the OS shell actively hosts the
	// AppMenu, so simulate an available OS menu bar first.
	runtime.SetAppMenuPresentation(eng, backend.PresentNative)

	src := menu.New(menu.Submenu("Edit", menu.Item{ID: "copy", Label: "Copy"}))
	eng.SetAppMenu(src)
	src.Items[0].Label = "Mutated"

	if notified.Items[0].Label != "Edit" {
		t.Fatalf("handler received mutated label %q, want Edit", notified.Items[0].Label)
	}
	got := eng.AppMenu()
	got.Items[0].Label = "Mutated2"
	if eng.AppMenu().Items[0].Label != "Edit" {
		t.Fatal("AppMenu() did not return an isolated clone")
	}
}

func TestAppMenuHostedAndEvent(t *testing.T) {
	eng := runtime.New(runtime.Options{Width: 200, Height: 100})
	defer eng.Close()

	if runtime.AppMenuHosted(eng) {
		t.Fatal("expected AppMenuHosted to default to false")
	}

	var events int
	runtime.ConfigureStateNotifier(eng, func() {
		events++
	})

	runtime.SetAppMenuPresentation(eng, backend.PresentNative)
	if !runtime.AppMenuHosted(eng) {
		t.Fatal("expected AppMenuHosted to be true")
	}
	if events != 1 {
		t.Fatalf("events = %d, want 1", events)
	}

	// Setting the same state is a no-op.
	runtime.SetAppMenuPresentation(eng, backend.PresentNative)
	if events != 1 {
		t.Fatalf("duplicate SetAppMenuPresentation emitted extra event: %d", events)
	}

	runtime.SetAppMenuPresentation(eng, backend.PresentManaged)
	if runtime.AppMenuHosted(eng) {
		t.Fatal("expected AppMenuHosted to be false")
	}
	if events != 2 {
		t.Fatalf("events = %d, want 2", events)
	}
}

func TestContextMenuNativeAndFallback(t *testing.T) {
	eng := runtime.New(runtime.Options{Width: 200, Height: 100})
	defer eng.Close()

	var fallbackCalls int
	var closeCalls int
	runtime.ConfigureMenuDriver(eng, func(h *runtime.MenuDriver) {
		h.OnContextMenuFallback = func(m menu.Menu, x, y float32, _ shell.Options) {
			fallbackCalls++
		}
		h.OnContextMenuClose = func() {
			closeCalls++
		}
	})

	ctxMenu := menu.New(menu.Item{ID: "cut", Label: "Cut"})
	eng.ShowContextMenu(ctxMenu, 12, 34)
	if fallbackCalls != 1 {
		t.Fatalf("fallbackCalls = %d, want 1", fallbackCalls)
	}
	got, pos, open := runtime.ContextMenu(eng)
	if !open || pos != (geom.Point{X: 12, Y: 34}) || len(got.Items) != 1 {
		t.Fatalf("unexpected ContextMenu(): %+v, %v, %v", got, pos, open)
	}

	eng.CloseContextMenu()
	if closeCalls != 1 {
		t.Fatalf("closeCalls = %d, want 1", closeCalls)
	}
	if _, _, open := runtime.ContextMenu(eng); open {
		t.Fatal("expected context menu to be closed")
	}

	// Native handler claiming the menu suppresses fallback.
	runtime.ConfigureMenuDriver(eng, func(h *runtime.MenuDriver) {
		h.OnContextMenu = func(m menu.Menu, x, y float32, done func(bool)) {
			done(true)
		}
	})
	eng.ShowContextMenu(ctxMenu, 5, 6)
	eng.Flush()
	if fallbackCalls != 1 {
		t.Fatalf("expected fallback not to be called when native returns true, got %d", fallbackCalls)
	}
	if _, _, open := runtime.ContextMenu(eng); open {
		t.Fatal("expected fallback context menu state to stay closed when native claims")
	}

	// Native handler returning false falls back to Kite.
	runtime.ConfigureMenuDriver(eng, func(h *runtime.MenuDriver) {
		h.OnContextMenu = func(m menu.Menu, x, y float32, done func(bool)) {
			done(false)
		}
	})
	eng.ShowContextMenu(ctxMenu, 7, 8)
	eng.Flush()
	if fallbackCalls != 2 {
		t.Fatalf("fallbackCalls = %d, want 2", fallbackCalls)
	}
}

func TestWindowMenuHandler(t *testing.T) {
	eng := runtime.New(runtime.Options{Width: 200, Height: 100})
	defer eng.Close()

	if eng.ShowWindowMenu(10, 20) {
		t.Fatal("expected ShowWindowMenu to return false with no handler")
	}
	var gotX, gotY float32
	runtime.ConfigureMenuDriver(eng, func(h *runtime.MenuDriver) {
		h.OnWindowMenu = func(x, y float32) {
			gotX, gotY = x, y
		}
	})
	if !eng.ShowWindowMenu(42, 18) {
		t.Fatal("expected ShowWindowMenu to return true")
	}
	if gotX != 42 || gotY != 18 {
		t.Fatalf("got (%v, %v), want (42, 18)", gotX, gotY)
	}
}

func TestMenuContextFirstAndAppMenu(t *testing.T) {
	var barHits, ctxHits, disabledHits int
	m := menu.New(

		menu.Submenu("File",
			menu.Item{ID: "save", Label: "Save", OnClick: func() { barHits++ }},
			menu.Item{
				ID: "disabled", Label: "Disabled", Disabled: true,
				OnClick: func() { disabledHits++ },
			},
		),
	)
	env := gfxtest.New(t, gfxtest.Config{
		Headless: gfxtest.WindowConfig{Width: 320, Height: 200, AppMenu: m},
	})
	env.SetAppMenuHosted(true)
	env.ShowContextMenu(menu.New(

		menu.Item{ID: "save", Label: "Context Save", OnClick: func() { ctxHits++ }},
	), 10, 10)

	user := env.User()
	bar := env.AppMenu()
	if user.TryClick(bar.GetByID("disabled")) == nil {
		t.Fatal("disabled item accepted")
	}
	if user.TryClick(bar.QueryByID("missing")) == nil {
		t.Fatal("missing item accepted")
	}
	user.Click(env.ContextMenu().GetByRole(dom.RoleMenuItem, "Context Save"))

	if ctxHits != 1 || barHits != 0 || disabledHits != 0 {
		t.Fatalf("hits = ctx:%d bar:%d disabled:%d, want 1/0/0", ctxHits, barHits, disabledHits)
	}
	if env.QueryContextMenu() != nil {
		t.Fatal("expected context menu to close")
	}
	user.Click(env.AppMenu().GetByID("save"))

	if barHits != 1 {
		t.Fatalf("barHits = %d, want 1", barHits)
	}
}

func TestShortcutDispatchInHandleInput(t *testing.T) {
	traits := backend.Traits{ShortcutOS: goruntime.GOOS}
	eng := runtime.New(runtime.Options{
		Width:    200,
		Height:   100,
		Platform: runtime.NewPlatformServices(nil, traits, nil),
	})
	defer eng.Close()

	var saveCount, disabledCount int
	eng.SetAppMenu(menu.New(
		menu.Submenu("File",
			menu.Item{ID: "save", Label: "Save", Shortcut: "primary+s", OnClick: func() { saveCount++ }},
			menu.Item{ID: "nope", Label: "Nope", Shortcut: "primary+d", Disabled: true, OnClick: func() { disabledCount++ }},
		),
	))

	primaryMod := key.ModCtrl
	if goruntime.GOOS == "darwin" {
		primaryMod = key.ModSuper
	}

	var keyDown event.Event
	eng.Document().AddEventListener(event.EventKeyDown, func(ev event.Event) {
		keyDown = ev
	})

	eng.SendKey(key.Key{Code: 's', Mod: primaryMod})
	if keyDown == nil || keyDown.DefaultPrevented() {
		t.Fatal("running a menu shortcut must not cancel keydown")
	}
	if saveCount != 1 {
		t.Fatalf("saveCount = %d, want 1", saveCount)
	}

	eng.SendKey(key.Key{Code: 'd', Mod: primaryMod})
	if disabledCount != 0 {
		t.Fatalf("disabledCount = %d, want 0", disabledCount)
	}

	originalMenu := eng.AppMenu()
	var shortcutCount, copies int
	eng.SetAppMenu(menu.New(menu.Item{
		ID:       "custom",
		Label:    "Custom",
		Shortcut: "primary+c",
		OnClick:  func() { shortcutCount++ },
	}))
	eng.Document().AddEventListener(event.EventCopy, func(event.Event) { copies++ })
	eng.SendKey(key.Key{Code: 'c', Mod: primaryMod})
	if shortcutCount != 1 || copies != 0 || keyDown.DefaultPrevented() {
		t.Fatal("custom shortcut must consume copy without canceling keydown")
	}

	eng.SetAppMenu(menu.New(menu.Item{
		Role:    menu.RoleCopy,
		OnClick: func() { shortcutCount++ },
	}))
	eng.SendKey(key.Key{Code: 'c', Mod: primaryMod})
	if shortcutCount != 2 || copies != 1 || keyDown.DefaultPrevented() {
		t.Fatal("copy role must allow copy without canceling keydown")
	}

	eng.SetAppMenu(originalMenu)
	// If a listener calls PreventDefault(), shortcut must not fire.
	eng.Document().AddEventListener(event.EventKeyDown, func(ev event.Event) {
		ev.PreventDefault()
	}, event.Capture())
	eng.SendKey(key.Key{Code: 's', Mod: primaryMod})
	if saveCount != 1 {
		t.Fatalf("expected PreventDefault to block menu shortcut, saveCount = %d", saveCount)
	}
	if !keyDown.DefaultPrevented() {
		t.Fatal("listener cancellation was lost after dispatch")
	}
}

func TestVisibilityPausesRenderAndRAFWhileDrainingTasks(t *testing.T) {
	drv := &recordingDriver{}
	eng := runtime.New(runtime.Options{
		Width:  200,
		Height: 100,
		Hidden: true,
	})
	eng.Bind(drv)
	defer eng.Close()

	var visEvents []bool
	eng.AddEventListener(event.EventVisibilityChange, func(ev event.Event) {
		if ve, ok := ev.(*event.VisibilityEvent); ok {
			visEvents = append(visEvents, ve.Visible)
		}
	})

	var rafRan atomic.Bool
	eng.RequestAnimationFrame(func(time.Time) {
		rafRan.Store(true)
	})

	var taskRan atomic.Bool
	eng.PostMacro(func() {
		taskRan.Store(true)
	})

	eng.Flush()
	if !taskRan.Load() {
		t.Fatal("expected scheduled tasks to drain even while hidden")
	}
	if rafRan.Load() {
		t.Fatal("expected RAF callbacks to remain paused while hidden")
	}
	if drv.renders.Load() != 0 {
		t.Fatalf("expected 0 renders while hidden, got %d", drv.renders.Load())
	}

	eng.SetVisible(true)
	eng.Flush()
	if !rafRan.Load() {
		t.Fatal("expected RAF callback to resume once visible")
	}
	if drv.renders.Load() == 0 {
		t.Fatal("expected render to happen once visible")
	}
	if len(visEvents) != 1 || !visEvents[0] {
		t.Fatalf("visEvents = %v, want [true]", visEvents)
	}

	// Setting same visibility is a no-op.
	eng.SetVisible(true)
	if len(visEvents) != 1 {
		t.Fatalf("duplicate SetVisible(true) emitted extra event: %v", visEvents)
	}
}

func TestMeasureContentHeight(t *testing.T) {
	eng := runtime.New(runtime.Options{Width: 300, Height: 200})
	defer eng.Close()

	if h := runtime.MeasureContentHeight(eng, 300); h != 0 {
		t.Fatalf("empty document height = %v, want 0", h)
	}

	doc := eng.Document()
	root := element.NewBox(doc)
	root.SetStyle(style.S().
		Display(style.DisplayFlex).
		FlexDirection(style.FlexColumn).
		Padding(10))
	child1 := element.NewBox(doc)
	child1.SetStyle(style.S().Height(style.Px(40)))
	child2 := element.NewBox(doc)
	child2.SetStyle(style.S().Height(style.Px(60)))
	root.AppendChild(child1)
	root.AppendChild(child2)
	eng.Mount(root)

	got := runtime.MeasureContentHeight(eng, 300)
	if got != 120 {
		t.Fatalf("MeasureContentHeight(300) = %v, want 120", got)
	}

	// Ensure MeasureContentHeight at a different width also works cleanly.
	got2 := runtime.MeasureContentHeight(eng, 200)
	if got2 != 120 {
		t.Fatalf("MeasureContentHeight(200) = %v, want 120", got2)
	}
	_ = dom.KindElement
}

func TestMeasureContentSize(t *testing.T) {
	eng := runtime.New(runtime.Options{Width: 220, Height: 120, AutoHeight: true})
	defer eng.Close()

	doc := eng.Document()
	// Mimics CreateRoot's Width(100%) wrapper around a MinWidth(220) FlexColumn menu.
	wrapper := element.NewBox(doc)
	wrapper.SetStyle(style.S().Width(style.Pct(100)))

	panel := element.NewBox(doc)
	panel.SetStyle(style.S().
		Display(style.DisplayFlex).
		FlexDirection(style.FlexColumn).
		MinWidth(style.Px(220)).
		Padding(4))
	row := element.NewBox(doc)
	row.SetStyle(style.S().Width(style.Pct(100)).Height(style.Px(30)))
	panel.AppendChild(row)
	wrapper.AppendChild(panel)
	eng.Mount(wrapper)

	sz := runtime.MeasureContentSize(eng, 480)
	if sz.Width != 220 || sz.Height != 38 {
		t.Fatalf("MeasureContentSize(480) = %+v, want {Width:220 Height:38}", sz)
	}
}

func BenchmarkAppMenuShortcutLookup(b *testing.B) {
	eng := runtime.New(runtime.Options{Width: 300, Height: 200})
	defer eng.Close()

	var hits int
	eng.SetAppMenu(menu.New(
		menu.Submenu("File",
			menu.Item{ID: "new", Label: "New", Shortcut: "primary+n"},
			menu.Item{ID: "open", Label: "Open...", Shortcut: "primary+o"},
			menu.Item{ID: "save", Label: "Save", Shortcut: "primary+s"},
			menu.Item{ID: "saveas", Label: "Save As...", Shortcut: "primary+shift+s"},
			menu.Item{ID: "close", Label: "Close", Shortcut: "primary+w"},
		),
		menu.Submenu("Edit",
			menu.Item{ID: "undo", Label: "Undo", Shortcut: "primary+z"},
			menu.Item{ID: "redo", Label: "Redo", Shortcut: "primary+shift+z"},
			menu.Item{ID: "cut", Label: "Cut", Shortcut: "primary+x"},
			menu.Item{ID: "copy", Label: "Copy", Shortcut: "primary+c"},
			menu.Item{ID: "paste", Label: "Paste", Shortcut: "primary+v"},
		),
		menu.Submenu("View",
			menu.Item{ID: "palette", Label: "Command Palette", Shortcut: "primary+shift+p"},
			menu.Item{ID: "reload", Label: "Reload", Shortcut: "primary+r", OnClick: func() { hits++ }},
		),
	))

	primaryMod := key.ModCtrl
	if goruntime.GOOS == "darwin" {
		primaryMod = key.ModSuper
	}
	matchKey := key.Key{Code: 'r', Mod: primaryMod}
	missKey := key.Key{Code: 'a'}

	b.Run("Match", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			eng.SendKey(matchKey)
		}
	})
	b.Run("Miss", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			eng.SendKey(missKey)
		}
	})
	_ = hits
}
