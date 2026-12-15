---
title: Menus, tray, and multi-window apps
description: Coordinate multiple windows, native or GPU-rendered menus, system tray items, and floating tray panels in GFX apps.
platforms: [GFX]
---

GFX builds on the port-neutral [`core/menu` and `core/tray`](../platforms/tray.md) contracts to coordinate top-level windows, menu bars, context menus, system tray items, and floating tray panels on a single OS event loop.

## Multi-surface apps (`gfx.New`)

Use `gfx.New` when an application needs more than one surface — such as a main window paired with a system tray icon and a floating popover panel, or multiple top-level windows sharing one font registry:

```go
b, err := skyglow.New(skyglow.Config{})
if err != nil {
	log.Fatal(err)
}
app, err := gfx.New(b, gfx.AppConfig{})
if err != nil {
	log.Fatal(err)
}

mainWin := app.CreateWindow(gfx.WindowConfig{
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

gfx.CreateRoot(mainWin.Body()).Render(MainView())
gfx.CreateRoot(panel.Body()).Render(PanelView())

app.OnStart(func(ctx context.Context) error {
    _, err := mainWin.Open().Await(ctx)
    return err
})

if err := app.Run(ctx); err != nil {
	log.Fatal(err)
}
```

Every surface registered on an `App` automatically shares a single mutex-guarded `*gfx.FontRegistry` (pass `AppConfig{Fonts: customRegistry}` to override).

### Feature config structs

Each surface uses a dedicated, zero-value-safe config struct:

| Struct | Entry point | Zero-value defaults |
| --- | --- | --- |
| `gfx.AppConfig` | `gfx.New(b, cfg)` | Standard Dock/taskbar app (`Accessory: false`), shared system `FontRegistry`, OS clipboard, automatic renderer. Invalid settings are returned by `New` |
| `gfx.WindowConfig` | `app.CreateWindow(cfg)` | Resizable (`FixedSize: false`) 800 × 600 window titled `"Kite"`, visible (`Hidden: false`), `ContextMenu` presentation `PresentAuto` |
| `gfx.PanelConfig` | `app.AddPanel(cfg)` | 320 × 400 frameless always-on-top panel, starts hidden (`StartVisible: false`), hides on blur (`StayOpenOnBlur: false`) |
| `gfx.TrayConfig` | `app.AddTray(cfg)` | Native OS tray item opened during `app.Run`; in a browser an in-memory tray (no OS tray) |

`Add*` methods take exactly one config value. There are no functional options.

### Handles

- **`*gfx.WindowHandle`**: `Show()`, `Hide()`, `Close()`, `SetTitle(string)`, `Maximize()`, `Restore()`, `Minimize()`, `SetTitleBar(TitleBarConfig)`, `StartDrag()`, `StartResize(ResizeEdge)`, `RequestClose()`, `ShowWindowMenu(x, y)`, `SetAppMenu(menu.Menu)`, `SetAppMenuPresentation(Presentation)`, `SetContextMenuPresentation(Presentation)`, `ShowContextMenu(menu.Menu, Point, ContextMenuOptions)`, `Open() *promise.Promise[promise.None]`, `Destroy()`, `OnReadyToShow(event.Listener)`, `OnCloseRequested(event.Listener)`, plus the surface methods shared with `PanelHandle` (below).
- **`*gfx.PanelHandle`**: `Show()`, `Hide()`, `Toggle()`, `ShowAnchored(anchor, hasAnchor)`, `SetPinned(bool)`, plus the shared surface methods. When `AutoHeight` is configured (`HeightRange{Min, Max}`), the panel measures its mounted content height before present and resizes smoothly within `[Min, Max]`.
- **Shared by windows and panels**: `Body()`, `Document()`, `Theme()`, `State() gfx.WindowState` (actual values after fallbacks), `Config() gfx.SurfaceConfig` (requested values), `OnStateChange(func(gfx.WindowState, gfx.Changed)) (cancel func())`, `SetBackdrop`, `SetColorSchemePreference`, `SetOpacity`. Setters return nothing and may be called from any goroutine; see [Window handles and state](services.md#window-handles-and-state).
- **`*gfx.TrayHandle`**: `Tray()`, `SetIcon(icon)`, `SetTitle(title)`, `SetTooltip(tip)`, `SetMenu(m)`, `OnClick(fn)`, `BindPanel(panel)`. Binding a panel wires left-click to toggle the panel anchored to the tray icon's live screen rect, and hides unpinned panels automatically on right-click before opening the tray menu.

## Tray-panel apps

For menu-bar / system-tray utilities with no main window, create the app in accessory mode, add one panel and one tray item, and bind them so a left click toggles the panel:

```go
b, err := skyglow.New(skyglow.Config{})
if err != nil {
	log.Fatal(err)
}
app, err := gfx.New(b, gfx.AppConfig{Accessory: true})
if err != nil {
	log.Fatal(err)
}
panel := app.AddPanel(gfx.PanelConfig{
	Width:      340,
	Height:     240,
	AutoHeight: gfx.HeightRange{Min: 160, Max: 420},
})
app.AddTray(gfx.TrayConfig{
	Icon:    menu.TemplateIcon(trayImg),
	Title:   "Status",
	Tooltip: "Quick Status",
	Menu:    buildTrayMenu(),
}).BindPanel(panel)
gfx.CreateRoot(panel.Body()).Render(StatusPanel())
err = app.Run(ctx)
```

A tray keeps the app alive without windows. Tray click hooks run on the app goroutine.
Call `app.Quit()` to [request a quit](services.md#app-lifecycle) without blocking.

While the panel is hidden, its engine skips GPU presentation and pauses `RequestAnimationFrame` while continuing to drain scheduled callbacks (`PostMacro` / tray menu clicks). Components can react to open/hide transitions with [`gfx.UseWindowState`](hooks.md#visibility-and-declarative-menu--tray-hooks) (`s.Visible`), and imperative code with `panel.OnStateChange`.

## Application menus (`AppMenu`) vs. Context menus (`ContextMenu`)

Kite strictly decouples the window's **application menu** (`AppMenu`) from ephemeral **context menus** (`WindowConfig.ContextMenu`):

- **Application menu (`WindowConfig.AppMenuConfig`):** `AppMenuConfig{Presentation}` says who shows the registered application menu: the OS global menu bar (**macOS** `NSMenu`, **KDE** Global Menu over `com.canonical.AppMenu.Registrar`) or Kite's `gfx.AppMenu` slot. Only resolution decides, using the same `Auto` / `Native` / `Managed` rules as context menus with native support read from `platform.CapAppMenu`; mounting a component never changes OS state. On **Windows 11**, **GNOME Wayland**, **non-KDE X11**, and **Web** there is no global menu bar, so the slot shows the menu. The context menu presentation never affects the application menu.
- **Context menus (`WindowConfig.ContextMenu`):** `ContextMenuConfig{Presentation}` says who handles ephemeral right-click / popup context menus. It is data only; what a Kite-handled menu looks like is decided by a renderer (below), never by configuration.

| Presentation | Behavior |
| --- | --- |
| `gfx.PresentAuto` *(default)* | Decided by the platform conventions and the backend capabilities: OS-native menus where the platform uses them and the backend supports them (**macOS `NSMenu`**), Kite's OS-styled floating GPU popups with `BackdropPanel` everywhere else (**Windows 11 Acrylic**, **Linux Wayland/X11**, **Web**). Providing a renderer on a trigger resolves `Auto` to `Managed`. |
| `gfx.PresentNative` | The OS draws and handles the menu. Where the backend has no native context menu (see `platform.CapContextMenu`), the menu falls back to `Managed` with the built-in look and a warning in `App.ResolvedConfig().Warnings`; with a renderer the fallback uses your renderer and records no warning. |
| `gfx.PresentManaged` | Kite handles the menu, drawn by the renderer you pass or by the built-in look, even on platforms with native menus. |

Read the presentation in effect with `win.State().ContextMenu`, read the application menu presentation with `win.State().AppMenu` (`PresentNative` means the OS bar shows it), or switch live with `win.SetAppMenuPresentation(p)` and `win.SetContextMenuPresentation(p)`.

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

### The app menu slot

Place one `gfx.AppMenu` (Kitex) or `chrome.NewAppMenu(win, opts)` (imperative) where the menu should go. It renders nothing while the OS bar shows the menu, and mounting it changes nothing globally. The shape is a closed set carried by `Form`: `chrome.BarForm`, `chrome.ButtonForm`, or the default `chrome.AutoForm`, which shows a bar in the normal layout and a hamburger button when the slot sits inside a `gfx.TitleBar` (an ancestor with class `chrome.TitleBarClass`).

```go
// Kitex
gfx.AppMenu.Props(gfx.AppMenuProps{
	Form: chrome.AutoForm{
        Button: chrome.ButtonForm{Placement: chrome.PlaceBelowEnd},
    },
	Menu: gfx.KitexMenu(&BrandMenu{}), // dropdown look of every form
})

// Imperative
slot := chrome.NewAppMenu(win, chrome.AppMenuOptions{
    Form: chrome.ButtonForm{Icon: logo}
})
root.AppendChild(slot.Element())
```

When the result is `Managed` and no slot is mounted, the menu is reachable only through its shortcuts, and one `AppMenu` warning is recorded in `App.ResolvedConfig().Warnings` (visible in DevTools and with `KITE_GFX_DEBUG`).

`gfx.MenuBar` and `gfx.MenuButton` (`chrome.NewMenuBar`, `chrome.NewMenuButton`) are plain widgets for any menu and never touch the OS menu bar; the slot is built on them. Custom looks use the renderer pairs `chrome.MenuBarRenderer` / `gfx.KitexMenuBarRenderer` and `chrome.MenuButtonRenderer` / `gfx.KitexMenuButtonRenderer` (embed `chrome.DefaultMenuBarRenderer` or `gfx.DefaultKitexMenuBarRenderer`, and override only the entry). Dropdowns of every form use the same `MenuRenderer` as context menus.

Keyboard follows the platform Traits: where `MenuBarAltKeys` is set (Windows, Linux) Alt or F10 focuses the bar, Alt plus the access key of an entry (the letter after `&` in `&File`) opens it and underlines the key while Alt is held; macOS has none. While a menu is open, ←/→ move between top-level menus, hovering another entry switches to it and Esc returns focus. Bar and entries carry the `menubar` / `menuitem` roles; element IDs are `kite-menubar`, `kite-menubar-item-<id>` and `kite-menubutton`. Clicking an entry or button again closes its menu.

### Floating popups

How floating popups are presented for menu bar dropdowns and Kite-rendered context menus:

- **Wayland:** Native `xdg_popup` + `xdg_positioner` child popups with `BackdropPanel` (rounded KDE blur when available, `xdg_shell` v3 in-place `reposition` when hovering across menu bar items).
- **macOS, Windows, X11:** Reusable frameless `NonActivating` floating popup windows with `BackdropPanel` (macOS Liquid Glass / Popover vibrancy, Windows 11 Desktop Acrylic, neutral near-native colors and corner radii) positioned at screen coordinates with automatic edge flipping and cascading submenus.
- **Browser / offscreen engines:** In-DOM overlay popups. `gfx.App` attaches this fallback automatically; for an engine from `offscreen.New`, call `gfx.AttachContextMenuFallback(eng)` once after creating it.

Every window owns its popup menus, as a browser page owns its dropdowns. The menu stack runs on the window's own loop; each level shown in a floating popup is a child window with a loop of its own, so a popup keeps drawing while the OS runs a modal loop (live resize, window move). Popups never take focus: keys go to the owning window, which hands them to its stack. The stack and a level only talk by messages and never wait for each other's loop. The stack sends "build and show this menu", "update row i" or "report row i's rectangle"; the level builds its elements, measures and positions on its own loop, and answers with "shown", "failed" or "open the submenu of row i beside this rectangle". Overlays take the same path on the window's own loop. A popup window is created hidden and shown as soon as the first frame with its content has been submitted (not drawn): a backend presents frames only while the window is shown (and, on Wayland, has an `xdg_popup` role and an acked configure), so it never blocks on a window the OS does not draw; it drops earlier frames, reports them done, and posts an expose event once the window is shown, which makes the popup redraw its whole content as the compositor maps it. Whether it draws its own shadow is decided from the platform traits before its window exists, and whether it can be see-through from the window's capabilities, never by asking its drawing surface. A window that loses focus closes its own menus, so opening a menu in another window closes this one's, and closing a window closes its popup windows first. Native context menus (`PresentNative`) are sent to the OS without waiting; if the OS declines, the window then opens Kite's own menu.

## Showcase example

Run the full multi-surface showcase from the repository root:

```sh
go run ./examples/gfx/capabilities                     # main window + tray + floating auto-height panel
go run ./examples/gfx/capabilities -custom-menus       # force Kite GPU menus on every OS
go run ./examples/gfx/capabilities -tray-only          # accessory tray-panel-only mode
go run ./examples/gfx/capabilities -custom-titlebar  # main window with OS-extended custom titlebar chrome
go run ./examples/gfx/capabilities -transparent      # per-pixel transparent main window surface
```

The Appearance tab also demonstrates the ready-made custom-titlebar components (`gfx.TitleBar` with a `gfx.AppMenu` slot that becomes a hamburger button inside the titlebar), live window-control status via `gfx.UseWindowState`, window-opacity chips driven by `SetOpacity` and read back from `WindowState.Opacity`, and declarative `style.Q().ReducedTransparency()` adaptation (see [Custom titlebars, transparency & opacity](services.md)).
