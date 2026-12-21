package runtime_test

import (
	"context"
	"errors"
	"fmt"
	"github.com/masterkeysrd/kite/core/dom"
	"image/color"
	goruntime "runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
	"weak"

	"github.com/masterkeysrd/kite/core/clipboard"

	"github.com/masterkeysrd/kite/core/animation"
	"github.com/masterkeysrd/kite/internal/term"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/key"
	"github.com/masterkeysrd/kite/core/mouse"
	"github.com/masterkeysrd/kite/core/theme"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
	"github.com/masterkeysrd/kite/internal/render"
	"github.com/masterkeysrd/kite/internal/term/runtime"
	"github.com/masterkeysrd/kite/internal/term/terminal"
	"github.com/masterkeysrd/kite/term/backend"
	"github.com/masterkeysrd/kite/term/backend/headless"
	"github.com/masterkeysrd/kite/term/element"
	"github.com/masterkeysrd/kite/term/style"
)

// ---------------------------------------------------------------------------
// Fake helpers
// ---------------------------------------------------------------------------

// fakeClock is an injectable Clock for deterministic time tests.
type fakeClock struct {
	mu  sync.Mutex
	now time.Time
}

func newFakeClock(t time.Time) *fakeClock { return &fakeClock{now: t} }

func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *fakeClock) After(d time.Duration) <-chan time.Time {
	ch := make(chan time.Time, 1)
	go func() {
		c.mu.Lock()
		target := c.now.Add(d)
		c.mu.Unlock()
		for {
			time.Sleep(time.Millisecond)
			c.mu.Lock()
			n := c.now
			c.mu.Unlock()
			if !n.Before(target) {
				ch <- n
				return
			}
		}
	}()
	return ch
}

func (c *fakeClock) Advance(d time.Duration) {
	c.mu.Lock()
	c.now = c.now.Add(d)
	c.mu.Unlock()
}

// newTestEngine creates an Engine with a mock backend and fake layout engine
// for unit tests. Width and height default to 80x24.
func newTestEngine(
	t *testing.T,
	opts ...runtime.Options,
) (*runtime.Terminal, *headless.Backend) {
	t.Helper()
	b := headless.New(80, 24)
	opt := runtime.Options{}
	if len(opts) > 0 {
		opt = opts[0]
	}
	if opt.Clock == nil {
		opt.Clock = runtime.RealClock()
	}
	e := runtime.New(b, opt)
	return e, b
}

// newTestEngineWithCaps creates an Engine with specific backend capabilities.
func newTestEngineWithCaps(
	t *testing.T,
	caps backend.Caps,
) (*runtime.Terminal, *headless.Backend) {
	t.Helper()
	b := headless.NewWithCaps(80, 24, caps)
	e := runtime.New(b, runtime.Options{Clock: runtime.RealClock()})
	return e, b
}

// ---------------------------------------------------------------------------
// Phase-gate tests
// ---------------------------------------------------------------------------

type recordingClipboardBackend struct {
	*headless.Backend
	sets []string
	text string
}

var _ backend.Backend = (*recordingClipboardBackend)(nil)
var _ backend.Clipboard = (*recordingClipboardBackend)(nil)

func (b *recordingClipboardBackend) Clipboard() backend.Clipboard { return b }
func (b *recordingClipboardBackend) Request(string)               {}
func (b *recordingClipboardBackend) Set(mime string, data []byte) {
	b.sets = append(b.sets, mime)
	b.text = string(data)
}

func TestCanceledInputDefaults(t *testing.T) {
	e, _ := newTestEngine(t)
	t.Cleanup(e.Stop)
	button := element.Button(element.Span("press"))
	other := element.Button("other")
	root := element.Box(button, other)
	e.Mount(root)
	e.EnsureFreshLayout()
	button.Focus()
	doc := e.Document()
	if !doc.IsElementFocused(button) {
		t.Fatal("button not focused")
	}

	var downs, clicks, ups int
	root.AddEventListener(event.EventKeyDown, func(ev event.Event) {
		downs++
		ev.PreventDefault()
	})
	root.AddEventListener(event.EventClick, func(event.Event) { clicks++ })
	root.AddEventListener(event.EventMouseUp, func(event.Event) { ups++ })
	for _, typ := range []event.EventType{
		event.EventCopy, event.EventCut, event.EventPaste, event.EventContextMenu,
	} {
		root.AddEventListener(typ, func(ev event.Event) { t.Errorf("unexpected %s", ev.Type()) })
	}
	for _, code := range []rune{key.KeyEnter, key.KeySpace, key.KeyTab, key.KeyMenu} {
		e.ProcessRawEvent(&backend.RawKeyEvent{Key: key.Key{Code: code}})
	}
	for _, mod := range []key.Mod{key.ModCtrl, key.ModSuper} {
		for _, code := range "cxv" {
			e.ProcessRawEvent(&backend.RawKeyEvent{Key: key.Key{Code: code, Mod: mod}})
		}
	}
	if downs != 10 || clicks != 0 || !doc.IsElementFocused(button) {
		t.Fatalf("canceled keys: downs=%d clicks=%d focus=%T", downs, clicks, doc.ActiveElement())
	}

	other.Focus()
	cancel := root.AddEventListener(event.EventMouseDown, func(ev event.Event) {
		ev.PreventDefault()
	})
	press := &backend.RawMouseEvent{X: 2, Y: 1, Button: mouse.ButtonLeft}
	e.ProcessRawEvent(press)
	release := *press
	release.Action = mouse.ActionUp
	e.ProcessRawEvent(&release)
	if !doc.IsElementFocused(other) || clicks != 1 || ups != 1 {
		t.Fatalf("canceled press: clicks=%d ups=%d focus=%T", clicks, ups, doc.ActiveElement())
	}

	var wheel *event.WheelEvent
	root.AddEventListener(event.EventWheel, func(ev event.Event) {
		wheel = ev.(*event.WheelEvent)
	})
	e.ProcessRawEvent(&backend.RawMouseEvent{X: 2, Y: 1, Action: mouse.ActionWheel, DeltaY: 1})
	if wheel == nil || wheel.DeltaMode != event.DeltaLine {
		t.Fatal("expected line-based wheel input")
	}

	cancel.Cancel()
	e.ProcessRawEvent(press)
	if !doc.IsElementFocused(button) {
		t.Fatal("press did not focus the enclosing button")
	}
}

func TestClipboardProxyWrite(t *testing.T) {
	for _, tc := range []struct {
		name  string
		items []clipboard.WriteItem
		want  []string
		fail  error
	}{
		{
			name: "plain only",
			items: []clipboard.WriteItem{{Representations: []clipboard.WriteRepresentation{
				{MIME: "text/plain", Data: []byte("a")},
			}}},
			want: []string{"text/plain"},
		},
		{
			name: "html rejected",
			items: []clipboard.WriteItem{{Representations: []clipboard.WriteRepresentation{
				{MIME: "text/html", Data: []byte("<i>a</i>")},
				{MIME: "text/plain", Data: []byte("a")},
			}}},
			fail: dom.NotAllowedError,
		},
		{
			name: "custom rejected",
			items: []clipboard.WriteItem{{Representations: []clipboard.WriteRepresentation{
				{MIME: "text/plain", IsCustom: true, Data: []byte("a")},
			}}},
			fail: dom.NotAllowedError,
		},
		{name: "no text", items: []clipboard.WriteItem{{}}, fail: dom.NotAllowedError},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b := &recordingClipboardBackend{Backend: headless.New(80, 24)}
			app := runtime.New(b, runtime.Options{})
			defer app.Stop()

			provider := app.ClipboardProvider()
			before := provider.ChangeCount()

			err := provider.Write(t.Context(), tc.items)
			if !errors.Is(err, tc.fail) {
				t.Fatalf("Write() error = %v, want %v", err, tc.fail)
			}
			if !slices.Equal(b.sets, tc.want) {
				t.Fatalf("Set = %v; want %v", b.sets, tc.want)
			}
			if changed := provider.ChangeCount() != before; changed != (tc.fail == nil) {
				t.Fatalf("change count advanced = %v, want %v", changed, tc.fail == nil)
			}
		})
	}
}

func TestClipboardProxyReadRejectsOtherFormats(t *testing.T) {
	b := &recordingClipboardBackend{Backend: headless.New(80, 24)}
	app := runtime.New(b, runtime.Options{})
	defer app.Stop()

	_, err := app.ClipboardProvider().ReadRepresentation(t.Context(), 0, "image/png", false)
	if !errors.Is(err, dom.NotFoundError) {
		t.Fatalf("ReadRepresentation() error = %v, want NotFoundError", err)
	}
}

// syncClipboardBackend records OSC 52 writes made from the clipboard worker.
type syncClipboardBackend struct {
	*headless.Backend
	mu   sync.Mutex
	sets map[string]string
}

var _ backend.Clipboard = (*syncClipboardBackend)(nil)

func (b *syncClipboardBackend) Clipboard() backend.Clipboard { return b }
func (b *syncClipboardBackend) Request(string)               {}
func (b *syncClipboardBackend) Set(mime string, data []byte) {
	b.mu.Lock()
	defer b.mu.Unlock()

	if b.sets == nil {
		b.sets = make(map[string]string)
	}

	b.sets[mime] = string(data)
}

func (b *syncClipboardBackend) get(mime string) string {
	b.mu.Lock()
	defer b.mu.Unlock()

	return b.sets[mime]
}

func TestCtrlCCopiesStyledDocumentTextWithInputOnPage(t *testing.T) {
	const copied = "Bold italic"

	b := &syncClipboardBackend{Backend: headless.New(80, 24)}
	app := runtime.New(b, runtime.Options{})
	t.Cleanup(app.Stop)

	field := element.Input("")
	span := element.Span(copied)
	span.Style(style.S().Bold(true).Italic(true))
	app.Mount(element.Box(field, span))
	settleFrames(app)

	doc := app.Document()
	text := span.FirstChild()
	if err := doc.Selection().SetBaseAndExtent(text, 0, text, len(copied)); err != nil {
		t.Fatal(err)
	}

	field.Blur()

	if doc.IsElementFocused(field) {
		t.Fatal("input still focused after Blur")
	}

	app.ProcessRawEvent(&backend.RawKeyEvent{Key: key.Key{Code: 'c', Mod: key.ModCtrl}})

	deadline := time.Now().Add(2 * time.Second)
	for b.get("text/plain") == "" && time.Now().Before(deadline) {
		settleFrames(app)
	}

	if got := b.get("text/plain"); got != copied {
		t.Errorf("OSC 52 text/plain = %q, want %q", got, copied)
	}
	if doc.IsElementFocused(field) {
		t.Error("Ctrl+C focused the input and dropped the document selection")
	}
	if got := doc.Selection().String(); got != copied {
		t.Errorf("document selection = %q, want %q", got, copied)
	}
}

// settleFrames steps the terminal several times so that provider work done on
// a worker can settle on the loop.
func settleFrames(eng *runtime.Terminal) {
	const frames = 20

	for range frames {
		eng.Frame()
		time.Sleep(time.Millisecond)
	}
}

func newTestPasteEngine(
	t *testing.T,
	cb clipboard.Provider,
) (*runtime.Terminal, *element.TextAreaElement) {
	t.Helper()
	b := headless.New(80, 24)
	eng := runtime.New(b, runtime.Options{Clipboard: cb})
	t.Cleanup(eng.Stop)

	doc := eng.Document()
	if got := eng.ClipboardProvider(); got != cb {
		t.Fatalf("terminal provider = %T, want configured provider %T", got, cb)
	}

	ta := element.TextArea("")
	doc.AppendChild(ta)
	ta.Focus()
	return eng, ta
}

func TestTextAreaPasteAndCopyUseConfiguredClipboard(t *testing.T) {
	cb := new(clipboard.Memory)
	cb.Seed(map[string][]byte{"text/plain": []byte("clipboard text")})
	eng, ta := newTestPasteEngine(t, cb)

	eng.ProcessRawEvent(&backend.RawKeyEvent{Key: key.Key{Code: 'v', Mod: key.ModCtrl}})
	settleFrames(eng)

	if got := ta.Value(); got != "clipboard text" {
		t.Fatalf("textarea after paste = %q, want clipboard text", got)
	}

	ta.SetSelectionRange(0, len("clip"))
	eng.ProcessRawEvent(&backend.RawKeyEvent{Key: key.Key{Code: 'c', Mod: key.ModCtrl}})
	settleFrames(eng)

	if got := string(cb.RawItems()[0]["text/plain"]); got != "clip" {
		t.Fatalf("clipboard after copy = %q, want selected text %q", got, "clip")
	}
}

func TestEngine_KeyDownPreventDefaultCancelsPaste(t *testing.T) {
	cb := new(clipboard.Memory)
	cb.Seed(map[string][]byte{"text/plain": []byte("should not paste")})
	eng, ta := newTestPasteEngine(t, cb)

	pasteCount := 0
	ta.AddEventListener(event.EventKeyDown, func(e event.Event) {
		if !e.IsTrusted() || !e.Cancelable() || !e.Composed() || !e.Bubbles() {
			t.Error("wrong host keydown flags")
		}
		e.PreventDefault()
	})
	ta.AddEventListener(event.EventPaste, func(e event.Event) {
		pasteCount++
	})

	eng.ProcessRawEvent(&backend.RawKeyEvent{Key: key.Key{Code: 'v', Mod: key.ModCtrl}})
	eng.Frame()

	if pasteCount != 0 {
		t.Fatalf("paste listener fired %d times, want 0", pasteCount)
	}
	if got := ta.Value(); got != "" {
		t.Fatalf("textarea Value() = %q, want empty", got)
	}
}

func TestEngine_CtrlV_ExposesImageFileAndHonorsPreventDefault(t *testing.T) {
	cb := new(clipboard.Memory)
	cb.Seed(map[string][]byte{
		"image/png":  {0x89, 'P', 'N', 'G'},
		"text/plain": []byte("screenshot.png"),
	})
	eng, ta := newTestPasteEngine(t, cb)

	var gotImage []byte
	var gotText string
	ta.AddEventListener(event.EventPaste, func(e event.Event) {
		data := e.(*event.ClipboardEvent).ClipboardData()
		gotText = data.GetData("text/plain")
		for _, file := range data.Files() {
			if file.Type() != "image/png" {
				continue
			}

			e.PreventDefault()
			gotImage, _ = file.Bytes()
		}
	})

	eng.ProcessRawEvent(&backend.RawKeyEvent{Key: key.Key{Code: 'v', Mod: key.ModCtrl}})
	settleFrames(eng)

	if string(gotImage) != "\x89PNG" {
		t.Fatalf("got image/png = %q, want PNG header", gotImage)
	}
	if gotText != "screenshot.png" {
		t.Fatalf("got text/plain = %q, want %q", gotText, "screenshot.png")
	}
	if got := ta.Value(); got != "" {
		t.Fatalf("textarea Value() = %q, want empty because PreventDefault was called", got)
	}
}

func TestEngine_BracketedPaste_UsesRawTextAndHonorsPreventDefault(t *testing.T) {
	for _, tc := range []struct {
		name    string
		prevent bool
		want    string
	}{
		{name: "inserted", want: "screenshot.png"},
		{name: "prevented", prevent: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cb := new(clipboard.Memory)
			cb.Seed(map[string][]byte{"text/plain": []byte("system clipboard")})
			eng, ta := newTestPasteEngine(t, cb)

			var types []string
			var gotText string
			ta.AddEventListener(event.EventPaste, func(e event.Event) {
				data := e.(*event.ClipboardEvent).ClipboardData()
				types, gotText = data.Types(), data.GetData("text/plain")
				if tc.prevent {
					e.PreventDefault()
				}
			})

			eng.ProcessRawEvent(&backend.RawPasteEvent{Text: "screenshot.png"})

			if gotText != "screenshot.png" || !slices.Equal(types, []string{"text/plain"}) {
				t.Fatalf("paste data = %q %v, want only the bracketed text", gotText, types)
			}
			if got := ta.Value(); got != tc.want {
				t.Fatalf("textarea Value() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestEngine_EventCoalescing_MouseMove(t *testing.T) {
	b := headless.New(80, 24)
	e := runtime.New(b, runtime.Options{})
	defer e.Stop()

	count := 0
	div := element.NewBox(e.Document()).
		Style(style.S().Width(style.Pct(100)).Height(style.Pct(100)))
	div.AddEventListener(event.EventMouseMove, func(ev event.Event) {
		count++
	})
	e.Document().Body().AppendChild(div)

	// We need to trigger layout so hit testing works.
	e.Frame()

	// Push multiple mouse moves into the buffer.
	for _, raw := range []backend.RawEvent{
		&backend.RawMouseEvent{X: 1, Y: 1, Action: mouse.ActionMove},
		&backend.RawMouseEvent{X: 2, Y: 2, Action: mouse.ActionMove},
		&backend.RawMouseEvent{X: 3, Y: 3, Action: mouse.ActionMove},
	} {
		b.PostEvent(raw)
	}
	e.PostBatchForTest([]backend.RawEvent{<-b.Events(), <-b.Events(), <-b.Events()})
	e.Frame()

	if count != 1 {
		t.Errorf("expected 1 mousemove event, got %d", count)
	}
}

func TestEngine_EventCoalescing_WheelEvents(t *testing.T) {
	b := headless.New(80, 24)
	e := runtime.New(b, runtime.Options{})
	defer e.Stop()

	var lastDeltaY int
	count := 0
	div := element.NewBox(e.Document()).
		Style(style.S().Width(style.Pct(100)).Height(style.Pct(100)))
	div.AddEventListener(event.EventWheel, func(ev event.Event) {
		we := ev.(*event.WheelEvent)
		lastDeltaY = int(we.DeltaY)
		count++
	})
	e.Document().Body().AppendChild(div)

	// Layout.
	e.Frame()

	// Push multiple wheel events.
	for _, raw := range []backend.RawEvent{
		&backend.RawMouseEvent{X: 1, Y: 1, Action: mouse.ActionWheel, DeltaY: 1},
		&backend.RawMouseEvent{X: 1, Y: 1, Action: mouse.ActionWheel, DeltaY: 2},
		&backend.RawMouseEvent{X: 1, Y: 1, Action: mouse.ActionWheel, DeltaY: 3},
	} {
		b.PostEvent(raw)
	}
	e.PostBatchForTest([]backend.RawEvent{<-b.Events(), <-b.Events(), <-b.Events()})
	e.Frame()

	if count != 1 {
		t.Errorf("expected 1 wheel event, got %d", count)
	}
	if lastDeltaY != 6 {
		t.Errorf("expected deltaY 6, got %d", lastDeltaY)
	}
}

func TestTerminalColorSchemePreference(t *testing.T) {
	for _, tc := range []struct {
		pref     theme.Preference
		forced   theme.Scheme
		detected theme.Scheme
	}{
		{pref: theme.PreferenceLight, forced: theme.SchemeLight, detected: theme.SchemeDark},
		{pref: theme.PreferenceDark, forced: theme.SchemeDark, detected: theme.SchemeLight},
	} {
		t.Run(tc.pref.String(), func(t *testing.T) {
			e, b := newTestEngineWithCaps(t, backend.Caps{})
			t.Cleanup(e.Stop)
			terminalHost := terminal.FromDocument(e.Document())
			var changes []theme.Scheme
			terminalHost.AddEventListener(event.EventColorSchemeChange, func(ev event.Event) {
				if change, ok := ev.(*event.ColorSchemeEvent); ok && ev.Target() == e {
					changes = append(changes, change.Scheme)
				}
			})

			terminalHost.SetColorSchemePreference(tc.pref)
			terminalHost.SetColorSchemePreference(tc.pref)
			b.SetColorScheme(tc.detected)
			e.ProcessRawEvent(<-b.Events())
			if e.Caps().ColorScheme != tc.detected || e.ColorScheme() != tc.forced {
				t.Fatal("detection and preference did not stay independent")
			}

			terminalHost.SetColorSchemePreference(theme.PreferenceSystem)
			want := []theme.Scheme{tc.forced, tc.detected}
			if e.ColorScheme() != tc.detected || !slices.Equal(changes, want) {
				t.Errorf("effective = %v, changes = %v; want %v", e.ColorScheme(), changes, want)
			}
		})
	}
}

func TestEngineColorSchemeEvents(t *testing.T) {
	e, b := newTestEngineWithCaps(t, backend.Caps{ColorScheme: style.ColorSchemeDark})
	defer e.Stop()
	window := terminal.FromDocument(e.Document())
	if window.ColorScheme() != style.ColorSchemeDark {
		t.Fatalf("initial scheme: %s", window.ColorScheme())
	}

	var changes int
	window.AddEventListener(event.EventColorSchemeChange, func(ev event.Event) {
		if ev.CurrentTarget() != window {
			t.Error("terminal window returned a different event target")
		}
		changes++
		change, ok := ev.(*event.ColorSchemeEvent)
		if !ok || change.Scheme != window.ColorScheme() || ev.Bubbles() || ev.Target() != window {
			t.Errorf("unexpected scheme event: %+v", ev)
		}
	})
	for _, next := range []style.ColorScheme{style.ColorSchemeLight, style.ColorSchemeDark} {
		b.SetColorScheme(next)
		e.ProcessRawEvent(<-b.Events())
		e.ProcessRawEvent(&backend.RawColorSchemeEvent{Scheme: next})
		if b.Caps().ColorScheme != next || e.ColorScheme() != next {
			t.Fatalf("scheme not updated to %s", next)
		}
	}
	if changes != 2 {
		t.Fatalf("got %d events, want 2", changes)
	}
	b.CloseEvents()
	b.SetColorScheme(style.ColorSchemeLight)
}

// TestEngine_Frame_NoOp_WhenClean verifies that a frame with no dirty bits
// does not trigger BeginFrame / EndFrame on the backend.
func TestEngine_Frame_NoOp_WhenClean(t *testing.T) {
	t.Parallel()

	e, b := newTestEngine(t)
	defer e.Stop()

	// Clear initial dirty bits from engine initialization (SetViewportSize).
	e.Frame()
	b.BeginFrameCalls = 0
	b.EndFrameCalls = 0

	e.Frame()

	if b.BeginFrameCalls != 0 {
		t.Errorf("BeginFrameCalls = %d, want 0 (no dirty bits)", b.BeginFrameCalls)
	}
	if b.EndFrameCalls != 0 {
		t.Errorf("EndFrameCalls = %d, want 0 (no dirty bits)", b.EndFrameCalls)
	}
}

// TestEngine_Frame_RunsAllPhases_WhenAllDirty verifies that a frame with all
// dirty bits set triggers all five phases.
func TestEngine_Frame_RunsAllPhases_WhenAllDirty(t *testing.T) {
	t.Parallel()

	e, b := newTestEngine(t)
	defer e.Stop()

	// Clear initial dirty flags.
	e.Frame()
	b.BeginFrameCalls = 0
	b.EndFrameCalls = 0

	root := e.RenderView()
	root.MarkDirty(render.DirtyStyle | render.DirtyLayout | render.DirtyPaint)

	e.Frame()

	if b.BeginFrameCalls != 1 {
		t.Errorf("BeginFrameCalls = %d, want 1", b.BeginFrameCalls)
	}
	if b.EndFrameCalls != 1 {
		t.Errorf("EndFrameCalls = %d, want 1", b.EndFrameCalls)
	}
	if root.Flags()&render.DirtyLayout != 0 {
		t.Error("layout engine did not clear DirtyLayout")
	}
}

func TestRequestAnimationFrame(t *testing.T) {
	start := time.Unix(100, 0)
	clk := newFakeClock(start)
	e, _ := newTestEngine(t, runtime.Options{Clock: clk})
	defer e.Stop()

	var calls []int
	var cancel func()
	e.RequestAnimationFrame(func(now time.Time) {
		if !now.Equal(start) {
			t.Fatalf("first timestamp = %v, want %v", now, start)
		}
		clk.Advance(time.Second)
		calls = append(calls, 1)
		cancel()
		e.RequestAnimationFrame(func(time.Time) { calls = append(calls, 3) })
	})
	cancel = e.RequestAnimationFrame(func(time.Time) { t.Fatal("cancelled during frame") })
	e.RequestAnimationFrame(func(now time.Time) {
		if !now.Equal(start) {
			t.Fatalf("second timestamp = %v, want same frame time %v", now, start)
		}
		calls = append(calls, 2)
	})
	e.RequestAnimationFrame(func(time.Time) { t.Fatal("cancelled before frame") })()

	e.Frame()
	if !slices.Equal(calls, []int{1, 2}) {
		t.Fatalf("first frame calls = %v, want [1 2]", calls)
	}
	e.Frame()
	if !slices.Equal(calls, []int{1, 2, 3}) {
		t.Fatalf("second frame calls = %v, want [1 2 3]", calls)
	}
	e.OnFrameRendered(func() { t.Error("rendered with no remaining callbacks") })
	e.Frame()

	e.RequestAnimationFrame(func(time.Time) { t.Fatal("queued callback ran after stop") })
	e.Stop()
	e.RequestAnimationFrame(func(time.Time) { t.Fatal("accepted callback after stop") })
	e.Frame()
}

func TestConcurrentFrameRequests(t *testing.T) {
	e, _ := newTestEngine(t)
	defer e.Stop()

	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			for range 50 {
				e.RequestAnimationFrame(func(time.Time) {})()
			}
		})
	}
	e.Frame()
	wg.Wait()
	e.Frame()
}

func TestFrameTween(t *testing.T) {
	clk := newFakeClock(time.Unix(100, 0))
	e, _ := newTestEngine(t, runtime.Options{Clock: clk})
	defer e.Stop()

	var values []int
	anim := animation.New(e, animation.KeyframeEffect[int]{
		Keyframes:   animation.FromTo(0, 100),
		Interpolate: animation.IntInterpolator,
		Apply: func(v int) {
			values = append(values, v)
		},
		Options: animation.KeyframeOptions{
			EffectTiming: animation.EffectTiming{
				Duration: time.Second,
				Fill:     animation.FillForwards,
				Easing:   animation.Linear,
			},
		},
	})
	for range 4 {
		e.Frame()
		clk.Advance(time.Second / 2)
	}
	if anim.PlayState() != animation.PlayStateFinished {
		t.Fatal("tween did not finish")
	}
	e.OnFrameRendered(func() { t.Error("rendered another frame after tween finished") })
	e.Frame()
	if !slices.Equal(values, []int{0, 0, 50, 100}) {
		t.Fatalf("tween values = %v, want [0 0 50 100]", values)
	}
}

func TestCancelledRAFSkipsFrameAndReleasesCallback(t *testing.T) {
	e, _ := newTestEngine(t)
	defer e.Stop()
	e.Frame()
	e.OnFrameRendered(func() { t.Error("rendered after cancelling the only callback") })

	queue := func() (weak.Pointer[[64]byte], func()) {
		payload := new([64]byte)
		cancel := e.RequestAnimationFrame(func(time.Time) {
			t.Fatalf("released callback ran: %v", payload)
		})
		return weak.Make(payload), cancel
	}
	assertReleased := func(ptr weak.Pointer[[64]byte]) {
		t.Helper()
		for range 4 {
			goruntime.GC()
			if ptr.Value() == nil {
				return
			}
		}
		t.Fatal("engine retained callback payload")
	}

	cancelled, cancel := queue()
	cancel()
	e.Frame()
	assertReleased(cancelled)

	stopped, _ := queue()
	e.Stop()
	assertReleased(stopped)
	goruntime.KeepAlive(e)
}

// TestEngine_PhaseGate_StyleOnly verifies that only the style phase runs when
// only DirtyStyle is set.
func TestEngine_PhaseGate_StyleOnly(t *testing.T) {
	t.Parallel()

	e, b := newTestEngine(t)
	defer e.Stop()

	// Clear initial dirty flags (from SetViewportSize in newTestEngine).
	e.Frame()
	b.BeginFrameCalls = 0
	b.EndFrameCalls = 0

	root := e.RenderView()
	root.MarkDirty(render.DirtyStyle)

	e.Frame()

	// Style phase ran but no paint (no paint dirty).
	if b.BeginFrameCalls != 0 {
		t.Errorf("BeginFrameCalls = %d, want 0 (no paint dirty)", b.BeginFrameCalls)
	}
	// Layout Engine checks removed since LayoutNG runs implicitly through root node
}

// TestEngine_PhaseGate_LayoutOnly verifies that only the layout phase runs
// when only DirtyLayout is set.
func TestEngine_PhaseGate_LayoutOnly(t *testing.T) {
	t.Parallel()

	e, b := newTestEngine(t)
	defer e.Stop()

	// Clear initial dirty flags.
	e.Frame()
	b.BeginFrameCalls = 0
	b.EndFrameCalls = 0

	root := e.RenderView()
	root.MarkDirty(render.DirtyLayout)

	e.Frame()

	// Layout ran and triggered paint.
	if b.BeginFrameCalls != 1 {
		t.Errorf("BeginFrameCalls = %d, want 1 (layout triggers paint)", b.BeginFrameCalls)
	}
	if root.Flags()&render.DirtyLayout != 0 {
		t.Error("layout engine did not clear DirtyLayout")
	}
}

// TestEngine_PhaseGate_PaintOnly verifies that only the paint phase runs when
// only DirtyPaint is set.
func TestEngine_PhaseGate_PaintOnly(t *testing.T) {
	t.Parallel()

	e, b := newTestEngine(t)
	defer e.Stop()

	// Clear initial dirty flags.
	e.Frame()
	b.BeginFrameCalls = 0
	b.EndFrameCalls = 0

	root := e.RenderView()
	root.MarkDirty(render.DirtyPaint)

	e.Frame()

	// Paint phase ran.
	if b.BeginFrameCalls != 1 {
		t.Errorf("BeginFrameCalls = %d, want 1 (paint dirty)", b.BeginFrameCalls)
	}
}

// ---------------------------------------------------------------------------
// Frame loop / lifecycle tests
// ---------------------------------------------------------------------------

// TestEngine_Run_RestoresAfterPanic verifies cleanup during panic unwinding.
func TestEngine_Run_RestoresAfterPanic(t *testing.T) {
	eng, b := newTestEngine(t, runtime.Options{ShutdownTimeout: 10 * time.Millisecond})
	started := make(chan struct{})
	release := make(chan struct{})
	defer close(release)

	eng.Scheduler().RunBackground(func(context.Context) {
		close(started)
		<-release
	})
	<-started

	stopped := false
	eng.AddEventListener(event.EventStop, func(event.Event) {
		stopped = true
		if b.RestoreCalls != 0 {
			t.Error("terminal was restored before stop hooks ran")
		}
	})

	want := fmt.Errorf("panic from microtask")
	eng.Post(func() {
		panic(want)
	})

	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()

	defer func() {
		if got := recover(); got != want {
			t.Errorf("Run panic = %v, want original panic %v", got, want)
		}

		if !stopped {
			t.Error("Run did not stop the engine")
		}

		if b.RestoreCalls != 1 {
			t.Errorf("Restore calls = %d, want 1", b.RestoreCalls)
		}
	}()

	_ = eng.Run(ctx)
}

func TestDocumentHasFocusFollowsTerminal(t *testing.T) {
	e, _ := newTestEngine(t)
	doc := e.Document()
	if !doc.HasFocus() {
		t.Fatal("terminal should start focused")
	}

	for _, focused := range []bool{false, true} {
		e.ProcessRawEvent(&backend.RawFocusEvent{Focused: focused})
		if doc.HasFocus() != focused {
			t.Errorf("expected document focus %t", focused)
		}
	}
}

// TestEngine_Run_StopHooksMayTouchTheDOM verifies that stop hooks, such as a
// Kitex root unmounting its tree, run in the loop's task scope however Run
// ends, so strict builds accept their DOM access.
func TestEngine_Run_StopHooksMayTouchTheDOM(t *testing.T) {
	tests := []struct {
		name string
		end  func(e *runtime.Terminal, cancel context.CancelFunc)
	}{
		{
			name: "context canceled",
			end: func(_ *runtime.Terminal, cancel context.CancelFunc) {
				cancel()
			},
		},
		{
			name: "Stop from a task",
			end: func(e *runtime.Terminal, _ context.CancelFunc) {
				e.Post(e.Stop)
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e, _ := newTestEngine(t)
			box := element.NewBox(e.Document())
			e.Mount(box)
			touched := false
			e.AddEventListener(event.EventStop, func(event.Event) {
				if e.Document().HasFocus() {
					t.Error("terminal retained focus during stop")
				}
				box.AppendChild(element.NewBox(e.Document()))
				touched = box.FirstChild() != nil
			})

			ctx, cancel := context.WithTimeout(t.Context(), time.Second)
			defer cancel()
			tt.end(e, cancel)

			var err any
			func() {
				defer func() { err = recover() }()
				_ = e.Run(ctx)
			}()
			if err != nil {
				t.Fatalf("Run panicked: %v", err)
			}
			if !touched {
				t.Error("the stop hook did not run")
			}
		})
	}
}

// TestEngine_Run_BlocksUntilStop verifies that Run blocks until Stop is called.
func TestEngine_Run_BlocksUntilStop(t *testing.T) {
	t.Parallel()

	e, _ := newTestEngine(t)

	done := make(chan struct{})
	go func() {
		err := e.Run(context.Background())
		if err != nil {
			t.Errorf("Run returned error: %v", err)
		}
		close(done)
	}()

	// Give it a moment to start.
	time.Sleep(20 * time.Millisecond)
	e.Stop()

	select {
	case <-done:
		// OK.
	case <-time.After(1 * time.Second):
		t.Fatal("Run did not exit after Stop")
	}
}

// ---------------------------------------------------------------------------
// Macro / Microtask tests
// ---------------------------------------------------------------------------

func TestDispatchEventCallbackScope(t *testing.T) {
	for _, tc := range []struct {
		name string
		want []string
	}{
		{"direct", []string{"A", "micro", "nested", "B", "return"}},
		{"listener", []string{"A", "B", "return", "micro", "nested", "outer B"}},
		{"PostMacro", []string{"A", "B", "return", "micro", "nested", "next"}},
		{"rAF", []string{"A", "B", "return", "micro", "nested", "next"}},
		{"observer", []string{"A", "B", "return", "micro", "nested", "next"}},
		{"microtask", []string{"A", "B", "return", "micro", "nested"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := runtime.New(headless.New(20, 5), runtime.Options{})
			t.Cleanup(e.Stop)
			box := element.NewBox(e.Document())
			e.Document().AppendChild(box)
			var got []string
			record := func(s string) { got = append(got, s) }
			box.AddEventListener(event.EventClick, func(event.Event) {
				record("A")
				e.Post(func() {
					record("micro")
					e.Post(func() { record("nested") })
				})
			})
			box.AddEventListener(event.EventClick, func(event.Event) { record("B") })
			dispatch := func() {
				box.DispatchEvent(event.New(event.EventClick, event.Init{Bubbles: true}))
				record("return")
			}
			switch tc.name {
			case "direct":
				dispatch()
			case "listener":
				box.AddEventListener(event.EventChange, func(event.Event) { dispatch() })
				box.AddEventListener(event.EventChange, func(event.Event) { record("outer B") })
				box.DispatchEvent(event.New(event.EventChange, event.Init{Bubbles: true}))
			case "PostMacro":
				e.PostMacro(dispatch)
				e.PostMacro(func() { record("next") })
				e.Frame()
			case "rAF":
				e.RequestAnimationFrame(func(time.Time) { dispatch() })
				e.RequestAnimationFrame(func(time.Time) { record("next") })
				e.Frame()
			case "observer":
				e.OnFrameRendered(dispatch)
				e.OnFrameRendered(func() { record("next") })
				e.Frame()
			case "microtask":
				e.Post(dispatch)
				e.Frame()
			}
			if !slices.Equal(got, tc.want) {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
}

func TestEngine_Post_RunsInMicrotaskPhase(t *testing.T) {
	t.Parallel()

	e, _ := newTestEngine(t)
	defer e.Stop()

	var run bool
	e.Post(func() { run = true })

	e.Frame()

	if !run {
		t.Error("microtask was not executed")
	}
}

// TestEngine_PostMacro_RespectsBudget verifies that macrotasks are capped
// by the count budget.
func TestEngine_PostMacro_RespectsBudget(t *testing.T) {
	t.Parallel()

	e, _ := newTestEngine(t, runtime.Options{
		MacroTaskBudget: 2,
	})
	defer e.Stop()

	var count atomic.Int32
	for range 5 {
		e.PostMacro(func() { count.Add(1) })
	}

	e.Frame()

	if count.Load() != 2 {
		t.Errorf("executed %d macrotasks, want 2 (budget-capped)", count.Load())
	}

	e.Frame()

	if count.Load() != 4 {
		t.Errorf("after 2nd frame, executed %d total macrotasks, want 4", count.Load())
	}
}

// ---------------------------------------------------------------------------
// Worker pool tests
// ---------------------------------------------------------------------------

func TestEngine_Scheduler_RunBackground(t *testing.T) {
	t.Parallel()

	e, _ := newTestEngine(t)
	defer e.Stop()

	var runs atomic.Int32
	var completes atomic.Int32

	e.Scheduler().RunBackground(func(ctx context.Context) {
		runs.Add(1)
		e.Scheduler().QueueMicrotask(func() {
			completes.Add(1)
		})
	})

	// Wait for job to run and result to be posted.
	deadline := time.Now().Add(500 * time.Millisecond)
	for time.Now().Before(deadline) {
		if runs.Load() > 0 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}

	if runs.Load() == 0 {
		t.Fatal("task did not run on worker")
	}

	// The job queues its completion after it counts the run, so keep running
	// frames until the microtask has been queued and executed.
	deadline = time.Now().Add(500 * time.Millisecond)
	for completes.Load() == 0 && time.Now().Before(deadline) {
		e.Frame()
		time.Sleep(time.Millisecond)
	}

	if completes.Load() == 0 {
		t.Error("completion microtask was not called")
	}
}

// ---------------------------------------------------------------------------
// Resize and Re-layout tests
// ---------------------------------------------------------------------------

func TestEngine_Resize(t *testing.T) {
	b := headless.New(80, 24)
	e := runtime.New(b, runtime.Options{})
	defer e.Stop()

	// 1. Initial Frame
	e.Frame()
	if e.RenderView().ViewportSize().Width != 80 {
		t.Errorf("initial viewport width = %v, want 80", e.RenderView().ViewportSize().Width)
	}
	if b.BeginFrameCalls != 1 {
		t.Errorf("initial BeginFrameCalls = %d, want 1", b.BeginFrameCalls)
	}

	// 2. Simulate Resize
	e.RenderView().SetViewportSize(geom.Size{Width: 120, Height: 40})

	// Check if dirty bits are set
	if e.RenderView().Flags()&render.DirtyLayout == 0 {
		t.Error("DirtyLayout not set after SetViewportSize")
	}
	if e.RenderView().Flags()&render.DirtyPaint == 0 {
		t.Error("DirtyPaint not set after SetViewportSize")
	}

	b.BeginFrameCalls = 0
	e.Frame()

	if e.RenderView().ViewportSize().Width != 120 {
		t.Errorf("after resize viewport width = %v, want 120", e.RenderView().ViewportSize().Width)
	}
	if b.BeginFrameCalls != 1 {
		t.Errorf("after resize BeginFrameCalls = %d, want 1", b.BeginFrameCalls)
	}
}

func TestEngine_ChildDirtyLayout_TriggersParentRelayout(t *testing.T) {
	b := headless.New(80, 24)
	e := runtime.New(b, runtime.Options{})
	defer e.Stop()

	doc := e.Document()
	root := e.RenderView()

	// Create a child
	child := element.NewBox(doc)
	doc.AppendChild(child)

	e.Frame() // Initial layout
	b.BeginFrameCalls = 0
	b.EndFrameCalls = 0

	// Get child's render object
	childRO := e.RenderObject(child)
	if childRO == nil {
		t.Fatal("child render object not found")
	}

	// Mark child dirty
	childRO.MarkDirty(render.DirtyLayout | render.DirtyPaint)

	// Parent (root) should now have ChildNeedsLayout
	if root.Flags()&render.ChildNeedsLayout == 0 {
		t.Error("root does not have ChildNeedsLayout after child MarkDirty")
	}

	e.Frame()

	if b.BeginFrameCalls != 1 {
		t.Errorf("BeginFrameCalls = %d, want 1 (child was dirty)", b.BeginFrameCalls)
	}
}

// ---------------------------------------------------------------------------
// Custom Render Object tests
// ---------------------------------------------------------------------------

type customNode struct {
	internaldom.ElementStorage
	created bool
}

func (c *customNode) CreateRenderObject() render.Object {
	c.created = true
	return render.NewBox(c, c)
}

func TestEngine_CustomRenderObject(t *testing.T) {
	e, _ := newTestEngine(t)
	defer e.Stop()

	doc := e.Document()
	cn := &customNode{}
	cn.ElementStorage = internaldom.NewElement(doc, "custom", cn)
	doc.AppendChild(cn)

	e.Frame()

	if !cn.created {
		t.Error("CustomObjectProvider.CreateRenderObject was not called")
	}

	if e.RenderObject(cn) == nil {
		t.Error("custom node has no render object")
	}
}

type wrappedNode struct{ *customNode }

func TestEngine_CustomRenderObject_Wrapped(t *testing.T) {
	e, _ := newTestEngine(t)
	defer e.Stop()

	doc := e.Document()
	cn := &customNode{}
	wn := &wrappedNode{customNode: cn}
	cn.ElementStorage = internaldom.NewElement(doc, "wrapper", wn)

	doc.AppendChild(wn)

	e.Frame()

	if !cn.created {
		t.Error("CustomObjectProvider.CreateRenderObject was not called on inner node")
	}

	if e.RenderObject(wn) == nil {
		t.Error("wrapped node has no render object")
	}
}

func TestEngine_SetTimeout(t *testing.T) {
	e, _ := newTestEngine(t)
	defer e.Stop()

	var called atomic.Bool
	timer := e.SetTimeout(func() {
		called.Store(true)
	}, 10*time.Millisecond)
	defer timer.Stop()

	// Initially not called
	e.Frame()
	if called.Load() {
		t.Error("SetTimeout called prematurely")
	}

	// Wait for the timeout to elapse
	time.Sleep(30 * time.Millisecond)

	// Since callback is queued as a microtask, we need to run a frame to execute it
	e.Frame()
	if !called.Load() {
		t.Error("SetTimeout callback was not executed after delay")
	}
}

func TestEngine_SetTimeout_Cancel(t *testing.T) {
	e, _ := newTestEngine(t)
	defer e.Stop()

	var called atomic.Bool
	timer := e.SetTimeout(func() {
		called.Store(true)
	}, 20*time.Millisecond)

	// Stop it immediately
	timer.Stop()

	// Wait for delay to pass
	time.Sleep(40 * time.Millisecond)

	e.Frame()
	if called.Load() {
		t.Error("SetTimeout callback was executed despite being stopped")
	}
}

func TestEngine_SetInterval(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		e, _ := newTestEngine(t)
		defer e.Stop()

		const interval = 10 * time.Millisecond
		var count atomic.Int32
		timer := e.SetInterval(func() {
			count.Add(1)
		}, interval)

		<-time.After(2 * interval)
		synctest.Wait()
		e.Frame()
		c := count.Load()
		if c < 2 {
			t.Errorf("expected at least 2 ticks, got %d", c)
		}

		<-time.After(interval)
		synctest.Wait()
		timer.Stop()
		<-time.After(2 * interval)
		synctest.Wait()
		e.Frame()
		c2 := count.Load()
		if c2 != c {
			t.Errorf("count changed after Stop: was %d, now %d", c, c2)
		}
	})
}

func TestEngine_DynamicStyleChange(t *testing.T) {
	e, b := newTestEngine(t)
	defer e.Stop()

	red := color.RGBA{R: 255, G: 0, B: 0, A: 255}
	box := element.NewBox(e.Document())
	box.Style(style.S().Foreground(red))

	e.Document().AppendChild(box)

	e.Frame() // Initial frame should paint

	// Verify initial computed style
	ro := e.RenderObject(box)
	if ro == nil {
		t.Fatalf("expected render object for box")
	}
	if term.ComputedStyle(ro).Foreground != red {
		t.Fatalf("expected foreground to be red, got %v", term.ComputedStyle(ro).Foreground)
	}

	b.BeginFrameCalls = 0
	b.EndFrameCalls = 0

	// Now update the style to blue
	blue := color.RGBA{R: 0, G: 0, B: 255, A: 255}
	box.Style(style.S().Foreground(blue))

	e.Frame() // Second frame

	// Verify updated computed style
	if term.ComputedStyle(ro).Foreground != blue {
		t.Errorf("expected foreground to be updated to blue, got %v", term.ComputedStyle(ro).Foreground)
	}

	// Verify that it repainted!
	if b.BeginFrameCalls != 1 {
		t.Errorf("expected BeginFrameCalls = 1 (repaint on style change), got %d", b.BeginFrameCalls)
	}
}

func TestTerminalShortcuts(t *testing.T) {
	for _, kind := range []event.EventType{event.EventStop, event.EventClose} {
		t.Run(string(kind), func(t *testing.T) {
			e, _ := newTestEngine(t)
			order := ""
			register := e.OnStop
			if kind == event.EventClose {
				register = e.OnClose
			}

			e.AddEventListener(kind, func(event.Event) { order += "a" })
			register(func() { order += "b" })
			e.AddEventListener(kind, func(event.Event) { order += "c" })
			e.Stop()
			if order != "abc" {
				t.Errorf("order = %q, want abc", order)
			}
		})
	}
}

func TestTerminalShutdownEvents(t *testing.T) {
	e, b := newTestEngine(t)
	attached := terminal.FromDocument(e.Document())
	var got []string
	for _, typ := range []event.EventType{event.EventStop, event.EventClose} {
		attached.AddEventListener(typ, func(ev event.Event) {
			if ev.Target() != e || ev.CurrentTarget() != e || b.RestoreCalls != 0 {
				t.Errorf("%s did not reach the engine before restoration", typ)
			}

			got = append(got, string(ev.Type()))
			ev.PreventDefault()
			e.Post(func() { got = append(got, "microtask") })
		})
		e.AddEventListener(typ, func(event.Event) { got = append(got, "second") })
	}

	e.Stop()
	e.Stop()

	want := []string{"stop", "microtask", "second", "close", "microtask", "second"}
	if !slices.Equal(got, want) || b.RestoreCalls != 1 {
		t.Fatalf("shutdown = %v, restores = %d; want %v and one restore", got, b.RestoreCalls, want)
	}
}

func TestTerminalRequestsEngineFrame(t *testing.T) {
	e, _ := newTestEngineWithCaps(t, backend.Caps{})
	t.Cleanup(e.Stop)

	attached := terminal.FromDocument(e.Document())
	if attached != e || attached.Document() != e.Document() {
		t.Fatal("document and terminal do not share the engine")
	}

	if _, ok := e.ClipboardProvider().(*runtime.ClipboardProxy); !ok {
		t.Fatalf("default provider = %T, want backend proxy", e.ClipboardProvider())
	}
	if attached.Clipboard() == nil {
		t.Fatal("terminal has no W3C clipboard")
	}

	e.Mount(element.Box("frame"))
	e.Frame()
	frames := 0
	e.OnFrameRendered(func() {
		frames++
	})

	attached.RequestFrame()
	e.Frame()

	if frames != 1 {
		t.Fatalf("window request produced %d additional frames, want 1", frames)
	}
}

func TestTerminal_SetTitleAndBell(t *testing.T) {
	e, b := newTestEngineWithCaps(t, backend.Caps{Title: true, Bell: true, ProgressBar: true})
	defer e.Stop()

	term := terminal.FromDocument(e.Document())
	if term == nil {
		t.Fatalf("expected terminal object on document")
	}

	// 1. Test SetTitle
	term.SetTitle("Hello World")
	if !strings.Contains(b.Output.String(), "\x1b]2;Hello World\x07") {
		t.Errorf("expected SetTitle sequence in output, got %q", b.Output.String())
	}

	// Reset output buffer
	b.Output.Reset()

	// 2. Test Bell
	term.Bell()
	if !strings.Contains(b.Output.String(), "\x07") {
		t.Errorf("expected Bell sequence in output, got %q", b.Output.String())
	}

	// Reset output buffer
	b.Output.Reset()

	// 3. Test SetProgressBar
	term.SetProgressBar(backend.ProgressBarNormal, 75)
	if !strings.Contains(b.Output.String(), "\x1b]9;4;1;75\x07") {
		t.Errorf("expected SetProgressBar sequence in output, got %q", b.Output.String())
	}

	// Reset output buffer
	b.Output.Reset()

	// 4. Test SetProgramStatus
	e.SetProgramStatus(&backend.ProgramStatus{
		State: backend.ProgramStateWorking,
	})
	// Initially Caps.ProgramStatus is false in this test
	if b.ProgramStatus != nil {
		t.Errorf("expected SetProgramStatus to be no-op when caps disabled, got %v", b.ProgramStatus)
	}
}

func TestEngine_ProgramStatusSupportEvent(t *testing.T) {
	e, b := newTestEngine(t)
	defer e.Stop()

	if e.Caps().ProgramStatus {
		t.Errorf("expected initial Caps.ProgramStatus to be false")
	}

	received := false
	e.AddEventListener(terminal.EventProgramStatusSupport, func(ev event.Event) {
		received = ev.Type() == terminal.EventProgramStatusSupport && ev.Target() == e
	})

	e.ProcessRawEvent(&backend.RawProgramStatusSupportEvent{})

	if !received {
		t.Errorf("expected EventProgramStatusSupport to be dispatched to host")
	}

	if !e.Caps().ProgramStatus {
		t.Errorf("expected Caps.ProgramStatus to be true after support event")
	}

	// Now SetProgramStatus should work through Terminal
	term := terminal.FromDocument(e.Document())
	term.SetProgramStatus(&backend.ProgramStatus{
		State: backend.ProgramStateWorking,
		Title: "Building...",
	})

	if b.ProgramStatus == nil || b.ProgramStatus.State != backend.ProgramStateWorking {
		t.Errorf("expected ProgramStatus to be set on backend, got %v", b.ProgramStatus)
	}

	if !strings.Contains(b.Output.String(), "\x1b]7501;state=working") {
		t.Errorf("expected OSC 7501 sequence in output, got %q", b.Output.String())
	}

	// Clear program status
	term.SetProgramStatus(nil)
	if b.ProgramStatus != nil {
		t.Errorf("expected ProgramStatus to be nil after clear, got %v", b.ProgramStatus)
	}
	if !strings.Contains(b.Output.String(), "\x1b]7501;state=clear\x07") {
		t.Errorf("expected OSC 7501 clear sequence in output, got %q", b.Output.String())
	}
}

func TestEngine_ProgramResume_CapabilityAndLifecycle(t *testing.T) {
	t.Run("no-op when Caps.ProgramResume is false", func(t *testing.T) {
		e, b := newTestEngine(t)
		defer e.Stop()

		e.SetProgramResume(&backend.ProgramResume{Args: []string{"kite-app"}})
		if b.CurrentProgramResume() != nil {
			t.Fatalf("expected SetProgramResume to be a no-op when capability is disabled, got %+v", b.CurrentProgramResume())
		}
	})

	t.Run("forwards through Terminal and clears on normal Stop", func(t *testing.T) {
		b := headless.NewWithCaps(80, 24, backend.Caps{ProgramResume: true})
		e := runtime.New(b, runtime.Options{})

		term := terminal.FromDocument(e.Document())
		term.SetProgramResume(&backend.ProgramResume{
			Args: []string{"kite-app", "--session", "abc"},
			Dir:  "/tmp",
		})

		got := b.CurrentProgramResume()
		if got == nil || len(got.Args) != 3 || got.Dir != "/tmp" {
			t.Fatalf("expected ProgramResume to be forwarded to backend, got %+v", got)
		}

		e.Stop()
		if b.CurrentProgramResume() != nil {
			t.Fatalf("expected normal Stop() to clear ProgramResume, got %+v", b.CurrentProgramResume())
		}
		if !strings.Contains(b.Output.String(), "clear=1") {
			t.Fatalf("expected OSC 7577 clear sequence on normal Stop(), got %q", b.Output.String())
		}
	})

	t.Run("preserves ProgramResume when Run exits via ctx cancellation", func(t *testing.T) {
		b := headless.NewWithCaps(80, 24, backend.Caps{ProgramResume: true})
		e := runtime.New(b, runtime.Options{})
		defer e.Stop()

		e.SetProgramResume(&backend.ProgramResume{Args: []string{"kite-app"}, Dir: "/tmp"})

		ctx, cancel := context.WithCancel(context.Background())
		done := make(chan error, 1)
		go func() {
			done <- e.Run(ctx)
		}()

		time.Sleep(15 * time.Millisecond)
		cancel()

		select {
		case err := <-done:
			if err != context.Canceled {
				t.Fatalf("expected context.Canceled, got %v", err)
			}
		case <-time.After(time.Second):
			t.Fatal("timed out waiting for Engine.Run to exit on ctx cancellation")
		}

		if got := b.CurrentProgramResume(); got == nil || len(got.Args) != 1 || got.Args[0] != "kite-app" {
			t.Fatalf("expected ProgramResume to be preserved after ctx cancellation, got %+v", got)
		}
	})

	t.Run("preserves ProgramResume when backend Events channel closes", func(t *testing.T) {
		b := headless.NewWithCaps(80, 24, backend.Caps{ProgramResume: true})
		e := runtime.New(b, runtime.Options{})
		defer e.Stop()

		e.SetProgramResume(&backend.ProgramResume{Args: []string{"kite-app"}, Dir: "/tmp"})

		done := make(chan error, 1)
		go func() {
			done <- e.Run(context.Background())
		}()

		time.Sleep(15 * time.Millisecond)
		b.CloseEvents()

		select {
		case err := <-done:
			if err != nil {
				t.Fatalf("expected nil error when backend events close, got %v", err)
			}
		case <-time.After(time.Second):
			t.Fatal("timed out waiting for Engine.Run to exit on closed Events channel")
		}

		if got := b.CurrentProgramResume(); got == nil || len(got.Args) != 1 || got.Args[0] != "kite-app" {
			t.Fatalf("expected ProgramResume to be preserved after backend Events close, got %+v", got)
		}
	})
}

func TestEngine_InlineMode(t *testing.T) {
	b := headless.New(80, 24)
	e := runtime.New(b, runtime.Options{Inline: true})
	defer e.Stop()

	if !e.IsInline() {
		t.Fatalf("expected e.IsInline() to be true")
	}
	if !b.Inline {
		t.Fatalf("expected b.Inline to be true")
	}

	box1 := element.NewBox(e.Document())
	box1.Style(style.S().Height(style.Cells(1)))
	box2 := element.NewBox(e.Document())
	box2.Style(style.S().Height(style.Cells(1)))
	container := element.NewBox(e.Document())
	container.AppendChild(box1)
	container.AppendChild(box2)
	e.Mount(container)

	e.Frame()

	frame1 := b.LastFrame().Surface
	if frame1 == nil {
		t.Fatalf("expected a rendered frame")
	}
	if frame1.Height != 2 {
		t.Errorf("expected 2-row frame, got height %d", frame1.Height)
	}
	if frame1.Width != 80 {
		t.Errorf("expected width 80, got width %d", frame1.Width)
	}

	// Dynamically grow to 4 rows
	box3 := element.NewBox(e.Document())
	box3.Style(style.S().Height(style.Cells(1)))
	box4 := element.NewBox(e.Document())
	box4.Style(style.S().Height(style.Cells(1)))
	container.AppendChild(box3)
	container.AppendChild(box4)

	e.Frame()

	frame2 := b.LastFrame().Surface
	if frame2.Height != 4 {
		t.Errorf("expected 4-row frame after growing, got height %d", frame2.Height)
	}

	// Dynamically shrink back to 2 rows
	container.RemoveChild(box3)
	container.RemoveChild(box4)

	e.Frame()

	frame3 := b.LastFrame().Surface
	if frame3.Height != 2 {
		t.Errorf("expected 2-row frame after shrinking, got height %d", frame3.Height)
	}

	// Shrink to 0 rows
	container.RemoveChild(box1)
	container.RemoveChild(box2)

	e.Frame()

	frame4 := b.LastFrame().Surface
	if frame4.Height != 0 {
		t.Errorf("expected 0-row frame after removing all, got height %d", frame4.Height)
	}
}

func TestEngine_Clear_RepaintsMountedUI(t *testing.T) {
	for _, inline := range []bool{false, true} {
		t.Run(fmt.Sprintf("inline=%t", inline), func(t *testing.T) {
			e, b := newTestEngine(t, runtime.Options{Inline: inline})
			defer e.Stop()

			doc := e.Document()
			box := element.NewBox(doc)
			box.Style(style.S().Height(style.Cells(2)))
			box.AppendChild(doc.CreateTextNode("Composer"))
			e.Mount(box)
			e.Frame()
			initial := b.LastFrame().Surface
			e.Frame()
			if b.EndFrameCalls != 1 {
				t.Fatal("expected clean UI not to repaint")
			}

			e.Clear()

			if b.ClearCalls != 1 {
				t.Fatalf("expected one backend clear, got %d", b.ClearCalls)
			}
			if e.RenderView().Flags()&render.DirtyPaint == 0 {
				t.Error("expected Clear to mark render view paint-dirty")
			}
			e.Frame()
			if b.EndFrameCalls != 2 {
				t.Fatalf("expected Clear to force repaint, got %d frames", b.EndFrameCalls)
			}
			frame := b.LastFrame().Surface
			if frame.Height != initial.Height || frame.CellAt(0, 0).Content != "C" {
				t.Errorf("expected mounted UI repainted at row 0, got %#v", frame)
			}
		})
	}
}

func TestEngine_InsertAbove(t *testing.T) {
	b := headless.New(80, 24)
	e := runtime.New(b, runtime.Options{Inline: true})
	defer e.Stop()

	doc := internaldom.NewDocument()
	el := element.NewBox(doc)
	el.Style(style.S().Width(style.Cells(10)).Height(style.Cells(3)).Border(style.SingleBorder()))
	txt := doc.CreateTextNode("Hi")
	el.AppendChild(txt)

	e.InsertAbove(el)

	if len(b.InsertedAbove) != 1 {
		t.Fatalf("expected 1 buffer inserted above, got %d", len(b.InsertedAbove))
	}

	buf := b.InsertedAbove[0]
	if buf.Height != 3 {
		t.Errorf("expected inserted buffer height 3, got %d", buf.Height)
	}
	if buf.Width != 80 {
		t.Errorf("expected inserted buffer width 80, got %d", buf.Width)
	}

	// Check top-left corner has border
	c00 := buf.CellAt(0, 0)
	if c00.Content != "┌" {
		t.Errorf("expected top-left border ┌, got %q", c00.Content)
	}

	// Check text "H" at (1, 1) and "i" at (2, 1)
	c11 := buf.CellAt(1, 1)
	if c11.Content != "H" {
		t.Errorf("expected 'H' at (1,1), got %q", c11.Content)
	}
	c21 := buf.CellAt(2, 1)
	if c21.Content != "i" {
		t.Errorf("expected 'i' at (2,1), got %q", c21.Content)
	}
}

func TestEngine_InsertAbove_RepaintsInlineActiveFrameEvenWhenDOMUnchanged(t *testing.T) {
	e, b := newTestEngine(t, runtime.Options{Inline: true})
	defer e.Stop()

	doc := e.Document()
	box := element.NewBox(doc)
	box.Style(style.S().Width(style.Cells(30)).Height(style.Cells(2)))
	txt := doc.CreateTextNode("Active inline UI")
	box.AppendChild(txt)
	e.Mount(box)

	// First frame mounts and paints the active inline UI.
	e.Frame()

	if b.BeginFrameCalls != 1 || b.EndFrameCalls != 1 {
		t.Fatalf("expected 1 initial frame, got Begin=%d End=%d", b.BeginFrameCalls, b.EndFrameCalls)
	}
	lastFrame := b.LastFrame().Surface
	if lastFrame == nil || lastFrame.Height != 2 {
		t.Fatalf("expected 2-row initial frame, got %#v", lastFrame)
	}
	if lastFrame.CellAt(0, 0).Content != "A" {
		t.Errorf("expected 'A' at (0, 0), got %q", lastFrame.CellAt(0, 0).Content)
	}

	// Reset frame counters
	b.BeginFrameCalls = 0
	b.EndFrameCalls = 0

	// A clean frame without any DOM or dirty changes should NOT repaint.
	e.Frame()
	if b.BeginFrameCalls != 0 || b.EndFrameCalls != 0 {
		t.Fatalf("expected 0 frames when clean, got Begin=%d End=%d", b.BeginFrameCalls, b.EndFrameCalls)
	}

	// Insert static content above using a detached DOM node.
	staticDoc := internaldom.NewDocument()
	staticEl := element.NewBox(staticDoc)
	staticEl.Style(style.S().Width(style.Cells(20)).Height(style.Cells(1)))
	staticEl.AppendChild(staticDoc.CreateTextNode("Static item"))

	e.InsertAbove(staticEl)

	if len(b.InsertedAbove) != 1 {
		t.Fatalf("expected 1 buffer in InsertedAbove, got %d", len(b.InsertedAbove))
	}
	if b.InsertedAbove[0].CellAt(0, 0).Content != "S" {
		t.Errorf("expected 'S' in static buffer, got %q", b.InsertedAbove[0].CellAt(0, 0).Content)
	}

	// Calling InsertAbove should have marked renderView paint-dirty.
	if e.RenderView().Flags()&render.DirtyPaint == 0 {
		t.Errorf("expected RenderView to have DirtyPaint flag set after InsertAbove")
	}

	// Even though the active DOM tree was NOT modified, the next Frame() must repaint
	// the active inline content.
	e.Frame()

	if b.BeginFrameCalls != 1 || b.EndFrameCalls != 1 {
		t.Fatalf("expected active frame to be repainted after InsertAbove, got Begin=%d End=%d", b.BeginFrameCalls, b.EndFrameCalls)
	}
	repaintedFrame := b.LastFrame().Surface
	if repaintedFrame == nil || repaintedFrame.Height != 2 {
		t.Fatalf("expected repainted frame height 2, got %#v", repaintedFrame)
	}
	if repaintedFrame.CellAt(0, 0).Content != "A" {
		t.Errorf("expected 'A' at (0, 0) in repainted frame, got %q", repaintedFrame.CellAt(0, 0).Content)
	}
}

func TestEngine_InlineMode_OverflowClampsAndBottomAnchors(t *testing.T) {
	b := headless.New(80, 20)
	e := runtime.New(b, runtime.Options{Inline: true})
	defer e.Stop()

	doc := e.Document()
	container := element.NewBox(doc)

	// 50 lines of streaming text
	for i := range 50 {
		line := element.NewBox(doc)
		line.Style(style.S().Height(style.Cells(1)))
		line.AppendChild(doc.CreateTextNode(fmt.Sprintf("streaming line %02d", i)))
		container.AppendChild(line)
	}

	// Bottom input composer (height 1)
	input := element.NewInput(doc, "composer text")
	input.Style(style.S().Height(style.Cells(1)).Width(style.Cells(30)))
	container.AppendChild(input)

	// Bottom status bar (height 1)
	statusBar := element.NewBox(doc)
	statusBar.Style(style.S().Height(style.Cells(1)))
	statusBar.AppendChild(doc.CreateTextNode("Status: Running"))
	container.AppendChild(statusBar)

	e.Mount(container)
	input.Focus()

	e.Frame()

	// 1. The painted frame buffer height is clamped to viewport.Height (20)
	lastFrame := b.LastFrame().Surface
	if lastFrame == nil {
		t.Fatalf("expected a rendered frame")
	}
	if lastFrame.Height != 20 {
		t.Fatalf("expected painted frame buffer height clamped to 20, got %d", lastFrame.Height)
	}

	// 2. The frame shows the bottom 20 rows (lines 32..49 + input composer + status bar)
	getLine := func(buf *backend.Buffer, y int) string {
		var sb strings.Builder
		for x := 0; x < buf.Width; x++ {
			sb.WriteString(buf.CellAt(x, y).Content)
		}
		return strings.TrimRight(sb.String(), " ")
	}

	// Row 0 of the clamped viewport should show line 32 (tail of streaming text, NOT line 00)
	if !strings.HasPrefix(getLine(lastFrame, 0), "streaming line 32") {
		t.Errorf("expected row 0 to show 'streaming line 32', got %q", getLine(lastFrame, 0))
	}
	// Row 18 shows the input composer
	if !strings.Contains(getLine(lastFrame, 18), "composer text") {
		t.Errorf("expected row 18 to contain 'composer text', got %q", getLine(lastFrame, 18))
	}
	// Row 19 shows the status bar
	if !strings.Contains(getLine(lastFrame, 19), "Status: Running") {
		t.Errorf("expected row 19 to contain 'Status: Running', got %q", getLine(lastFrame, 19))
	}

	// 3. Hardware cursor for the focused input:
	// It should be visible and positioned at row 18 within the 20-row viewport.
	if !b.Cursor.Visible {
		t.Errorf("expected hardware cursor to be visible")
	}
	if b.Cursor.Y != 18 {
		t.Errorf("expected hardware cursor Y = 18, got %d", b.Cursor.Y)
	}
}

func BenchmarkPipeline_Standard(b *testing.B) {
	mockBackend := headless.New(80, 24)
	e := runtime.New(mockBackend, runtime.Options{})
	for b.Loop() {
		e.Frame()
	}
}

func BenchmarkPipeline_Profiling(b *testing.B) {
	mockBackend := headless.New(80, 24)
	e := runtime.New(mockBackend, runtime.Options{Profiler: true})
	for b.Loop() {
		e.Frame()
	}
}

func BenchmarkEngine_ScrollOnly_1000Nodes(b *testing.B) {
	mockBackend := headless.New(120, 40)
	e := runtime.New(mockBackend, runtime.Options{})

	doc := e.Document()

	// Content Area
	content := element.NewBox(doc)
	content.Style(style.S().
		Width(style.Pct(100)).
		Height(style.Pct(100)).
		Display(style.DisplayFlex).
		FlexDirection(style.FlexColumn).
		Overflow(style.OverflowAuto))

	// Add 200 row items to get around 1000 nodes total.
	for i := range 200 {
		row := element.NewBox(doc)
		row.Style(style.S().
			Display(style.DisplayFlex).
			FlexDirection(style.FlexRow).
			Padding(0, 1).
			Border(style.SingleBorder()))

		titleBox := element.NewBox(doc)
		titleBox.Style(style.S().Width(style.Pct(50)))
		txt := doc.CreateTextNode(fmt.Sprintf("Item Title #%d", i))
		titleBox.AppendChild(txt)

		badge := element.NewBox(doc)
		badge.Style(style.S().
			Background(color.RGBA{R: 100, G: 200, B: 100, A: 255}).
			Padding(0, 1))
		badge.AppendChild(doc.CreateTextNode("ACTIVE"))

		row.AppendChild(titleBox)
		row.AppendChild(badge)
		content.AppendChild(row)
	}

	e.Mount(content)
	e.Frame() // Initial sync, style, layout, paint

	b.ReportAllocs()
	for i := 0; b.Loop(); i++ {
		// Change scroll to trigger a scroll update
		content.ScrollTo(0, float32(i%100))

		// Execute pipeline frame
		e.Frame()
	}
}

func BenchmarkEngine_HitTest_TextArea(b *testing.B) {
	be := headless.New(80, 24)
	e := runtime.New(be, runtime.Options{})
	defer e.Stop()

	// 500 lines.
	var sb strings.Builder
	for range 500 {
		sb.WriteString("This is a reasonably long line of text for testing hit testing performance\n")
	}
	txa := element.NewTextArea(e.Document(), sb.String())
	e.Document().AppendChild(txa)
	e.Frame() // Layout

	for b.Loop() {
		// Hit test at the very last line to force walking all fragments if the implementation is linear.
		e.HitTest(10, 20)
	}
}

func BenchmarkEngine_ScrollBurst_Coalesced(b *testing.B) {
	be := headless.New(80, 24)
	e := runtime.New(be, runtime.Options{})
	defer e.Stop()

	var sb strings.Builder
	for range 1000 {
		sb.WriteString("Line content\n")
	}
	txa := element.NewTextArea(e.Document(), sb.String())
	e.Document().AppendChild(txa)
	e.Frame() // Initial layout

	batch := make([]backend.RawEvent, 500)
	for b.Loop() {
		// Simulate 500 wheel ticks arriving before the 8ms ticker fires.
		for i := range batch {
			me := backend.AcquireRawMouseEvent()
			me.X = 10
			me.Y = 10
			me.Action = mouse.ActionWheel
			me.DeltaY = 1
			batch[i] = me
		}
		e.PostBatchForTest(batch)
		e.Frame()
	}
}

func BenchmarkEngine_ScrollBurst_NonCoalesced(b *testing.B) {
	be := headless.New(80, 24)
	e := runtime.New(be, runtime.Options{})
	defer e.Stop()

	var sb strings.Builder
	for range 1000 {
		sb.WriteString("Line content\n")
	}
	txa := element.NewTextArea(e.Document(), sb.String())
	e.Document().AppendChild(txa)
	e.Frame() // Initial layout

	for b.Loop() {
		// Simulate 500 wheel ticks, each triggering a frame (no coalescing).
		for range 500 {
			me := backend.AcquireRawMouseEvent()
			me.X = 10
			me.Y = 10
			me.Action = mouse.ActionWheel
			me.DeltaY = 1
			e.PostBatchForTest([]backend.RawEvent{me})
			e.Frame()
		}
	}
}
