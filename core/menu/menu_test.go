package menu_test

import (
	"image"
	"runtime"
	"testing"

	"github.com/masterkeysrd/kite/core/key"
	"github.com/masterkeysrd/kite/core/menu"
)

func TestIconIsZero(t *testing.T) {
	t.Parallel()

	var zero menu.Icon
	if !zero.IsZero() {
		t.Fatal("zero Icon.IsZero() = false, want true")
	}
	if !(menu.Icon{Template: true}).IsZero() {
		t.Fatal("Icon{Template: true} without Image should report IsZero() = true")
	}

	img := image.NewRGBA(image.Rect(0, 0, 16, 16))
	nonZero := menu.Icon{Image: img, Template: true}
	if nonZero.IsZero() {
		t.Fatal("Icon with Image reported IsZero() = true, want false")
	}
}

func TestConstructorsAndOptions(t *testing.T) {
	t.Parallel()

	img := image.NewRGBA(image.Rect(0, 0, 8, 8))
	clicked := false

	m := menu.Named("File",
		menu.Item{
			ID:       "open",
			Label:    "Open...",
			Shortcut: "primary+o",
			Icon:     menu.ImageIcon(img),
			Checked:  true,
			OnClick:  func() { clicked = true },
		},
		menu.Separator(),
		menu.Submenu("Recent",
			menu.Item{ID: "recent.1", Label: "main.go", Disabled: true},
		),
		menu.Item{
			ID:      "templates",
			Label:   "Templates",
			Icon:    menu.TemplateIcon(img),
			Submenu: menu.Named("Templates", menu.Item{ID: "tpl.1", Label: "Blank"}),
		},
	)

	if m.Title != "File" {
		t.Errorf("Title = %q, want %q", m.Title, "File")
	}
	if m.IsEmpty() {
		t.Fatal("IsEmpty() = true, want false")
	}
	if !menu.New().IsEmpty() {
		t.Fatal("empty menu.New().IsEmpty() = false, want true")
	}

	open, ok := m.FindByID("open")
	if !ok {
		t.Fatal("FindByID(open) not found")
	}
	if open.Kind != menu.KindAction || open.Label != "Open..." || open.Shortcut != "primary+o" || !open.Checked || open.Icon.Image != img || open.Icon.Template {
		t.Errorf("unexpected open item: %+v", open)
	}

	tpl, ok := m.FindByID("templates")
	if !ok {
		t.Fatal("FindByID(templates) not found")
	}
	if tpl.Kind != menu.KindSubmenu || !tpl.Icon.Template || tpl.Icon.Image != img {
		t.Errorf("unexpected templates submenu: %+v", tpl)
	}

	if !m.Trigger("open") {
		t.Fatal("Trigger(open) = false, want true")
	}
	if !clicked {
		t.Fatal("open OnClick was not invoked")
	}
}

func TestRoleItemDefaultsAndOverrides(t *testing.T) {
	t.Parallel()

	tests := []struct {
		role     menu.Role
		wantID   string
		wantLbl  string
		wantShrt string
	}{
		{menu.RoleAbout, "about", "About", ""},
		{menu.RoleQuit, "quit", "Quit", "primary+q"},
		{menu.RoleClose, "close", "Close", "primary+w"},
		{menu.RoleMinimize, "minimize", "Minimize", "primary+m"},
		{menu.RoleZoom, "zoom", "Zoom", ""},
		{menu.RoleCut, "cut", "Cut", "primary+x"},
		{menu.RoleCopy, "copy", "Copy", "primary+c"},
		{menu.RolePaste, "paste", "Paste", "primary+v"},
		{menu.RoleSelectAll, "select_all", "Select All", "primary+a"},
		{menu.RoleUndo, "undo", "Undo", "primary+z"},
		{menu.RoleRedo, "redo", "Redo", "primary+shift+z"},
	}

	for _, tc := range tests {
		it := menu.RoleItem(tc.role)
		if it.Kind != menu.KindAction || it.Role != tc.role || it.ID != tc.wantID || it.Label != tc.wantLbl || it.Shortcut != tc.wantShrt {
			t.Errorf("RoleItem(%q) = %+v, want ID=%q Label=%q Shortcut=%q", tc.role, it, tc.wantID, tc.wantLbl, tc.wantShrt)
		}
	}

	custom := menu.New(menu.Item{
		ID:       "app.quit",
		Label:    "Exit",
		Shortcut: "ctrl+q",
		Role:     menu.RoleQuit,
	}).Items[0]
	if custom.ID != "app.quit" || custom.Label != "Exit" || custom.Shortcut != "ctrl+q" {
		t.Errorf("RoleItem override failed: %+v", custom)
	}

	autoFilled := menu.New(menu.Item{Role: menu.RoleQuit}).Items[0]
	if autoFilled.ID != "quit" || autoFilled.Label != "Quit" || autoFilled.Shortcut != "primary+q" {
		t.Errorf("auto-filled RoleQuit = %+v, want defaults", autoFilled)
	}
}

func TestEqualStructure(t *testing.T) {
	t.Parallel()

	img := image.NewRGBA(image.Rect(0, 0, 8, 8))
	a := menu.New(
		menu.Submenu("File",
			menu.Item{ID: "save", Label: "Save", Shortcut: "primary+s", Icon: menu.ImageIcon(img), OnClick: func() {}},
		),
	)
	b := menu.New(
		menu.Submenu("File",
			menu.Item{ID: "save", Label: "Save", Shortcut: "primary+s", Icon: menu.ImageIcon(img), OnClick: func() {}},
		),
	)
	if !a.EqualStructure(b) {
		t.Fatal("menus differing only by OnClick closures should be structurally equal")
	}

	c := b.Clone()
	c.Items[0].Submenu.Items[0].Checked = true
	if a.EqualStructure(c) {
		t.Fatal("menus differing by Checked state should not be structurally equal")
	}
}

func TestCloneIsolation(t *testing.T) {
	t.Parallel()

	orig := menu.Named("Root",
		menu.Item{ID: "a", Label: "A"},
		menu.Submenu("Sub", menu.Item{ID: "b", Label: "B"}),
	)
	cloned := orig.Clone()
	cloned.Title = "Mutated"
	cloned.Items[0].Label = "Changed"
	cloned.Items[1].Submenu.Items[0].Label = "ChangedB"

	if orig.Title != "Root" {
		t.Errorf("orig.Title mutated to %q", orig.Title)
	}
	if orig.Items[0].Label != "A" {
		t.Errorf("orig.Items[0].Label mutated to %q", orig.Items[0].Label)
	}
	if orig.Items[1].Submenu.Items[0].Label != "B" {
		t.Errorf("orig submenu item mutated to %q", orig.Items[1].Submenu.Items[0].Label)
	}
}

func TestFindTriggerAndShortcutLookup(t *testing.T) {
	t.Parallel()

	subTriggered := false
	disabledTriggered := false

	m := menu.New(
		menu.Item{ID: "disabled_act", Label: "Disabled", Disabled: true, Shortcut: "primary+d", OnClick: func() { disabledTriggered = true }},
		menu.Submenu("File",
			menu.Item{ID: "save", Label: "Save", Shortcut: "primary+s", OnClick: func() { subTriggered = true }},
		),
		menu.Item{
			ID:       "locked_sub",
			Label:    "Locked",
			Disabled: true,
			Submenu: menu.New(
				menu.Item{ID: "hidden", Label: "Hidden", Shortcut: "primary+h"},
			),
		},
		menu.Item{ID: "noop", Label: "NoOp"},
	)

	if _, ok := m.FindByID(""); ok {
		t.Error("FindByID(\"\") should return false")
	}
	if _, ok := m.FindByID("missing"); ok {
		t.Error("FindByID(missing) should return false")
	}
	if m.Trigger("disabled_act") || disabledTriggered {
		t.Error("Trigger should return false and not call OnClick for disabled action")
	}
	if m.Trigger("locked_sub") {
		t.Error("Trigger should return false for KindSubmenu")
	}
	if m.Trigger("hidden") {
		t.Error("Trigger should return false for item inside disabled submenu")
	}
	if !m.Trigger("noop") {
		t.Error("Trigger(noop) with nil OnClick should return true")
	}
	if !m.Trigger("save") || !subTriggered {
		t.Error("Trigger(save) inside submenu failed")
	}

	if _, ok := m.FindByShortcut(key.Key{Code: 'd', Mod: key.ModSuper}, "darwin"); ok {
		t.Error("FindByShortcut matched disabled action")
	}
	if _, ok := m.FindByShortcut(key.Key{Code: 'h', Mod: key.ModSuper}, "darwin"); ok {
		t.Error("FindByShortcut matched action inside disabled submenu")
	}
	it, ok := m.FindByShortcut(key.Key{Code: 's', Mod: key.ModSuper}, "darwin")
	if !ok || it.ID != "save" {
		t.Errorf("FindByShortcut(Cmd+S, darwin) = (%+v, %v), want id=save", it, ok)
	}
	it, ok = m.FindByShortcut(key.Key{Code: 's', Mod: key.ModCtrl}, "linux")
	if !ok || it.ID != "save" {
		t.Errorf("FindByShortcut(Ctrl+S, linux) = (%+v, %v), want id=save", it, ok)
	}
}

func TestParseFormatAndMatchShortcut(t *testing.T) {
	t.Parallel()

	spec, ok := menu.ParseShortcut("primary+s", "darwin")
	if !ok || spec.Mod != key.ModSuper || spec.Key.Code != 's' || spec.KeyEquivalent != "s" {
		t.Fatalf("ParseShortcut(primary+s, darwin) = (%+v, %v)", spec, ok)
	}

	specWin, ok := menu.ParseShortcut("primary+s", "windows")
	if !ok || specWin.Mod != key.ModCtrl || specWin.Key.Code != 's' {
		t.Fatalf("ParseShortcut(primary+s, windows) = (%+v, %v)", specWin, ok)
	}

	specDefault, ok := menu.ParseShortcut("primary+s", "")
	wantDefaultMod := key.ModCtrl
	if runtime.GOOS == "darwin" {
		wantDefaultMod = key.ModSuper
	}
	if !ok || specDefault.Mod != wantDefaultMod {
		t.Fatalf("ParseShortcut(primary+s, \"\") = (%+v, %v), want mod %v", specDefault, ok, wantDefaultMod)
	}

	modCases := []struct {
		expr     string
		targetOS string
		wantMod  key.Mod
		wantCode rune
	}{
		{"cmd+k", "linux", key.ModSuper, 'k'},
		{"meta+k", "linux", key.ModSuper, 'k'},
		{"super+k", "linux", key.ModSuper, 'k'},
		{"ctrl+control+a", "darwin", key.ModCtrl, 'a'},
		{"alt+opt+option+x", "darwin", key.ModAlt, 'x'},
		{"shift+enter", "linux", key.ModShift, key.KeyEnter},
		{"esc", "linux", 0, key.KeyEscape},
		{"escape", "linux", 0, key.KeyEscape},
		{"tab", "linux", 0, key.KeyTab},
		{"space", "linux", 0, key.KeySpace},
		{"backspace", "linux", 0, key.KeyBackspace},
		{"delete", "linux", 0, key.KeyDelete},
		{"up", "linux", 0, key.KeyUp},
		{"down", "linux", 0, key.KeyDown},
		{"left", "linux", 0, key.KeyLeft},
		{"right", "linux", 0, key.KeyRight},
		{"home", "linux", 0, key.KeyHome},
		{"end", "linux", 0, key.KeyEnd},
		{"pageup", "linux", 0, key.KeyPgUp},
		{"pagedown", "linux", 0, key.KeyPgDown},
		{"f1", "linux", 0, key.KeyF1},
		{"f12", "linux", 0, key.KeyF12},
		{"primary+,", "darwin", key.ModSuper, ','},
		{"primary+.", "darwin", key.ModSuper, '.'},
		{"primary+/", "darwin", key.ModSuper, '/'},
		{"primary+-", "darwin", key.ModSuper, '-'},
		{"primary+=", "darwin", key.ModSuper, '='},
		{"primary++", "darwin", key.ModSuper, '+'},
	}

	for _, tc := range modCases {
		got, ok := menu.ParseShortcut(tc.expr, tc.targetOS)
		if !ok {
			t.Errorf("ParseShortcut(%q, %q) failed", tc.expr, tc.targetOS)
			continue
		}
		if got.Mod != tc.wantMod || got.Key.Code != tc.wantCode {
			t.Errorf("ParseShortcut(%q, %q) = Mod:%v Code:%v, want Mod:%v Code:%v",
				tc.expr, tc.targetOS, got.Mod, got.Key.Code, tc.wantMod, tc.wantCode)
		}
	}

	invalid := []string{"", "ctrl", "primary+shift", "ctrl+", "+s", "ctrl+unknownkey", "a+b"}
	for _, expr := range invalid {
		if _, ok := menu.ParseShortcut(expr, "linux"); ok {
			t.Errorf("ParseShortcut(%q) unexpectedly succeeded", expr)
		}
	}

	formatCases := []struct {
		expr     string
		targetOS string
		want     string
	}{
		{"primary+s", "darwin", "⌘S"},
		{"primary+shift+z", "darwin", "⇧⌘Z"},
		{"ctrl+alt+shift+cmd+k", "darwin", "⌃⌥⇧⌘K"},
		{"primary+s", "linux", "Ctrl+S"},
		{"primary+shift+z", "windows", "Ctrl+Shift+Z"},
		{"alt+f4", "windows", "Alt+F4"},
		{"", "darwin", ""},
		{"invalid+nope", "linux", ""},
	}
	for _, tc := range formatCases {
		if got := menu.FormatShortcut(tc.expr, tc.targetOS); got != tc.want {
			t.Errorf("FormatShortcut(%q, %q) = %q, want %q", tc.expr, tc.targetOS, got, tc.want)
		}
	}

	if !menu.MatchShortcut("primary+s", key.Key{Code: 's', Mod: key.ModSuper}, "darwin") {
		t.Error("expected Cmd+S to match primary+s on darwin")
	}
	if !menu.MatchShortcut("primary+s", key.Key{Code: 'S', Mod: key.ModCtrl | key.ModCapsLock}, "linux") {
		t.Error("expected Ctrl+S (with CapsLock) to match primary+s on linux")
	}
	if !menu.MatchShortcut("primary+c", key.Key{Code: 'с', BaseCode: 'c', Mod: key.ModCtrl}, "linux") {
		t.Error("expected BaseCode fallback to match primary+c on linux")
	}
	if menu.MatchShortcut("primary+s", key.Key{Code: 's', Mod: key.ModCtrl}, "darwin") {
		t.Error("Ctrl+S should not match primary+s on darwin")
	}
}

func BenchmarkParseShortcut(b *testing.B) {
	b.ReportAllocs()
	var sink menu.ShortcutSpec
	for b.Loop() {
		sink, _ = menu.ParseShortcut("primary+shift+s", "darwin")
	}
	_ = sink
}

func BenchmarkMatchShortcut(b *testing.B) {
	k := key.Key{Code: 's', Mod: key.ModCtrl | key.ModShift}
	b.ReportAllocs()
	var sink bool
	for b.Loop() {
		sink = menu.MatchShortcut("primary+shift+s", k, "linux")
	}
	_ = sink
}

func BenchmarkMenuBarClone(b *testing.B) {
	bar := menu.New(
		menu.Submenu("File",
			menu.Item{ID: "new", Label: "New", Shortcut: "primary+n"},
			menu.Item{ID: "open", Label: "Open...", Shortcut: "primary+o"},
			menu.Item{ID: "save", Label: "Save", Shortcut: "primary+s"},
			menu.Separator(),
			menu.Submenu("Recent",
				menu.Item{ID: "r1", Label: "main.go"},
				menu.Item{ID: "r2", Label: "app.go"},
				menu.Item{ID: "r3", Label: "window.go"},
			),
			menu.Separator(),
			menu.RoleItem(menu.RoleQuit),
		),
		menu.Submenu("Edit",
			menu.RoleItem(menu.RoleUndo),
			menu.RoleItem(menu.RoleRedo),
			menu.Separator(),
			menu.RoleItem(menu.RoleCut),
			menu.RoleItem(menu.RoleCopy),
			menu.RoleItem(menu.RolePaste),
			menu.RoleItem(menu.RoleSelectAll),
		),
		menu.Submenu("View",
			menu.Item{ID: "zoom.in", Label: "Zoom In", Shortcut: "primary+plus"},
			menu.Item{ID: "zoom.out", Label: "Zoom Out", Shortcut: "primary+minus"},
			menu.Item{ID: "sidebar", Label: "Show Sidebar", Checked: true},
		),
	)

	b.ReportAllocs()
	var sink menu.Menu
	for b.Loop() {
		sink = bar.Clone()
	}
	_ = sink
}
