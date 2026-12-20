package integration_test

import (
	"slices"
	"testing"

	"github.com/masterkeysrd/kite/core/clipboard"
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/dom/domtest"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/key"
	gfxbackend "github.com/masterkeysrd/kite/gfx/backend"
	gfxelement "github.com/masterkeysrd/kite/gfx/element"
	gfxruntime "github.com/masterkeysrd/kite/internal/gfx/runtime"
	"github.com/masterkeysrd/kite/internal/gpu/gputest"
	termruntime "github.com/masterkeysrd/kite/internal/term/runtime"
	termbackend "github.com/masterkeysrd/kite/term/backend"
	"github.com/masterkeysrd/kite/term/backend/headless"
	termelement "github.com/masterkeysrd/kite/term/element"
)

// changeLog records the clipboardchange events one host receives.
type changeLog struct {
	events  []*event.ClipboardChangeEvent
	trusted []bool
}

// watch listens for clipboardchange on target.
func (l *changeLog) watch(target dom.EventTarget) {
	target.AddEventListener(event.EventClipboardChange, func(ev event.Event) {
		change, ok := ev.(*event.ClipboardChangeEvent)
		if !ok {
			return
		}

		l.events = append(l.events, change)
		l.trusted = append(l.trusted, change.IsTrusted())
	})
}

// last returns the newest event, or nil.
func (l *changeLog) last() *event.ClipboardChangeEvent {
	if len(l.events) == 0 {
		return nil
	}

	return l.events[len(l.events)-1]
}

// changeWindow is a stepped GFX window that logs clipboardchange.
type changeWindow struct {
	win   *gfxruntime.Window
	field *gfxelement.TextInputElement
	log   *changeLog
}

// newChangeWindow opens a window of the app that owns services. Stepped
// windows start focused, so it removes focus to start unfocused.
func newChangeWindow(t *testing.T, services *gfxruntime.PlatformServices) *changeWindow {
	t.Helper()

	win := gfxruntime.New(gfxruntime.Options{
		Width: 360, Height: 160, ScaleFactor: 1,
		Platform: services,
	})
	win.Bind(new(gputest.Recorder))
	t.Cleanup(win.Close)

	field := gfxelement.TextInput("abc")
	win.Mount(gfxelement.Box(field))

	log := new(changeLog)
	log.watch(win.Platform().Clipboard())

	changed := &changeWindow{win: win, field: field, log: log}
	changed.focus(false)

	return changed
}

func (w *changeWindow) focus(focused bool) { gfxruntime.SetWindowFocused(w.win, focused) }

func (w *changeWindow) press(k key.Key) {
	w.win.HandleBackendInput(&gfxbackend.RawKeyEvent{Key: k})
}

// settleWindows steps every window so worker results reach their loops.
func settleWindows(windows ...*changeWindow) {
	settleFrames(func() {
		for _, w := range windows {
			w.win.StepFrame()
		}
	})
}

func newChangeServices(board clipboard.Provider) *gfxruntime.PlatformServices {
	return gfxruntime.NewPlatformServices(board, gfxbackend.Traits{}, nil)
}

func expectChangeCount(t *testing.T, name string, log *changeLog, want int) {
	t.Helper()

	if len(log.events) != want {
		t.Fatalf("%s clipboardchange events = %d, want %d", name, len(log.events), want)
	}
}

func TestGFXClipboardChangeFollowsFocus(t *testing.T) {
	board := new(clipboard.Memory)
	services := newChangeServices(board)
	first := newChangeWindow(t, services)
	second := newChangeWindow(t, services)

	first.focus(true)

	first.win.Platform().Clipboard().WriteText("one")
	first.win.Platform().Clipboard().WriteText("two")
	settleWindows(first, second)

	if len(first.log.events) == 0 {
		t.Fatal("focused window received no clipboardchange")
	}
	expectChangeCount(t, "unfocused window", second.log, 0)

	for _, trusted := range first.log.trusted {
		if !trusted {
			t.Error("clipboardchange is not trusted")
		}
	}

	latest := first.log.last()
	if got := latest.Types(); !slices.Equal(got, []string{"text/plain"}) {
		t.Errorf("Types() = %v, want [text/plain]", got)
	}

	second.focus(true)
	settleWindows(first, second)

	expectChangeCount(t, "second window after focus", second.log, 1)

	if second.log.last().ChangeIDBytes() != latest.ChangeIDBytes() {
		t.Error("windows of one app saw different change IDs")
	}
	if !second.log.trusted[0] {
		t.Error("deferred clipboardchange is not trusted")
	}
}

func TestGFXClipboardChangeOnClear(t *testing.T) {
	board := new(clipboard.Memory)
	board.SeedText("old")

	win := newChangeWindow(t, newChangeServices(board))
	win.focus(true)

	win.win.Platform().Clipboard().Write()
	settleWindows(win)

	expectChangeCount(t, "window", win.log, 1)

	if types := win.log.last().Types(); len(types) != 0 {
		t.Errorf("Types() after clear = %v, want none", types)
	}
}

func TestGFXClipboardChangeOnUserCopyAndCut(t *testing.T) {
	board := new(clipboard.Memory)
	services := newChangeServices(board)
	copying := newChangeWindow(t, services)
	other := newChangeWindow(t, services)

	copying.focus(true)
	copying.field.Focus()
	copying.field.SetSelectionRange(0, 3)

	copying.press(ctrl('c'))
	settleWindows(copying, other)

	expectChangeCount(t, "after copy", copying.log, 1)
	expectChangeCount(t, "other window after copy", other.log, 0)

	copying.press(ctrl('x'))
	settleWindows(copying, other)

	expectChangeCount(t, "after cut", copying.log, 2)

	if copying.log.events[0].ChangeIDBytes() == copying.log.events[1].ChangeIDBytes() {
		t.Error("copy and cut reported the same change ID")
	}

	other.focus(true)
	settleWindows(copying, other)

	expectChangeCount(t, "other window after focus", other.log, 1)
}

func TestGFXSyntheticClipboardEventsDoNotFireChange(t *testing.T) {
	board := new(clipboard.Memory)
	win := newChangeWindow(t, newChangeServices(board))

	win.focus(true)
	win.field.Focus()
	win.field.SetSelectionRange(0, 3)

	for _, typ := range []event.EventType{event.EventCopy, event.EventCut} {
		ev := event.NewClipboardEvent(typ, event.ClipboardEventInit{
			Bubbles:    true,
			Cancelable: true,
		})
		ev.ClipboardData().SetData("text/plain", "synthetic")

		win.field.DispatchEvent(ev)
	}

	settleWindows(win)

	expectChangeCount(t, "window", win.log, 0)

	if len(board.RawItems()) != 0 {
		t.Errorf("synthetic events wrote the clipboard: %v", board.RawItems())
	}
}

func TestGFXClipboardChangeReportsExternalCopyOnFocus(t *testing.T) {
	board := new(clipboard.Memory)
	win := newChangeWindow(t, newChangeServices(board))

	win.focus(true)
	settleWindows(win)
	expectChangeCount(t, "window before the external copy", win.log, 0)

	board.Seed(map[string][]byte{
		"text/plain":            []byte("plain"),
		"text/html":             []byte("<b>rich</b>"),
		"image/png":             []byte("png"),
		"image/svg+xml":         []byte("<svg/>"),
		"text/uri-list":         []byte("file:///x"),
		"web application/json":  []byte("{}"),
		"web text/x-kite-extra": []byte("extra"),
	})

	win.focus(true)
	settleWindows(win)

	expectChangeCount(t, "window after the external copy", win.log, 1)

	want := []string{"text/plain", "text/html", "image/png"}
	if got := win.log.last().Types(); !slices.Equal(got, want) {
		t.Errorf("Types() = %v, want only the mandatory %v", got, want)
	}

	win.focus(false)
	board.SeedText("while blurred")
	settleWindows(win)
	expectChangeCount(t, "blurred window", win.log, 1)

	win.focus(true)
	settleWindows(win)
	expectChangeCount(t, "window after refocus", win.log, 2)
}

func TestGFXAppsHaveUncorrelatedChangeIDs(t *testing.T) {
	var logs []*changeLog

	for range 2 {
		board := new(clipboard.Memory)
		board.SeedText("same count")

		win := newChangeWindow(t, newChangeServices(board))
		board.SeedText("same count again")

		win.focus(true)
		settleWindows(win)

		expectChangeCount(t, "app window", win.log, 1)

		logs = append(logs, win.log)
	}

	if logs[0].last().ChangeIDBytes() == logs[1].last().ChangeIDBytes() {
		t.Error("two apps produced the same change ID for the same change count")
	}
}

// changeTerminal is a headless terminal that logs clipboardchange.
type changeTerminal struct {
	app   *termruntime.Terminal
	field *termelement.InputElement
	log   *changeLog
}

func newChangeTerminal(t *testing.T, board clipboard.Provider) *changeTerminal {
	t.Helper()

	app := termruntime.New(headless.New(80, 24), termruntime.Options{Clipboard: board})
	t.Cleanup(app.Stop)

	field := termelement.Input("abc")
	app.Mount(termelement.Box(field))
	field.Focus()

	log := new(changeLog)
	log.watch(app.Clipboard())

	return &changeTerminal{app: app, field: field, log: log}
}

func (c *changeTerminal) press(k key.Key) {
	c.app.ProcessRawEvent(&termbackend.RawKeyEvent{Key: k})
}

func (c *changeTerminal) settle() { settleFrames(c.app.Frame) }

func TestTerminalClipboardShortcuts(t *testing.T) {
	ctrlShift := func(code rune) key.Key {
		return key.Key{Code: code, Mod: key.ModCtrl | key.ModShift}
	}
	cmd := func(code rune) key.Key { return key.Key{Code: code, Mod: key.ModSuper} }

	for _, tc := range []struct {
		name  string
		copy  key.Key
		cut   key.Key
		paste key.Key
	}{
		{name: "ctrl+shift", copy: ctrlShift('c'), cut: ctrlShift('x'), paste: ctrlShift('v')},
		{name: "cmd", copy: cmd('c'), cut: cmd('x'), paste: cmd('v')},
	} {
		t.Run(tc.name, func(t *testing.T) {
			board := new(clipboard.Memory)
			term := newChangeTerminal(t, board)

			term.field.SetSelectionRange(0, 3)
			term.press(tc.copy)
			term.settle()

			if got := string(firstItem(board)["text/plain"]); got != "abc" {
				t.Fatalf("clipboard after copy = %q, want abc", got)
			}
			if term.field.Value() != "abc" {
				t.Errorf("value after copy = %q, want abc", term.field.Value())
			}

			term.press(tc.cut)
			term.settle()

			if term.field.Value() != "" {
				t.Errorf("value after cut = %q, want empty", term.field.Value())
			}

			term.press(tc.paste)
			domtest.Eventually(t, func() bool {
				term.settle()

				return term.field.Value() == "abc"
			}, clipboardWait)

			if len(term.log.events) < 2 {
				t.Errorf("clipboardchange events = %d, want one per copy and cut",
					len(term.log.events))
			}
		})
	}
}

func TestTerminalClipboardChangeFollowsFocus(t *testing.T) {
	board := new(clipboard.Memory)
	term := newChangeTerminal(t, board)

	term.field.SetSelectionRange(0, 3)
	term.press(ctrl('c'))
	term.settle()

	expectChangeCount(t, "terminal after copy", term.log, 1)

	if !term.log.trusted[0] {
		t.Error("clipboardchange is not trusted")
	}

	term.app.ProcessRawEvent(&termbackend.RawFocusEvent{Focused: false})
	board.SeedText("outside")
	term.settle()

	expectChangeCount(t, "blurred terminal", term.log, 1)

	term.app.ProcessRawEvent(&termbackend.RawFocusEvent{Focused: true})
	term.settle()

	expectChangeCount(t, "terminal after refocus", term.log, 2)
}

func TestTerminalSyntheticClipboardEventsDoNotFireChange(t *testing.T) {
	board := new(clipboard.Memory)
	term := newChangeTerminal(t, board)

	term.field.SetSelectionRange(0, 3)
	term.field.DispatchEvent(event.NewClipboardEvent(event.EventCopy, event.ClipboardEventInit{
		Bubbles:    true,
		Cancelable: true,
	}))
	term.settle()

	expectChangeCount(t, "terminal", term.log, 0)
}
