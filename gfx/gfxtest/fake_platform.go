package gfxtest

import (
	"sync"
	"sync/atomic"
	"time"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/menu"
	"github.com/masterkeysrd/kite/core/theme"
	"github.com/masterkeysrd/kite/core/tray"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/gfx/backend/skyglow"
	"github.com/masterkeysrd/kite/internal/testutil"
)

// FakePlatform is an in-memory stand-in for the operating system's windowing
// layer. An [gfx.App] built with [NewApp] opens its windows, panels and trays
// on it, so tests can run the whole app lifecycle deterministically and then
// inspect what the app asked the platform to do.
//
//	fp := gfxtest.NewFakePlatform()
//	app := gfxtest.NewApp(t, gfx.AppConfig{}, fp)
//	h := app.CreateWindow(gfx.WindowConfig{Title: "A"})
//	app.OnStart(func(ctx context.Context) error {
//		_, err := h.Open().Await(ctx)
//		return err
//	})
//	go app.Run(ctx)
//	win := <-fp.Opened()
//
// Every window supports show, hide, resize and pinning like a panel does.
type FakePlatform struct {
	app *fakeApp
}

// NewFakePlatform returns an empty fake platform.
func NewFakePlatform() *FakePlatform {
	return &FakePlatform{app: &fakeApp{
		wake:    make(chan struct{}, 1),
		opened:  make(chan *FakeWindow, 64),
		running: make(chan struct{}),
	}}
}

// EnablePopupWindows enables child placement for subsequently opened windows.
func (p *FakePlatform) EnablePopupWindows() {
	p.app.mu.Lock()
	p.app.popupWindows = true
	p.app.mu.Unlock()
}

// HostAppMenu makes every window opened afterwards report that the OS hosts
// its application menu (like the macOS menu bar) and record it in
// [FakeWindow.AppMenu].
func (p *FakePlatform) HostAppMenu() {
	p.app.mu.Lock()
	p.app.hostAppMenu = true
	p.app.mu.Unlock()
}

// AppMenuHostAbsent makes every window opened afterwards able to hand its
// application menu to the OS, but start without a host to take it, like KDE
// before its Global Menu registrar runs. Use [FakeWindow.SetAppMenuHost] to
// start and stop the host while the window is open.
func (p *FakePlatform) AppMenuHostAbsent() {
	p.app.mu.Lock()
	p.app.menuTarget = true
	p.app.mu.Unlock()
}

// NoWindowPosition makes every window opened afterwards behave like a Wayland
// window: the app can neither place it nor read where it is.
func (p *FakePlatform) NoWindowPosition() {
	p.app.mu.Lock()
	p.app.hide |= backend.CapWindowPosition
	p.app.mu.Unlock()
}

// NoWindowManagement makes every window opened afterwards behave like a
// backend with no window management: the app cannot size, place, maximize,
// minimize, fullscreen, float or focus it, and cannot read any of that.
func (p *FakePlatform) NoWindowManagement() {
	p.app.mu.Lock()
	p.app.hide |= frameCaps
	p.app.mu.Unlock()
}

// NoWindowManagementIn is [FakePlatform.NoWindowManagement] for the windows
// opened with the given title only, so one app can mix backends with and
// without window management.
func (p *FakePlatform) NoWindowManagementIn(title string) {
	p.app.mu.Lock()
	p.app.hideByTitle = setCaps(p.app.hideByTitle, title, frameCaps)
	p.app.mu.Unlock()
}

// NativeOpacityIn makes the windows opened with the given title apply
// whole-window opacity natively, as most desktop backends do. Other windows
// keep the client-side fade.
func (p *FakePlatform) NativeOpacityIn(title string) {
	p.app.mu.Lock()
	if p.app.nativeOpacity == nil {
		p.app.nativeOpacity = make(map[string]bool)
	}
	p.app.nativeOpacity[title] = true
	p.app.mu.Unlock()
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
func (p *FakePlatform) BindTray(t tray.Tray) {
	p.app.mu.Lock()
	p.app.nextTrays = append(p.app.nextTrays, t)
	p.app.mu.Unlock()
}

// Opened receives each window and panel as the app opens it.
func (p *FakePlatform) Opened() <-chan *FakeWindow { return p.app.opened }

// Running is closed once the app has opened and wired every surface and
// entered the platform event loop. Wait on it before calling live setters
// from the test goroutine.
func (p *FakePlatform) Running() <-chan struct{} { return p.app.running }

// Windows returns every window and panel opened so far, in opening order.
func (p *FakePlatform) Windows() []*FakeWindow {
	p.app.mu.Lock()
	defer p.app.mu.Unlock()
	return append([]*FakeWindow(nil), p.app.windows...)
}

// Trays returns every tray opened so far, in opening order.
func (p *FakePlatform) Trays() []tray.Tray {
	p.app.mu.Lock()
	defer p.app.mu.Unlock()
	return append([]tray.Tray(nil), p.app.trays...)
}

type fakeApp struct {
	loops        loopSet
	calls        testutil.FIFO
	mu           sync.Mutex
	windows      []*FakeWindow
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
	wake          chan struct{}
	announced     int
	opened        chan *FakeWindow
	running       chan struct{}
	runOnce       sync.Once
}

var (
	_ backend.Backend     = (*fakeApp)(nil)
	_ backend.TrayService = (*fakeApp)(nil)
)

// Traits returns the conventions of the machine the test runs on.
func (a *fakeApp) Traits() backend.Traits { return skyglow.DefaultTraits() }

// Close does nothing: the fake holds no OS resources.
func (a *fakeApp) Close() error { return nil }

// Start accepts the options and does nothing: the fake has no OS to prepare.
func (a *fakeApp) Start(backend.StartOptions) error { return nil }

func (a *fakeApp) CreateWindow(
	opts backend.WindowOptions,
	in backend.Inbox,
) (backend.Window, error) {
	w := &FakeWindow{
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
	a.mu.Lock()
	a.windows = append(a.windows, w)
	hosted := a.hostAppMenu
	menuTarget := a.menuTarget
	hide := a.hide | a.hideByTitle[opts.Title]
	opacity := a.nativeOpacity[opts.Title]
	w.hiddenCaps = hide
	if !a.popupWindows {
		w.hiddenCaps |= backend.CapChildPopupWindow
	}
	a.mu.Unlock()
	a.Wake()
	if w.Capabilities().Has(backend.CapWindowState) {
		pos, known := w.Position()
		w.emit(&backend.RawWindowStateEvent{
			State: backend.DisplayStateNormal, Position: pos, PositionKnown: known,
		})
	}
	w.emit(&backend.RawBeginFrameEvent{Repaint: true})
	if hosted || menuTarget {
		w.appMenuHost.Store(hosted)
		return w, nil
	}
	if hide != 0 {
		return capsWindow{FakeWindow: w, hidden: hide}, nil
	}
	if opacity {
		return &opacityWindow{FakeWindow: w}, nil
	}
	return w, nil
}

// SupportsTray reports true: the fake always has a tray.
func (a *fakeApp) SupportsTray() bool { return true }

// CreateTray hands out the next queued tray, or an in-memory one.
func (a *fakeApp) CreateTray(backend.TrayOptions) (tray.Tray, error) {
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

func (a *fakeApp) Wake() {
	select {
	case a.wake <- struct{}{}:
	default:
	}
}

const fakeMaxWait = 10 * time.Millisecond

// PollEvents waits for a Wake or until, but never longer than fakeMaxWait. The
// fake has no app events: the windows post theirs to their inboxes.
func (a *fakeApp) PollEvents(until time.Time, buf []backend.RawEvent) []backend.RawEvent {
	a.calls.Drain()
	for a.announced < len(a.windows) {
		select {
		case a.opened <- a.windows[a.announced]:
		default:
		}
		a.announced++
	}
	a.runOnce.Do(func() { close(a.running) })
	if wait := min(time.Until(until), fakeMaxWait); !until.IsZero() && wait > 0 {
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
	return buf
}

// FakeWindow is a window or panel opened on a [FakePlatform]. Its methods are
// safe to call from any goroutine.
type FakeWindow struct {
	id   backend.WindowID
	app  *fakeApp
	in   backend.Inbox
	opts backend.WindowOptions

	mu            sync.Mutex
	title         string
	width, height float32
	visible       bool
	pinned        bool
	anchor        geom.Rect
	hasAnchor     bool
	appMenu       menu.Menu
	native        *nativeMenu
	closed        atomic.Bool
	appMenuHost   atomic.Bool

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

	framesMu   sync.Mutex
	frames     Recorder
	kept       bool
	hiddenCaps backend.Caps
}

func (a *fakeApp) WindowsClosed() bool { return a.calls.Empty() }

func (w *FakeWindow) enqueue(job func()) {
	w.app.calls.Push(w.app.loops.command(job), w.app.Wake)
}

// Capabilities reports what a fake window can do. The application menu
// host is stored before [FakeWindow.SetAppMenuHost] posts the change.
func (w *FakeWindow) Capabilities() backend.Caps {
	caps := backend.CapTheme | backend.CapDisplay | backend.CapWindowSize | backend.CapPanel |
		backend.CapWindowPosition | backend.CapAlwaysOnTop | backend.CapFullscreen |
		backend.CapWindowState | backend.CapActivation | backend.CapContextMenu |
		backend.CapChildPopupWindow
	if w.appMenuHost.Load() {
		caps |= backend.CapAppMenu
	}
	return caps &^ w.hiddenCaps
}

func (w *FakeWindow) MapPoint(_ geom.Point, done func(geom.Point, bool)) {
	w.enqueue(func() { done(geom.Point{}, false) })
}

func (w *FakeWindow) ShowAtScreen(geom.Point)      {}
func (w *FakeWindow) SetCanvasColor(backend.Color) {}

// PlaceChild maps a child on the backend thread when its parent is available.
func (w *FakeWindow) PlaceChild(_ backend.ChildPlacement, done func(bool)) {
	w.enqueue(func() {
		ok := w.opts.Parent != nil && !w.closed.Load() &&
			w.Capabilities().Has(backend.CapChildPopupWindow)
		if ok {
			w.show()
		}
		done(ok)
	})
}

// ShowContextMenu retains the OS snapshot until selection or dismissal.
func (w *FakeWindow) ShowContextMenu(m menu.Menu, at geom.Point, done func(bool)) {
	w.enqueue(func() {
		if !w.Capabilities().Has(backend.CapContextMenu) || w.closed.Load() {
			done(false)
			return
		}
		w.mu.Lock()
		prev := w.native
		w.native = &nativeMenu{m.Clone(), at, done}
		w.mu.Unlock()
		if prev != nil {
			prev.done(true)
		}
	})
}

func (w *FakeWindow) ShowWindowMenu(_ geom.Point, done func(bool)) {
	w.enqueue(func() { done(false) })
}
func (w *FakeWindow) SetTransparency(_ float32, done func(bool)) {
	w.enqueue(func() { done(false) })
}
func (w *FakeWindow) SetTitleBarStyle(_ backend.TitleBarStyle, done func(bool)) {
	w.enqueue(func() { done(false) })
}
func (w *FakeWindow) SetBackdrop(_ theme.Backdrop, done func(bool)) {
	w.enqueue(func() { done(false) })
}

// BeginFrame hands out the surface the window records its next frame into.
func (w *FakeWindow) BeginFrame() backend.Surface {
	w.framesMu.Lock()
	defer w.framesMu.Unlock()
	return w.frames.BeginFrame()
}

// EndFrame records the frame so tests can inspect what the window drew, and
// reports it done to the window's inbox like a backend with a renderer does.
func (w *FakeWindow) EndFrame() (backend.FrameOutcome, error) {
	w.framesMu.Lock()
	defer w.framesMu.Unlock()
	if w.frames.FrameCount() == 0 && !w.Visible() {
		w.kept = true
		return backend.FrameKept, nil
	}
	if err := w.frames.EndFrame(); err != nil {
		return backend.FrameDiscarded, err
	}
	if w.Visible() {
		w.emit(&backend.RawBeginFrameEvent{})
	}
	return backend.FrameSubmitted, nil
}

// FrameCount returns how many frames the window has drawn.
func (w *FakeWindow) FrameCount() int {
	w.framesMu.Lock()
	defer w.framesMu.Unlock()
	return w.frames.FrameCount()
}

// LastScene returns the most recently presented frame, or a zero snapshot if
// none was presented.
func (w *FakeWindow) LastScene() SceneSnapshot {
	w.framesMu.Lock()
	defer w.framesMu.Unlock()
	return w.frames.LastScene()
}

var (
	_ backend.Window     = (*FakeWindow)(nil)
	_ backend.Anchorer   = (*FakeWindow)(nil)
	_ backend.Resizer    = (*FakeWindow)(nil)
	_ backend.Positioner = (*FakeWindow)(nil)
	_ backend.Reporter   = (*FakeWindow)(nil)
	_ backend.Floater    = (*FakeWindow)(nil)
	_ backend.Activator  = (*FakeWindow)(nil)
)

// ID returns the window's identity within the fake backend.
func (w *FakeWindow) ID() backend.WindowID { return w.id }

// Theme reports the theme of the color scheme the fake window runs in.
func (w *FakeWindow) Theme() theme.Theme {
	return theme.Theme{SystemScheme: w.ColorScheme()}.Normalized()
}

// HasOverlayControls reports false: a fake window has no native controls.
func (w *FakeWindow) HasOverlayControls() bool { return false }

// ControlsOnLeft reports false: a fake window has no native controls.
func (w *FakeWindow) ControlsOnLeft() bool { return false }

// SafeInset returns the zero value: a fake window has no native chrome.
func (w *FakeWindow) SafeInset() geom.Edges { return geom.Edges{} }

// fakeDisplay is the monitor every fake window reports.
var fakeDisplay = backend.DisplayInfo{
	Bounds:   geom.Rect{Size: geom.Size{Width: 1920, Height: 1080}},
	WorkArea: geom.Rect{Size: geom.Size{Width: 1920, Height: 1040}},
	Scale:    1,
}

// SetContentSize resizes the content area and reports the new size to the app
// as the OS would.
func (w *FakeWindow) SetContentSize(width, height float32) {
	w.mu.Lock()
	w.width, w.height = width, height
	w.mu.Unlock()
	w.reportResize()
}

// SetSizeLimits records the content size limits.
func (w *FakeWindow) SetSizeLimits(minWidth, minHeight, maxWidth, maxHeight float32) {
	w.mu.Lock()
	w.minW, w.minH, w.maxW, w.maxH = minWidth, minHeight, maxWidth, maxHeight
	w.mu.Unlock()
}

// SetResizable records whether the user may resize the window.
func (w *FakeWindow) SetResizable(resizable bool) {
	w.mu.Lock()
	w.resizable = resizable
	w.mu.Unlock()
}

// Position returns the window position.
func (w *FakeWindow) Position() (geom.Point, bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.pos, w.Capabilities().Has(backend.CapWindowPosition)
}

// SetPosition moves the window.
func (w *FakeWindow) SetPosition(x, y float32) {
	w.mu.Lock()
	w.pos = geom.Point{X: x, Y: y}
	w.mu.Unlock()
}

// Center moves the window to the middle of the fake monitor's work area.
func (w *FakeWindow) Center() {
	w.mu.Lock()
	area := fakeDisplay.WorkArea
	w.pos = geom.Point{
		X: area.Origin.X + (area.Size.Width-w.width)/2,
		Y: area.Origin.Y + (area.Size.Height-w.height)/2,
	}
	w.mu.Unlock()
}

// Display returns the fake monitor.
func (w *FakeWindow) Display() (backend.DisplayInfo, bool) { return fakeDisplay, true }

// SetAlwaysOnTop records whether the window floats above others.
func (w *FakeWindow) SetAlwaysOnTop(onTop bool) {
	w.mu.Lock()
	w.onTop = onTop
	w.mu.Unlock()
}

// SetFullscreen enters or leaves fullscreen. Entering resizes the content to
// the fake monitor; leaving restores the previous size.
func (w *FakeWindow) SetFullscreen(fullscreen bool, done func(bool)) {
	w.displayCommand(backend.CapFullscreen, func() {
		w.setFullscreen(fullscreen)
	}, done)
}

func (w *FakeWindow) setFullscreen(fullscreen bool) {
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
func (w *FakeWindow) Fullscreen() bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.fullscreen
}

func (w *FakeWindow) displayCommand(capability backend.Caps, apply func(), done func(bool)) {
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
func (w *FakeWindow) Maximize(done func(bool)) {
	w.displayCommand(backend.CapWindowState, func() {
		w.mu.Lock()
		w.maximized, w.minimized = true, false
		w.mu.Unlock()
	}, done)
}

// Minimize iconifies the window on the polling thread.
func (w *FakeWindow) Minimize(done func(bool)) {
	w.displayCommand(backend.CapWindowState, func() {
		w.mu.Lock()
		w.minimized = true
		w.mu.Unlock()
	}, done)
}

// Restore returns the window to its normal state on the polling thread.
func (w *FakeWindow) Restore(done func(bool)) {
	w.displayCommand(backend.CapWindowState, func() {
		w.mu.Lock()
		w.maximized, w.minimized = false, false
		w.mu.Unlock()
	}, done)
}

// Maximized reports whether the window is maximized.
func (w *FakeWindow) Maximized() bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.maximized
}

// Minimized reports whether the window is iconified.
func (w *FakeWindow) Minimized() bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.minimized
}

// Focus counts the focus request.
func (w *FakeWindow) Focus() {
	w.mu.Lock()
	w.focusCalls++
	w.mu.Unlock()
}

// RequestAttention counts the attention request.
func (w *FakeWindow) RequestAttention() {
	w.mu.Lock()
	w.attentionCalls++
	w.mu.Unlock()
}

// FocusRequests returns how many times the app asked for keyboard focus.
func (w *FakeWindow) FocusRequests() int {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.focusCalls
}

// AttentionRequests returns how many times the app asked for attention.
func (w *FakeWindow) AttentionRequests() int {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.attentionCalls
}

// SizeLimits returns the content size limits the app last applied; a zero
// value means no limit.
func (w *FakeWindow) SizeLimits() (minWidth, minHeight, maxWidth, maxHeight float32) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.minW, w.minH, w.maxW, w.maxH
}

// AlwaysOnTop reports whether the app floated the window above others.
func (w *FakeWindow) AlwaysOnTop() bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.onTop
}

func (w *FakeWindow) reportResize() {
	w.mu.Lock()
	width, height := w.width, w.height
	w.mu.Unlock()
	w.emit(&backend.RawResizeEvent{Width: width, Height: height, Scale: 1})
}

func (w *FakeWindow) emit(raw backend.RawEvent) {
	if w.in != nil {
		w.in.Post(raw)
	}
}

// capsWindow reports fewer capabilities than the window implements, so tests
// can see how the app copes with a backend that lacks them.
type capsWindow struct {
	*FakeWindow
	hidden backend.Caps
}

var _ backend.Window = capsWindow{}

// Capabilities returns the fake window's caps without the hidden ones.
func (c capsWindow) Capabilities() backend.Caps {
	return c.FakeWindow.Capabilities() &^ c.hidden
}

// opacityWindow is a [FakeWindow] that fades the whole window natively.
type opacityWindow struct {
	*FakeWindow
	transparency float32
}

var _ backend.Window = (*opacityWindow)(nil)

// Capabilities adds native opacity to the fake window's caps.
func (w *opacityWindow) Capabilities() backend.Caps {
	return w.FakeWindow.Capabilities() | backend.CapOpacity
}

func (w *opacityWindow) SetTransparency(transparency float32, done func(bool)) {
	w.enqueue(func() {
		w.mu.Lock()
		w.transparency = transparency
		w.mu.Unlock()
		done(true)
	})
}

func (w *opacityWindow) Transparency() float32 {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.transparency
}

const frameCaps = backend.CapWindowSize | backend.CapWindowPosition | backend.CapDisplay |
	backend.CapAlwaysOnTop | backend.CapFullscreen | backend.CapWindowState |
	backend.CapActivation

// Title returns the window title.
func (w *FakeWindow) Title() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.title
}

// Panel reports whether the app opened this surface as a floating panel.
func (w *FakeWindow) Panel() bool { return w.opts.Role == backend.WindowRolePanel }

// Frameless reports whether the surface was opened without native chrome.
func (w *FakeWindow) Frameless() bool { return w.opts.Frameless }

// Resizable reports whether the user may resize the surface.
func (w *FakeWindow) Resizable() bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.resizable
}

// Dimensions returns the content size in logical points.
func (w *FakeWindow) Dimensions() (width, height float32) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.width, w.height
}

// Closed reports whether the platform closed the window.
func (w *FakeWindow) Closed() bool { return w.closed.Load() }

// Visible reports whether the surface is shown.
func (w *FakeWindow) Visible() bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.visible
}

// Pinned reports whether the panel is pinned open.
func (w *FakeWindow) Pinned() bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.pinned
}

// Anchor returns the tray anchor the surface was last shown against.
func (w *FakeWindow) Anchor() (geom.Rect, bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.anchor, w.hasAnchor
}

// AppMenu returns the application menu the app last handed to the fake OS. It
// is only recorded after [FakePlatform.HostAppMenu].
func (w *FakeWindow) AppMenu() menu.Menu {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.appMenu
}

// Resize reports a new size to the app as the OS would.
func (w *FakeWindow) Resize(width, height, scale float32) {
	w.mu.Lock()
	w.width, w.height = width, height
	w.mu.Unlock()
	w.emit(&backend.RawResizeEvent{Width: width, Height: height, Scale: scale})
}

// RequestClose asks the app to close the window as the OS close button would
// and reports whether the app closed it. The app answers while the event is
// delivered, so the result is only meaningful once the app is running.
func (w *FakeWindow) RequestClose() bool {
	w.emit(&backend.RawCloseRequestEvent{})
	return w.closed.Load()
}

func (w *FakeWindow) Size() (float32, float32, float32) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.width, w.height, 1
}
func (w *FakeWindow) SetTitle(s string) {
	w.enqueue(func() {
		w.mu.Lock()
		w.title = s
		w.mu.Unlock()
	})
}
func (*FakeWindow) SetCursor(backend.Cursor)       {}
func (*FakeWindow) ColorScheme() event.ColorScheme { return event.ColorSchemeLight }
func (w *FakeWindow) Close()                       { w.enqueue(func() { w.closed.Store(true) }) }

func (w *FakeWindow) Show() {
	w.enqueue(w.show)
}

func (w *FakeWindow) show() {
	w.framesMu.Lock()
	if w.kept {
		w.kept = false
		_ = w.frames.EndFrame()
	}
	w.framesMu.Unlock()
	w.mu.Lock()
	w.visible = true
	w.mu.Unlock()
	w.emit(&backend.RawVisibilityEvent{Visible: true})
	w.emit(&backend.RawBeginFrameEvent{Repaint: true})
}

func (w *FakeWindow) Hide() {
	w.enqueue(func() {
		w.mu.Lock()
		w.visible = false
		w.mu.Unlock()
		w.emit(&backend.RawVisibilityEvent{})
	})
}

func (w *FakeWindow) SetSize(width, height float32) {
	w.mu.Lock()
	w.width, w.height = width, height
	w.mu.Unlock()
}

func (w *FakeWindow) ShowAnchored(anchor geom.Rect, hasAnchor bool) {
	w.enqueue(func() {
		w.mu.Lock()
		if hasAnchor {
			w.anchor, w.hasAnchor = anchor, true
		}
		w.mu.Unlock()
		w.show()
	})
}

// SetPinned records the pin request on the polling thread.
func (w *FakeWindow) SetPinned(pinned bool) {
	w.enqueue(func() {
		w.mu.Lock()
		w.pinned = pinned
		w.mu.Unlock()
	})
}

// SetAppMenu records a menu on the polling thread.
func (w *FakeWindow) SetAppMenu(m menu.Menu) {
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
func (p *FakePlatform) GlobalMenu() menu.Menu {
	p.app.mu.Lock()
	defer p.app.mu.Unlock()
	return p.app.globalMenu.Clone()
}

// GainFocus sends a native focus-in event to the window loop.
func (w *FakeWindow) GainFocus() { w.emit(&backend.RawFocusInEvent{}) }

// LoseFocus sends a native focus-out event to the window loop.
func (w *FakeWindow) LoseFocus() { w.emit(&backend.RawFocusOutEvent{}) }

// SetAppMenuHost simulates the OS application menu host (such as KDE's Global
// Menu registrar) appearing or disappearing while the window is open. The app
// then reads the window's capabilities again. It does nothing on windows that
// cannot hand their menu to the OS; see [FakePlatform.HostAppMenu] and
// [FakePlatform.AppMenuHostAbsent].
func (w *FakeWindow) SetAppMenuHost(present bool) {
	if w.appMenuHost.Swap(present) == present {
		return
	}
	w.emit(&backend.RawCapsChangeEvent{})
}
