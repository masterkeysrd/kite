package engine_test

import (
	"runtime"
	"sync/atomic"
	"testing"
	"time"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/key"
	"github.com/masterkeysrd/kite/core/menu"
	"github.com/masterkeysrd/kite/core/tray"
	"github.com/masterkeysrd/kite/gfx/element"
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/internal/gfx/engine"
	"github.com/masterkeysrd/kite/internal/gfx/platform"
	"github.com/masterkeysrd/kite/internal/gfx/shell"
	"github.com/masterkeysrd/kite/internal/gpu"
)

type recordingDriver struct {
	renders atomic.Int32
	resizes atomic.Int32
	closes  atomic.Int32
}

var _ gpu.Driver = (*recordingDriver)(nil)
var _ gpu.Surface = (*recordingDriver)(nil)

func (d *recordingDriver) Resize(int, int, float32) error      { d.resizes.Add(1); return nil }
func (d *recordingDriver) UploadAtlas([]gpu.AtlasUpload) error { return nil }
func (d *recordingDriver) Render(*gpu.Scene) error             { d.renders.Add(1); return nil }
func (d *recordingDriver) Close() error                        { d.closes.Add(1); return nil }

func TestOptionsDefaultsAndHidden(t *testing.T) {
	m := menu.New(menu.Submenu("File", menu.Item{ID: "new", Label: "New"}))
	tr := tray.NewMemoryTray()

	eng := engine.New(nil, nil, engine.Options{
		Width:   300,
		Height:  200,
		AppMenu: m,
		Tray:    tr,
		Hidden:  true,
	})
	defer eng.Close()

	if eng.Visible() {
		t.Fatal("expected Visible() = false when Hidden = true")
	}
	if eng.Tray() != tr {
		t.Fatal("expected Tray() to return configured tray")
	}
	gotMenu := eng.AppMenu()
	if len(gotMenu.Items) != 1 || gotMenu.Items[0].Label != "File" {
		t.Fatalf("unexpected AppMenu: %+v", gotMenu)
	}

	eng2 := engine.New(nil, nil, engine.Options{Width: 100, Height: 100})
	defer eng2.Close()
	if !eng2.Visible() {
		t.Fatal("expected Visible() = true by default")
	}
}

func TestAppMenuCloneAndHandler(t *testing.T) {
	eng := engine.New(nil, nil, engine.Options{Width: 200, Height: 100})
	defer eng.Close()

	var notified menu.Menu
	engine.ConfigureMenuHost(eng, func(h *engine.MenuHost) {
		h.OnAppMenu = func(m menu.Menu) {
			notified = m
		}
	})

	// The host handler is only notified while the OS shell actively hosts the
	// AppMenu, so simulate an available OS menu bar first.
	engine.SetAppMenuPresentation(eng, platform.PresentNative)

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
	eng := engine.New(nil, nil, engine.Options{Width: 200, Height: 100})
	defer eng.Close()

	if engine.AppMenuHosted(eng) {
		t.Fatal("expected AppMenuHosted to default to false")
	}

	var events int
	engine.ConfigureStateNotifier(eng, func() {
		events++
	})

	engine.SetAppMenuPresentation(eng, platform.PresentNative)
	if !engine.AppMenuHosted(eng) {
		t.Fatal("expected AppMenuHosted to be true")
	}
	if events != 1 {
		t.Fatalf("events = %d, want 1", events)
	}

	// Setting the same state is a no-op.
	engine.SetAppMenuPresentation(eng, platform.PresentNative)
	if events != 1 {
		t.Fatalf("duplicate SetAppMenuPresentation emitted extra event: %d", events)
	}

	engine.SetAppMenuPresentation(eng, platform.PresentManaged)
	if engine.AppMenuHosted(eng) {
		t.Fatal("expected AppMenuHosted to be false")
	}
	if events != 2 {
		t.Fatalf("events = %d, want 2", events)
	}
}

func TestContextMenuNativeAndFallback(t *testing.T) {
	eng := engine.New(nil, nil, engine.Options{Width: 200, Height: 100})
	defer eng.Close()

	var fallbackCalls int
	var closeCalls int
	engine.ConfigureMenuHost(eng, func(h *engine.MenuHost) {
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
	got, pos, open := engine.ContextMenu(eng)
	if !open || pos != (geom.Point{X: 12, Y: 34}) || len(got.Items) != 1 {
		t.Fatalf("unexpected ContextMenu(): %+v, %v, %v", got, pos, open)
	}

	eng.CloseContextMenu()
	if closeCalls != 1 {
		t.Fatalf("closeCalls = %d, want 1", closeCalls)
	}
	if _, _, open := engine.ContextMenu(eng); open {
		t.Fatal("expected context menu to be closed")
	}

	// Native handler claiming the menu suppresses fallback.
	engine.ConfigureMenuHost(eng, func(h *engine.MenuHost) {
		h.OnContextMenu = func(m menu.Menu, x, y float32) bool {
			return true
		}
	})
	eng.ShowContextMenu(ctxMenu, 5, 6)
	if fallbackCalls != 1 {
		t.Fatalf("expected fallback not to be called when native returns true, got %d", fallbackCalls)
	}
	if _, _, open := engine.ContextMenu(eng); open {
		t.Fatal("expected fallback context menu state to stay closed when native claims")
	}

	// Native handler returning false falls back to Kite.
	engine.ConfigureMenuHost(eng, func(h *engine.MenuHost) {
		h.OnContextMenu = func(m menu.Menu, x, y float32) bool {
			return false
		}
	})
	eng.ShowContextMenu(ctxMenu, 7, 8)
	if fallbackCalls != 2 {
		t.Fatalf("fallbackCalls = %d, want 2", fallbackCalls)
	}
}

func TestWindowMenuHandler(t *testing.T) {
	eng := engine.New(nil, nil, engine.Options{Width: 200, Height: 100})
	defer eng.Close()

	if eng.ShowWindowMenu(10, 20) {
		t.Fatal("expected ShowWindowMenu to return false with no handler")
	}
	var gotX, gotY float32
	engine.ConfigureMenuHost(eng, func(h *engine.MenuHost) {
		h.OnWindowMenu = func(x, y float32) bool {
			gotX, gotY = x, y
			return true
		}
	})
	if !eng.ShowWindowMenu(42, 18) {
		t.Fatal("expected ShowWindowMenu to return true")
	}
	if gotX != 42 || gotY != 18 {
		t.Fatalf("got (%v, %v), want (42, 18)", gotX, gotY)
	}
}

func TestTriggerMenuContextFirstAndAppMenu(t *testing.T) {
	eng := engine.New(nil, nil, engine.Options{Width: 200, Height: 100})
	defer eng.Close()

	var barHits, ctxHits, disabledHits int
	eng.SetAppMenu(menu.New(
		menu.Submenu("File",
			menu.Item{ID: "save", Label: "Save", OnClick: func() { barHits++ }},
			menu.Item{ID: "disabled", Label: "Disabled", Disabled: true, OnClick: func() { disabledHits++ }},
		),
	))
	eng.ShowContextMenu(menu.New(
		menu.Item{ID: "save", Label: "Context Save", OnClick: func() { ctxHits++ }},
	), 10, 10)

	if eng.TriggerMenu("disabled") {
		t.Fatal("expected disabled menu item not to trigger")
	}
	if eng.TriggerMenu("missing") {
		t.Fatal("expected missing menu item not to trigger")
	}
	// Context menu takes precedence and closes on trigger.
	if !eng.TriggerMenu("save") {
		t.Fatal("expected context menu item to trigger")
	}
	eng.Flush()
	if ctxHits != 1 || barHits != 0 || disabledHits != 0 {
		t.Fatalf("hits = ctx:%d bar:%d disabled:%d, want 1/0/0", ctxHits, barHits, disabledHits)
	}
	if _, _, open := engine.ContextMenu(eng); open {
		t.Fatal("expected context menu to close after TriggerMenu match")
	}

	// Next trigger hits application menu.
	if !eng.TriggerMenu("save") {
		t.Fatal("expected application menu item to trigger")
	}
	eng.Flush()
	if barHits != 1 {
		t.Fatalf("barHits = %d, want 1", barHits)
	}
}

func TestShortcutDispatchInHandleInput(t *testing.T) {
	eng := engine.New(nil, nil, engine.Options{Width: 200, Height: 100})
	defer eng.Close()

	var saveCount, disabledCount int
	eng.SetAppMenu(menu.New(
		menu.Submenu("File",
			menu.Item{ID: "save", Label: "Save", Shortcut: "primary+s", OnClick: func() { saveCount++ }},
			menu.Item{ID: "nope", Label: "Nope", Shortcut: "primary+d", Disabled: true, OnClick: func() { disabledCount++ }},
		),
	))

	primaryMod := key.ModCtrl
	if runtime.GOOS == "darwin" {
		primaryMod = key.ModSuper
	}

	var defaultPrevented atomic.Bool
	eng.Document().AddEventListener(event.EventKeyDown, func(ev event.Event) {
		defaultPrevented.Store(ev.DefaultPrevented())
	})

	eng.SendKey(key.Key{Code: 's', Mod: primaryMod})
	if saveCount != 1 {
		t.Fatalf("saveCount = %d, want 1", saveCount)
	}

	eng.SendKey(key.Key{Code: 'd', Mod: primaryMod})
	if disabledCount != 0 {
		t.Fatalf("disabledCount = %d, want 0", disabledCount)
	}

	// If a listener calls PreventDefault(), shortcut must not fire.
	eng.Document().AddEventListener(event.EventKeyDown, func(ev event.Event) {
		ev.PreventDefault()
	}, event.Capture())
	eng.SendKey(key.Key{Code: 's', Mod: primaryMod})
	if saveCount != 1 {
		t.Fatalf("expected PreventDefault to block menu shortcut, saveCount = %d", saveCount)
	}
	_ = defaultPrevented.Load()
}

func TestVisibilityPausesRenderAndRAFWhileDrainingTasks(t *testing.T) {
	drv := &recordingDriver{}
	eng := engine.New(drv, drv, engine.Options{
		Width:  200,
		Height: 100,
		Hidden: true,
	})
	defer eng.Close()

	var visEvents []bool
	eng.Document().AddEventListener(event.EventVisibilityChange, func(ev event.Event) {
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
	eng := engine.New(nil, nil, engine.Options{Width: 300, Height: 200})
	defer eng.Close()

	if h := engine.MeasureContentHeight(eng, 300); h != 0 {
		t.Fatalf("empty document height = %v, want 0", h)
	}

	doc := eng.Document()
	root := element.NewView(doc)
	root.SetStyle(style.S().
		Display(style.DisplayFlex).
		FlexDirection(style.FlexColumn).
		Padding(10))
	child1 := element.NewView(doc)
	child1.SetStyle(style.S().Height(style.Px(40)))
	child2 := element.NewView(doc)
	child2.SetStyle(style.S().Height(style.Px(60)))
	root.AppendChild(child1)
	root.AppendChild(child2)
	eng.Mount(root)

	got := engine.MeasureContentHeight(eng, 300)
	if got != 120 {
		t.Fatalf("MeasureContentHeight(300) = %v, want 120", got)
	}

	// Ensure MeasureContentHeight at a different width also works cleanly.
	got2 := engine.MeasureContentHeight(eng, 200)
	if got2 != 120 {
		t.Fatalf("MeasureContentHeight(200) = %v, want 120", got2)
	}
	_ = dom.KindElement
}

func TestMeasureContentSize(t *testing.T) {
	eng := engine.New(nil, nil, engine.Options{Width: 220, Height: 120, AutoHeight: true})
	defer eng.Close()

	doc := eng.Document()
	// Mimics CreateRoot's Width(100%) wrapper around a MinWidth(220) FlexColumn menu.
	wrapper := element.NewView(doc)
	wrapper.SetStyle(style.S().Width(style.Pct(100)))

	panel := element.NewView(doc)
	panel.SetStyle(style.S().
		Display(style.DisplayFlex).
		FlexDirection(style.FlexColumn).
		MinWidth(style.Px(220)).
		Padding(4))
	row := element.NewView(doc)
	row.SetStyle(style.S().Width(style.Pct(100)).Height(style.Px(30)))
	panel.AppendChild(row)
	wrapper.AppendChild(panel)
	eng.Mount(wrapper)

	sz := engine.MeasureContentSize(eng, 480)
	if sz.Width != 220 || sz.Height != 38 {
		t.Fatalf("MeasureContentSize(480) = %+v, want {Width:220 Height:38}", sz)
	}
}

func BenchmarkAppMenuShortcutLookup(b *testing.B) {
	eng := engine.New(nil, nil, engine.Options{Width: 300, Height: 200})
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
	if runtime.GOOS == "darwin" {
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
