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

app.SetMenu(buildMainMenu())
mainWin := app.CreateWindow(gfx.WindowConfig{
	Title:       "Dashboard",
	Width:       960,
	Height:      640,
	CloseAction: gfx.CloseHide,
	AppMenu:     gfx.AppMenuAuto,
})

panel := app.CreatePanel(gfx.PanelConfig{
	Hidden:     true,
	Width:      360,
	Height:     260,
	AutoHeight: gfx.HeightRange{Min: 180, Max: 420},
})

tr := app.CreateTray(gfx.TrayConfig{
	Icon:    menu.TemplateIcon(trayImg),
	Title:   "Kite",
	Tooltip: "Dashboard status",
	Menu:    buildTrayMenu(),
})
tr.OnClick(tr.TogglePanel(panel))

ui.CreateRoot(mainWin.Body()).Render(kitex.Fragment(ui.AppMenu(), MainView()))
ui.CreateRoot(panel.Body()).Render(PanelView())

app.OnStart(func(ctx context.Context) error {
	if _, err := mainWin.Open().Await(ctx); err != nil {
		return err
	}
	_, err := panel.Open().Await(ctx)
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
| `gfx.PanelConfig` | `app.CreatePanel(cfg)` | 320 × 400, frameless, on top, hides on blur |
| `gfx.TrayConfig` | `app.CreateTray(cfg)` | OS tray item opened in `Run`; in memory on web |

Windows and panels start closed. `Open` shows them at readiness unless `Hidden` is set.

### Handles

- **`*gfx.WindowHandle`**: `SetMenu(menu.Menu)` replaces the window override.
  `SetAppMenuForm(gfx.AppMenuForm)` changes the slot, not the OS menu.
  `SetContextMenuPresentation` and `ShowContextMenu` control context menus.
- **`*gfx.PanelHandle`**: `Toggle()`, `ShowAnchored(anchor)` and `SetPinned(bool)`.
  `AutoHeight` measures mounted content before present and clamps it to `HeightRange{Min, Max}`.
  Blur hides the panel unless `KeepOpenOnBlur` or pinning keeps it open.
- **Shared by windows and panels**: `Open`, `Show`, `Hide`, `Close` and `Destroy`.
  `State()` reports actual values and `Config()` reports requests. See
  [Window handles and state](services.md#window-handles-and-state).
- **`*gfx.TrayHandle`**: `Tray()`, `SetIcon`, `SetTitle`, `SetTooltip`, `SetMenu` and `OnClick`.
  `TogglePanel(panel)` returns a handler that toggles at the left click's screen anchor.
  A right click with a menu hides the panel unless pinned.

## Tray-panel apps

Register trays before `Run` and keep the `*gfx.TrayHandle` returned by `app.CreateTray`.
Pass each handle through props or Kitex context to the components that manage that item.
Its setters are safe from any goroutine, including before the backend opens the item.
`ui.UseTray(handle)` reads the underlying tray, which is `nil` until it opens.
`host.App().OnTrayChange(fn)` queues an initial refresh and forwards app `traychange`
events to the document loop. Call the returned cancellation function there. A panel has no
implicit tray: link it explicitly with `item.OnClick(item.TogglePanel(panel))`.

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
panel := app.CreatePanel(gfx.PanelConfig{
	Hidden:     true,
	Width:      340,
	Height:     240,
	AutoHeight: gfx.HeightRange{Min: 160, Max: 420},
})
item := app.CreateTray(gfx.TrayConfig{
	Icon:    menu.TemplateIcon(trayImg),
	Title:   "Status",
	Tooltip: "Quick Status",
	Menu:    buildTrayMenu(),
})
item.OnClick(item.TogglePanel(panel))
ui.CreateRoot(panel.Body()).Render(StatusPanel())
app.OnStart(func(ctx context.Context) error {
	_, err := panel.Open().Await(ctx)
	return err
})
err = app.Run(ctx)
```

A tray keeps the app alive without windows. Tray click hooks run on the app goroutine.
Call `app.Quit()` to [request a quit](services.md#app-lifecycle) without blocking.

While the panel is hidden, its engine skips GPU presentation and pauses `RequestAnimationFrame` while continuing to drain scheduled callbacks (`PostMacro` / tray menu clicks). Components can react to open/hide transitions with [`ui.UseWindowState`](hooks.md#visibility-and-declarative-menu--tray-hooks) (`s.Visible`), and imperative code with `panel.AddEventListener(event.EventStateChange, handler)`.

## Application menus (`AppMenu`) vs. Context menus (`ContextMenu`)

Kite strictly decouples the window's **application menu** (`AppMenu`) from ephemeral **context menus** (`WindowConfig.ContextMenu`):

- **Application menu:** `gfx.AppConfig.Menu` and `app.SetMenu(m)` supply the shared menu.
  `gfx.WindowConfig.Menu`, `win.SetMenu(m)` and `ui.UseAppMenu(m)` override it for one window.
  An empty override restores inheritance, including later updates. The macOS menu bar and
  KDE Global Menu show the focused window's effective menu. `WindowConfig.AppMenu` controls
  only the in-window slot; `AppMenuConfig.PopupSurface` selects its dropdown surface.
- **Context menus (`WindowConfig.ContextMenu`):** `ContextMenuConfig{Presentation}` says who handles ephemeral right-click / popup context menus. It is data only; what a Kite-handled menu looks like is decided by a renderer (below), never by configuration.

| Presentation | Behavior |
| --- | --- |
| `gfx.PresentAuto` *(default)* | Decided by the platform conventions and the backend capabilities: OS-native menus where the platform uses them and the backend supports them (**macOS `NSMenu`**), Kite's OS-styled floating GPU popups with `BackdropPanel` everywhere else (**Windows 11 Acrylic**, **Linux Wayland/X11**, **Web**). Providing a renderer on a trigger resolves `Auto` to `Managed`. |
| `gfx.PresentNative` | The OS draws and handles the menu. Where the backend has no native context menu (see `platform.CapContextMenu`), the menu falls back to `Managed` with the built-in look and a warning in `App.ResolvedConfig().Warnings`; with a renderer the fallback uses your renderer and records no warning. |
| `gfx.PresentManaged` | Kite handles the menu, drawn by the renderer you pass or by the built-in look, even on platforms with native menus. |

`win.State().ContextMenu` reports context-menu presentation. `win.State().AppMenu` reports
OS hosting (`PresentNative` for an OS bar), and `win.State().AppMenuForm` reports the resolved
slot form. Use `win.SetAppMenuForm(form)` and `win.SetContextMenuPresentation(p)` independently.

### Opening context menus and custom looks

Attach a context menu to an element instead of opening it by hand. Kite handles right-click, the Menu key and Shift+F10, opens the menu at the pointer or below the element, and owns the popup stack (one popup per submenu level, hover delay, arrow keys, type-ahead, Esc, outside-click and focus-loss dismissal):

```go
// Imperative: returns a detach function.
detach := chrome.AttachContextMenu(el, m, chrome.ContextMenuOptions{})

// Kitex.
ui.ContextMenu.Props(ui.ContextMenuProps{Menu: m}, child)
open := ui.UseContextMenu(m, gfx.ContextMenuOptions{}) // custom triggers: open(gfx.Point{X: x, Y: y})
```

`win.ShowContextMenu(m, gfx.Point{X: x, Y: y}, gfx.ContextMenuOptions{})` is the low-level form with the same options.

A renderer draws one menu level (`CreateFace` / `UpdateFace`) and its rows (`CreateItem` / `UpdateItem`); Kite calls it again for every submenu. Embed `chrome.DefaultMenuRenderer` and override only what should differ. Embedding is not virtual, so the default methods build rows through `MenuFaceProps.Controller`, which dispatches to your renderer: overriding only `CreateItem` changes the rows the default face draws.

```go
type BrandMenu struct{ chrome.DefaultMenuRenderer }

func (*BrandMenu) CreateItem(p chrome.MenuItemProps) dom.Element {
	row := element.NewBox(p.Env.Document)
	row.AppendChild(element.NewText(p.Env.Document, p.Item.Label))
	return row // Kite binds hover, click and the menuitem role.
}

chrome.AttachContextMenu(el, m, chrome.ContextMenuOptions{Renderer: &BrandMenu{}})
```

Kitex apps write a `ui.KitexMenuRenderer` (`Face`, `Item`), embed `ui.DefaultKitexMenuRenderer`, and wrap it with `ui.KitexMenu`. Every face and row is its own Kitex root, so hooks inside renderers are safe.

```go
type KitexBrand struct{ ui.DefaultKitexMenuRenderer }

func (*KitexBrand) Item(p chrome.MenuItemProps) kitex.Node { /* a row */ }

ui.ContextMenu.Props(ui.ContextMenuProps{Menu: m, Renderer: ui.KitexMenu(&KitexBrand{})}, child)
```

`chrome.NewMenuTrigger(el, m, chrome.MenuTriggerOptions{Placement: chrome.PlaceBelowEnd})` opens a menu from an element's edge with a named placement (`PlaceBelow`, `PlaceBelowStart`, `PlaceBelowEnd`, `PlaceRight`); in-window overlays flip and clamp to the viewport, while OS popup windows are placed from the anchor and left to the window manager to keep on screen.

### The app menu slot

Place `ui.AppMenu()` or `chrome.NewAppMenu(win, opts)` where the menu belongs.
Kite never inserts it into the body. `WindowConfig.AppMenu` selects the form:

- `gfx.AppMenuAuto` leaves the slot empty with an OS bar (macOS or KDE Global Menu),
  draws a button on GNOME and draws a bar on Windows and other desktops without a host.
- `gfx.AppMenuNone` leaves the slot empty. Keyboard shortcuts remain active.
- `gfx.AppMenuBar` and `gfx.AppMenuButton` draw a bar and a compact button respectively.
- `gfx.AppMenuTitleBar` draws a compact button only in a managed title bar, for example
  `ui.TitleBar.Props(ui.TitleBarProps{Leading: ui.AppMenu()})`.

Explicit forms do not disable the OS menu. `Form` on the slot supplies rendering options;
`chrome.AutoForm` groups both looks. Wrap a Kitex bar renderer with `ui.KitexMenuBar`.

```go
// Kitex
ui.AppMenu.Props(ui.AppMenuProps{
	Form: chrome.AutoForm{
        Button: chrome.ButtonForm{Placement: chrome.PlaceBelowEnd},
    },
	Menu: ui.KitexMenu(&BrandMenu{}), // dropdown look of every form
})

// Imperative
slot := chrome.NewAppMenu(win, chrome.AppMenuOptions{
	Form: chrome.ButtonForm{Icon: logo},
})
root.AppendChild(slot.Element())
slot.Attach()
```

If a nonempty menu needs an in-window form but no slot is mounted, Kite records one
`AppMenu` warning in `app.ResolvedConfig().Warnings`. Shortcuts remain active. An OS-hosted
menu or an explicit `AppMenuNone` does not require a slot.

`ui.MenuBar` and `ui.MenuButton` (`chrome.NewMenuBar`, `chrome.NewMenuButton`) are plain widgets for any menu and never touch the OS menu bar; the slot is built on them. Custom looks use the renderer pairs `chrome.MenuBarRenderer` / `ui.KitexMenuBarRenderer` and `chrome.MenuButtonRenderer` / `ui.KitexMenuButtonRenderer` (embed `chrome.DefaultMenuBarRenderer` or `ui.DefaultKitexMenuBarRenderer`, and override only the entry). Dropdowns of every form use the same `MenuRenderer` as context menus.

Keyboard follows the platform Traits: where `MenuBarAltKeys` is set (Windows, Linux) Alt or F10 focuses the bar, Alt plus the access key of an entry (the letter after `&` in `&File`) opens it and underlines the key while Alt is held; macOS has none. While a menu is open, ←/→ move between top-level menus, hovering another entry switches to it and Esc returns focus. Bar and entries carry the `menubar` / `menuitem` roles; element IDs are `kite-menubar`, `kite-menubar-item-<id>` and `kite-menubutton`. Clicking an entry or button again closes its menu.

### Floating popups

Use `app.CreatePopup(parent, gfx.PopupConfig{Width: 280, Sizing: gfx.PopupSizingContent})`
for a non-activating popup. Mount content with `ui.CreateRoot(popup.Body()).Render(content)`
during setup. Once the parent is open, call `popup.ShowAt(rect, gfx.Placement{})`
with a logical rectangle from the parent. The default is below, aligned to the start.
`gfx.Placement{Side: gfx.SideRight, Align: gfx.AlignEnd}` requests the right edge and
bottom alignment. Placement flips when space is limited. `Show` reuses the last anchor;
`Hide` retains the content, `Close` retains the document, and `Destroy` releases both.

`PopupSizingFixed` (default) uses `Width` and `Height` (220 × 120 by default).
`PopupSizingContent` measures the body's height at the requested width before showing
and when content changes, limited by the available space. `SetSize` changes the
requested dimensions; content sizing still determines the height.

`PopupConfig.PopupSurface` overrides the window and app defaults. Auto uses an
in-window overlay on the web and whenever popup windows are unavailable. The same
body moves into the parent's document and uses its loop and viewport. An explicit
`PopupSurfaceWindow` falls back to an overlay with a warning in `app.ResolvedConfig().Warnings`.

`DismissLight` (default) hides on Escape, a press outside the popup in the app, or
parent focus loss. `DismissManual` never grabs input and leaves dismissal to the app.
A native grab extends dismissal to other apps where supported. A manual ancestor or
refused compositor grab leaves in-app dismissal active and records a warning in
`app.ResolvedConfig().Warnings`. A new grab closes conflicting levels above its parent.

Managed context menus and menu-bar dropdowns use `PopupHandle` for window levels.
`PopupSurface` selects **where** Kite draws them, independently of `Presentation`.
Set `PopupSurface` on `ContextMenuConfig` or `AppMenuConfig` to override `WindowConfig`,
which overrides `AppConfig`. `PopupSurfaceAuto` inherits, then uses a window where
available. `PopupSurfaceOverlay` keeps menus inside the viewport; `PopupSurfaceWindow`
requests a window and falls back to an overlay when unsupported.
See **All → Menus → Popup help** in `examples/gfx/capabilities` for an app popup.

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

The Appearance tab also demonstrates the ready-made custom-titlebar components (`ui.TitleBar` with a `ui.AppMenu` slot that becomes a hamburger button inside the titlebar), live window-control status via `ui.UseWindowState`, window-opacity chips driven by `SetOpacity` and read back from `WindowState.Opacity`, and declarative `style.Q().ReducedTransparency()` adaptation (see [Custom titlebars, transparency & opacity](services.md)).
