package chrome

import (
	"time"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/gfx/element"
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/internal/gfx/host"
	"github.com/masterkeysrd/kite/internal/gfx/shell"
)

// resizeBorder is the width in points of the strip along a frameless window's
// edges that starts a resize.
const resizeBorder = 6

// TitleBarOptions configure a [TitleBar]. The zero value is an empty titlebar
// in the built-in look.
type TitleBarOptions struct {
	// Title is the window title the bar shows where Center is nil.
	Title string
	// Leading, Center and Trailing are the content slots. They are mounted
	// when the bar shows and stay yours: replace them with [TitleBar.SetOptions].
	Leading, Center, Trailing dom.Element
	// Renderer draws the bar frame. Nil uses [DefaultTitleBarRenderer].
	Renderer TitleBarRenderer
	// Controls draws the window controls Kite owns. Nil uses
	// [DefaultWindowControlsRenderer]. Providing one resolves
	// [PresentAuto] controls to managed, as a renderer is a clear signal.
	Controls WindowControlsRenderer
	// ControlsVisibility hides the controls Kite draws. The zero value shows
	// them.
	ControlsVisibility ControlsVisibility
}

// TitleBar is the slot that shows the window's titlebar where Kite owns the
// titlebar area. It renders nothing while the window keeps the OS titlebar, so
// apps can always mount it, and shows the bar when the window's
// [TitleBarConfig] resolves to an overlaid or removed titlebar.
//
// The bar owns the behaviour: empty parts start a window drag, a double press
// and a right press follow the platform conventions, drawn window controls
// act on the window and take part in OS hit testing, and a frameless window
// resizes from its edges. Renderers only draw. An [AppMenu] inside the bar
// becomes a button.
type TitleBar struct {
	win  Window
	opts TitleBarOptions

	host     *element.BoxElement
	face     dom.Element
	controls dom.Element
	ctl      *controlsCtl
	regions  *TitleBarRegions
	behavior shell.TitleBarBehavior

	release  func()
	subs     []event.Subscription
	attached bool

	publishQueued bool
	cancelFrame   func()
}

// NewTitleBar builds the titlebar slot for win. Mount [TitleBar.Element] at
// the top of the window. The slot connects itself once mounted; call
// [TitleBar.Attach] to do it at a known moment.
func NewTitleBar(win Window, opts TitleBarOptions) *TitleBar {
	t := &TitleBar{win: win, opts: opts}
	t.regions = newRegions(t)
	t.host = element.NewBox(win.Document())
	t.host.SetClass(TitleBarClass)
	t.host.SetStyle(style.S().
		Display(style.DisplayFlex).
		Width(style.Pct(100)).
		Flex(1, 1, style.Auto))
	t.host.SetAttribute("role", "banner")
	t.host.SetHidden(true)
	if eng := engineOfDoc(win.Document()); eng != nil {
		eng.PostMacro(t.Attach)
	}
	return t
}

// Element returns the slot's host element.
func (t *TitleBar) Element() dom.Element { return t.host }

// Regions returns the regions controller of the bar.
func (t *TitleBar) Regions() *TitleBarRegions { return t.regions }

// SetOptions replaces the bar's content, renderers and controls visibility
// and redraws it.
func (t *TitleBar) SetOptions(opts TitleBarOptions) {
	rendererChanged := t.opts.Renderer != opts.Renderer || t.opts.Controls != opts.Controls
	t.opts = opts
	if rendererChanged {
		t.clear()
	}
	t.sync()
}

// SetTitle changes the title the bar shows.
func (t *TitleBar) SetTitle(title string) {
	if t.opts.Title == title {
		return
	}
	t.opts.Title = title
	t.sync()
}

// Attach connects the slot to the window: it registers as a mounted slot,
// follows the resolved titlebar and the window state, and shows the bar. It
// does nothing when already attached.
func (t *TitleBar) Attach() {
	if t.attached {
		return
	}
	eng := engineOfDoc(t.win.Document())
	if eng == nil {
		return
	}
	t.attached = true
	doc := t.win.Document()
	t.behavior = shell.TitleBarBehavior{
		Actions: windowActions{eng: eng, win: controllerOf(t.win)},
		Tracker: shell.PressTracker{Now: eng.Now},
		Traits:  eng.Traits(),
	}
	t.subs = []event.Subscription{
		doc.AddEventListener(host.EventWindowStateChange, func(event.Event) { t.sync() }),
		doc.AddEventListener(event.EventMouseDown, t.pressEdge, event.Capture()),
		t.host.AddEventListener(event.EventMouseDown, t.pressBar),
		t.host.AddEventListener(event.EventContextMenu, t.pressBar),
	}
	t.release = host.RegisterTitleBarSlot(eng, t.opts.Controls != nil)
	t.sync()
}

// Detach disconnects the slot from the window and removes what it showed.
func (t *TitleBar) Detach() {
	if !t.attached {
		return
	}
	t.attached = false
	for _, s := range t.subs {
		s.Cancel()
	}
	t.subs = nil
	t.release()
	t.clear()
	t.host.SetHidden(true)
}

func (t *TitleBar) engine() *host.Window { return engineOfDoc(t.win.Document()) }

func (t *TitleBar) sync() {
	eng := t.engine()
	if eng == nil || !t.attached {
		return
	}
	st := host.ReadWindowControls(eng)
	if st.TitleBarArea == backend.TitleBarAreaNative {
		t.clear()
		t.host.SetHidden(true)
		return
	}
	t.host.SetHidden(false)
	env := envOf(t.win.Document())
	state := TitleBarState{Focused: st.Focused, Maximized: st.Maximized}
	managed := st.TitleBarControls == backend.PresentManaged &&
		t.opts.ControlsVisibility != ControlsHidden
	side := SideTrailing
	if st.ControlsOnLeft || (managed && env.Traits.TitleBarChrome == backend.TitleBarChromeMacOS) {
		side = SideLeading
	}
	t.syncControls(managed, state, env)
	props := TitleBarFaceProps{
		Title:        t.opts.Title,
		Leading:      t.opts.Leading,
		Center:       t.opts.Center,
		Trailing:     t.opts.Trailing,
		Controls:     t.controls,
		ControlsSide: side,
		SafeInset:    st.SafeInset,
		State:        state,
		Regions:      t.regions,
		Env:          env,
	}
	if t.face == nil {
		t.face = t.renderer().CreateTitleBar(props)
		if t.face != nil {
			t.host.AppendChild(t.face)
			t.announceFace(eng)
		}
	} else {
		t.renderer().UpdateTitleBar(t.face, props)
	}
	t.queuePublish()
}

// announceFace tells the slots inside the bar that it is now part of the
// document, so an [AutoForm] app menu re-reads whether it sits in a titlebar.
func (t *TitleBar) announceFace(eng *host.Window) {
	doc := t.win.Document()
	eng.PostMacro(func() {
		host.DeliverToDocument(eng, event.NewBaseEvent(host.EventAppMenuChange, doc, false))
	})
}

func (t *TitleBar) syncControls(managed bool, state TitleBarState, env MenuEnv) {
	if !managed {
		t.dropControls()
		return
	}
	if t.ctl == nil {
		t.ctl = &controlsCtl{bar: t, r: t.controlsRenderer()}
	}
	t.ctl.state, t.ctl.env = state, env
	if t.controls == nil {
		t.controls = t.ctl.r.CreateControls(t.ctl.groupProps())
		return
	}
	t.ctl.r.UpdateControls(t.controls, t.ctl.groupProps())
	t.ctl.UpdateControls()
}

func (t *TitleBar) dropControls() {
	if t.ctl != nil {
		for _, b := range t.ctl.entries {
			for _, s := range b.subs {
				s.Cancel()
			}
			delete(t.regions.bound, b.el)
		}
	}
	t.ctl, t.controls = nil, nil
}

func (t *TitleBar) clear() {
	t.dropControls()
	t.regions.forget()
	if t.face != nil {
		t.host.RemoveChild(t.face)
		t.face = nil
	}
	if t.cancelFrame != nil {
		t.cancelFrame()
		t.cancelFrame = nil
	}
	t.publishQueued = false
	if eng := t.engine(); eng != nil {
		host.SetControlRegions(eng, nil)
	}
}

func (t *TitleBar) renderer() TitleBarRenderer {
	if t.opts.Renderer != nil {
		return t.opts.Renderer
	}
	return &DefaultTitleBarRenderer{}
}

func (t *TitleBar) controlsRenderer() WindowControlsRenderer {
	if t.opts.Controls != nil {
		return t.opts.Controls
	}
	return &DefaultWindowControlsRenderer{}
}

func (t *TitleBar) perform(kind ControlKind) {
	switch kind {
	case ControlMinimize:
		t.behavior.Actions.Minimize()
	case ControlMaximize, ControlRestore:
		t.behavior.Actions.ToggleMaximize()
	case ControlClose:
		t.behavior.Actions.Close()
	}
}

func (t *TitleBar) pressBar(ev event.Event) {
	me, ok := ev.(*event.MouseEvent)
	if !ok {
		return
	}
	target, _ := me.Target().(dom.Node)
	if shell.Interactive(target, t.host) {
		return
	}
	if me.Type() == event.EventContextMenu {
		if me.Button == event.ButtonRight {
			me.SetContextMenuDefault(func() {
				if t.attached {
					t.behavior.Press(me.Button, me.Screen.X, me.Screen.Y)
				}
			})
		}

		return
	}
	if me.Button == event.ButtonLeft && t.behavior.Press(me.Button, me.Screen.X, me.Screen.Y) {
		me.PreventDefault()
	}
}

func (t *TitleBar) pressEdge(ev event.Event) {
	me, ok := ev.(*event.MouseEvent)
	eng := t.engine()
	if !ok || eng == nil || me.Button != event.ButtonLeft {
		return
	}
	st := host.ReadWindowControls(eng)
	if st.TitleBarArea != backend.TitleBarAreaNone || st.Maximized {
		return
	}
	w, h, _ := host.ViewportSize(eng)
	edge := shell.ResizeEdgeAt(me.Screen.X, me.Screen.Y, w, h, resizeBorder)
	if edge == backend.ResizeEdgeNone {
		return
	}
	me.PreventDefault()
	me.StopPropagation()
	t.behavior.Actions.StartResize(edge)
}

func (t *TitleBar) queuePublish() {
	eng := t.engine()
	if eng == nil || t.publishQueued {
		return
	}
	t.publishQueued = true
	t.cancelFrame = eng.RequestAnimationFrame(func(time.Time) {
		t.publishQueued = false
		t.cancelFrame = nil
		if t.attached {
			host.SetControlRegions(eng, t.regions.hitRegions())
		}
	})
}

// windowActions performs titlebar actions on the window of an engine. The
// minimize, maximize and close buttons go through the window's controller so
// they share the handle's capability checks and close handling.
type windowActions struct {
	eng *host.Window
	win WindowController
}

var _ shell.WindowActions = windowActions{}

func (a windowActions) StartDrag() { host.StartWindowDrag(a.eng) }

func (a windowActions) StartResize(edge backend.ResizeEdge) {
	host.StartWindowResize(a.eng, uint8(edge))
}

func (a windowActions) Minimize() {
	if a.win != nil {
		a.win.Minimize()
	}
}

func (a windowActions) ToggleMaximize() {
	if a.win != nil {
		a.win.ToggleMaximize()
	}
}

func (a windowActions) Close() {
	if a.win != nil {
		a.win.RequestClose()
	}
}

func (a windowActions) ShowWindowMenu(x, y float32) bool {
	return host.ShowWindowMenuAt(a.eng, x, y)
}
