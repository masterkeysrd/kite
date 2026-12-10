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
	Title:       "Dashboard",
	Width:       960,
	Height:      640,
	ContextMenu: gfx.ContextMenuConfig{Presentation: gfx.PresentAuto},
	CloseAction: gfx.CloseHide,
	AppMenu:     buildMainMenu(),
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
| `gfx.WindowConfig` | `app.AddWindow(cfg)` / `gfx.Run` | Resizable (`FixedSize: false`) 800 × 600 window titled `"Kite"`, visible (`Hidden: false`), `ContextMenu` presentation `PresentAuto` |
| `gfx.PanelConfig` | `app.AddPanel(cfg)` | 320 × 400 frameless always-on-top panel, starts hidden (`StartVisible: false`), hides on blur (`StayOpenOnBlur: false`) |
| `gfx.TrayConfig` | `app.AddTray(cfg)` | Native OS tray item opened during `app.Run`; in a browser an in-memory tray (no OS tray) |

`Add*` methods take exactly one config value. There are no functional options.

### Handles

- **`*gfx.WindowHandle`**: `Show()`, `Hide()`, `Close()`, `SetTitle(string)`, `Maximize()`, `Restore()`, `Minimize()`, `SetTitleBarStyle(TitleBarStyle)`, `SetAppMenu(menu.Menu)`, `SetAppMenuPreference(AppMenuPreference)`, `SetContextMenuPresentation(Presentation)`, `ShowContextMenu(menu.Menu, Point, ContextMenuOptions)`, `OnCloseRequested(func() CloseAction)`, plus the surface methods shared with `PanelHandle` (below).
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

## Application menus (`AppMenu`) vs. Context menus (`ContextMenu`)

Kite strictly decouples the window's **application menu** (`AppMenu`) from ephemeral **context menus** (`WindowConfig.ContextMenu`):

- **Application menu (`AppMenu`):** Hosted by an external OS shell wherever the platform provides one — **macOS** (`NSMenu` global bar) and **KDE** (Global Menu over `com.canonical.AppMenu.Registrar`). On **Windows 11**, **GNOME Wayland**, **non-KDE X11**, and **Web**, there is no external global menu bar, so Kite renders an in-window `gfx.MenuBar` styled to match the host OS (neutral Fluent menus & Acrylic popups on Windows 11, where Win32 `HMENU` is scoped strictly to `platform/tray`). The context menu presentation never affects `AppMenu` hosting.
- **Context menus (`WindowConfig.ContextMenu`):** `ContextMenuConfig{Presentation}` says who handles ephemeral right-click / popup context menus. It is data only; what a Kite-handled menu looks like is decided by a renderer (below), never by configuration.

| Presentation | Behavior |
| --- | --- |
| `gfx.PresentAuto` *(default)* | Decided by the platform conventions and the backend capabilities: OS-native menus where the platform uses them and the backend supports them (**macOS `NSMenu`**), Kite's OS-styled floating GPU popups with `BackdropPanel` everywhere else (**Windows 11 Acrylic**, **Linux Wayland/X11**, **Web**). Providing a renderer on a trigger resolves `Auto` to `Managed`. |
| `gfx.PresentNative` | The OS draws and handles the menu. Where the backend has no native context menu (see `platform.CapContextMenu`), the menu falls back to `Managed` with the built-in look and a warning in `App.ResolvedConfig().Warnings`; with a renderer the fallback uses your renderer and records no warning. |
| `gfx.PresentManaged` | Kite handles the menu, drawn by the renderer you pass or by the built-in look, even on platforms with native menus. |

Read the presentation in effect with `win.State().ContextMenu`, inspect `AppMenu` hosting with `win.State().AppMenuHosted`, or switch live with `win.SetAppMenuPreference(pref)` and `win.SetContextMenuPresentation(p)`.

### Opening context menus and custom looks

Attach a context menu to an element instead of opening it by hand. Kite handles right-click, the Menu key and Shift+F10, opens the menu at the pointer or below the element, and owns the popup stack (one popup per submenu level, hover delay, arrow keys, type-ahead, Esc, outside-click and focus-loss dismissal):

```go
// Imperative: returns a detach function.
detach := chrome.AttachContextMenu(el, m, chrome.ContextMenuOptions{})

// Kitex.
gfx.ContextMenu.Props(gfx.ContextMenuProps{Menu: m}, child)
open := gfx.UseContextMenu(m, gfx.ContextMenuOptions{}) // custom triggers: open(gfx.Point{X: x, Y: y})
```

`win.ShowContextMenu(m, gfx.Point{X: x, Y: y}, gfx.ContextMenuOptions{})` is the low-level form with the same options.

A renderer draws one menu level (`CreateFace` / `UpdateFace`) and its rows (`CreateItem` / `UpdateItem`); Kite calls it again for every submenu. Embed `chrome.DefaultMenuRenderer` and override only what should differ. Embedding is not virtual, so the default methods build rows through `MenuFaceProps.Controller`, which dispatches to your renderer: overriding only `CreateItem` changes the rows the default face draws.

```go
type BrandMenu struct{ chrome.DefaultMenuRenderer }

func (*BrandMenu) CreateItem(p chrome.MenuItemProps) dom.Element {
	row := element.NewView(p.Env.Document)
	row.AppendChild(element.NewText(p.Env.Document, p.Item.Label))
	return row // Kite binds hover, click and the menuitem role.
}

chrome.AttachContextMenu(el, m, chrome.ContextMenuOptions{Renderer: &BrandMenu{}})
```

Kitex apps write a `gfx.KitexMenuRenderer` (`Face`, `Item`), embed `gfx.DefaultKitexMenuRenderer`, and wrap it with `gfx.KitexMenu`. Every face and row is its own Kitex root, so hooks inside renderers are safe.

```go
type KitexBrand struct{ gfx.DefaultKitexMenuRenderer }

func (*KitexBrand) Item(p chrome.MenuItemProps) kitex.Node { /* a row */ }

gfx.ContextMenu.Props(gfx.ContextMenuProps{Menu: m, Renderer: gfx.KitexMenu(&KitexBrand{})}, child)
```

`chrome.NewMenuTrigger(el, m, chrome.MenuTriggerOptions{Placement: chrome.PlaceBelowEnd})` opens a menu from an element's edge with a named placement (`PlaceBelow`, `PlaceBelowStart`, `PlaceBelowEnd`, `PlaceRight`); in-window overlays flip and clamp to the viewport, while OS popup windows are placed from the anchor and left to the window manager to keep on screen.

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
