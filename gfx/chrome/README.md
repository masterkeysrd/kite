# chrome

Package `chrome` is the window-chrome layer of the GFX port: the UI around a window's content, such as menus, titlebars and window controls, together with the renderer interfaces that let an app give that UI its own look. Content widgets such as buttons and inputs stay in [`gfx/element`](../element/).

The package is imperative. It builds and updates DOM elements and never imports Kitex; the Kitex wrappers `gfx.ContextMenu`, `gfx.AppMenu` and `gfx.TitleBar` live in [`gfx`](../) and only call what is available here.

## Presentation and renderers

`gfx.WindowConfig` says who handles a slot (the OS or Kite) through a data-only `Presentation`. A renderer says what a Kite-handled slot looks like. Kite owns the behaviour: opening, the popup stack, hover delay, keyboard navigation, type-ahead, placement and dismissal. Renderers only draw, and Kite's built-in look is just the default renderer, written against the same public interfaces an app can implement.

Embed a default renderer and override only what should look different:

```go
type BrandMenu struct {
	chrome.DefaultMenuRenderer
}

var _ chrome.MenuRenderer = (*BrandMenu)(nil)

func (m *BrandMenu) CreateItem(p chrome.MenuItemProps) dom.Element {
	row := m.DefaultMenuRenderer.CreateItem(p)
	row.SetID("brand-row-" + p.Item.ID)
	return row
}
```

Embedding is not virtual, so default methods never call each other directly. They go through the controller in their props, which dispatches to the renderer you passed.

## What's here

| Area | Constructors and interfaces |
| --- | --- |
| Context menus | `AttachContextMenu` opens a menu from right-click, the Menu key and Shift+F10. `NewMenuTrigger` opens one from an element's edge. |
| Menu rendering | `MenuRenderer` draws one menu level and its rows; embed `DefaultMenuRenderer`. |
| Menu bar and app menu | `NewMenuBar` and `NewMenuButton` are plain widgets; `NewAppMenu` is the slot that shows the window's application menu where Kite handles it. |
| Titlebar | `NewTitleBar` is the slot that shows the titlebar when the window's `TitleBarConfig` gives the area to Kite. It owns dragging, double and right presses, window controls and edge resizing. |
| Titlebar rendering | `TitleBarRenderer` and `WindowControlsRenderer`, with embeddable `DefaultTitleBarRenderer` and `DefaultWindowControlsRenderer`. |

## Learn more

- [GFX menus and tray guide](../../docs/gfx/menus-and-tray.md)
- [Windows, fonts, and services](../../docs/gfx/services.md)
- [Desktop capabilities example](../../examples/gfx/capabilities/) for menus, context menus and custom titlebars in one window
