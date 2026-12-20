package gfxtest_test

import (
	"image"
	"testing"
	"time"

	"github.com/masterkeysrd/kite/core/clipboard"
	"github.com/masterkeysrd/kite/core/color"
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/menu"
	"github.com/masterkeysrd/kite/core/promise"
	"github.com/masterkeysrd/kite/core/tray"
	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/element"
	"github.com/masterkeysrd/kite/gfx/gfxtest"
	"github.com/masterkeysrd/kite/gfx/style"
)

func TestEnvironmentClipboard(t *testing.T) {
	env := gfxtest.New(t, gfxtest.Config{})
	board := env.Window.Clipboard()
	if board == nil || env.Window.Platform().ClipboardProvider() != board {
		t.Fatal("environment did not install a memory clipboard")
	}
	if env.Window.Platform().Clipboard() == nil {
		t.Fatal("environment window has no W3C clipboard")
	}

	custom := new(clipboard.Memory)
	env = gfxtest.New(t, gfxtest.Config{Headless: gfxtest.WindowConfig{Clipboard: custom}})
	if env.Window.Clipboard() != nil || env.Window.Platform().ClipboardProvider() != custom {
		t.Fatal("environment replaced supplied clipboard")
	}

	env = gfxtest.New(t, gfxtest.Config{Headless: gfxtest.WindowConfig{NoClipboard: true}})
	platform := env.Window.Platform()
	if platform.Clipboard() != nil || platform.ClipboardProvider() != nil {
		t.Fatal("NoClipboard still installed a clipboard")
	}
}

func TestEnvironmentW3CClipboard(t *testing.T) {
	env := gfxtest.New(t, gfxtest.Config{})
	memory := env.Window.Clipboard()
	board := env.Window.Platform().Clipboard()

	written := false
	board.WriteText("notes").Then(func(promise.None) { written = true }, nil)

	for range 200 {
		if written {
			break
		}

		env.Flush()
		time.Sleep(time.Millisecond)
	}

	if !written {
		t.Fatal("WriteText did not settle on the window loop")
	}

	if got := string(memory.RawItems()[0]["text/plain"]); got != "notes" {
		t.Fatalf("clipboard = %q, want notes", got)
	}
}

func TestEnvironmentContrast(t *testing.T) {
	const half = 0.5
	black, white := style.Black, style.White
	tint := black.WithAlpha(half)
	canvas := style.RGB(0xed, 0xf3, 0xf5)
	parent := style.S().Background(white)
	child := style.S().Background(black)
	shadow := style.BoxShadow{Blur: 4, Color: black}

	for _, tc := range []struct {
		name     string
		root     style.Color
		backdrop gfx.Backdrop
		parent   style.Style
		child    style.Style
		want     float64
	}{
		{name: "opaque root", root: white, backdrop: gfx.BackdropTransparent, want: 21},
		{name: "transparent canvas", root: tint, backdrop: gfx.BackdropTransparent},
		{name: "opaque canvas", root: tint, want: color.Ratio(black, color.Over(tint, canvas))},
		{name: "opaque parent", root: black, parent: parent, want: 21},
		{
			name:   "translucent child",
			parent: parent,
			child:  child.Background(tint),
			want:   color.Ratio(black, color.Over(tint, white)),
		},
		{
			name:   "overlapping fills fade together",
			root:   white,
			parent: child.Opacity(half),
			child:  child,
			want:   color.Ratio(black, style.RGB(128, 128, 128)),
		},
		{
			name:   "nested opacity",
			root:   white,
			parent: style.S().Opacity(half),
			child:  child.Opacity(half),
			want:   color.Ratio(black, style.RGB(191, 191, 191)),
		},
		{name: "filter", root: white, parent: style.S().BackdropFilter(style.BackdropBlur(4))},
		{name: "inside caster", root: white, parent: style.S().BoxShadow(shadow), want: 21},
	} {
		env := gfxtest.New(t, gfxtest.Config{
			Headless: gfxtest.WindowConfig{ColorScheme: gfx.ColorSchemeLight},
		})
		env.SetBackdrop(tc.backdrop)
		body, ok := env.Window.Body().(element.Element)
		if !ok {
			t.Fatal("body is not a GFX element")
		}

		body.SetStyle(style.S().Background(tc.root))
		label := element.Box("Ready").Style(tc.child.Color(black))
		body.AppendChild(element.Box(label).Style(tc.parent))
		env.Flush()

		got, known := env.Contrast(label)
		if got != tc.want || known != (tc.want != 0) {
			t.Errorf("%s: Contrast = (%g, %t), want %g", tc.name, got, known, tc.want)
		}
	}
}

func TestEnvironmentContrastSibling(t *testing.T) {
	const side = 80
	box := style.S().Width(style.Px(side)).Height(style.Px(side))
	clip := box.Width(style.Px(side / 4)).OverflowX(style.OverflowHidden)
	imageBox := element.Image(image.NewRGBA(image.Rect(0, 0, side, side)))
	imageBox.SetStyle(box.Display(style.DisplayBlock))
	fill := element.Box().Style(box.Background(style.Black))
	border := style.BorderAll(side/2, style.Black)
	shadow := style.BoxShadow{OffsetX: side / 2, Blur: 4, Color: style.Black}
	caster := box.Width(style.Px(side / 4)).BoxShadow(shadow)

	for _, tc := range []struct {
		name    string
		sibling dom.Element
		want    float64
	}{
		{name: "image", sibling: imageBox},
		{name: "offset shadow", sibling: element.Box().Style(caster)},
		{name: "clipped", sibling: element.Box(fill).Style(clip), want: 21},
		{name: "border", sibling: element.Box().Style(box.Border(border)), want: 1},
	} {
		env := gfxtest.New(t, gfxtest.Config{})
		label := element.Box("Ready").Style(box.MarginTop(-side).Color(style.Black))
		root := element.Box(tc.sibling, label).Style(box.Background(style.White))
		env.Window.Body().AppendChild(root)
		env.Flush()

		got, known := env.Contrast(label)
		if got != tc.want || known != (tc.want != 0) {
			t.Errorf("%s: Contrast = (%g, %t), want %g", tc.name, got, known, tc.want)
		}
	}
}

func TestEnvironmentMenuTrayAndVisibilityHelpers(t *testing.T) {
	var hits int
	m := menu.New(
		menu.Submenu("File",
			menu.Item{ID: "open", Label: "Open", OnClick: func() { hits++ }},
		),
	)
	env := gfxtest.New(t, gfxtest.Config{
		Headless: gfxtest.WindowConfig{
			Width:   320,
			Height:  240,
			AppMenu: m,
		},
	})

	if env.Tray() == nil {
		t.Fatal("expected auto-wired MemoryTray")
	}
	env.SetAppMenuHosted(true)
	env.User().Click(env.AppMenu().GetByID("open"))
	if hits != 1 {
		t.Fatalf("hits = %d, want 1", hits)
	}

	// Custom tray override.
	customTray := tray.NewMemoryTray()
	customTray.SetTitle("Custom")
	envCustom := gfxtest.New(t, gfxtest.Config{
		Headless: gfxtest.WindowConfig{
			Width:  200,
			Height: 100,
			Tray:   customTray,
		},
	})
	if envCustom.Tray() != customTray || envCustom.Tray().Title() != "Custom" {
		t.Fatal("expected WithTray to override auto-wired MemoryTray")
	}

	var ctxHits int
	env.ShowContextMenu(menu.New(
		menu.Item{ID: "open", Label: "Context Open", OnClick: func() { ctxHits++ }},
	), 25, 35)
	got := env.ContextMenu()
	items := got.GetAllByRole(dom.RoleMenuItem, "")
	if got.Origin != (geom.Point{X: 25, Y: 35}) || len(items) != 1 {
		t.Fatalf("origin=%v items=%d", got.Origin, len(items))
	}
	env.User().Click(got.GetByRole(dom.RoleMenuItem, "Context Open"))
	if ctxHits != 1 || hits != 1 {
		t.Fatalf("context=%d app=%d", ctxHits, hits)
	}
	if env.QueryContextMenu() != nil {
		t.Fatal("expected menu to close")
	}

	// Visibility helpers.
	if !env.Visible() {
		t.Fatal("expected Visible() = true by default")
	}
	env.SetVisible(false)
	if env.Visible() {
		t.Fatal("expected Visible() = false after SetVisible(false)")
	}
}
