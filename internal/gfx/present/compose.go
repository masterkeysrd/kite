package present

import (
	"sync"

	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/menu"
	"github.com/masterkeysrd/kite/core/theme"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/internal/gfx/platform"
)

type composed struct {
	platform.Window
	*Swapchain
}

var (
	_ backend.Window              = (*composed)(nil)
	_ platform.Target             = (*Swapchain)(nil)
	_ backend.Inbox               = (*capsInbox)(nil)
	_ backend.Reporter            = (*composed)(nil)
	_ backend.Resizer             = (*composed)(nil)
	_ backend.Positioner          = (*composed)(nil)
	_ backend.Anchorer            = (*composed)(nil)
	_ backend.Floater             = (*composed)(nil)
	_ backend.Dragger             = (*composed)(nil)
	_ backend.Activator           = (*composed)(nil)
	_ backend.Themer              = (*composed)(nil)
	_ backend.AppMenuHoster       = (*composed)(nil)
	_ backend.ControlRegionSetter = (*composed)(nil)
)

// Compose creates a hidden platform window and binds its renderer and first token.
func (r *Renderer) Compose(
	p platform.WindowSystem, options backend.WindowOptions, inbox backend.Inbox,
) (backend.Window, error) {
	sc := r.NewSwapchain()
	caps := &capsInbox{Inbox: inbox}
	native, err := p.CreateWindow(options, caps, sc)
	if err != nil || native == nil {
		return nil, err
	}
	w := &composed{native, sc}
	caps.bind(w)
	sc.owner = w
	w.Attach(w, inbox.Post)
	facts := native.Facts()
	if facts.Backdrop || facts.Alpha {
		w.requestAlpha(alphaRequest{mode: alphaTransparent, done: func(ok bool) {
			if facts.Backdrop && !ok {
				w.correctBackdrop(func(bool) {})
			}
		}})
	}
	return w, nil
}

// capsInbox retains notifications received during window creation. The
// platform publishes each native snapshot before the renderer filters it.
type capsInbox struct {
	backend.Inbox
	mu      sync.Mutex
	win     *composed
	pending []backend.Caps
}

// Post queues capability changes without delaying other input.
func (in *capsInbox) Post(raw backend.RawEvent) {
	change, ok := raw.(*backend.RawCapsChangeEvent)
	if !ok {
		in.Inbox.Post(raw)
		return
	}
	in.mu.Lock()
	defer in.mu.Unlock()
	if in.win == nil {
		in.pending = append(in.pending, change.Caps)

		return
	}
	in.publish(change.Caps)
}

func (in *capsInbox) publish(caps backend.Caps) {
	w := in.win
	w.PublishCaps(caps, func() {
		in.Inbox.Post(&backend.RawCapsChangeEvent{Caps: w.effectiveCaps(caps)})
	})
}

func (in *capsInbox) bind(win *composed) {
	in.mu.Lock()
	defer in.mu.Unlock()
	in.win = win
	for _, caps := range in.pending {
		in.publish(caps)
	}
	in.pending = nil
}

func (w *composed) DisplayTicks(platform.TickTarget) platform.TickSource {
	return w.Ticks()
}

func (w *composed) ID() backend.WindowID {
	return w.Facts().ID
}

func (w *composed) Size() (float32, float32, float32) {
	f := w.Facts()
	return f.Width, f.Height, f.Scale
}

func (w *composed) ColorScheme() theme.Scheme {
	return w.Theme().SystemScheme
}

func (w *composed) Theme() theme.Theme {
	return w.Facts().Theme
}

func (w *composed) Display() (backend.DisplayInfo, bool) {
	f := w.Facts()
	return f.Display, f.DisplayKnown
}

func (w *composed) Position() (geom.Point, bool) {
	f := w.Facts()
	return f.Position, f.PositionKnown
}
func (w *composed) HasAppMenuHost() bool     { return w.Facts().AppMenu }
func (w *composed) HasOverlayControls() bool { return w.Facts().Overlay }
func (w *composed) ControlsOnLeft() bool     { return w.Facts().Left }
func (w *composed) SafeInset() geom.Edges    { return w.Facts().Inset }

type answerSlot struct{ deliver func() }

func (w *composed) reserve() func(func()) {
	slot := new(answerSlot)
	w.mu.Lock()
	w.answers = append(w.answers, slot)
	w.mu.Unlock()
	return func(deliver func()) {
		w.mu.Lock()
		slot.deliver = deliver
		for len(w.answers) != 0 && w.answers[0].deliver != nil {
			next := w.answers[0].deliver
			w.answers[0] = nil
			w.answers = w.answers[1:]
			w.mu.Unlock()
			next()
			w.mu.Lock()
		}
		w.mu.Unlock()
	}
}

func (w *composed) ordered(done func(bool)) func(bool) {
	complete := w.reserve()
	return func(ok bool) { complete(func() { done(ok) }) }
}

func (w *composed) MapPoint(p geom.Point, done func(geom.Point, bool)) {
	complete := w.reserve()
	w.Window.MapPoint(p, func(mapped geom.Point, ok bool) {
		complete(func() { done(mapped, ok) })
	})
}

func (w *composed) ShowContextMenu(m menu.Menu, p geom.Point, done func(bool)) {
	w.Window.ShowContextMenu(m, p, w.ordered(done))
}

func (w *composed) ShowWindowMenu(p geom.Point, done func(bool)) {
	w.Window.ShowWindowMenu(p, w.ordered(done))
}

func (w *composed) SetTransparency(t float32, done func(bool)) {
	w.Window.SetTransparency(t, w.ordered(done))
}

func (w *composed) SetTitleBarStyle(s backend.TitleBarStyle, done func(bool)) {
	w.Window.SetTitleBarStyle(s, w.ordered(done))
}

func (w *composed) correctBackdrop(done func(bool)) {
	w.Window.SetBackdrop(theme.BackdropOpaque, func(bool) {
		w.inbox.Post(&backend.RawBackdropActiveEvent{Active: false})
		done(false)
	})
}

func (w *composed) StartOutboundDrag(req backend.OutboundDrag, done func(backend.DragEffect)) {
	complete := w.reserve()
	w.Window.StartOutboundDrag(req, func(effect backend.DragEffect) {
		complete(func() { done(effect) })
	})
}

func (w *composed) SetBackdrop(b theme.Backdrop, done func(bool)) {
	done = w.ordered(done)
	if !w.Capabilities().Has(backend.CapBackdrop) {
		w.Sync(func() { done(false) })
		return
	}
	w.Window.SetBackdrop(b, func(active bool) {
		mode := alphaOpaque
		if active || w.Facts().Alpha {
			mode = alphaTransparent
		}
		w.requestAlpha(alphaRequest{mode: mode, done: func(ok bool) {
			if active && !ok {
				w.correctBackdrop(done)
				return
			}
			w.Sync(func() { done(active && ok) })
		}})
	})
}

func (w *composed) SetCanvasColor(c backend.Color) {
	w.SetFrameCanvas(c)
	w.Window.SetCanvasColor(c)
}

func (w *composed) Capabilities() backend.Caps {
	return w.effectiveCaps(w.Facts().Caps)
}

func (w *composed) effectiveCaps(caps backend.Caps) backend.Caps {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.alphaKnown && !w.alphaSupported {
		caps &^= backend.CapBackdrop
	}
	return caps
}

func (w *composed) SetIMECaretRect(c backend.IMECaret) {
	w.Window.SetIMECaretRect(c)
}
func (w *composed) SetPinned(on bool) {
	if on {
		w.Do(platform.Pin)
	} else {
		w.Do(platform.Unpin)
	}
}
func (w *composed) SetResizable(on bool) {
	if on {
		w.Do(platform.AllowResize)
	} else {
		w.Do(platform.PreventResize)
	}
}
func (w *composed) SetAlwaysOnTop(on bool) {
	if on {
		w.Do(platform.Float)
	} else {
		w.Do(platform.Unfloat)
	}
}
func (w *composed) SetFullscreen(on bool, done func(bool)) {
	action := platform.LeaveFullscreen
	if on {
		action = platform.EnterFullscreen
	}
	w.Window.Display(action, w.ordered(done))
}
func (w *composed) Center()           { w.Do(platform.Center) }
func (w *composed) Focus()            { w.Do(platform.Focus) }
func (w *composed) RequestAttention() { w.Do(platform.Attention) }
func (w *composed) Maximize(done func(bool)) {
	w.Window.Display(platform.Maximize, w.ordered(done))
}
func (w *composed) Minimize(done func(bool)) {
	w.Window.Display(platform.Minimize, w.ordered(done))
}
func (w *composed) Restore(done func(bool)) {
	w.Window.Display(platform.Restore, w.ordered(done))
}
func (w *composed) StartDrag() { w.Do(platform.Drag) }

type operation func()

var _ Operation = operation(nil)

func (op operation) Apply() { op() }

func (w *composed) shown() {
	if w.role == unconfigured {
		w.awaiting = true
		return
	}
	w.Changed(Show)
}

func (w *composed) Show() {
	w.Request(Show, operation(func() {
		w.Window.Show(w.shown)
	}))
}

func (w *composed) Hide() {
	w.Request(Hide, operation(func() {
		w.Window.Hide(func() { w.Changed(Hide) })
	}))
}

func (w *composed) Close() {
	w.Request(Close, operation(func() {
		w.Window.Close(func() { w.r.windows-- })
	}))
}

func (w *composed) ShowAtScreen(p geom.Point) {
	if !w.Capabilities().Has(backend.CapScreenCoords) {
		return
	}
	w.Request(Show, operation(func() {
		w.Window.ShowAtScreen(p, func(ok bool) {
			if ok {
				w.shown()
			} else {
				w.Changed(Hide)
			}
		})
	}))
}
func (w *composed) ShowAnchored(r geom.Rect, known bool) {
	a := platform.Anchor{Rect: r, Known: known}
	w.Request(Show, operation(func() { w.Window.ShowAnchored(a, w.shown) }))
}
func (w *composed) PlaceChild(child backend.ChildPlacement, done func(bool)) {
	p := platform.Placement{
		Rect: child.Anchor, Width: child.Size.Width, Height: child.Size.Height,
		Grab:     child.Depth == 0 && child.Grab == backend.GrabAuto,
		Position: child.Placement, Offset: child.Offset, GrabRefused: child.GrabRefused,
	}
	done = w.ordered(done)
	if !w.Capabilities().Has(backend.CapChildPopupWindow) {
		w.Window.PlaceChild(p, done)
		return
	}
	place := operation(func() {
		w.Window.PlaceChild(p, func(ok bool) {
			if ok {
				w.shown()
			} else {
				w.Changed(Hide)
			}
			done(ok)
		})
	})
	w.request(request{kind: Show, op: place, cancel: func() {
		w.Sync(func() { done(false) })
	}})
}
