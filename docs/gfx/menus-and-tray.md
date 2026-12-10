---
title: Menus, tray, and multi-window apps
description: Coordinate multiple windows, native or GPU-rendered menus, system tray items, and floating tray panels in GFX apps.
platforms: [GFX]
---

GFX builds on the port-neutral [`core/menu` and `core/tray`](../platforms/tray.md) contracts to coordinate top-level windows, menu bars, context menus, system tray items, and floating tray panels on a single OS event loop.

## Multi-surface apps (`gfx.NewApp`)

Use `gfx.NewApp` when an application needs more than one surface — such as a main window paired with a system tray icon and a floating popover panel, or multiple top-level windows sharing one font registry:

```go
app, err := gfx.NewApp(gfx.AppConfig{})
if err != nil {
	log.Fatal(err)
}

mainWin := app.AddWindow(gfx.WindowConfig{
	Title:                 "Dashboard",
	Width:                 960,
	Height:                640,
	ContextMenuPreference: gfx.ContextMenuAuto,
	CloseAction:           gfx.CloseHide,
	AppMenu:               buildMainMenu(),
})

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
| `gfx.AppConfig` | `gfx.NewApp(cfg)` | Standard Dock/taskbar app (`Accessory: false`), shared system `FontRegistry`, OS clipboard, automatic renderer. Invalid settings are returned by `NewApp` |
| `gfx.WindowConfig` | `app.AddWindow(cfg)` / `gfx.Run` | Resizable (`FixedSize: false`) 800 × 600 window titled `"Kite"`, visible (`Hidden: false`), `ContextMenuAuto` |
| `gfx.PanelConfig` | `app.AddPanel(cfg)` | 320 × 400 frameless always-on-top panel, starts hidden (`StartVisible: false`), hides on blur (`StayOpenOnBlur: false`) |
| `gfx.TrayConfig` | `app.AddTray(cfg)` | Native OS tray item opened during `app.Run`; in a browser an in-memory tray (no OS tray) |

`Add*` methods take exactly one config value. There are no functional options.

### Handles

- **`*gfx.WindowHandle`**: `Show()`, `Hide()`, `Close()`, `SetTitle(string)`, `Maximize()`, `Restore()`, `Minimize()`, `SetTitleBarStyle(TitleBarStyle)`, `SetAppMenu(menu.Menu)`, `SetAppMenuPreference(AppMenuPreference)`, `SetContextMenuPreference(ContextMenuPreference)`, `ShowContextMenu(menu.Menu, x, y)`, `OnCloseRequested(func() CloseAction)`, plus the surface methods shared with `PanelHandle` (below).
- **`*gfx.PanelHandle`**: `Show()`, `Hide()`, `Toggle()`, `ShowAnchored(anchor, hasAnchor)`, `SetPinned(bool)`, plus the shared surface methods. When `AutoHeight` is configured (`HeightRange{Min, Max}`), the panel measures its mounted content height before present and resizes smoothly within `[Min, Max]`.
- **Shared by windows and panels**: `Engine()`, `Document()`, `Mount(el)`, `Theme()`, `State() gfx.WindowState` (actual values after fallbacks), `Config() gfx.SurfaceConfig` (requested values), `OnStateChange(func(gfx.WindowState, gfx.Changed)) (cancel func())`, `SetBackdrop`, `SetColorSchemePreference`, `SetOpacity`. Setters return nothing and may be called from any goroutine; see [Window handles and state](services.md#window-handles-and-state).
- **`*gfx.TrayHandle`**: `Tray()`, `SetIcon(icon)`, `SetTitle(title)`, `SetTooltip(tip)`, `SetMenu(m)`, `OnClick(fn)`, `BindPanel(panel)`. Binding a panel wires left-click to toggle the panel anchored to the tray icon's live screen rect, and hides unpinned panels automatically on right-click before opening the tray menu.

## Single-call tray-panel apps (`gfx.RunTray`)

For menu-bar / system-tray utilities with no main window, `gfx.RunTray` is a thin wrapper over `gfx.NewApp` in accessory mode. It adds one panel and one tray item, binds them so a left click toggles the panel, calls `mount` with the panel's handle, and runs:

```go
err := gfx.RunTray(ctx,
	gfx.TrayConfig{
		Icon:    menu.TemplateIcon(trayImg),
		Title:   "Status",
		Tooltip: "Quick Status",
		Menu:    buildTrayMenu(),
	},
	gfx.PanelConfig{
		Width:      340,
		Height:     240,
		AutoHeight: gfx.HeightRange{Min: 160, Max: 420},
	},
	func(p *gfx.PanelHandle) {
		gfx.CreateRoot(p.Engine()).Render(StatusPanel())
	},
)
```

While the panel is hidden, its engine skips GPU presentation and pauses `RequestAnimationFrame` while continuing to drain scheduled callbacks (`PostMacro` / tray menu clicks). Components can react to open/hide transitions with [`gfx.UseWindowState`](hooks.md#visibility-and-declarative-menu--tray-hooks) (`s.Visible`), and imperative code with `panel.OnStateChange`.

## Application menus (`AppMenu`) vs. Context menus (`ContextMenuPreference`)

Kite strictly decouples the window's **application menu** (`AppMenu`) from ephemeral **context menus** (`ContextMenuPreference`):

- **Application menu (`AppMenu`):** Hosted by an external OS shell wherever the platform provides one — **macOS** (`NSMenu` global bar) and **KDE** (Global Menu over `com.canonical.AppMenu.Registrar`). On **Windows 11**, **GNOME Wayland**, **non-KDE X11**, and **Web**, there is no external global menu bar, so Kite renders an in-window `gfx.MenuBar` styled to match the host OS (neutral Fluent menus & Acrylic popups on Windows 11, where Win32 `HMENU` is scoped strictly to `platform/tray`). `ContextMenuPreference` never affects `AppMenu` hosting.
- **Context menus (`ContextMenuPreference`):** Controls how ephemeral right-click / popup context menus are presented:

| Preference | Behavior |
| --- | --- |
| `gfx.ContextMenuAuto` *(default)* | Uses OS-native context menus where the platform offers modern native support (**macOS `NSMenu`**) and Kite's OS-styled floating GPU popups with `BackdropPanel` everywhere else (**Windows 11 Acrylic**, **Linux Wayland/X11**, and **Web**). |
| `gfx.ContextMenuNative` | Prefers OS-native context menus wherever available (macOS `NSMenu`), falling back cleanly to Kite's floating GPU popups when the platform has no modern native context menu API. |
| `gfx.ContextMenuCustom` | Prefers Kite's GPU floating popups even on platforms with native context menus (e.g. macOS). Never disables OS `AppMenu` hosting. |

Inspect `AppMenu` hosting at runtime with `win.State().AppMenuHosted`, or switch the application menu and context menu presentation live with `win.SetAppMenuPreference(pref)` and `win.SetContextMenuPreference(pref)`.

### In-window menu bar and floating popups

Read `AppMenuHosted` from the window state inside your root component to render `gfx.MenuBar` automatically whenever no external OS shell hosts `AppMenu` (avoiding duplicate bars on macOS or KDE with Global Menu active):

```go
hosted := gfx.UseWindowState(func(s gfx.WindowState) bool {
	return s.AppMenuHosted
})
var topBar kitex.Node = kitex.Empty()
if !hosted {
	topBar = gfx.MenuBar.Props(gfx.MenuBarProps{
		ID:   "window-menubar",
		Menu: appMenu,
	})
}
```

How floating popups are presented for in-window `gfx.MenuBar` dropdowns and Kite-rendered context menus:

- **Wayland:** Native `xdg_popup` + `xdg_positioner` child popups with `BackdropPanel` (rounded KDE blur when available, `xdg_shell` v3 in-place `reposition` when hovering across menu bar items).
- **macOS, Windows, X11:** Reusable frameless `NonActivating` floating popup windows with `BackdropPanel` (macOS Liquid Glass / Popover vibrancy, Windows 11 Desktop Acrylic, neutral near-native colors and corner radii) positioned at screen coordinates with automatic edge flipping and cascading submenus.
- **Browser / offscreen engines:** In-DOM overlay popups. `gfx.App`, `gfx.Run` and `gfx.RunTray` attach this fallback automatically; for an engine from `offscreen.New`, call `gfx.AttachContextMenuFallback(eng)` once after creating it.

## Showcase example

Run the full multi-surface showcase from the repository root:

```sh
go run ./examples/gfx/capabilities                     # main window + tray + floating auto-height panel
go run ./examples/gfx/capabilities -custom-menus       # force Kite GPU menus on every OS
go run ./examples/gfx/capabilities -tray-only          # accessory tray-panel-only mode
go run ./examples/gfx/capabilities -custom-titlebar  # main window with OS-extended custom titlebar chrome
go run ./examples/gfx/capabilities -transparent      # per-pixel transparent main window surface
```

The Appearance tab also demonstrates the ready-made custom-titlebar components (`gfx.TitleBar` with a hamburger `gfx.MenuButton`), live window-control status via `gfx.UseWindowState`, window-opacity chips driven by `SetOpacity` and read back from `WindowState.Opacity`, and declarative `style.Q().ReducedTransparency()` adaptation (see [Custom titlebars, transparency & opacity](services.md)).
