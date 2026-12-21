package platform

import (
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/masterkeysrd/kite/core/a11y"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/menu"
	"github.com/masterkeysrd/kite/core/theme"
	"github.com/masterkeysrd/kite/core/tray"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/internal/gfx/handle"
)

// WindowSystem drives native windows and polling on the app thread.
// Only Wake may run on another goroutine.
type WindowSystem interface {
	// SupportsTray reports native tray availability on the polling thread.
	SupportsTray() bool
	// OpenTray creates an item on the polling thread or returns an error.
	OpenTray() (tray.Tray, error)
	// Start opens the window system once before polling.
	Start(backend.StartOptions) error
	// CreateWindow returns a hidden window bound to its inbox and target.
	CreateWindow(backend.WindowOptions, backend.Inbox, Target) (Window, error)
	// PollEvents services commands and returns only app events by the deadline.
	PollEvents(time.Time, []backend.RawEvent) []backend.RawEvent
	// Wake interrupts polling from any goroutine without waiting.
	Wake()
	// Close releases the connection after native windows close.
	Close()
}

// Target receives the platform's display, resize and role signals.
type Target interface {
	TickTarget
	ResizeTarget
	// Configured releases a pending show on the app thread after role ack.
	Configured()
	// RequireConfigure prevents drawing until the app thread confirms the role.
	RequireConfigure()
}

// Window accepts calls from any goroutine. Commands run in FIFO order on
// the window system's thread and never wait. Callbacks run on that thread.
// Presentation is independent of the command FIFO.
type Window interface {
	Presenter
	// NativeSurface returns the immutable drawing target until close.
	NativeSurface() handle.Surface
	// Ticks returns the bound display source without a native query.
	Ticks() TickSource
	// Facts returns the most recently published snapshot.
	Facts() Facts
	// Sync refreshes Facts on the window system's thread after every
	// earlier command, then calls done there.
	Sync(done func())
	// PublishCaps queues a snapshot from any goroutine without waiting.
	// It calls done on the window thread after updating Facts.
	PublishCaps(backend.Caps, func())
	// Show requests mapping and signals when the request has run.
	Show(func())
	// Hide unmaps the window before signaling completion.
	Hide(func())
	// Close releases native resources before signaling completion.
	Close(func())
	// ShowAtScreen reports whether a popup was mapped at a screen point.
	ShowAtScreen(geom.Point, func(bool))
	// ShowAnchored requests panel placement and signals completion.
	ShowAnchored(Anchor, func())
	// PlaceChild reports whether the parent-relative role was assigned.
	PlaceChild(Placement, func(bool))
	// MapPoint reports the screen position or false when unavailable.
	MapPoint(geom.Point, func(geom.Point, bool))
	// SetTitle queues the native title text.
	SetTitle(string)
	// SetCursor requests the window's pointer shape.
	SetCursor(backend.Cursor)
	// SetCanvasColor queues the fill for exposed native pixels.
	SetCanvasColor(backend.Color)
	// SetAppMenu queues a snapshot of the application menu.
	SetAppMenu(menu.Menu)
	// ShowContextMenu reports whether the menu opened at the given point.
	ShowContextMenu(menu.Menu, geom.Point, func(bool))
	// ShowWindowMenu reports whether the system menu opened.
	ShowWindowMenu(geom.Point, func(bool))
	// SetBackdrop reports whether the requested backdrop is active.
	SetBackdrop(theme.Backdrop, func(bool))
	// SetTransparency reports whether native opacity was applied.
	SetTransparency(float32, func(bool))
	// SetTitleBarStyle reports whether the requested style was accepted.
	SetTitleBarStyle(backend.TitleBarStyle, func(bool))
	// StartOutboundDrag hands a drag to the OS and reports the operation the
	// receiver performed, or backend.DragEffectNone when unsupported.
	StartOutboundDrag(backend.OutboundDrag, func(backend.DragEffect))
	// UpdateAccessibility queues a copy of the tree for the native bridge.
	UpdateAccessibility(a11y.Tree)
	// AnnounceAccessibility queues a spoken message for the native bridge.
	AnnounceAccessibility(a11y.Announcement)
	// SetColorSchemePreference queues the requested appearance.
	SetColorSchemePreference(theme.Preference)
	// SetControlRegions copies the hit regions before dispatch.
	SetControlRegions([]backend.ControlRegion)
	// SetIMECaretRect queues the candidate anchor from any goroutine without waiting.
	SetIMECaretRect(backend.IMECaret)
	// SetContentSize requests a logical client extent.
	SetContentSize(float32, float32)
	// SetSizeLimits requests logical minimum and maximum extents.
	SetSizeLimits(float32, float32, float32, float32)
	// SetPosition requests a screen location where supported.
	SetPosition(float32, float32)
	// StartResize requests interactive resizing from the indicated edge.
	StartResize(backend.ResizeEdge)
	// Display queues a display command from any goroutine, never waits and
	// answers on the window thread, false if unsupported or closed.
	Display(Action, func(bool))
	// Do queues a window action, ignoring unsupported actions.
	Do(Action)
}

// Native is owned exclusively by the window system thread except for Present.
type Native interface {
	Presenter
	backend.Anchorer
	// SetAppMenu installs the OS menu on the window thread where supported.
	SetAppMenu(menu.Menu)
	// SetContentSize applies a logical size on the window thread where supported.
	SetContentSize(float32, float32)
	// ID returns the stable window identity.
	ID() backend.WindowID
	// NativeSurface returns the drawing handle that survives until Close.
	NativeSurface() handle.Surface
	// DisplayTicks binds the refresh source once at creation.
	DisplayTicks(TickTarget) TickSource
	// Size reads the logical content extent and scale.
	Size() (float32, float32, float32)
	// Visible reports the current mapping state.
	Visible() bool
	// ColorScheme reads the current system scheme.
	ColorScheme() theme.Scheme
	// NeedsAlphaSurface reports alpha requirements beyond the backdrop.
	NeedsAlphaSurface() bool
	// SetCanvasColor updates exposed native pixels where applicable.
	SetCanvasColor(backend.Color)
	// Capabilities reads the native feature set on the window thread.
	Capabilities() backend.Caps
	// ClientToScreen converts client coordinates on the window thread.
	ClientToScreen(float32, float32) (geom.Point, bool)
	// ShowAtScreen maps a popup on the window thread if supported.
	ShowAtScreen(geom.Point)
	// ShowContextMenu reports whether the window thread displayed the menu.
	ShowContextMenu(menu.Menu, float32, float32) bool
	// ShowWindowMenu reports whether the window thread opened the system menu.
	ShowWindowMenu(float32, float32) bool
	// SetTransparency reports whether the window thread applied the fade.
	SetTransparency(float32) bool
	// SetTitleBarStyle reports whether the window thread applied the chrome.
	SetTitleBarStyle(backend.TitleBarStyle) bool
	// SetBackdrop reports the native effect selected on the window thread.
	SetBackdrop(theme.Backdrop) bool
	// StartOutboundDrag begins an OS drag session on the window thread and
	// calls done once with the operation performed, later and from the same
	// thread if the session outlives the call. A platform without
	// backend.CapOutboundDrag calls done with backend.DragEffectNone.
	StartOutboundDrag(backend.OutboundDrag, func(backend.DragEffect))
	// UpdateAccessibility replaces the tree exposed to assistive technology
	// on the window thread. The tree is owned by the callee.
	UpdateAccessibility(a11y.Tree)
	// AnnounceAccessibility speaks a message on the window thread.
	AnnounceAccessibility(a11y.Announcement)
	// BackdropActive reads the native effect on the window thread before GPU validation.
	BackdropActive() bool
	// PlacePopup assigns a child role or returns false if unavailable.
	PlacePopup(Placement) bool
	// SetFullscreen updates native fullscreen on the window thread.
	SetFullscreen(bool)
	// Maximize requests maximization on the window thread.
	Maximize()
	// Minimize requests iconification on the window thread.
	Minimize()
	// Restore requests normal display on the window thread.
	Restore()
	// SetTitle applies the requested native title.
	SetTitle(string)
	// SetIMECaretRect applies the candidate anchor on the platform thread.
	SetIMECaretRect(backend.IMECaret)
	// SetCursor installs the pointer shape over the window.
	SetCursor(backend.Cursor)
	// Show maps the window without consuming the retained frame.
	Show()
	// Hide unmaps the window but preserves it for reuse.
	Hide()
	// Close releases native resources after presentation has finished.
	Close()
}

// Anchor describes tray placement.
type Anchor struct {
	Rect  geom.Rect
	Known bool
}

// Placement positions a child role and optionally grabs input.
type Placement struct {
	Rect          geom.Rect
	Width, Height float32
	Grab          bool
	// Position carries the preferred anchor edge and alignment.
	Position backend.Placement
	// Offset adjusts menu spacing in logical points.
	Offset geom.Point
	// GrabRefused reports a refused grab on the display thread.
	GrabRefused func()
}

// Action identifies a native command without a payload.
type Action uint8

const (
	Center Action = iota
	Pin
	Unpin
	AllowResize
	PreventResize
	Float
	Unfloat
	EnterFullscreen
	LeaveFullscreen
	Maximize
	Minimize
	Restore
	Focus
	Attention
	Drag
)

// Facts is a copy of the last state sampled on the window system thread.
type Facts struct {
	ID                                      backend.WindowID
	Caps                                    backend.Caps
	Width, Height, Scale                    float32
	Theme                                   theme.Theme
	Display                                 backend.DisplayInfo
	Position                                geom.Point
	Inset                                   geom.Edges
	Transparency                            float32
	Visible, DisplayKnown, PositionKnown    bool
	Overlay, Left, Backdrop, Alpha, AppMenu bool
}

// Queue belongs to one platform. Only native commands can be enqueued.
type Queue struct {
	mu   sync.Mutex
	jobs []func()
}

// Drain runs on the window system thread, including in nested modal loops.
func (q *Queue) Drain() {
	for {
		q.mu.Lock()
		if len(q.jobs) == 0 {
			q.mu.Unlock()
			return
		}
		job := q.jobs[0]
		q.jobs[0] = nil
		q.jobs = q.jobs[1:]
		q.mu.Unlock()
		job()
	}
}

// Waker makes the owning thread service its private command queue.
type Waker interface {
	// Wake requests a queue drain from any goroutine without waiting.
	Wake()
}

// Commands binds a native window to its platform queue during CreateWindow.
type Commands struct {
	n       Native
	q       *Queue
	wake    Waker
	surface handle.Surface
	ticks   TickSource
	facts   atomic.Pointer[Facts]
	closed  bool
}

var _ Window = (*Commands)(nil)

// Bind samples the initial state and installs the display clock on the app thread.
func Bind(n Native, q *Queue, wake Waker, target Target) *Commands {
	w := &Commands{n: n, q: q, wake: wake, surface: n.NativeSurface()}
	w.ticks = n.DisplayTicks(target)
	w.sample()
	return w
}

func (w *Commands) post(job func()) {
	q := w.q
	q.mu.Lock()
	first := len(q.jobs) == 0
	q.jobs = append(q.jobs, job)
	q.mu.Unlock()
	if first {
		w.wake.Wake()
	}
}

func (w *Commands) sample() {
	if w.closed {
		return
	}
	n := w.n
	f := Facts{ID: n.ID(), Visible: n.Visible()}
	f.Width, f.Height, f.Scale = n.Size()
	f.Caps = n.Capabilities()
	if v, ok := n.(backend.Reporter); ok {
		f.Theme = v.Theme()
		f.Display, f.DisplayKnown = v.Display()
		f.Overlay, f.Left, f.Inset = v.HasOverlayControls(), v.ControlsOnLeft(), v.SafeInset()
	} else {
		f.Theme = theme.Theme{SystemScheme: n.ColorScheme()}.Normalized()
	}
	f.AppMenu = f.Caps.Has(backend.CapAppMenu)
	if v, ok := n.(backend.Positioner); ok {
		f.Position, f.PositionKnown = v.Position()
	}
	f.Backdrop = n.BackdropActive()
	f.Alpha = n.NeedsAlphaSurface()
	w.facts.Store(&f)
}

// Facts reads the published window state.
func (w *Commands) Facts() Facts { return *w.facts.Load() }

// NativeSurface reads the immutable drawing target.
func (w *Commands) NativeSurface() handle.Surface { return w.surface }

// Ticks returns the bound clock.
func (w *Commands) Ticks() TickSource { return w.ticks }

// Present bypasses native commands and follows the platform's presentation policy.
func (w *Commands) Present(f Frame, done func(error)) { w.n.Present(f, done) }

// PublishCaps preserves the watcher's snapshot even when several changes
// are queued before the next poll.
func (w *Commands) PublishCaps(caps backend.Caps, done func()) {
	w.post(func() {
		if w.closed {
			return
		}
		f := w.Facts()
		f.Caps = caps
		f.AppMenu = caps.Has(backend.CapAppMenu)
		w.facts.Store(&f)
		done()
	})
}

// Sync: any goroutine; runs on the window system's thread; never waits.
func (w *Commands) Sync(done func()) {
	w.post(func() { w.sample(); done() })
}

func (w *Commands) change(fn func(), done func()) {
	w.post(func() {
		if !w.closed {
			fn()
			w.sample()
		}
		done()
	})
}

// Show: any goroutine; runs on the window system's thread; never waits.
func (w *Commands) Show(done func()) { w.change(w.n.Show, done) }

// Hide: any goroutine; runs on the window system's thread; never waits.
func (w *Commands) Hide(done func()) { w.change(w.n.Hide, done) }

// Close: any goroutine; runs on the window system's thread; never waits.
func (w *Commands) Close(done func()) {
	w.post(func() {
		if !w.closed {
			w.closed = true
			w.n.Close()
		}
		done()
	})
}

// ShowAtScreen: any goroutine; runs on the window system's thread; never waits.
func (w *Commands) ShowAtScreen(p geom.Point, done func(bool)) {
	w.post(func() {
		if w.closed || !w.Facts().Caps.Has(backend.CapScreenCoords) {
			done(false)
			return
		}
		w.n.ShowAtScreen(p)
		w.sample()
		done(true)
	})
}

// ShowAnchored: any goroutine; runs on the window system's thread; never waits.
func (w *Commands) ShowAnchored(a Anchor, done func()) {
	w.change(func() { w.n.ShowAnchored(a.Rect, a.Known) }, done)
}

func (w *Commands) answer(capability backend.Caps, run func() bool, done func(bool)) {
	w.post(func() {
		result := !w.closed && w.Facts().Caps.Has(capability) && run()
		w.sample()
		done(result)
	})
}

// PlaceChild: any goroutine; runs on the window system's thread; never waits.
func (w *Commands) PlaceChild(p Placement, done func(bool)) {
	w.post(func() {
		allowed := !w.closed && w.Facts().Caps.Has(backend.CapChildPopupWindow)
		placed := allowed && w.n.PlacePopup(p)
		w.sample()
		done(placed)
	})
}

// MapPoint: any goroutine; runs on the window system's thread; never waits.
func (w *Commands) MapPoint(p geom.Point, done func(geom.Point, bool)) {
	w.post(func() {
		if w.closed || !w.Facts().Caps.Has(backend.CapScreenCoords) {
			done(geom.Point{}, false)
			return
		}
		done(w.n.ClientToScreen(p.X, p.Y))
	})
}

func send[T any](w *Commands, run func(T)) {
	w.post(func() {
		if v, ok := w.n.(T); ok && !w.closed {
			run(v)
		}
	})
}

// SetTitle: any goroutine; runs on the window system's thread; never waits.
func (w *Commands) SetTitle(s string) { send(w, func(n Native) { n.SetTitle(s) }) }

// SetCursor: any goroutine; runs on the window system's thread; never waits.
func (w *Commands) SetCursor(c backend.Cursor) { send(w, func(n Native) { n.SetCursor(c) }) }

// SetCanvasColor: any goroutine; runs on the window system's thread; never waits.
func (w *Commands) SetCanvasColor(c backend.Color) {
	send(w, func(v Native) { v.SetCanvasColor(c) })
}

// SetAppMenu: any goroutine; runs on the window system's thread; never waits.
func (w *Commands) SetAppMenu(m menu.Menu) {
	m = m.Clone()
	w.post(func() {
		if !w.closed {
			w.n.SetAppMenu(m)
		}
	})
}

// ShowContextMenu: any goroutine; runs on the window system's thread; never waits.
func (w *Commands) ShowContextMenu(m menu.Menu, p geom.Point, done func(bool)) {
	m = m.Clone()
	w.answer(backend.CapContextMenu, func() bool { return w.n.ShowContextMenu(m, p.X, p.Y) }, done)
}

// ShowWindowMenu: any goroutine; runs on the window system's thread; never waits.
func (w *Commands) ShowWindowMenu(p geom.Point, done func(bool)) {
	w.answer(backend.CapWindowMenu, func() bool { return w.n.ShowWindowMenu(p.X, p.Y) }, done)
}

// SetBackdrop: any goroutine; runs on the window system's thread; never waits.
func (w *Commands) SetBackdrop(b theme.Backdrop, done func(bool)) {
	w.answer(backend.CapBackdrop, func() bool { return w.n.SetBackdrop(b) }, done)
}

// SetTransparency: any goroutine; runs on the window system's thread; never waits.
func (w *Commands) SetTransparency(t float32, done func(bool)) {
	w.answer(backend.CapOpacity, func() bool { return w.n.SetTransparency(t) }, done)
}

// SetTitleBarStyle: any goroutine; runs on the window system's thread; never waits.
func (w *Commands) SetTitleBarStyle(s backend.TitleBarStyle, done func(bool)) {
	w.answer(backend.CapTitleBar, func() bool { return w.n.SetTitleBarStyle(s) }, done)
}

// StartOutboundDrag: any goroutine; runs on the window system's thread; never waits.
func (w *Commands) StartOutboundDrag(req backend.OutboundDrag, done func(backend.DragEffect)) {
	req.Items = slices.Clone(req.Items)
	w.post(func() {
		if w.closed || !w.Facts().Caps.Has(backend.CapOutboundDrag) {
			done(backend.DragEffectNone)

			return
		}

		w.n.StartOutboundDrag(req, done)
	})
}

// UpdateAccessibility: any goroutine; runs on the window system's thread; never waits.
func (w *Commands) UpdateAccessibility(tree a11y.Tree) {
	tree = tree.Clone()
	w.post(func() {
		if !w.closed && w.Facts().Caps.Has(backend.CapAccessibility) {
			w.n.UpdateAccessibility(tree)
		}
	})
}

// AnnounceAccessibility: any goroutine; runs on the window system's thread; never waits.
func (w *Commands) AnnounceAccessibility(msg a11y.Announcement) {
	w.post(func() {
		if !w.closed && w.Facts().Caps.Has(backend.CapAccessibility) {
			w.n.AnnounceAccessibility(msg)
		}
	})
}

// SetColorSchemePreference: any goroutine; runs on the window system's thread; never waits.
func (w *Commands) SetColorSchemePreference(p theme.Preference) {
	send(w, func(v backend.Themer) { v.SetColorSchemePreference(p) })
}

// SetControlRegions: any goroutine; runs on the window system's thread; never waits.
func (w *Commands) SetControlRegions(r []backend.ControlRegion) {
	r = slices.Clone(r)
	send(w, func(v backend.ControlRegionSetter) { v.SetControlRegions(r) })
}

// SetIMECaretRect queues the anchor on the window system's thread without waiting.
func (w *Commands) SetIMECaretRect(c backend.IMECaret) {
	w.post(func() {
		if !w.closed && w.Facts().Caps.Has(backend.CapIME) {
			w.n.SetIMECaretRect(c)
		}
	})
}

// SetContentSize: any goroutine; runs on the window system's thread; never waits.
func (w *Commands) SetContentSize(x, y float32) {
	w.post(func() {
		if !w.closed {
			w.n.SetContentSize(x, y)
		}
	})
}

// SetSizeLimits: any goroutine; runs on the window system's thread; never waits.
func (w *Commands) SetSizeLimits(a, b, c, d float32) {
	send(w, func(v backend.Resizer) { v.SetSizeLimits(a, b, c, d) })
}

// SetPosition: any goroutine; runs on the window system's thread; never waits.
func (w *Commands) SetPosition(x, y float32) {
	send(w, func(v backend.Positioner) { v.SetPosition(x, y) })
}

// StartResize: any goroutine; runs on the window system's thread; never waits.
func (w *Commands) StartResize(edge backend.ResizeEdge) {
	send(w, func(v backend.Dragger) { v.StartResize(edge) })
}

// Display: any goroutine; runs on the window system's thread; never waits.
func (w *Commands) Display(a Action, done func(bool)) {
	capability := backend.CapWindowState
	if a == EnterFullscreen || a == LeaveFullscreen {
		capability = backend.CapFullscreen
	}
	w.answer(capability, func() bool {
		switch a {
		case EnterFullscreen, LeaveFullscreen:
			w.n.SetFullscreen(a == EnterFullscreen)
		case Maximize:
			w.n.Maximize()
		case Minimize:
			w.n.Minimize()
		case Restore:
			w.n.Restore()
		default:
			return false
		}
		return true
	}, done)
}

// Do: any goroutine; runs on the window system's thread; never waits.
func (w *Commands) Do(a Action) {
	switch a {
	case Center:
		send(w, backend.Positioner.Center)
	case Pin, Unpin:
		w.post(func() {
			if !w.closed {
				w.n.SetPinned(a == Pin)
			}
		})
	case AllowResize, PreventResize:
		send(w, func(v backend.Resizer) { v.SetResizable(a == AllowResize) })
	case Float, Unfloat:
		send(w, func(v backend.Floater) { v.SetAlwaysOnTop(a == Float) })
	case Focus:
		send(w, backend.Activator.Focus)
	case Attention:
		send(w, backend.Activator.RequestAttention)
	case Drag:
		send(w, backend.Dragger.StartDrag)
	}
}
