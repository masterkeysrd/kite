---
title: Menus, tray, and multi-window apps
description: Coordinate multiple windows, native or GPU-rendered menus, system tray items, and floating tray panels in GFX apps.
platforms: [GFX]
---

GFX builds on the port-neutral [`core/menu` and `core/tray`](../platforms/tray.md) contracts to coordinate top-level windows, menu bars, context menus, system tray items, and floating tray panels on a single OS event loop.

## Multi-surface apps (`gfx.NewApp`)

Use `gfx.NewApp` when an application needs more than one surface — such as a main window paired with a system tray icon and a floating popover panel, or multiple top-level windows sharing one font registry:

```go
app := gfx.NewApp(gfx.AppConfig{
	Accessory: false,
})

mainWin := app.AddWindow(gfx.WindowConfig{
	Title:     "Dashboard",
	Width:     960,
	Height:    640,
	MenuStyle: gfx.MenuStyleAuto,
	MenuBar:   buildMainMenu(),
})
mainWin.SetCloseHides(true)

panel := app.AddPanel(gfx.PanelConfig{
	Width:      360,
	Height:     260,
	AutoHeight: gfx.HeightRange{Min: 180, Max: 420},
})

tr := app.AddTray(gfx.TrayConfig{
	Icon:    menu.TemplateIcon(trayImg),
	Title:   "Kite",
	Tooltip: "Dashboard status",
	Menu:    buildTrayMenu(),
})
tr.BindPanel(panel)

gfx.CreateRoot(mainWin.Engine()).Render(MainView())
gfx.CreateRoot(panel.Engine()).Render(PanelView())

if err := app.Run(ctx); err != nil {
	log.Fatal(err)
}
```

Every surface registered on an `App` automatically shares a single mutex-guarded `*gfx.FontRegistry` (pass `AppConfig{Fonts: customRegistry}` to override).

### Feature config structs

Each surface uses a dedicated, zero-value-safe config struct:

| Struct | Entry point | Zero-value defaults |
| --- | --- | --- |
| `gfx.AppConfig` | `gfx.NewApp(cfg...)` | Standard Dock/taskbar app (`Accessory: false`), shared system `FontRegistry` |
| `gfx.WindowConfig` | `app.AddWindow(cfg...)` | Resizable (`FixedSize: false`) 800 × 600 window titled `"Kite"`, visible (`Hidden: false`), `MenuStyleAuto` |
| `gfx.PanelConfig` | `app.AddPanel(cfg...)` | 320 × 400 frameless always-on-top panel, starts hidden (`StartVisible: false`), hides on blur (`StayOpenOnBlur: false`) |
| `gfx.TrayConfig` | `app.AddTray(cfg...)` | Native OS tray item opened during `app.Run` (set `Backend` to inject a `tray.MemoryTray` in tests) |
| `gfx.TrayPanelConfig` | `gfx.TrayPanel(cfg...)` | Composes `Panel` (`PanelConfig`) + `Tray` (`TrayConfig`) in accessory mode |

### Handles

- **`*gfx.WindowHandle`**: `Engine()`, `Show()`, `Hide()`, `Close()`, `SetCloseHides(bool)`, `SetMenuBar(menu.Menu)`, `MenuStyle()`, `EffectiveMenuStyle()`, `SetMenuStyle(MenuStyle)`, `ShowContextMenu(menu.Menu, x, y)`.
- **`*gfx.PanelHandle`**: `Engine()`, `Visible()`, `Show()`, `Hide()`, `Toggle()`, `ShowAnchored(anchor, hasAnchor)`, `SetPinned(bool)`. When `AutoHeight` is configured (`HeightRange{Min, Max}`), the panel measures its mounted content height before present and resizes smoothly within `[Min, Max]`.
- **`*gfx.TrayHandle`**: `Tray()`, `SetIcon(icon)`, `SetTitle(title)`, `SetTooltip(tip)`, `SetMenu(m)`, `OnClick(fn)`, `BindPanel(panel)`. Binding a panel wires left-click to toggle the panel anchored to the tray icon's live screen rect, and hides unpinned panels automatically on right-click before opening the tray menu.

## Single-call tray-panel apps (`gfx.TrayPanel`)

For menu-bar / system-tray utilities with no main window, `gfx.TrayPanel` returns a standard `gfx.Host` backed by `gfx.NewApp` in accessory mode:

```go
eng := gfx.New(gfx.TrayPanel(gfx.TrayPanelConfig{
	Panel: gfx.PanelConfig{
		Width:      340,
		Height:     240,
		AutoHeight: gfx.HeightRange{Min: 160, Max: 420},
	},
	Tray: gfx.TrayConfig{
		Icon:    menu.TemplateIcon(trayImg),
		Title:   "Status",
		Tooltip: "Quick Status",
		Menu:    buildTrayMenu(),
	},
}))
gfx.CreateRoot(eng).Render(StatusPanel())
err := eng.Run(ctx)
```

While the panel is hidden, its engine skips GPU presentation and pauses `RequestAnimationFrame` while continuing to drain scheduled callbacks (`PostMacro` / tray menu clicks). Components can react to open/hide transitions with [`gfx.UseVisible()`](hooks.md#visibility-and-declarative-menu--tray-hooks).

## Menu styles (`MenuStyleAuto`, `MenuStyleNative`, `MenuStyleCustom`)

`MenuStyle` controls whether menus are delegated to the OS or rendered by Kite's GPU overlay and floating popup stack:

| Style | Behavior |
| --- | --- |
| `gfx.MenuStyleAuto` *(default)* | Selects the platform-idiomatic default: **OS-native** on macOS (`NSMenu`) and on KDE when a Global Menu registrar (`com.canonical.AppMenu.Registrar`) is active; **Kite custom GPU menus** on Windows, GNOME Wayland, non-KDE X11, and Web. |
| `gfx.MenuStyleNative` | Explicitly prefers OS-native menus wherever the platform provides them (including Win32 `HMENU`/`TrackPopupMenuEx` on Windows and KDE `AppMenu` on Linux), falling back to Kite custom menus only when no native API exists. |
| `gfx.MenuStyleCustom` | Always renders menu bars (`gfx.MenuBar`) and floating popup context menus with Kite's GPU components on every OS. |

Inspect the resolved style at runtime with `win.EffectiveMenuStyle()` or switch live with `win.SetMenuStyle(style)`.

### In-window menu bar and floating popups

Call `gfx.UseMenuStyle()` inside your root component to render `gfx.MenuBar` automatically whenever the window resolves to `MenuStyleCustom` (avoiding duplicate bars on macOS or KDE with Global Menu active):

```go
var topBar kitex.Node = kitex.Empty()
if gfx.UseMenuStyle() == gfx.MenuStyleCustom {
	topBar = gfx.MenuBar.Props(gfx.MenuBarProps{
		ID:   "window-menubar",
		Menu: appMenu,
	})
}
```

How popups are presented under custom menus (or on platforms without native context menus):

- **Wayland:** Native `xdg_popup` + `xdg_positioner` child popups (with `xdg_shell` v3 in-place `reposition` when hovering across menu bar items).
- **macOS, Windows, X11:** Reusable frameless floating popup windows positioned at screen coordinates with automatic edge flipping and cascading submenus.
- **Browser / Headless / Custom hosts:** In-DOM overlay popups. `Window`, `TrayPanel`, and `App` attach this fallback automatically; for `gfx.Headless` or `gfx.Custom` hosts, call `gfx.AttachContextMenuFallback(eng)` once after creating the engine.

## Showcase example

Run the full multi-surface showcase from the repository root:

```sh
go run ./examples/gfx/capabilities                 # main window + tray + floating auto-height panel
go run ./examples/gfx/capabilities -custom-menus   # force Kite GPU menus on every OS
go run ./examples/gfx/capabilities -tray-only      # accessory tray-panel-only mode
```
