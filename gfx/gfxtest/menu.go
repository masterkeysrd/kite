package gfxtest

import (
	"fmt"
	"strconv"
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/dom/domtest"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/menu"
	"github.com/masterkeysrd/kite/gfx/chrome"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
	"github.com/masterkeysrd/kite/internal/gfx/runtime"
)

// Menu scopes queries to one menu and exposes its requested origin.
type Menu struct {
	domtest.Screen
	// Origin is the requested anchor in logical window coordinates.
	Origin geom.Point
}

func requiredMenu(tb testing.TB, screen domtest.Screen, root dom.Element) Menu {
	tb.Helper()
	if root == nil {
		tb.Fatalf("no open menu")
	}
	return Menu{Screen: screen.Within(root)}
}

type menuProjection struct {
	root  dom.Element
	items map[dom.Element]menu.Item
}

func (p *menuProjection) build(m menu.Menu, role dom.Role) dom.Element {
	p.items = make(map[dom.Element]menu.Item)
	doc := internaldom.NewDocument()
	p.root = doc.CreateElement(string(role), nil)
	p.root.SetAttribute("role", string(role))
	doc.Body().AppendChild(p.root)
	p.appendItems(p.root, m)
	doc.Freeze()
	return p.root
}

func (p *menuProjection) appendItems(parent dom.Element, m menu.Menu) {
	doc := parent.OwnerDocument()
	for _, it := range m.Items {
		if it.Kind == menu.KindSeparator {
			continue
		}
		el := doc.CreateElement("menuitem", nil)
		label, _, _ := chrome.ParseAccessKey(it.Label)
		el.SetID(it.ID)
		el.SetAttribute("role", "menuitem")
		el.SetAttribute("aria-label", label)
		el.SetAttribute("aria-disabled", strconv.FormatBool(it.Disabled))
		if it.IsCheckable() {
			el.SetAttribute("aria-checked", strconv.FormatBool(it.Checked))
		}
		el.AppendChild(doc.CreateTextNode(label, nil))
		parent.AppendChild(el)
		p.items[el] = it
		if it.Kind == menu.KindSubmenu {
			sub := doc.CreateElement("menu", nil)
			sub.SetAttribute("role", "menu")
			sub.SetAttribute("aria-label", label)
			el.AppendChild(sub)
			p.appendItems(sub, it.Submenu)
		}
	}
}

func (p *menuProjection) action(el dom.Element, button event.MouseButton) (func(), error) {
	it := p.items[el]
	if button != event.ButtonLeft || it.Kind != menu.KindAction {
		return nil, fmt.Errorf("native menu selection requires a primary click on an action")
	}
	for n := el; n != nil; n = n.ParentElement() {
		if p.items[n].Disabled {
			return nil, fmt.Errorf("disabled menu item %q", it.Label)
		}
	}
	return it.OnClick, nil
}

// QueryContextMenu returns the deepest open overlay menu or nil.
func (e *Environment) QueryContextMenu() dom.Element {
	if _, _, open := runtime.ContextMenu(e.eng); !open {
		return nil
	}
	return lastMenu(e.Screen())
}

func lastMenu(screen domtest.Screen) dom.Element {
	menus := screen.QueryAllByRole(dom.RoleMenu, "")
	if len(menus) == 0 {
		return nil
	}
	return menus[len(menus)-1]
}

// ContextMenu requires an open menu and scopes queries to it.
func (e *Environment) ContextMenu() Menu {
	e.t.Helper()
	m := requiredMenu(e.t, e.Screen(), e.QueryContextMenu())
	_, m.Origin, _ = runtime.ContextMenu(e.eng)
	return m
}

// QueryAppMenu returns the managed bar or the OS bar's read-only projection.
func (e *Environment) QueryAppMenu() dom.Element {
	if bar := e.QueryByRole(dom.RoleMenuBar, ""); bar != nil {
		return bar
	}
	if m := e.eng.AppMenu(); e.AppMenuHosted() && !m.IsEmpty() {
		return e.projection.build(m, dom.RoleMenuBar)
	}
	return nil
}

// TrayMenu scopes test queries to the memory tray's native menu snapshot.
func (e *Environment) TrayMenu() Menu {
	e.t.Helper()
	mt := e.Tray()
	if mt == nil || mt.Closed() || mt.Menu().IsEmpty() {
		e.t.Fatal("no tray menu")
		return Menu{}
	}
	root := e.projection.build(mt.Menu(), dom.RoleMenu)
	return requiredMenu(e.t, e.Screen(), root)
}

// AppMenu requires a displayed application menu.
func (e *Environment) AppMenu() Menu {
	e.t.Helper()
	return requiredMenu(e.t, e.Screen(), e.QueryAppMenu())
}
