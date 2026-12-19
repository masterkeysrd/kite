package tray_test

import (
	"image"
	"sync"
	"testing"

	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/menu"
	"github.com/masterkeysrd/kite/core/mouse"
	"github.com/masterkeysrd/kite/core/tray"
)

func TestMemoryTrayLifecycleAndGetters(t *testing.T) {
	t.Parallel()

	tr := tray.NewMemoryTray()
	img := image.NewRGBA(image.Rect(0, 0, 16, 16))
	icon := tray.Icon{Image: img, Template: true}

	tr.SetIcon(icon)
	tr.SetTitle("Status")
	tr.SetTooltip("Kite App")

	if got := tr.Icon(); got.Image != img || !got.Template {
		t.Errorf("Icon() = %+v, want image with Template=true", got)
	}
	if got := tr.Title(); got != "Status" {
		t.Errorf("Title() = %q, want %q", got, "Status")
	}
	if got := tr.Tooltip(); got != "Kite App" {
		t.Errorf("Tooltip() = %q, want %q", got, "Kite App")
	}
	if tr.Closed() {
		t.Fatal("Closed() = true before Close()")
	}

	var gotEvent tray.ClickEvent
	clicks := 0
	tr.OnClick(func(ev tray.ClickEvent) {
		clicks++
		gotEvent = ev
		// Mutating tray inside callback must not deadlock.
		tr.SetTitle("Clicked")
	})

	wantEvent := tray.ClickEvent{
		Button:    mouse.ButtonLeft,
		Anchor:    geom.Rect{Origin: geom.Point{X: 100, Y: 0}, Size: geom.Size{Width: 24, Height: 22}},
		HasAnchor: true,
	}
	tr.Click(wantEvent)

	if clicks != 1 {
		t.Fatalf("clicks = %d, want 1", clicks)
	}
	if gotEvent != wantEvent {
		t.Errorf("got ClickEvent = %+v, want %+v", gotEvent, wantEvent)
	}
	if tr.Title() != "Clicked" {
		t.Errorf("Title() after callback = %q, want %q", tr.Title(), "Clicked")
	}

	if err := tr.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}
	if !tr.Closed() {
		t.Fatal("Closed() = false after Close()")
	}

	// Setters and Click after Close() must be no-ops.
	tr.SetIcon(tray.Icon{})
	tr.SetTitle("AfterClose")
	tr.SetTooltip("AfterClose")
	tr.SetMenu(menu.New(menu.Item{ID: "x", Label: "X"}))
	tr.OnClick(func(tray.ClickEvent) { t.Error("OnClick callback registered after Close()") })
	tr.Click(wantEvent)

	if tr.Title() != "Clicked" || tr.Tooltip() != "Kite App" || tr.Icon().Image != img {
		t.Errorf("state changed after Close(): title=%q tooltip=%q icon=%+v", tr.Title(), tr.Tooltip(), tr.Icon())
	}
	if !tr.Menu().IsEmpty() {
		t.Errorf("menu changed after Close(): %+v", tr.Menu())
	}
	if clicks != 1 {
		t.Errorf("Click after Close() invoked callback: clicks=%d", clicks)
	}
}

func TestMemoryTrayMenuIsolationAndTrigger(t *testing.T) {
	t.Parallel()

	tr := tray.NewMemoryTray()
	triggered := 0

	src := menu.New(
		menu.Item{ID: "open", Label: "Open", OnClick: func() { triggered++ }},
		menu.Submenu("More",
			menu.Item{ID: "about", Label: "About", OnClick: func() { triggered += 10 }},
		),
	)
	tr.SetMenu(src)

	// Mutating caller's menu after SetMenu must not affect stored menu.
	src.Items[0].Label = "Mutated"
	src.Items[1].Submenu.Items[0].Label = "MutatedAbout"

	gotMenu := tr.Menu()
	if gotMenu.Items[0].Label != "Open" {
		t.Fatalf("SetMenu did not isolate caller slice: got %q", gotMenu.Items[0].Label)
	}
	if gotMenu.Items[1].Submenu.Items[0].Label != "About" {
		t.Fatalf("SetMenu did not isolate submenu slice: got %q", gotMenu.Items[1].Submenu.Items[0].Label)
	}

	// Mutating returned menu from Menu() must not affect stored menu.
	gotMenu.Items[0].Label = "MutatedGetter"
	if tr.Menu().Items[0].Label != "Open" {
		t.Fatalf("Menu() did not clone stored menu")
	}

	if !tr.TriggerMenu("open") {
		t.Fatal("TriggerMenu(open) = false, want true")
	}
	if !tr.TriggerMenu("about") {
		t.Fatal("TriggerMenu(about) = false, want true")
	}
	if tr.TriggerMenu("missing") {
		t.Fatal("TriggerMenu(missing) = true, want false")
	}
	if triggered != 11 {
		t.Errorf("triggered = %d, want 11", triggered)
	}

	_ = tr.Close()
	if tr.TriggerMenu("open") {
		t.Error("TriggerMenu after Close() returned true, want false")
	}
	if triggered != 11 {
		t.Errorf("TriggerMenu after Close() invoked OnClick: triggered=%d", triggered)
	}
}

func TestMemoryTrayConcurrency(t *testing.T) {
	t.Parallel()

	tr := tray.NewMemoryTray()
	m := menu.New(menu.Item{ID: "ping", Label: "Ping"})
	tr.OnClick(func(tray.ClickEvent) {})

	var wg sync.WaitGroup
	for i := range 16 {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			for range 50 {
				tr.SetTitle("t")
				tr.SetTooltip("tip")
				tr.SetIcon(tray.Icon{Template: n%2 == 0})
				tr.SetMenu(m)
				_ = tr.Title()
				_ = tr.Tooltip()
				_ = tr.Icon()
				_ = tr.Menu()
				_ = tr.Closed()
				tr.Click(tray.ClickEvent{Button: mouse.ButtonRight})
				_ = tr.TriggerMenu("ping")
			}
		}(i)
	}
	wg.Wait()
}
