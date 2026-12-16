package chrome

import (
	"image"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/gfx/element"
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/internal/gfx/host"
	"github.com/masterkeysrd/kite/internal/gfx/resolve"
)

// AppMenuForm is the closed set of shapes the application menu slot can take:
// [BarForm], [ButtonForm] and [AutoForm]. Only this package implements it.
type AppMenuForm interface{ appMenuForm() }

// BarForm shows the application menu as a menu bar.
type BarForm struct {
	// Placement is where dropdowns open relative to bar entries.
	Placement Placement
	// Renderer draws the bar. Nil uses [DefaultMenuBarRenderer].
	Renderer MenuBarRenderer
}

// ButtonForm shows the application menu behind one compact button.
type ButtonForm struct {
	// Icon is the button's image. Nil shows the renderer's default glyph.
	Icon image.Image
	// Label is text shown in the button.
	Label string
	// Placement is where the menu opens relative to the button.
	Placement Placement
	// Renderer draws the button. Nil uses [DefaultMenuButtonRenderer].
	Renderer MenuButtonRenderer
}

// AutoForm supplies both sets of rendering options. The window selects the form.
type AutoForm struct {
	Bar    BarForm
	Button ButtonForm
}

func (BarForm) appMenuForm()    {}
func (ButtonForm) appMenuForm() {}
func (AutoForm) appMenuForm()   {}

// AppMenuOptions configure an [AppMenu] slot. The zero value is an
// [AutoForm] with the built-in look.
type AppMenuOptions struct {
	// Form supplies rendering options for the selected window form.
	Form AppMenuForm
	// Menu draws the dropdowns of every form. Nil uses
	// [DefaultMenuRenderer].
	Menu MenuRenderer
}

func (o AppMenuOptions) hasRenderer() bool {
	if o.Menu != nil {
		return true
	}
	switch f := o.Form.(type) {
	case BarForm:
		return f.Renderer != nil
	case ButtonForm:
		return f.Renderer != nil
	case AutoForm:
		return f.Bar.Renderer != nil || f.Button.Renderer != nil
	}
	return false
}

type appMenuKind uint8

const (
	appMenuNone appMenuKind = iota
	appMenuBar
	appMenuButton
)

// AppMenu displays the registered menu in the form selected by its window.
// The slot never changes OS hosting or inserts itself into the document.
type AppMenu struct {
	win  Window
	opts AppMenuOptions

	host     *element.BoxElement
	kind     appMenuKind
	bar      *MenuBar
	button   *MenuButton
	release  func()
	sub      event.Subscription
	attached bool
}

// NewAppMenu builds the application menu slot for win. Mount
// [AppMenu.Element] where the menu should appear: at the top of the window or
// inside a titlebar. The slot connects itself once mounted; call
// [AppMenu.Attach] to do it at a known moment.
func NewAppMenu(win Window, opts AppMenuOptions) *AppMenu {
	a := &AppMenu{win: win, opts: opts}
	a.host = element.NewBox(win.Document())
	a.host.SetHidden(true)
	if eng := engineOfDoc(win.Document()); eng != nil {
		eng.PostMacro(a.Attach)
	}
	return a
}

// Element returns the slot's host element.
func (a *AppMenu) Element() dom.Element { return a.host }

// Attach connects the slot to the window: it registers as a mounted slot,
// follows the registered menu and the resolved presentation, and picks its
// form. It does nothing when already attached.
func (a *AppMenu) Attach() {
	if a.attached {
		return
	}
	eng := engineOfDoc(a.win.Document())
	if eng == nil {
		return
	}
	a.attached = true
	a.sub = a.win.Document().AddEventListener(host.EventAppMenuChange, func(event.Event) {
		a.sync()
	})
	a.release = host.RegisterAppMenuSlot(eng, a.opts.hasRenderer())
	a.sync()
}

// Detach disconnects the slot from the window and removes what it showed.
func (a *AppMenu) Detach() {
	if !a.attached {
		return
	}
	a.attached = false
	a.sub.Cancel()
	a.release()
	a.clear()
	a.host.SetHidden(true)
}

func (a *AppMenu) clear() {
	if a.bar != nil {
		a.bar.Detach()
		a.bar = nil
	}
	if a.button != nil {
		a.button.Detach()
		a.button = nil
	}
	for c := a.host.FirstChild(); c != nil; c = a.host.FirstChild() {
		a.host.RemoveChild(c)
	}
	a.kind = appMenuNone
}

func (a *AppMenu) looks() (BarForm, ButtonForm) {
	switch f := a.opts.Form.(type) {
	case BarForm:
		return f, ButtonForm{}
	case ButtonForm:
		return BarForm{}, f
	case AutoForm:
		return f.Bar, f.Button
	}
	return BarForm{}, ButtonForm{}
}

func (a *AppMenu) sync() {
	eng := engineOfDoc(a.win.Document())
	if eng == nil || !a.attached {
		return
	}
	m := eng.AppMenu()
	barForm, btnForm := a.looks()
	form := host.AppMenuForm(eng)
	if form == resolve.AppMenuAuto {
		form = resolve.New(eng.Traits()).ResolveAppMenu(form, eng.Caps())
	}
	kind := appMenuNone
	switch form {
	case resolve.AppMenuBar:
		kind = appMenuBar
	case resolve.AppMenuButton:
		kind = appMenuButton
	case resolve.AppMenuTitleBar:
		if InTitleBar(a.host) {
			kind = appMenuButton
		}
	}
	if kind == appMenuNone || m.IsEmpty() {
		a.clear()
		a.host.SetHidden(true)
		return
	}
	a.host.SetHidden(false)
	if kind != a.kind {
		a.clear()
		a.build(kind, barForm, btnForm)
		a.kind = kind
	}
	switch kind {
	case appMenuBar:
		a.bar.SetMenu(m)
	case appMenuButton:
		a.button.SetMenu(m)
	}
}

func (a *AppMenu) build(kind appMenuKind, barForm BarForm, btnForm ButtonForm) {
	m := engineOfDoc(a.win.Document()).AppMenu()
	switch kind {
	case appMenuBar:
		a.host.SetStyle(style.S().Display(style.DisplayFlex).Width(style.Pct(100)))
		a.bar = NewMenuBar(a.win, m, MenuBarOptions{
			Renderer:  barForm.Renderer,
			Menu:      a.opts.Menu,
			Placement: barForm.Placement,
		})
		a.host.AppendChild(a.bar.Element())
	case appMenuButton:
		a.host.SetStyle(style.S().Display(style.DisplayFlex).Flex(0, 0, style.Auto))
		a.button = NewMenuButton(a.win, m, MenuButtonOptions{
			Icon:      btnForm.Icon,
			Label:     btnForm.Label,
			Placement: btnForm.Placement,
			Renderer:  btnForm.Renderer,
			Menu:      a.opts.Menu,
		})
		a.host.AppendChild(a.button.Element())
	}
}
