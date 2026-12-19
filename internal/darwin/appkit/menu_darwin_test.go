//go:build darwin

package appkit

import (
	"image"
	"image/color"
	"os"
	"runtime"
	"testing"

	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/key"
	"github.com/masterkeysrd/kite/core/menu"
	"github.com/masterkeysrd/kite/core/mouse"
	"github.com/masterkeysrd/kite/core/tray"
	"github.com/masterkeysrd/kite/internal/darwin/foundation"
)

var mainTestQueue = make(chan func())

func TestMain(m *testing.M) {
	runtime.LockOSThread()
	done := make(chan int, 1)
	go func() {
		done <- m.Run()
	}()
	for {
		select {
		case fn := <-mainTestQueue:
			fn()
		case code := <-done:
			os.Exit(code)
		}
	}
}

func onMainThread(t *testing.T, fn func()) {
	t.Helper()
	done := make(chan struct{})
	mainTestQueue <- func() {
		defer close(done)
		fn()
	}
	<-done
}

func TestShortcutModToAppKit(t *testing.T) {
	tests := []struct {
		name string
		mod  key.Mod
		want ModifierFlags
	}{
		{"none", 0, 0},
		{"shift", key.ModShift, ModifierShift},
		{"ctrl", key.ModCtrl, ModifierControl},
		{"alt", key.ModAlt, ModifierOption},
		{"super", key.ModSuper, ModifierCommand},
		{"meta", key.ModMeta, ModifierCommand},
		{
			"all",
			key.ModShift | key.ModCtrl | key.ModAlt | key.ModSuper,
			ModifierShift | ModifierControl | ModifierOption | ModifierCommand,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := ShortcutModToAppKit(tc.mod); got != tc.want {
				t.Errorf("ShortcutModToAppKit(%v) = %#x, want %#x", tc.mod, got, tc.want)
			}
		})
	}
}

func TestDarwinShortcut(t *testing.T) {
	tests := []struct {
		name      string
		shortcut  string
		wantKey   string
		wantMask  ModifierFlags
		wantValid bool
	}{
		{"empty", "", "", 0, false},
		{"invalid", "bogus+s", "", 0, false},
		{"primary+s", "primary+s", "s", ModifierCommand, true},
		{"primary+shift+z", "primary+shift+z", "z", ModifierCommand | ModifierShift, true},
		{"ctrl+alt+enter", "ctrl+alt+enter", "\r", ModifierControl | ModifierOption, true},
		{"function key no mod", "f5", "\uf708", 0, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			gotKey, gotMask, gotOK := DarwinShortcut(tc.shortcut)
			if gotOK != tc.wantValid || gotKey != tc.wantKey || gotMask != tc.wantMask {
				t.Errorf("DarwinShortcut(%q) = (%q, %#x, %v), want (%q, %#x, %v)",
					tc.shortcut, gotKey, gotMask, gotOK, tc.wantKey, tc.wantMask, tc.wantValid)
			}
		})
	}
}

func TestAppKitScreenRectToTopLeft(t *testing.T) {
	tests := []struct {
		name     string
		rect     foundation.Rect
		primaryH float64
		want     geom.Rect
	}{
		{
			name: "menu bar icon on primary screen",
			rect: foundation.Rect{
				Origin: foundation.Point{X: 1200, Y: 876},
				Size:   foundation.Size{Width: 28, Height: 24},
			},
			primaryH: 900,
			want: geom.Rect{
				Origin: geom.Point{X: 1200, Y: 0},
				Size:   geom.Size{Width: 28, Height: 24},
			},
		},
		{
			name: "secondary screen above primary",
			rect: foundation.Rect{
				Origin: foundation.Point{X: 300, Y: 1956},
				Size:   foundation.Size{Width: 32, Height: 24},
			},
			primaryH: 900,
			want: geom.Rect{
				Origin: geom.Point{X: 300, Y: -1080},
				Size:   geom.Size{Width: 32, Height: 24},
			},
		},
		{
			name: "secondary screen below primary",
			rect: foundation.Rect{
				Origin: foundation.Point{X: 100, Y: -24},
				Size:   foundation.Size{Width: 24, Height: 24},
			},
			primaryH: 900,
			want: geom.Rect{
				Origin: geom.Point{X: 100, Y: 900},
				Size:   geom.Size{Width: 24, Height: 24},
			},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := AppKitScreenRectToTopLeft(tc.rect, tc.primaryH); got != tc.want {
				t.Errorf("AppKitScreenRectToTopLeft(%+v, %v) = %+v, want %+v",
					tc.rect, tc.primaryH, got, tc.want)
			}
		})
	}
}

func TestNewImageFromGoImage(t *testing.T) {
	defer foundation.LockThreadWithPool()()
	if err := EnsureInitialized(); err != nil {
		t.Fatal(err)
	}

	if img := NewImageFromGoImage(nil, 16, 16, true); !img.IsNil() {
		img.Release()
		t.Fatal("expected nil Image for nil input")
	}

	src := image.NewNRGBA(image.Rect(0, 0, 32, 32))
	src.SetNRGBA(0, 0, color.NRGBA{R: 255, G: 0, B: 0, A: 255})

	nsImg := NewImageFromGoImage(src, 16, 16, true)
	if nsImg.IsNil() {
		t.Fatal("NewImageFromGoImage returned nil")
	}
	defer nsImg.Release()

	sz := nsImg.Size()
	if sz.Width != 16 || sz.Height != 16 {
		t.Errorf("Size() = %+v, want {16 16}", sz)
	}
	if !nsImg.IsTemplate() {
		t.Error("expected IsTemplate() == true")
	}

	nsDefault := NewImageFromGoImage(src, 0, 0, false)
	if nsDefault.IsNil() {
		t.Fatal("NewImageFromGoImage(0,0) returned nil")
	}
	defer nsDefault.Release()
	if sz := nsDefault.Size(); sz.Width != 32 || sz.Height != 32 {
		t.Errorf("default Size() = %+v, want {32 32}", sz)
	}
	if nsDefault.IsTemplate() {
		t.Error("expected IsTemplate() == false")
	}
}

func TestBuildNSMenuAndTargetDispatch(t *testing.T) {
	defer foundation.LockThreadWithPool()()
	if err := EnsureInitialized(); err != nil {
		t.Fatal(err)
	}

	iconImg := image.NewRGBA(image.Rect(0, 0, 16, 16))
	iconImg.SetRGBA(0, 0, color.RGBA{R: 255, G: 255, B: 255, A: 255})

	var clicked []string
	var wrappedCount int

	m := menu.Named("TestMenu",
		menu.Item{
			ID:       "save",
			Label:    "Save",
			Shortcut: "primary+s",
			Checked:  true,
			Icon:     menu.TemplateIcon(iconImg),
			OnClick:  func() { clicked = append(clicked, "save") },
		},
		menu.Item{
			ID:       "disabled",
			Label:    "Disabled",
			Disabled: true,
			OnClick:  func() { clicked = append(clicked, "disabled") },
		},
		menu.Separator(),
		menu.Submenu("Edit",
			menu.RoleItem(menu.RoleCopy),
			menu.Item{
				ID:       "nested",
				Label:    "Nested",
				Shortcut: "f5",
				OnClick:  func() { clicked = append(clicked, "nested") },
			},
		),
	)

	nsMenu, cleanup := BuildNSMenu(m, func(fn func()) {
		wrappedCount++
		fn()
	})
	if nsMenu.IsNil() {
		t.Fatal("BuildNSMenu returned nil menu")
	}
	defer nsMenu.Release()

	if nsMenu.AutoenablesItems() {
		t.Error("expected autoenablesItems == false")
	}
	if got := nsMenu.NumberOfItems(); got != 4 {
		t.Fatalf("NumberOfItems() = %d, want 4", got)
	}

	saveItem := nsMenu.ItemAtIndex(0)
	if saveItem.Title() != "Save" {
		t.Errorf("item 0 title = %q, want Save", saveItem.Title())
	}
	if saveItem.KeyEquivalent() != "s" || saveItem.KeyEquivalentModifierMask() != ModifierCommand {
		t.Errorf("item 0 shortcut = (%q, %#x), want (\"s\", %#x)",
			saveItem.KeyEquivalent(), saveItem.KeyEquivalentModifierMask(), ModifierCommand)
	}
	if !saveItem.IsEnabled() || saveItem.State() != ControlStateOn {
		t.Errorf("item 0 enabled=%v state=%d, want true, %d", saveItem.IsEnabled(), saveItem.State(), ControlStateOn)
	}

	disabledItem := nsMenu.ItemAtIndex(1)
	if disabledItem.IsEnabled() {
		t.Error("expected item 1 to be disabled")
	}

	sepItem := nsMenu.ItemAtIndex(2)
	if !sepItem.IsSeparatorItem() {
		t.Error("expected item 2 to be separator")
	}

	subHolder := nsMenu.ItemAtIndex(3)
	sub := subHolder.Submenu()
	if sub.IsNil() || sub.NumberOfItems() != 2 {
		t.Fatalf("submenu items = %d, want 2", sub.NumberOfItems())
	}
	copyItem := sub.ItemAtIndex(0)
	if copyItem.KeyEquivalent() != "c" || copyItem.KeyEquivalentModifierMask() != ModifierCommand {
		t.Errorf("copy shortcut = (%q, %#x), want (\"c\", %#x)",
			copyItem.KeyEquivalent(), copyItem.KeyEquivalentModifierMask(), ModifierCommand)
	}
	nestedItem := sub.ItemAtIndex(1)
	if nestedItem.KeyEquivalent() != "\uf708" || nestedItem.KeyEquivalentModifierMask() != 0 {
		t.Errorf("nested shortcut = (%q, %#x), want (F5, 0)",
			nestedItem.KeyEquivalent(), nestedItem.KeyEquivalentModifierMask())
	}

	// Simulate KiteMenuTarget receiving menuItemClicked: for saveItem and nestedItem.
	foundation.Send1(menuTargetInst, selMenuItemClicked, uintptr(saveItem.ID()))
	foundation.Send1(menuTargetInst, selMenuItemClicked, uintptr(nestedItem.ID()))
	if len(clicked) != 2 || clicked[0] != "save" || clicked[1] != "nested" || wrappedCount != 2 {
		t.Fatalf("clicked=%v wrapped=%d, want [save nested] 2", clicked, wrappedCount)
	}

	// Cleanup must unregister tags idempotently so subsequent clicks do not fire.
	cleanup()
	cleanup()
	foundation.Send1(menuTargetInst, selMenuItemClicked, uintptr(saveItem.ID()))
	if len(clicked) != 2 {
		t.Fatalf("expected cleanup to unregister callbacks, got %v", clicked)
	}
}

func TestStatusItemLifecycleAndRouting(t *testing.T) {
	onMainThread(t, func() {
		defer foundation.NewAutoreleasePool().Drain()
		if err := EnsureInitialized(); err != nil {
			t.Fatal(err)
		}

		item, err := NewStatusItem()
		if err != nil {
			t.Fatalf("NewStatusItem: %v", err)
		}
		defer func() { _ = item.Close() }()

		var _ tray.Tray = item

		item.SetTitle("Kite")
		item.SetTooltip("Kite Tray")
		iconImg := image.NewRGBA(image.Rect(0, 0, 16, 16))
		iconImg.SetRGBA(0, 0, color.RGBA{R: 0, G: 0, B: 0, A: 255})
		item.SetIcon(tray.Icon{Image: iconImg, Template: true})

		var got []tray.ClickEvent
		item.OnClick(func(ev tray.ClickEvent) {
			got = append(got, ev)
		})

		// Simulate click via KiteMenuTarget.
		btn := item.handle.Button()
		if btn.IsNil() {
			t.Fatal("StatusItem button is nil")
		}
		foundation.Send1(menuTargetInst, selStatusItemClicked, uintptr(btn.ID()))
		if len(got) != 1 || got[0].Button != mouse.ButtonLeft {
			t.Fatalf("click events = %+v, want 1 left click", got)
		}

		if err := item.Close(); err != nil {
			t.Fatalf("Close: %v", err)
		}
		if !item.Closed() {
			t.Fatal("expected Closed() == true")
		}
		// Idempotent close + post-close click must be safe no-op.
		if err := item.Close(); err != nil {
			t.Fatalf("second Close: %v", err)
		}
		foundation.Send1(menuTargetInst, selStatusItemClicked, uintptr(btn.ID()))
		if len(got) != 1 {
			t.Fatalf("post-close click fired: %+v", got)
		}
	})
}
