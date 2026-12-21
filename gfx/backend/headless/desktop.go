package headless

import (
	"sync"
	"sync/atomic"
	"time"

	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/menu"
	"github.com/masterkeysrd/kite/core/theme"
	"github.com/masterkeysrd/kite/core/tray"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/internal/gfx/platform"
	"github.com/masterkeysrd/kite/internal/gpu/gputest"
)

// Driver is a copyable handle for one simulated desktop. Its methods are safe
// from test goroutines. Attach it through Config before starting the backend.
type Driver struct{ app *desktop }

// DriverConfig controls the test clock and display pacing.
type DriverConfig struct {
	// Start freezes the clock at this instant until Advance. Zero uses real time.
	Start time.Time
	// ManualTicks disables automatic display refreshes.
	ManualTicks bool
}

// NewDriver creates independent test controls before backend construction.
func NewDriver(cfg DriverConfig) Driver {
	return Driver{app: &desktop{now: cfg.Start, manual: cfg.ManualTicks,
		wake: make(chan struct{}, 1), opened: make(chan *Window, 64), running: make(chan struct{})}}
}

// EnablePopupWindows enables child placement for subsequently opened windows.
func (d Driver) EnablePopupWindows() {
	d.app.mu.Lock()
	d.app.popupWindows = true
	d.app.mu.Unlock()
}

// HostAppMenu makes every window opened afterwards report that the OS hosts
// its application menu (like the macOS menu bar) and record it in
// [Window.AppMenu].
func (d Driver) HostAppMenu() {
	d.app.mu.Lock()
	d.app.hostAppMenu = true
	d.app.mu.Unlock()
}

// AppMenuHostAbsent makes every window opened afterwards able to hand its
// application menu to the OS, but start without a host to take it, like KDE
// before its Global Menu registrar runs. Use [Window.SetAppMenuHost] to
// start and stop the host while the window is open.
func (d Driver) AppMenuHostAbsent() {
	d.app.mu.Lock()
	d.app.menuTarget = true
	d.app.hostAppMenu = false
	d.app.mu.Unlock()
}

// NoWindowPosition makes every window opened afterwards behave like a Wayland
// window: the app can neither place it nor read where it is.
func (d Driver) NoWindowPosition() {
	d.app.mu.Lock()
	d.app.hide |= backend.CapWindowPosition
	d.app.mu.Unlock()
}

// NoWindowManagement makes every window opened afterwards behave like a
// backend with no window management: the app cannot size, place, maximize,
// minimize, fullscreen, float or focus it, and cannot read any of that.
func (d Driver) NoWindowManagement() {
	d.app.mu.Lock()
	d.app.hide |= frameCaps
	d.app.mu.Unlock()
}

// NoWindowManagementIn is [Driver.NoWindowManagement] for the windows
// opened with the given title only, so one app can mix backends with and
// without window management.
func (d Driver) NoWindowManagementIn(title string) {
	d.app.mu.Lock()
	d.app.hideByTitle = setCaps(d.app.hideByTitle, title, frameCaps)
	d.app.mu.Unlock()
}

// NativeOpacityIn makes the windows opened with the given title apply
// whole-window opacity natively, as most desktop backends do. Other windows
// keep the client-side fade.
func (d Driver) NativeOpacityIn(title string) {
	d.app.mu.Lock()
	if d.app.nativeOpacity == nil {
		d.app.nativeOpacity = make(map[string]bool)
	}
	d.app.nativeOpacity[title] = true
	d.app.mu.Unlock()
}

func setCaps(m map[string]backend.Caps, title string, c backend.Caps) map[string]backend.Caps {
	if m == nil {
		m = make(map[string]backend.Caps)
	}
	m[title] |= c

	return m
}

// BindTray makes the next tray the app opens use t, for example a
// [tray.MemoryTray] the test keeps a reference to. Without it every opened
// tray is a fresh [tray.MemoryTray].
func (d Driver) BindTray(t tray.Tray) {
	d.app.mu.Lock()
	d.app.nextTrays = append(d.app.nextTrays, t)
	d.app.mu.Unlock()
}

// Opened receives each window and panel as the app opens it.
func (d Driver) Opened() <-chan *Window { return d.app.opened }

// Running closes when the app first polls the platform. From the test
// goroutine, wait on Opened for individual surfaces created by OnStart.
func (d Driver) Running() <-chan struct{} { return d.app.running }

// Windows returns every window and panel opened so far, in opening order.
func (d Driver) Windows() []*Window {
	d.app.mu.Lock()
	defer d.app.mu.Unlock()

	return append([]*Window(nil), d.app.windows...)
}

// ClosedWindows snapshots native windows in teardown order from any goroutine.
func (d Driver) ClosedWindows() []*Window {
	d.app.mu.Lock()
	defer d.app.mu.Unlock()

	return append([]*Window(nil), d.app.closed...)
}

// Trays returns every tray opened so far, in opening order.
func (d Driver) Trays() []tray.Tray {
	d.app.mu.Lock()
	defer d.app.mu.Unlock()

	return append([]tray.Tray(nil), d.app.trays...)
}

type desktop struct {
	cfg          Config
	now          time.Time
	manual       bool
	jobs         []func()
	events       []backend.RawEvent
	loops        tracker
	mu           sync.Mutex
	windows      []*Window
	closed       []*Window
	uploads      []AtlasSlot
	trays        []tray.Tray
	nextTrays    []tray.Tray
	hostAppMenu  bool
	popupWindows bool
	globalMenu   menu.Menu
	// menuTarget makes windows application menu targets even when no host is
	// present at open time.
	menuTarget  bool
	hide        backend.Caps
	hideByTitle map[string]backend.Caps
	// nativeOpacity holds the titles of windows that apply opacity natively.
	nativeOpacity map[string]bool
	outbound      []*outboundDrag
	access        accessibility
	wake          chan struct{}
	announced     int
	opened        chan *Window
	running       chan struct{}
	runOnce       sync.Once
}

func (a *desktop) Start(backend.StartOptions) error { return nil }
func (a *desktop) Close() {
	for _, w := range a.windows {
		w.stop()
	}
}
func (a *desktop) CreateWindow(
	opts backend.WindowOptions,
	in backend.Inbox,
	target platform.Target,
) (platform.Window, error) {
	w := &Window{
		id:     backend.NewWindowID(),
		app:    a,
		in:     in,
		opts:   opts,
		width:  opts.Width,
		height: opts.Height,
		title:  opts.Title,

		resizable: opts.Resizable,
		minW:      opts.MinWidth,
		minH:      opts.MinHeight,
		onTop:     opts.AlwaysOnTop,
	}

	if a.cfg.GPU == GPURecord && a.cfg.KeepLast {
		w.frames = new(gputest.Recorder)
	}
	w.scale = a.cfg.ScaleFactor
	if w.scale <= 0 {
		w.scale = 1
	}
	if a.manual {
		w.ticks.Bind(target)
	} else {
		w.ticks.Init(target, 60)
	}
	a.mu.Lock()
	a.windows = append(a.windows, w)
	hosted := a.hostAppMenu
	hide := a.hide | a.hideByTitle[opts.Title]
	opacity := a.nativeOpacity[opts.Title]
	caps := a.cfg.Caps | backend.CapOutboundDrag | backend.CapAccessibility
	if a.popupWindows {
		caps |= backend.CapChildPopupWindow
	}
	if opacity {
		caps |= backend.CapOpacity
	}
	w.caps.Store(uint64(caps &^ hide))
	w.menuTarget = a.menuTarget || hosted || caps.Has(backend.CapAppMenu)
	w.appMenuHost.Store(hosted || !a.menuTarget && caps.Has(backend.CapAppMenu))
	a.mu.Unlock()
	a.Wake()
	if w.Capabilities().Has(backend.CapWindowState) {
		pos, known := w.Position()
		w.emit(&backend.RawWindowStateEvent{
			State: backend.DisplayStateNormal, Position: pos, PositionKnown: known,
		})
	}

	return &native{w}, nil
}

// SupportsTray reports true: the desktop always has a tray.
func (a *desktop) SupportsTray() bool { return true }

// OpenTray hands out the next queued tray, or an in-memory one.
func (a *desktop) OpenTray() (tray.Tray, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	var t tray.Tray
	if len(a.nextTrays) > 0 {
		t, a.nextTrays = a.nextTrays[0], a.nextTrays[1:]
	} else {
		t = tray.NewMemoryTray()
	}
	a.trays = append(a.trays, t)

	return t, nil
}

// Wake interrupts PollEvents from any goroutine, coalescing pending wakeups.
func (a *desktop) Wake() {
	select {
	case a.wake <- struct{}{}:
	default:
	}
}

// PollEvents waits for a wake or deadline on the app thread, runs queued
// commands in order and returns application events only.
func (a *desktop) PollEvents(until time.Time, buf []backend.RawEvent) []backend.RawEvent {
	for a.announced < len(a.windows) {
		select {
		case a.opened <- a.windows[a.announced]:
		default:
		}
		a.announced++
	}
	a.runOnce.Do(func() { close(a.running) })
	if wait := time.Until(until); !until.IsZero() && wait > 0 {
		timer := time.NewTimer(wait)
		select {
		case <-a.wake:
		case <-timer.C:
		}
		timer.Stop()
	}
	select {
	case <-a.wake:
	default:
	}
	a.drain()
	a.mu.Lock()
	buf = append(buf, a.events...)
	a.events = nil
	a.mu.Unlock()

	return buf
}

// Window is a window or panel opened on a [Driver]. Its methods are
// safe to call from any goroutine.
type Window struct {
	id   backend.WindowID
	app  *desktop
	in   backend.Inbox
	opts backend.WindowOptions

	mu                    sync.Mutex
	title                 string
	width, height         float32
	visible               bool
	pinned                bool
	caret                 backend.IMECaret
	anchor                geom.Rect
	hasAnchor             bool
	shows, anchors, sizes int
	appMenu               menu.Menu
	native                *NativeMenu
	contextMenus          int
	closed                atomic.Bool
	menuTarget            bool
	appMenuHost           atomic.Bool

	resizable          bool
	minW, minH         float32
	maxW, maxH         float32
	pos                geom.Point
	onTop              bool
	fullscreen         bool
	preFullW, preFullH float32
	maximized          bool
	minimized          bool
	focusCalls         int
	attentionCalls     int

	framesMu     sync.Mutex
	nextFrame    chan struct{}
	draws        int
	hiddenDraws  int
	frames       *gputest.Recorder
	caps         atomic.Uint64
	scale        float32
	ticks        platform.Refresh
	transparency float32
}

// HiddenFrameCount returns the number of GPURecord draws while hidden, from any goroutine.
func (w *Window) HiddenFrameCount() int {
	w.framesMu.Lock()
	defer w.framesMu.Unlock()

	return w.hiddenDraws
}

func (w *Window) enqueue(job func()) { w.app.enqueue(job) }

// Capabilities returns the latest simulated platform features.
func (w *Window) Capabilities() backend.Caps {
	caps := backend.Caps(w.caps.Load()) &^ (backend.CapAppMenu | backend.CapCapture)
	if w.appMenuHost.Load() {
		caps |= backend.CapAppMenu
	}
	if w.app.cfg.GPU == GPUOffscreen {
		caps |= backend.CapCapture
	}

	return caps
}

// PlaceChild maps a child on the backend thread when its parent is available.
func (w *Window) PlaceChild(_ platform.Placement, done func(bool)) {
	w.enqueue(func() {
		ok := w.opts.Parent != nil && !w.closed.Load() &&
			w.Capabilities().Has(backend.CapChildPopupWindow)
		if ok {
			w.show()
		}
		done(ok)
	})
}

// ContextMenuCount reports accepted native menu requests from any goroutine.
func (w *Window) ContextMenuCount() int {
	w.mu.Lock()
	defer w.mu.Unlock()

	return w.contextMenus
}

// OpenedWithAppMenu reports from any goroutine whether creation supplied a menu.
func (w *Window) OpenedWithAppMenu() bool { return w.opts.AppMenu != nil }

// Backdrop returns the requested initial backdrop from any goroutine.
func (w *Window) Backdrop() theme.Backdrop { return w.opts.Backdrop }

// ShowContextMenu retains the OS snapshot until selection or dismissal.
func (w *Window) ShowContextMenu(m menu.Menu, at geom.Point, done func(bool)) {
	w.enqueue(func() {
		if !w.Capabilities().Has(backend.CapContextMenu) || w.closed.Load() {
			done(false)

			return
		}
		w.mu.Lock()
		w.contextMenus++
		prev := w.native
		w.native = &NativeMenu{m.Clone(), at, done}
		w.mu.Unlock()
		if prev != nil {
			prev.done(true)
		}
	})
}

// FrameCount returns how many frames the window has drawn.
func (w *Window) FrameCount() int {
	w.framesMu.Lock()
	defer w.framesMu.Unlock()

	return w.draws
}

// ID returns the window's identity within the headless backend.
func (w *Window) ID() backend.WindowID { return w.id }

// Theme reports the theme of the color scheme the simulated window runs in.
func (w *Window) Theme() theme.Theme {
	return theme.Theme{SystemScheme: w.ColorScheme()}.Normalized()
}

// HasOverlayControls reports false: a simulated window has no native controls.
func (w *Window) HasOverlayControls() bool { return false }

// ControlsOnLeft reports false: a simulated window has no native controls.
func (w *Window) ControlsOnLeft() bool { return false }

// SafeInset returns the zero value: a simulated window has no native chrome.
func (w *Window) SafeInset() geom.Edges { return geom.Edges{} }

// fakeDisplay is the monitor every simulated window reports.
var fakeDisplay = backend.DisplayInfo{
	Bounds:   geom.Rect{Size: geom.Size{Width: 1920, Height: 1080}},
	WorkArea: geom.Rect{Size: geom.Size{Width: 1920, Height: 1040}},
	Scale:    1,
}

// SetContentSize resizes the content area and reports the new size to the app
// as the OS would.
func (w *Window) SetContentSize(width, height float32) {
	w.mu.Lock()
	w.width, w.height = width, height
	w.sizes++
	w.mu.Unlock()
	w.reportResize()
}

// SetSizeLimits records the content size limits.
func (w *Window) SetSizeLimits(minWidth, minHeight, maxWidth, maxHeight float32) {
	w.mu.Lock()
	w.minW, w.minH, w.maxW, w.maxH = minWidth, minHeight, maxWidth, maxHeight
	w.mu.Unlock()
}

// SetResizable records whether the user may resize the window.
func (w *Window) SetResizable(resizable bool) {
	w.mu.Lock()
	w.resizable = resizable
	w.mu.Unlock()
}

// Position returns the window position.
func (w *Window) Position() (geom.Point, bool) {
	w.mu.Lock()
	defer w.mu.Unlock()

	return w.pos, w.Capabilities().Has(backend.CapWindowPosition)
}

// SetPosition moves the window.
func (w *Window) SetPosition(x, y float32) {
	w.mu.Lock()
	w.pos = geom.Point{X: x, Y: y}
	w.mu.Unlock()
}

// Center moves the window to the middle of the fake monitor's work area.
func (w *Window) Center() {
	w.mu.Lock()
	area := fakeDisplay.WorkArea
	w.pos = geom.Point{
		X: area.Origin.X + (area.Size.Width-w.width)/2,
		Y: area.Origin.Y + (area.Size.Height-w.height)/2,
	}
	w.mu.Unlock()
}

// Display returns the fake monitor.
func (w *Window) Display() (backend.DisplayInfo, bool) { return fakeDisplay, true }

// SetAlwaysOnTop records whether the window floats above others.
func (w *Window) SetAlwaysOnTop(onTop bool) {
	w.mu.Lock()
	w.onTop = onTop
	w.mu.Unlock()
}

// SetFullscreen enters or leaves fullscreen. Entering resizes the content to
// the fake monitor; leaving restores the previous size.
func (w *Window) SetFullscreen(fullscreen bool, done func(bool)) {
	w.displayCommand(backend.CapFullscreen, func() {
		w.setFullscreen(fullscreen)
	}, done)
}

func (w *Window) setFullscreen(fullscreen bool) {
	w.mu.Lock()
	if w.fullscreen == fullscreen {
		w.mu.Unlock()

		return
	}
	w.fullscreen = fullscreen
	if fullscreen {
		w.preFullW, w.preFullH = w.width, w.height
		w.width, w.height = fakeDisplay.Bounds.Size.Width, fakeDisplay.Bounds.Size.Height
	} else {
		w.width, w.height = w.preFullW, w.preFullH
	}
	w.mu.Unlock()
	w.reportResize()
}

// Fullscreen reports whether the window is fullscreen.
func (w *Window) Fullscreen() bool {
	w.mu.Lock()
	defer w.mu.Unlock()

	return w.fullscreen
}

func (w *Window) displayCommand(capability backend.Caps, apply func(), done func(bool)) {
	w.enqueue(func() {
		if w.closed.Load() || !w.Capabilities().Has(capability) {
			done(false)

			return
		}
		apply()
		var flags backend.DisplayFlags
		if w.Minimized() {
			flags |= backend.DisplayMinimized
		}
		if w.Maximized() {
			flags |= backend.DisplayMaximized
		}
		if w.Fullscreen() {
			flags |= backend.DisplayFullscreen
		}
		pos, known := w.Position()
		w.emit(&backend.RawWindowStateEvent{
			State: backend.DisplayStateOf(flags), Position: pos, PositionKnown: known,
		})
		done(true)
	})
}

// Maximize maximizes the window on the polling thread.
func (w *Window) Maximize(done func(bool)) {
	w.displayCommand(backend.CapWindowState, func() {
		w.mu.Lock()
		w.maximized, w.minimized = true, false
		w.mu.Unlock()
	}, done)
}

// Minimize iconifies the window on the polling thread.
func (w *Window) Minimize(done func(bool)) {
	w.displayCommand(backend.CapWindowState, func() {
		w.mu.Lock()
		w.minimized = true
		w.mu.Unlock()
	}, done)
}

// Restore returns the window to its normal state on the polling thread.
func (w *Window) Restore(done func(bool)) {
	w.displayCommand(backend.CapWindowState, func() {
		w.mu.Lock()
		w.maximized, w.minimized = false, false
		w.mu.Unlock()
	}, done)
}

// Maximized reports whether the window is maximized.
func (w *Window) Maximized() bool {
	w.mu.Lock()
	defer w.mu.Unlock()

	return w.maximized
}

// Minimized reports whether the window is iconified.
func (w *Window) Minimized() bool {
	w.mu.Lock()
	defer w.mu.Unlock()

	return w.minimized
}

// Focus counts the focus request.
func (w *Window) Focus() {
	w.mu.Lock()
	w.focusCalls++
	w.mu.Unlock()
}

// RequestAttention counts the attention request.
func (w *Window) RequestAttention() {
	w.mu.Lock()
	w.attentionCalls++
	w.mu.Unlock()
}

// FocusRequests returns how many times the app asked for keyboard focus.
func (w *Window) FocusRequests() int {
	w.mu.Lock()
	defer w.mu.Unlock()

	return w.focusCalls
}

// AttentionRequests returns how many times the app asked for attention.
func (w *Window) AttentionRequests() int {
	w.mu.Lock()
	defer w.mu.Unlock()

	return w.attentionCalls
}

// SizeLimits returns the content size limits the app last applied; a zero
// value means no limit.
func (w *Window) SizeLimits() (minWidth, minHeight, maxWidth, maxHeight float32) {
	w.mu.Lock()
	defer w.mu.Unlock()

	return w.minW, w.minH, w.maxW, w.maxH
}

// AlwaysOnTop reports whether the app floated the window above others.
func (w *Window) AlwaysOnTop() bool {
	w.mu.Lock()
	defer w.mu.Unlock()

	return w.onTop
}

func (w *Window) reportResize() {
	w.mu.Lock()
	width, height, scale := w.width, w.height, w.scale
	w.mu.Unlock()
	w.emit(&backend.RawResizeEvent{Width: width, Height: height, Scale: scale})
}

func (w *Window) emit(raw backend.RawEvent) {
	if w.in != nil {
		w.in.Post(raw)
	}
}

const frameCaps = backend.CapWindowSize | backend.CapWindowPosition | backend.CapDisplay |
	backend.CapAlwaysOnTop | backend.CapFullscreen | backend.CapWindowState |
	backend.CapActivation

// Title returns the window title.
func (w *Window) Title() string {
	w.mu.Lock()
	defer w.mu.Unlock()

	return w.title
}

// Panel reports whether the app opened this surface as a floating panel.
func (w *Window) Panel() bool { return w.opts.Role == backend.WindowRolePanel }

// Frameless reports whether the surface was opened without native chrome.
func (w *Window) Frameless() bool { return w.opts.Frameless }

// Resizable reports whether the user may resize the surface.
func (w *Window) Resizable() bool {
	w.mu.Lock()
	defer w.mu.Unlock()

	return w.resizable
}

// Dimensions returns the content size in logical points.
func (w *Window) Dimensions() (width, height float32) {
	w.mu.Lock()
	defer w.mu.Unlock()

	return w.width, w.height
}

// Closed reports whether the platform closed the window.
func (w *Window) Closed() bool { return w.closed.Load() }

// Visible reports whether the surface is shown.
func (w *Window) Visible() bool {
	w.mu.Lock()
	defer w.mu.Unlock()

	return w.visible
}

// Pinned reports whether the panel is pinned open.
func (w *Window) Pinned() bool {
	w.mu.Lock()
	defer w.mu.Unlock()

	return w.pinned
}

// Anchor returns the tray anchor the surface was last shown against.
func (w *Window) Anchor() (geom.Rect, bool) {
	w.mu.Lock()
	defer w.mu.Unlock()

	return w.anchor, w.hasAnchor
}

// AppMenu returns the application menu the app last handed to the fake OS. It
// is only recorded after [Driver.HostAppMenu].
func (w *Window) AppMenu() menu.Menu {
	w.mu.Lock()
	defer w.mu.Unlock()

	return w.appMenu
}

// Resize reports a new size to the app as the OS would.
func (w *Window) Resize(width, height, scale float32) {
	w.mu.Lock()
	w.width, w.height, w.scale = width, height, scale
	w.mu.Unlock()
	w.emit(&backend.RawResizeEvent{Width: width, Height: height, Scale: scale})
}

// RequestClose queues a user close request from any goroutine and returns the
// current closed state. Check Closed after settling for the result of the vote.
func (w *Window) RequestClose() bool {
	w.emit(&backend.RawCloseRequestEvent{})

	return w.closed.Load()
}

// Size returns logical dimensions and device scale from any goroutine.
func (w *Window) Size() (float32, float32, float32) {
	w.mu.Lock()
	defer w.mu.Unlock()

	return w.width, w.height, w.scale
}

// SetTitle queues a title change on the pump from any goroutine.
func (w *Window) SetTitle(s string) {
	w.enqueue(func() {
		w.mu.Lock()
		w.title = s
		w.mu.Unlock()
	})
}

// ColorScheme returns the simulated light scheme from any goroutine.
func (*Window) ColorScheme() theme.Scheme { return theme.SchemeLight }
func (w *Window) show() {
	w.mu.Lock()
	w.shows++
	w.visible = true
	w.mu.Unlock()
	w.emit(&backend.RawVisibilityEvent{Visible: true})
}

// SetAppMenu records a menu on the polling thread.
func (w *Window) SetAppMenu(m menu.Menu) {
	value := m.Clone()
	w.enqueue(func() {
		w.mu.Lock()
		w.appMenu = value
		w.mu.Unlock()
		w.app.mu.Lock()
		w.app.globalMenu = value.Clone()
		w.app.mu.Unlock()
	})
}

// GlobalMenu returns the last menu published to the shared OS bar.
func (d Driver) GlobalMenu() menu.Menu {
	d.app.mu.Lock()
	defer d.app.mu.Unlock()

	return d.app.globalMenu.Clone()
}

// GainFocus sends a native focus-in event to the window loop.
func (w *Window) GainFocus() { w.emit(&backend.RawFocusEvent{Focused: true}) }

// LoseFocus sends a native focus-out event to the window loop.
func (w *Window) LoseFocus() { w.emit(&backend.RawFocusEvent{Focused: false}) }

// SetAppMenuHost simulates the OS application menu host (such as KDE's Global
// Menu registrar) appearing or disappearing while the window is open. The app
// then reads the window's capabilities again. It does nothing on windows that
// cannot hand their menu to the OS; see [Driver.HostAppMenu] and
// [Driver.AppMenuHostAbsent].
func (w *Window) SetAppMenuHost(present bool) {
	if !w.menuTarget || w.appMenuHost.Swap(present) == present {
		return
	}
	w.emit(&backend.RawCapsChangeEvent{Caps: w.Capabilities()})
}

// ShowCount returns the total placements observed from any goroutine.
func (w *Window) ShowCount() int { w.mu.Lock(); defer w.mu.Unlock(); return w.shows }

// AnchorCount returns the number of anchored shows from any goroutine.
func (w *Window) AnchorCount() int { w.mu.Lock(); defer w.mu.Unlock(); return w.anchors }

// SizeCount returns the number of content size requests from any goroutine.
func (w *Window) SizeCount() int { w.mu.Lock(); defer w.mu.Unlock(); return w.sizes }

// Role returns the immutable window role from any goroutine.
func (w *Window) Role() backend.WindowRole { return w.opts.Role }

// NonActivating reports whether this window was opened without activation.
func (w *Window) NonActivating() bool { return w.opts.NonActivating }
