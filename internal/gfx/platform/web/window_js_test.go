//go:build js && wasm

package web

import (
	"runtime"
	"sync"
	"syscall/js"
	"testing"
	"time"

	"github.com/masterkeysrd/kite/core/theme"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/internal/gfx/platform"
)

func TestBrowserDisplayCommands(t *testing.T) {
	installBrowser(t)
	s := System{Canvas: "app"}
	if err := s.Start(backend.StartOptions{}); err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	win, err := s.CreateWindow(backend.WindowOptions{}, &recordingInbox{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	actions := []platform.Action{
		platform.Maximize, platform.Minimize, platform.Restore,
		platform.EnterFullscreen, platform.LeaveFullscreen,
	}
	answers := 0
	for i, action := range actions {
		win.Display(action, func(ok bool) {
			if ok || answers != i {
				t.Errorf("action %v: answer %d = %v, want %d = false", action, answers, ok, i)
			}
			answers++
		})
	}
	if answers != 0 {
		t.Errorf("%d inline answers", answers)
	}
	s.PollEvents(time.Now(), nil)
	if answers != len(actions) {
		t.Errorf("%d answers, want %d", answers, len(actions))
	}
}

// recordingInbox records the events posted to a window.
type recordingInbox struct {
	mu  sync.Mutex
	got []backend.RawEvent
}

func (i *recordingInbox) Post(raw backend.RawEvent) {
	i.mu.Lock()
	i.got = append(i.got, raw)
	i.mu.Unlock()
}

func (i *recordingInbox) take() []backend.RawEvent {
	i.mu.Lock()
	defer i.mu.Unlock()
	out := i.got
	i.got = nil
	return out
}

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
				this.connected = false;
				removedElements++;
			}

			getAttribute() {
				return null;
			}

			getContext() {}
			removeAttribute() {}
		}

		const canvases = [];
		const document = Object.assign(new Element(), {
			getElementById: id => canvases.find(c => c.id === id && c.connected) ?? null,
			querySelector: selector => selector === 'canvas' && canvases.find(c => c.connected),
			querySelectorAll: selector => selector === 'canvas[data-kite-window]'
				? canvases.filter(c => c.connected && c.slot) : [],
			createElement: tag => Object.assign(new Element(), { tag, ownerDocument: document }),
			body: { appendChild(el) {
				el.connected = true;
				if (el.tag === 'canvas') canvases.push(el);
			} }
		});
		for (const id of ['first', 'other', 'app', 'last']) {
			const canvas = document.createElement('canvas');
			canvas.id = id;
			canvas.slot = id !== 'other';
			document.body.appendChild(canvas);
		}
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

func TestBrowserComposition(t *testing.T) {
	installBrowser(t)
	w, err := CreateWindow(backend.WindowOptions{}, Canvas{ID: "app"})
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	in := new(recordingInbox)
	w.in = in
	bounds := js.FuncOf(func(js.Value, []js.Value) any {
		return map[string]any{"left": 10, "top": 20}
	})
	defer bounds.Release()
	w.canvas.Set("getBoundingClientRect", bounds)
	caret := backend.IMECaret{Active: true}
	caret.Rect.Origin.X, caret.Rect.Origin.Y = 4, 6
	w.SetIMECaretRect(caret)
	style := w.textarea.Get("style")
	if style.Get("left").String() != "14px" || style.Get("top").String() != "26px" {
		t.Error("candidate anchor is not in viewport coordinates")
	}
	for _, tc := range []struct{ name, data string }{
		{"compositionstart", ""}, {"keydown", "Process"}, {"compositionupdate", "に"},
		{"beforeinput", "に"}, {"compositionend", "日"}, {"beforeinput", "😀"},
	} {
		ev := js.Global().Get("Event").New(tc.name)
		ev.Set("key", tc.data)
		ev.Set("data", tc.data)
		ev.Set("inputType", "insertText")
		w.textarea.Call("dispatchEvent", ev)
	}
	got := in.take()
	if len(got) != 5 {
		t.Fatalf("input events %v, want five", got)
	}
	start, okStart := got[0].(*backend.RawCompositionEvent)
	key, okKey := got[1].(*backend.RawKeyEvent)
	update, okUpdate := got[2].(*backend.RawCompositionEvent)
	end, okEnd := got[3].(*backend.RawCompositionEvent)
	plain, okPlain := got[4].(*backend.RawKeyEvent)
	if !okStart || start.Phase != backend.CompositionStart || !okKey || !key.IsComposing ||
		!okUpdate || update.Preedit != "に" || !okEnd || end.Commit != "日" ||
		!okPlain || plain.Text != "😀" || plain.IsComposing {
		t.Errorf("unexpected composition sequence: %v", got)
	}
}

func TestBrowserWindowLifecycle(t *testing.T) {
	browser := installBrowser(t)
	window, err := CreateWindow(backend.WindowOptions{}, Canvas{ID: "app"})
	if err != nil {
		t.Fatal(err)
	}
	defer window.Close()

	width, height, scale := window.Size()
	if width != 80 || height != 60 || scale != 2 {
		t.Fatalf("size %g × %g at scale %g", width, height, scale)
	}

	events := &recordingInbox{}
	window.in = events
	window.Wake()
	for !window.pending {
		runtime.Gosched()
	}

	window.Wake()
	if browser.Call("scheduled").Int() != 1 {
		t.Fatal("duplicate animation request")
	}
	browser.Get("window").Call("frame", 0)
	if window.pending {
		t.Fatal("the animation frame left the request pending")
	}

	keyboardEvent := js.Global().Get("Event").New("keydown")
	keyboardEvent.Set("key", "a")
	keyboardEvent.Set("code", "KeyA")
	keyboardEvent.Set("metaKey", true)
	window.canvas.Call("dispatchEvent", keyboardEvent)

	var lastInput backend.RawEvent
	for _, ev := range events.take() {
		lastInput = ev
	}
	if pressed, ok := lastInput.(*backend.RawKeyEvent); !ok || pressed.Code != 'a' {
		t.Fatalf("key: %+v", lastInput)
	}

	menuEvent := js.Global().Get("Event").New("contextmenu", map[string]any{"cancelable": true})
	window.canvas.Call("dispatchEvent", menuEvent)
	if !menuEvent.Get("defaultPrevented").Bool() {
		t.Error("the browser context menu was not suppressed")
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
	window, err := CreateWindow(backend.WindowOptions{}, Canvas{ID: "app"})
	if err != nil {
		t.Fatal(err)
	}
	defer window.Close()

	if got := browser.Call("observedBox").String(); got != "device-pixel-content-box" {
		t.Fatalf("observed box %q, want device-pixel-content-box", got)
	}
	var resized [3]float32
	events := &recordingInbox{}
	window.in = events

	// 175 × 121 device pixels at ratio 2 is 87.5 × 60.5 CSS pixels. clientWidth
	// would have rounded this to 88 × 61 and left the canvas one pixel off.
	browser.Call("resize", 175, 121)
	for _, ev := range events.take() {
		if r, ok := ev.(*backend.RawResizeEvent); ok {
			resized = [3]float32{r.Width, r.Height, r.Scale}
		}
	}
	width, height, scale := window.Size()
	if width != 87.5 || height != 60.5 || scale != 2 || resized != [3]float32{87.5, 60.5, 2} {
		t.Fatalf("size %g × %g at scale %g, resize callback %v", width, height, scale, resized)
	}
}

func TestBrowserCanvasSlots(t *testing.T) {
	for _, tc := range []struct {
		name, id string
		want     []string
	}{
		{"configured", "app", []string{"app", "first", "last"}},
		{"default", "", []string{"first", "app", "last"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			checkCanvasSlots(t, tc.id, tc.want)
		})
	}
}

func checkCanvasSlots(t *testing.T, id string, want []string) {
	doc := installBrowser(t).Get("document")
	app, err := OpenApp(backend.StartOptions{}, id)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(app.Close)
	open := func() *Window {
		t.Helper()
		w, err := app.CreateWindow(backend.WindowOptions{}, &recordingInbox{})
		if err != nil {
			t.Fatal(err)
		}

		return w
	}

	var windows []*Window
	for i, id := range want {
		w := open()
		if !w.canvas.Equal(doc.Call("getElementById", id)) {
			t.Fatalf("window %d: want canvas %s", i, id)
		}
		windows = append(windows, w)
	}

	fallback := open()
	if fallback.canvas.Get("id").Truthy() || !fallback.canvas.Get("connected").Truthy() {
		t.Fatal("expected an appended canvas after exhausting slots")
	}

	windows[1].Close()
	if !open().canvas.Equal(windows[1].canvas) {
		t.Fatal("closed slot was not reused")
	}

	fallback.Close()
	if fallback.canvas.Get("connected").Truthy() {
		t.Error("backend-created canvas still attached")
	}

	app.Close()
	for _, w := range windows {
		if !w.canvas.Get("connected").Truthy() {
			t.Error("removed a host canvas")
		}
	}
}

func TestBrowserAppLifecycle(t *testing.T) {
	browser := installBrowser(t)
	app, err := OpenApp(backend.StartOptions{}, "app")
	if err != nil {
		t.Fatal(err)
	}

	inbox := &recordingInbox{}
	win, err := app.CreateWindow(backend.WindowOptions{}, inbox)
	if err != nil {
		t.Fatal(err)
	}
	resized := false
	for _, ev := range inbox.take() {
		r, ok := ev.(*backend.RawResizeEvent)
		if ok && r.Width == 80 && r.Height == 60 && r.Scale == 2 {
			resized = true
		}
	}
	if !resized {
		t.Fatal("expected initial resize event in the window inbox")
	}

	for !win.pending {
		runtime.Gosched()
	}
	browser.Get("window").Call("frame", 0)
	if win.pending {
		t.Fatal("the animation frame left the request pending")
	}

	app.Close()
	if active := browser.Call("listeners").Int(); active != 0 {
		t.Errorf("%d listeners still active after App.Close", active)
	}
}

func TestBrowserWindowTransparentAndOpacity(t *testing.T) {
	installBrowser(t)
	window, err := CreateWindow(backend.WindowOptions{
		Backdrop:     theme.BackdropTransparent,
		Transparency: 0.5,
	}, Canvas{ID: "app"})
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

	win, err := CreateWindow(backend.WindowOptions{}, Canvas{ID: "app"})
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
	queue := &recordingInbox{}
	win.in = queue

	mediaHarness.Call("setMatches", "(prefers-reduced-motion: reduce)", true)
	mediaHarness.Call("setMatches", "(prefers-contrast: more)", true)
	mediaHarness.Call("setMatches", "(prefers-reduced-transparency: reduce)", true)
	mediaHarness.Call("setMatches", "(prefers-color-scheme: dark)", false)
	mediaHarness.Call("setMatches", "(prefers-reduced-transparency: reduce)", false)
	for _, ev := range queue.take() {
		if rt, ok := ev.(*backend.RawThemeEvent); ok {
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
