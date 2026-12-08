//go:build js && wasm

package web

import (
	"errors"
	"runtime"
	"syscall/js"
	"testing"

	"github.com/masterkeysrd/kite/core/theme"
	input "github.com/masterkeysrd/kite/internal/event"
	"github.com/masterkeysrd/kite/internal/gfx/platform/contract"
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
	window, err := OpenWindow(contract.WindowOptions{CanvasID: "app"})
	if err != nil {
		t.Fatal(err)
	}
	defer window.Close()

	width, height, scale := window.Size()
	if width != 80 || height != 60 || scale != 2 {
		t.Fatalf("size %g × %g at scale %g", width, height, scale)
	}

	var lastInput input.RawInput
	frames := 0
	handler := contract.Handler{
		OnFrame: func() {
			frames++
		},
		OnInput: func(raw input.RawInput) {
			lastInput = raw
		},
	}
	finished := make(chan error, 1)
	go func() {
		finished <- window.Run(handler)
	}()
	for !window.pending {
		runtime.Gosched()
	}

	window.Wake()
	if browser.Call("scheduled").Int() != 1 {
		t.Fatal("duplicate animation request")
	}
	browser.Get("window").Call("frame", 0)
	if frames != 1 {
		t.Fatal("missing frame")
	}

	keyboardEvent := js.Global().Get("Event").New("keydown")
	keyboardEvent.Set("key", "a")
	keyboardEvent.Set("code", "KeyA")
	keyboardEvent.Set("metaKey", true)
	window.canvas.Call("dispatchEvent", keyboardEvent)

	if pressed, ok := lastInput.(*input.RawKey); !ok || pressed.Code != 'a' {
		t.Fatalf("key: %+v", lastInput)
	}

	window.Wake()
	window.Close()
	if err := <-finished; err != nil {
		t.Fatal(err)
	}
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
	window, err := OpenWindow(contract.WindowOptions{CanvasID: "app"})
	if err != nil {
		t.Fatal(err)
	}
	defer window.Close()

	if got := browser.Call("observedBox").String(); got != "device-pixel-content-box" {
		t.Fatalf("observed box %q, want device-pixel-content-box", got)
	}
	var resized [3]float32
	window.handler.OnResize = func(w, h, s float32) { resized = [3]float32{w, h, s} }

	// 175 × 121 device pixels at ratio 2 is 87.5 × 60.5 CSS pixels. clientWidth
	// would have rounded this to 88 × 61 and left the canvas one pixel off.
	browser.Call("resize", 175, 121)
	width, height, scale := window.Size()
	if width != 87.5 || height != 60.5 || scale != 2 || resized != [3]float32{87.5, 60.5, 2} {
		t.Fatalf("size %g × %g at scale %g, resize callback %v", width, height, scale, resized)
	}
}

func TestBrowserAppLifecycle(t *testing.T) {
	browser := installBrowser(t)
	app, err := OpenApp(contract.AppOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := app.OpenTray(); !errors.Is(err, ErrUnsupportedPlatform) {
		t.Fatalf("OpenTray err = %v, want ErrUnsupportedPlatform", err)
	}

	frames := 0
	resized := false
	win, err := app.OpenWindow(contract.WindowOptions{CanvasID: "app"}, contract.Handler{
		OnResize: func(w, h, s float32) {
			if w == 80 && h == 60 && s == 2 {
				resized = true
			}
		},
		OnFrame: func() {
			frames++
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !resized {
		t.Fatal("expected initial OnResize callback")
	}

	finished := make(chan error, 1)
	go func() {
		finished <- app.Run()
	}()
	for !win.(*Window).pending {
		runtime.Gosched()
	}

	browser.Get("window").Call("frame", 0)
	if frames != 1 {
		t.Fatalf("frames = %d, want 1", frames)
	}

	app.Quit()
	if err := <-finished; err != nil {
		t.Fatal(err)
	}
	if active := browser.Call("listeners").Int(); active != 0 {
		t.Errorf("%d listeners still active after App.Quit", active)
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

	win, err := OpenWindow(contract.WindowOptions{CanvasID: "app"})
	if err != nil {
		t.Fatal(err)
	}

	got := win.Theme()
	if got.SystemScheme != theme.SchemeDark || got.Scheme != theme.SchemeDark || got.ReducedMotion || got.HighContrast {
		t.Fatalf("initial Theme() = %+v", got)
	}
	if win.BackdropActive() || win.SetBackdrop(theme.BackdropWindow) || win.TransparentSurface() {
		t.Fatal("expected web backdrop and transparent surface to report false")
	}

	var events []theme.Theme
	win.handler.OnInput = func(raw input.RawInput) {
		if rt, ok := raw.(*input.RawTheme); ok {
			events = append(events, rt.Theme)
		}
	}

	mediaHarness.Call("setMatches", "(prefers-reduced-motion: reduce)", true)
	mediaHarness.Call("setMatches", "(prefers-contrast: more)", true)
	mediaHarness.Call("setMatches", "(prefers-color-scheme: dark)", false)

	if len(events) != 3 {
		t.Fatalf("got %d RawTheme events, want 3", len(events))
	}
	if !events[0].ReducedMotion || events[0].HighContrast {
		t.Fatalf("event[0] = %+v, want ReducedMotion=true", events[0])
	}
	if !events[1].ReducedMotion || !events[1].HighContrast {
		t.Fatalf("event[1] = %+v, want HighContrast=true", events[1])
	}
	if events[2].SystemScheme != theme.SchemeLight || events[2].Scheme != theme.SchemeLight {
		t.Fatalf("event[2] = %+v, want SchemeLight", events[2])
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
