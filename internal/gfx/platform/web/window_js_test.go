//go:build js && wasm

package web

import (
	"runtime"
	"syscall/js"
	"testing"
	"time"

	"github.com/masterkeysrd/kite/core/theme"
	"github.com/masterkeysrd/kite/core/tray"
	"github.com/masterkeysrd/kite/gfx/backend"
)

func installBrowser(t *testing.T) js.Value {
	t.Helper()

	browser := js.Global().Get("Function").New(`
		let activeListeners = 0;
		let scheduledFrames = 0;
		let removedElements = 0;

		class Element extends EventTarget {
			style = {};
			width = 300;
			height = 150;
			clientWidth = 80;
			clientHeight = 60;

			addEventListener(...args) {
				super.addEventListener(...args);
				activeListeners++;
			}

			removeEventListener(...args) {
				super.removeEventListener(...args);
				activeListeners--;
			}

			remove() {
				removedElements++;
			}

			getAttribute() {
				return null;
			}

			getContext() {}
			removeAttribute() {}
		}

		const canvas = new Element();
		const document = {
			getElementById: id => id === 'app' ? canvas : null,
			createElement: () => new Element(),
			body: { appendChild() {} }
		};

		let observerCallback = null;
		let observedBox = null;
		class ResizeObserverEntry {
			get devicePixelContentBoxSize() { return []; }
		}
		class ResizeObserver {
			constructor(callback) { observerCallback = callback; }
			observe(_, options) { observedBox = options && options.box; }
			disconnect() {}
		}

		const window = Object.assign(new Element(), {
			ResizeObserver,
			ResizeObserverEntry,
			devicePixelRatio: 2,
			requestAnimationFrame(callback) {
				this.frame = callback;
				return ++scheduledFrames;
			},
			cancelAnimationFrame() {
				this.frame = null;
			}
		});

		return {
			window,
			document,
			resize: (inline, block) => observerCallback([{ devicePixelContentBoxSize: [{ inlineSize: inline, blockSize: block }] }]),
			observedBox: () => observedBox,
			listeners: () => activeListeners,
			scheduled: () => scheduledFrames,
			removed: () => removedElements
		};
	`).Invoke()

	for _, name := range []string{"window", "document"} {
		old := js.Global().Get(name)
		js.Global().Set(name, browser.Get(name))
		t.Cleanup(func() {
			js.Global().Set(name, old)
		})
	}
	return browser
}

func TestBrowserWindowLifecycle(t *testing.T) {
	browser := installBrowser(t)
	window, err := CreateWindow(backend.WindowOptions{CanvasID: "app"})
	if err != nil {
		t.Fatal(err)
	}
	defer window.Close()

	width, height, scale := window.Size()
	if width != 80 || height != 60 || scale != 2 {
		t.Fatalf("size %g × %g at scale %g", width, height, scale)
	}

	events := newEventSink()
	window.events = events
	window.Wake()
	for !window.pending {
		runtime.Gosched()
	}

	window.Wake()
	if browser.Call("scheduled").Int() != 1 {
		t.Fatal("duplicate animation request")
	}
	browser.Get("window").Call("frame", 0)
	if len(events.signal) != 1 {
		t.Fatal("the animation frame did not wake the loop")
	}
	events.clearWake()

	keyboardEvent := js.Global().Get("Event").New("keydown")
	keyboardEvent.Set("key", "a")
	keyboardEvent.Set("code", "KeyA")
	keyboardEvent.Set("metaKey", true)
	window.canvas.Call("dispatchEvent", keyboardEvent)

	var lastInput backend.RawEvent
	for _, ev := range events.take(nil) {
		lastInput = ev.Raw
	}
	if pressed, ok := lastInput.(*backend.RawKeyEvent); !ok || pressed.Code != 'a' {
		t.Fatalf("key: %+v", lastInput)
	}

	window.Wake()
	window.Close()
	if active := browser.Call("listeners").Int(); active != 0 {
		t.Errorf("%d listeners still active", active)
	}
	if removed := browser.Call("removed").Int(); removed != 1 {
		t.Errorf("removed %d elements; only the textarea belongs to the window", removed)
	}
	if browser.Get("window").Get("frame").Truthy() {
		t.Error("animation callback still scheduled")
	}
}

func TestCanvasUsesExactDevicePixelSize(t *testing.T) {
	browser := installBrowser(t)
	window, err := CreateWindow(backend.WindowOptions{CanvasID: "app"})
	if err != nil {
		t.Fatal(err)
	}
	defer window.Close()

	if got := browser.Call("observedBox").String(); got != "device-pixel-content-box" {
		t.Fatalf("observed box %q, want device-pixel-content-box", got)
	}
	var resized [3]float32
	events := newEventSink()
	window.events = events

	// 175 × 121 device pixels at ratio 2 is 87.5 × 60.5 CSS pixels. clientWidth
	// would have rounded this to 88 × 61 and left the canvas one pixel off.
	browser.Call("resize", 175, 121)
	for _, ev := range events.take(nil) {
		if r, ok := ev.Raw.(*backend.RawResizeEvent); ok {
			resized = [3]float32{r.Width, r.Height, r.Scale}
		}
	}
	width, height, scale := window.Size()
	if width != 87.5 || height != 60.5 || scale != 2 || resized != [3]float32{87.5, 60.5, 2} {
		t.Fatalf("size %g × %g at scale %g, resize callback %v", width, height, scale, resized)
	}
}

func TestBrowserAppLifecycle(t *testing.T) {
	browser := installBrowser(t)
	app, err := OpenApp(backend.StartOptions{})
	if err != nil {
		t.Fatal(err)
	}
	tr, err := app.OpenTray()
	if err != nil || tr == nil {
		t.Fatalf("OpenTray = %v, %v; want an in-memory fallback tray", tr, err)
	}
	if _, ok := tr.(*tray.MemoryTray); !ok {
		t.Fatalf("OpenTray returned %T, want *tray.MemoryTray", tr)
	}

	win, err := app.CreateWindow(backend.WindowOptions{CanvasID: "app"})
	if err != nil {
		t.Fatal(err)
	}
	resized := false
	for _, ev := range app.PollEvents(time.Time{}, nil) {
		r, ok := ev.Raw.(*backend.RawResizeEvent)
		if ok && ev.Window == win.ID() && r.Width == 80 && r.Height == 60 && r.Scale == 2 {
			resized = true
		}
	}
	if !resized {
		t.Fatal("expected initial resize event")
	}

	for !win.pending {
		runtime.Gosched()
	}
	waiting := make(chan []backend.Event, 1)
	go func() {
		waiting <- app.PollEvents(time.Now().Add(time.Minute), nil)
	}()
	browser.Get("window").Call("frame", 0)
	select {
	case <-waiting:
	case <-time.After(5 * time.Second):
		t.Fatal("the animation frame did not wake PollEvents")
	}

	app.Close()
	if active := browser.Call("listeners").Int(); active != 0 {
		t.Errorf("%d listeners still active after App.Close", active)
	}
}

func TestBrowserWindowTransparentAndOpacity(t *testing.T) {
	installBrowser(t)
	window, err := CreateWindow(backend.WindowOptions{
		CanvasID:     "app",
		Backdrop:     theme.BackdropTransparent,
		Transparency: 0.5,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer window.Close()

	if !window.NeedsAlphaSurface() || !window.BackdropActive() {
		t.Fatal("expected an alpha canvas for BackdropTransparent")
	}
	if got := window.Transparency(); got != 0.5 {
		t.Fatalf("Transparency() = %v, want 0.5", got)
	}
	if got := window.canvas.Get("style").Get("opacity").String(); got != "0.5" {
		t.Fatalf("initial canvas opacity style = %q, want 0.5", got)
	}

	if !window.SetTransparency(0.75) {
		t.Fatal("SetTransparency must return true on the browser platform")
	}
	if got := window.Transparency(); got != 0.75 {
		t.Fatalf("Transparency() = %v, want 0.75", got)
	}
	if got := window.canvas.Get("style").Get("opacity").String(); got != "0.25" {
		t.Fatalf("canvas opacity style = %q, want 0.25", got)
	}

	if !window.SetTransparency(-2) {
		t.Fatal("SetTransparency must return true on the browser platform")
	}
	if got := window.Transparency(); got != 0 {
		t.Fatalf("Transparency() = %v, want 0 after clamping low", got)
	}
	if got := window.canvas.Get("style").Get("opacity").String(); got != "" {
		t.Fatalf("canvas opacity style = %q, want cleared for a fully visible window", got)
	}

	window.SetTransparency(2)
	if got := window.Transparency(); got != 1 {
		t.Fatalf("Transparency() = %v, want 1 after clamping high", got)
	}
	if got := window.canvas.Get("style").Get("opacity").String(); got != "0" {
		t.Fatalf("canvas opacity style = %q, want 0", got)
	}
}

func TestBrowserMatchMediaThemeAndCleanup(t *testing.T) {
	browser := installBrowser(t)

	mediaHarness := js.Global().Get("Function").New("win", `
		const queries = {};
		let mediaListeners = 0;
		class MediaQueryList extends EventTarget {
			constructor(media, matches) {
				super();
				this.media = media;
				this.matches = matches;
			}
			addEventListener(...args) {
				super.addEventListener(...args);
				mediaListeners++;
			}
			removeEventListener(...args) {
				super.removeEventListener(...args);
				mediaListeners--;
			}
		}
		win.matchMedia = (media) => {
			if (!queries[media]) {
				queries[media] = new MediaQueryList(media, media.includes('dark'));
			}
			return queries[media];
		};
		return {
			setMatches(media, val) {
				const q = queries[media];
				q.matches = val;
				const ev = new Event('change');
				ev.matches = val;
				q.dispatchEvent(ev);
			},
			mediaListeners: () => mediaListeners,
		};
	`).Invoke(browser.Get("window"))

	win, err := CreateWindow(backend.WindowOptions{CanvasID: "app"})
	if err != nil {
		t.Fatal(err)
	}

	got := win.Theme()
	if got.SystemScheme != theme.SchemeDark || got.Scheme != theme.SchemeDark || got.ReducedMotion || got.HighContrast || got.ReducedTransparency {
		t.Fatalf("initial Theme() = %+v", got)
	}
	if win.BackdropActive() || win.SetBackdrop(theme.BackdropWindow) {
		t.Fatal("expected web backdrop to report false")
	}
	if win.NeedsAlphaSurface() || win.SetBackdrop(theme.BackdropTransparent) {
		t.Fatal("expected an opaque canvas without BackdropTransparent at creation")
	}

	var events []theme.Theme
	queue := newEventSink()
	win.events = queue

	mediaHarness.Call("setMatches", "(prefers-reduced-motion: reduce)", true)
	mediaHarness.Call("setMatches", "(prefers-contrast: more)", true)
	mediaHarness.Call("setMatches", "(prefers-reduced-transparency: reduce)", true)
	mediaHarness.Call("setMatches", "(prefers-color-scheme: dark)", false)
	mediaHarness.Call("setMatches", "(prefers-reduced-transparency: reduce)", false)
	for _, ev := range queue.take(nil) {
		if rt, ok := ev.Raw.(*backend.RawThemeEvent); ok {
			events = append(events, rt.Theme)
		}
	}

	if len(events) != 5 {
		t.Fatalf("got %d RawTheme events, want 5", len(events))
	}
	if !events[0].ReducedMotion || events[0].HighContrast {
		t.Fatalf("event[0] = %+v, want ReducedMotion=true", events[0])
	}
	if !events[1].ReducedMotion || !events[1].HighContrast {
		t.Fatalf("event[1] = %+v, want HighContrast=true", events[1])
	}
	if !events[2].ReducedTransparency {
		t.Fatalf("event[2] = %+v, want ReducedTransparency=true", events[2])
	}
	if events[3].SystemScheme != theme.SchemeLight || events[3].Scheme != theme.SchemeLight {
		t.Fatalf("event[3] = %+v, want SchemeLight", events[3])
	}
	if !events[3].ReducedTransparency {
		t.Fatalf("event[3] = %+v, must preserve ReducedTransparency", events[3])
	}
	if events[4].ReducedTransparency {
		t.Fatalf("event[4] = %+v, want ReducedTransparency=false after toggle", events[4])
	}

	win.SetColorSchemePreference(theme.PreferenceDark)
	if got := win.Theme(); got.Preference != theme.PreferenceDark || got.Scheme != theme.SchemeDark || got.SystemScheme != theme.SchemeLight {
		t.Fatalf("after PreferenceDark: %+v", got)
	}

	win.Close()
	if active := mediaHarness.Call("mediaListeners").Int(); active != 0 {
		t.Errorf("%d matchMedia listeners still active after Close", active)
	}
	if active := browser.Call("listeners").Int(); active != 0 {
		t.Errorf("%d window/element listeners still active after Close", active)
	}
}
