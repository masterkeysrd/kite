---
title: Menus and system tray
description: Build portable menu trees with core/menu and run standalone OS system trays with core/tray and platform/tray across macOS, Windows, and Linux.
---

Kite separates menu and tray **contracts** from OS implementations so application logic stays port-neutral:

- `github.com/masterkeysrd/kite/core/menu` defines immutable menu trees, icons, standard OS roles, and portable keyboard shortcuts.
- `github.com/masterkeysrd/kite/core/tray` defines the `Tray` interface, `ClickEvent`, and an in-memory `MemoryTray` for headless tests.
- `github.com/masterkeysrd/kite/platform/tray` provides a standalone OS-native `core/tray.Tray` for background daemons and terminal apps.

UI ports (`gfx` and `term`) never import `platform/tray`. When building a GFX desktop app with windows or floating panels, use `gfx.New` instead so trays and windows share one OS event loop (see [Menus, tray, and multi-window apps](../gfx/menus-and-tray.md)).

For GFX, register an item with `app.CreateTray` before `app.Run`. Create a panel with
`app.CreatePanel(gfx.PanelConfig{Hidden: true})` and open it in `app.OnStart`.
`item.OnClick(item.TogglePanel(panel))` toggles the panel at the left click's screen anchor.
Click handlers run on the app loop. Use `panel.Post` for document work. Losing focus hides
an unpinned panel unless `KeepOpenOnBlur` is set.

## Declare a menu (`core/menu`)

Menus are plain Go values built with `menu.New`, `menu.Named`, `menu.Submenu`, `menu.Separator`, `menu.RoleItem`, and struct-literal `menu.Item` entries:

```go
m := menu.New(
	menu.Submenu("File",
		menu.Item{
			ID:       "new",
			Label:    "New Workspace",
			Icon:     menu.TemplateIcon(kiteImg),
			Shortcut: "primary+n",
			OnClick:  handleNew,
		},
		menu.Item{
			ID:       "save",
			Label:    "Save",
			Shortcut: "primary+s",
			Disabled: !dirty,
			OnClick:  handleSave,
		},
		menu.Separator(),
		menu.Submenu("Recent",
			menu.Item{ID: "r1", Label: "main.go", OnClick: openMain},
		),
		menu.Separator(),
		menu.Item{Role: menu.RoleQuit, OnClick: handleQuit},
	),
	menu.Submenu("Edit",
		menu.RoleItem(menu.RoleUndo),
		menu.RoleItem(menu.RoleRedo),
		menu.Separator(),
		menu.RoleItem(menu.RoleCut),
		menu.RoleItem(menu.RoleCopy),
		menu.RoleItem(menu.RolePaste),
	),
)
```

Normalization runs automatically in `menu.New`, `menu.Named`, `menu.Submenu`, and `Menu.Clone`:

- An `Item` with `Kind == KindAction` (the zero value) and non-empty `Submenu.Items` is automatically normalized to `KindSubmenu`.
- An `Item` with a `Role` (such as `RoleQuit`, `RoleAbout`, `RoleClose`, `RoleMinimize`, `RoleZoom`, `RoleCut`, `RoleCopy`, `RolePaste`, `RoleSelectAll`, `RoleUndo`, `RoleRedo`) fills in default `ID`, `Label`, and portable `Shortcut` values for any empty fields while preserving explicit overrides.

### Icons

`menu.Icon` (aliased as `tray.Icon`) wraps any `image.Image` with an optional `Template` flag:

- `menu.ImageIcon(img)` renders full-color icons (such as status dots or colored badges).
- `menu.TemplateIcon(img)` marks monochrome alpha masks so the host tints them for light or dark bars and menus (macOS `NSImage.isTemplate`, Linux `dbusmenu`/SNI XDG Desktop Portal dark-mode tinting).

### Portable shortcuts

Write shortcuts once with the `primary` modifier:

| Expression | macOS (`darwin`) | Windows & Linux |
| --- | --- | --- |
| `"primary+s"` | `⌘S` (`ModSuper`) | `Ctrl+S` (`ModCtrl`) |
| `"primary+shift+z"` | `⇧⌘Z` | `Ctrl+Shift+Z` |
| `"alt+f4"` | `⌥F4` | `Alt+F4` |
| `"super+k"` | `⌘K` | `Win+K` / `Super+K` |

Use `menu.ParseShortcut(s, targetOS)`, `menu.FormatShortcut(s, targetOS)`, `menu.MatchShortcut(s, key, targetOS)`, and `ShortcutSpec.Matches(key)` for custom parsing or zero-allocation key matching. `Menu.EqualStructure(other)` compares hierarchy and visual metadata while ignoring `OnClick` closures.

## Standalone system tray (`platform/tray`)

For CLI daemons, background utilities, or Terminal apps that need a system tray icon without opening a GFX window, call `platform/tray.New`. `platform/tray` re-exports `Config`, `Tray`, `Icon`, `Button`, `ClickEvent`, and `ButtonLeft`/`ButtonRight`/`ButtonMiddle` from `core/tray` so callers only need one tray import:

```go
tr, err := tray.New(tray.Config{
	Icon:    menu.TemplateIcon(iconImg),
	Title:   "Sync",
	Tooltip: "Background sync running",
	Menu: menu.New(
		menu.Item{ID: "sync", Label: "Sync Now", OnClick: triggerSync},
		menu.Separator(),
		menu.Item{Role: menu.RoleQuit, OnClick: shutdown},
	),
	OnClick: func(ev tray.ClickEvent) {
		if ev.Button == tray.ButtonLeft {
			triggerSync()
		}
	},
})
if err != nil {
	log.Fatal(err)
}
defer tr.Close()
```

| Method on `core/tray.Tray` | Effect |
| --- | --- |
| `SetIcon(icon)` | Replaces the tray icon (`Image` + `Template` flag) |
| `SetTitle(title)` | Shows inline status text next to the icon (macOS and Linux SNI shells; no-op on Windows) |
| `SetTooltip(tip)` | Sets the hover tooltip text |
| `SetMenu(m)` | Replaces the tray context menu |
| `OnClick(fn)` | Receives `ClickEvent` (`Button`, and `Anchor` / `HasAnchor` screen bounds when available) |
| `Close()` | Removes the tray item and releases OS resources |

## Platform support

| Platform | Implementation | Notes |
| --- | --- | --- |
| macOS | `NSStatusBar` / `NSStatusItem` + `NSMenu` | Pure Go (`CGO_ENABLED=0`, `purego`). Supports `Template` tinting, inline `SetTitle`, and live `Anchor` bounds. |
| Windows | `Shell_NotifyIconW` + `HMENU` (`TrackPopupMenuEx`) | Pure Go (`CGO_ENABLED=0`, `syscall`). Supports `Shell_NotifyIconGetRect` anchors and Windows 10/11 dark-mode menus. |
| Linux | Pure-Go D-Bus `org.kde.StatusNotifierItem` + `com.canonical.dbusmenu` | Pure Go (`CGO_ENABLED=0`, zero C deps). Tracks XDG Desktop Portal `color-scheme` changes for automatic `Template` icon tinting. |
| Browser / Other | — | `platform/tray.New` returns `tray.ErrUnsupportedPlatform`. |

## Testing with `MemoryTray`

Use `core/tray.NewMemoryTray()` in unit tests to inspect icon/title/tooltip/menu state and simulate user clicks or menu actions without touching the OS:

```go
mt := tray.NewMemoryTray()
mt.Click(tray.ClickEvent{Button: tray.ButtonLeft})
mt.TriggerMenu("sync")
```
