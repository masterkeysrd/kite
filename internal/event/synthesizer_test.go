package event_test

import (
	"slices"
	"testing"
	"time"

	"github.com/masterkeysrd/kite/core/composition"
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/key"
	"github.com/masterkeysrd/kite/core/mouse"
	"github.com/masterkeysrd/kite/core/theme"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
	internal "github.com/masterkeysrd/kite/internal/event"
)

func TestSynthesizerDocumentFacts(t *testing.T) {
	state := event.EventStateChange
	color := event.EventColorSchemeChange
	dark := theme.Theme{SystemScheme: theme.SchemeDark, Scheme: theme.SchemeDark}
	for _, tc := range []struct {
		name string
		raw  internal.RawInput
		want []event.EventType
	}{
		{"focus", &internal.RawFocus{Focused: true}, []event.EventType{event.EventActivate}},
		{"blur", &internal.RawFocus{Focused: false}, []event.EventType{event.EventDeactivate}},
		{"maximize", &internal.RawWindowState{State: internal.DisplayMaximized},
			[]event.EventType{state}},
		{"fullscreen", &internal.RawWindowState{State: internal.DisplayFullscreen},
			[]event.EventType{state}},
		{"move", &internal.RawWindowState{
			Position: geom.Point{X: 3, Y: -5}, PositionKnown: true,
		}, []event.EventType{state}},
		{"resize", &internal.RawResize{Width: 42, Height: 30}, []event.EventType{event.EventResize}},
		{"scale", &internal.RawResize{Scale: 2}, []event.EventType{event.EventResize}},
		{"theme", &internal.RawTheme{Theme: theme.Theme{ReducedMotion: true}},
			[]event.EventType{event.EventThemeChange}},
		{"scheme", &internal.RawColorScheme{Scheme: dark.Scheme}, []event.EventType{color}},
		{"theme and scheme", &internal.RawTheme{Theme: dark},
			[]event.EventType{color, event.EventThemeChange}},
		{"backdrop", &internal.RawBackdropActive{Active: true},
			[]event.EventType{event.EventBackdropChange}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := internal.NewSynthesizer(nil, nil, internal.SynthesizerOptions{})
			got := s.Process(tc.raw)
			if len(got) != len(tc.want) {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
			for i, want := range tc.want {
				if got[i].Type() != want {
					t.Errorf("event %d: got %s, want %s", i, got[i].Type(), want)
				}
			}
			if repeat := s.Process(tc.raw); len(repeat) != 0 {
				t.Errorf("no event when nothing changed: got %v", repeat)
			}
		})
	}
}

func TestSynthesizerVisibility(t *testing.T) {
	s := internal.NewSynthesizer(nil, nil, internal.SynthesizerOptions{})
	for _, tc := range []struct {
		name             string
		raw              internal.RawInput
		changed, visible bool
	}{
		{"hidden", &internal.RawVisibility{}, false, false},
		{"shown", &internal.RawVisibility{Visible: true}, true, true},
		{"visibility from minimized", &internal.RawWindowState{
			State: internal.DisplayMinimized,
		}, true, false},
		{"occluded while minimized", &internal.RawOcclusion{Occluded: true}, false, false},
		{"restore under cover", &internal.RawWindowState{
			State: internal.DisplayNormal,
		}, false, false},
		{"uncover", &internal.RawOcclusion{}, true, true},
		{"occlude", &internal.RawOcclusion{Occluded: true}, true, false},
		{"hide under cover", &internal.RawVisibility{}, false, false},
		{"uncover hidden", &internal.RawOcclusion{}, false, false},
		{"minimize hidden", &internal.RawWindowState{
			State: internal.DisplayMinimized,
		}, false, false},
		{"show minimized", &internal.RawVisibility{Visible: true}, false, false},
		{"restore", &internal.RawWindowState{State: internal.DisplayNormal}, true, true},
		{"hide", &internal.RawVisibility{}, true, false},
	} {
		got := s.Process(tc.raw)
		t.Run(tc.name, func(t *testing.T) {
			if _, frame := tc.raw.(*internal.RawWindowState); frame {
				if len(got) == 0 || got[len(got)-1].Type() != event.EventStateChange {
					t.Fatalf("missing state change: %v", got)
				}
				got = got[:len(got)-1]
			}
			if !tc.changed && len(got) != 0 || tc.changed && len(got) != 1 {
				t.Fatalf("got %v, expected change: %v", got, tc.changed)
			}
			if tc.changed {
				v, ok := got[0].Event.(*event.VisibilityEvent)
				if !ok || v.Type() != event.EventVisibilityChange || v.Visible != tc.visible {
					t.Errorf("got %v, want visibility %v", got, tc.visible)
				}
			}
			if repeat := s.Process(tc.raw); len(repeat) != 0 {
				t.Errorf("repeated fact produced %v", repeat)
			}
		})
	}
}

// stubHitTester returns a fixed event.EventTarget regardless of coordinates.
type stubHitTester struct {
	result event.EventTarget
}

func (h *stubHitTester) HitTest(_, _ float32) event.EventTarget { return h.result }

// stubFocus always returns the same focused object.
type stubFocus struct {
	target event.EventTarget
}

func (f *stubFocus) FocusedTarget() event.EventTarget { return f.target }

type pressClock struct{ now time.Time }

var _ internal.Clock = (*pressClock)(nil)

func (c *pressClock) Now() time.Time { return c.now }

type clickCase struct {
	name   string
	button mouse.Button
	x      float32
	gap    time.Duration
	count  int
	click  event.EventType
}

func TestSynthesizerClicks(t *testing.T) {
	for _, timing := range []mouse.Action{mouse.ActionDown, mouse.ActionUp} {
		clock := new(pressClock)
		hit := &stubHitTester{result: new(internaldom.Target)}
		s := internal.NewSynthesizer(hit, nil, internal.SynthesizerOptions{
			Clock: clock, ContextMenuAction: timing, DoubleClickInterval: 100 * time.Millisecond,
		})
		s.Process(&internal.RawMouse{Action: mouse.ActionMove})
		for _, tc := range []clickCase{
			{"first", mouse.ButtonLeft, 0, 0, 1, event.EventClick},
			{"double", mouse.ButtonLeft, 2, 99, 2, event.EventClick},
			{"triple", mouse.ButtonLeft, 4, 1, 3, event.EventClick},
			{"distance", mouse.ButtonLeft, 9, 1, 1, event.EventClick},
			{"timeout", mouse.ButtonLeft, 9, 101, 1, event.EventClick},
			{"middle", mouse.ButtonMiddle, 9, 1, 1, event.EventAuxClick},
			{"right", mouse.ButtonRight, 9, 1, 1, event.EventAuxClick},
			{"right twice", mouse.ButtonRight, 9, 1, 2, event.EventAuxClick},
		} {
			t.Run(tc.name, func(t *testing.T) {
				checkClickCase(t, s, hit, clock, timing, tc)
			})
		}
	}
}

func checkClickCase(
	t *testing.T,
	s *internal.Synthesizer,
	hit *stubHitTester,
	clock *pressClock,
	timing mouse.Action,
	tc clickCase,
) {
	clock.now = clock.now.Add(tc.gap * time.Millisecond)

	var got, want []event.EventType
	for _, action := range []mouse.Action{mouse.ActionDown, mouse.ActionUp} {
		raw := &internal.RawMouse{Button: tc.button, X: tc.x, Action: action}
		for _, ev := range s.Process(raw) {
			got = append(got, ev.Type())
			checkClickEvent(t, ev, hit.result, tc.button, tc.count)
		}
		if action == mouse.ActionDown {
			want = append(want, event.EventMouseDown)
		} else {
			want = append(want, event.EventMouseUp)
		}
		if tc.button == mouse.ButtonRight && action == timing {
			want = append(want, event.EventContextMenu)
		}
	}

	want = append(want, tc.click)
	if tc.name == "double" {
		want = append(want, event.EventDblClick)
	}
	if !slices.Equal(got, want) {
		t.Errorf("events = %v, want %v", got, want)
	}
}

func checkClickEvent(
	t *testing.T,
	ev internal.Result,
	target event.EventTarget,
	button mouse.Button,
	count int,
) {
	t.Helper()

	m, ok := ev.Event.(*event.MouseEvent)
	if !ok || ev.Destination != target || m.Target() != nil || m.Button != button {
		t.Fatalf("unexpected event: %+v", ev)
	}
	if ev.Type() != event.EventContextMenu && m.ClickCount != count {
		t.Errorf("%s count = %d, want %d", ev.Type(), m.ClickCount, count)
	}
}

func TestClickRequiresSameTarget(t *testing.T) {
	for _, button := range []mouse.Button{mouse.ButtonLeft, mouse.ButtonRight} {
		hit := &stubHitTester{result: new(internaldom.Target)}
		s := internal.NewSynthesizer(hit, nil, internal.SynthesizerOptions{})
		s.Process(&internal.RawMouse{Button: button})
		hit.result = new(internaldom.Target)
		up := s.Process(&internal.RawMouse{Button: button, Action: mouse.ActionUp})
		if containsType(up, event.EventClick) || containsType(up, event.EventAuxClick) {
			t.Errorf("button %v clicked a different target", button)
		}
	}
}

func TestComposition(t *testing.T) {
	target := new(internaldom.Target)
	s := internal.NewSynthesizer(nil, &stubFocus{target}, internal.SynthesizerOptions{})
	for _, raw := range []internal.RawComposition{
		{Type: event.EventCompositionStart},
		{Type: event.EventCompositionUpdate, Data: "日本", Cursor: 3,
			Clauses: []composition.Clause{{End: 3, Kind: composition.ClauseTarget}}},
		{Type: event.EventCompositionEnd, Data: "日本"},
	} {
		out := s.Process(&raw)
		if len(out) != 1 {
			t.Fatalf("%s: got %d events", raw.Type, len(out))
		}
		ce, ok := out[0].Event.(*event.CompositionEvent)
		if !ok || ce.Type() != raw.Type || ce.Data != raw.Data || ce.Cursor != raw.Cursor ||
			!slices.Equal(ce.Clauses, raw.Clauses) ||
			out[0].Destination != target || !ce.Bubbles() {
			t.Errorf("%s: got %#v", raw.Type, out[0])
		}
		out = s.Process(&internal.RawKey{Key: key.Key{Code: 'v', Mod: key.ModCtrl}})
		active := raw.Type != event.EventCompositionEnd
		if len(out) == 0 || (len(out) == 1) != active {
			t.Fatalf("%s: paste synthesis %v", raw.Type, out)
		}
		if ke, ok := out[0].Event.(*event.KeyEvent); !ok || ke.IsComposing != active {
			t.Errorf("%s: got %#v", raw.Type, out[0])
		}
	}
}

func compositionTypes(out []internal.Result) []event.EventType {
	types := make([]event.EventType, len(out))
	for i, result := range out {
		types[i] = result.Type()
	}

	return types
}

func TestCompositionStartCarriesSelectedText(t *testing.T) {
	for _, tc := range []struct {
		name     string
		selected string
	}{
		{name: "selection", selected: "selected text"},
		{name: "collapsed"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			target := &stubSelectionProvider{Target: new(internaldom.Target), selected: tc.selected}
			s := internal.NewSynthesizer(nil, &stubFocus{target}, internal.SynthesizerOptions{})

			out := s.Process(&internal.RawComposition{Type: event.EventCompositionStart})

			if len(out) != 1 {
				t.Fatalf("got %d events, want compositionstart", len(out))
			}
			start := out[0].Event.(*event.CompositionEvent)
			if start.Data != tc.selected {
				t.Errorf("data = %q, want %q", start.Data, tc.selected)
			}
		})
	}
}

func TestCompositionEventFlags(t *testing.T) {
	target := new(internaldom.Target)
	s := internal.NewSynthesizer(nil, &stubFocus{target}, internal.SynthesizerOptions{})

	for _, tc := range []struct {
		raw        internal.RawComposition
		cancelable bool
	}{
		{internal.RawComposition{Type: event.EventCompositionStart}, true},
		{internal.RawComposition{Type: event.EventCompositionUpdate, Data: "に"}, false},
		{internal.RawComposition{Type: event.EventCompositionEnd, Data: "に"}, false},
	} {
		out := s.Process(&tc.raw)
		ev := out[len(out)-1].Event.(*event.CompositionEvent)

		if ev.Type() != tc.raw.Type || !ev.Bubbles() || !ev.Composed() ||
			ev.Cancelable() != tc.cancelable {
			t.Errorf("%s: bubbles %v composed %v cancelable %v, want true true %v",
				tc.raw.Type, ev.Bubbles(), ev.Composed(), ev.Cancelable(), tc.cancelable)
		}
	}
}

func TestCompositionAlwaysPairsStartAndEnd(t *testing.T) {
	const (
		start  = event.EventCompositionStart
		update = event.EventCompositionUpdate
		end    = event.EventCompositionEnd
	)

	for _, tc := range []struct {
		name string
		raws []internal.RawComposition
		want [][]event.EventType
	}{
		{
			name: "explicit session",
			raws: []internal.RawComposition{{Type: start}, {Type: update, Data: "に"}, {Type: end}},
			want: [][]event.EventType{{start}, {update}, {end}},
		},
		{
			name: "update opens the session",
			raws: []internal.RawComposition{{Type: update, Data: "に"}, {Type: end, Data: "日"}},
			want: [][]event.EventType{{start, update}, {end}},
		},
		{
			name: "commit without a session",
			raws: []internal.RawComposition{{Type: end, Data: "日"}},
			want: [][]event.EventType{{start, end}},
		},
		{
			name: "end without a session or text",
			raws: []internal.RawComposition{{Type: end}},
			want: [][]event.EventType{{}},
		},
		{
			name: "repeated start",
			raws: []internal.RawComposition{{Type: start}, {Type: start}},
			want: [][]event.EventType{{start}, {}},
		},
		{
			name: "second end",
			raws: []internal.RawComposition{{Type: start}, {Type: end}, {Type: end}},
			want: [][]event.EventType{{start}, {end}, {}},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := internal.NewSynthesizer(nil, &stubFocus{new(internaldom.Target)},
				internal.SynthesizerOptions{})

			for i, raw := range tc.raws {
				got := compositionTypes(s.Process(&raw))
				if !slices.Equal(got, tc.want[i]) {
					t.Errorf("step %d (%s) = %v, want %v", i, raw.Type, got, tc.want[i])
				}
			}
		})
	}
}

func TestCompositionCancel(t *testing.T) {
	target := new(internaldom.Target)
	s := internal.NewSynthesizer(nil, &stubFocus{target}, internal.SynthesizerOptions{})
	keyA := &internal.RawKey{Key: key.Key{Code: 'a'}}
	ctrlV := &internal.RawKey{Key: key.Key{Code: 'v', Mod: key.ModCtrl}}

	start := s.Process(&internal.RawComposition{Type: event.EventCompositionStart})
	if ke := s.Process(keyA)[0].Event.(*event.KeyEvent); !ke.IsComposing {
		t.Fatal("keys must report IsComposing during a session")
	}
	s.CancelComposition()

	if s.SuppressedComposition(start[0]) {
		t.Error("the canceled start itself was already dispatched")
	}
	if ke := s.Process(ctrlV)[0].Event.(*event.KeyEvent); ke.IsComposing {
		t.Error("IsComposing stuck after the session was canceled")
	}

	update := s.Process(&internal.RawComposition{Type: event.EventCompositionUpdate, Data: "に"})
	if len(update) != 0 {
		t.Errorf("update after cancel = %v, want ignored", compositionTypes(update))
	}
	end := s.Process(&internal.RawComposition{Type: event.EventCompositionEnd, Data: "日"})
	if len(end) != 0 {
		t.Errorf("end after cancel = %v, want ignored", compositionTypes(end))
	}

	next := s.Process(&internal.RawComposition{Type: event.EventCompositionStart})
	wantNext := []event.EventType{event.EventCompositionStart}
	if got := compositionTypes(next); !slices.Equal(got, wantNext) {
		t.Errorf("new session after cancel = %v", got)
	}
}

func TestSuppressedCompositionSkipsRestOfCanceledBatch(t *testing.T) {
	s := internal.NewSynthesizer(nil, &stubFocus{new(internaldom.Target)},
		internal.SynthesizerOptions{})

	batch := s.Process(&internal.RawComposition{Type: event.EventCompositionUpdate, Data: "に"})
	if got := compositionTypes(batch); len(got) != 2 {
		t.Fatalf("batch = %v, want implicit start and update", got)
	}
	s.CancelComposition()

	if s.SuppressedComposition(batch[0]) || !s.SuppressedComposition(batch[1]) {
		t.Error("only the events after the canceled start are suppressed")
	}
	endBatch := s.Process(&internal.RawComposition{Type: event.EventCompositionEnd})
	if len(endBatch) != 0 {
		t.Errorf("end of a canceled session = %v", compositionTypes(endBatch))
	}
	next := s.Process(&internal.RawComposition{Type: event.EventCompositionStart})
	if len(next) != 1 {
		t.Errorf("session after the canceled one = %v", compositionTypes(next))
	}
}

func TestComposingEndedClearsOnlyThatTarget(t *testing.T) {
	target, other := new(internaldom.Target), new(internaldom.Target)
	s := internal.NewSynthesizer(nil, &stubFocus{target}, internal.SynthesizerOptions{})
	keyA := &internal.RawKey{Key: key.Key{Code: 'a'}}
	s.Process(&internal.RawComposition{Type: event.EventCompositionStart})

	s.ComposingEnded(other)
	if ke := s.Process(keyA)[0].Event.(*event.KeyEvent); !ke.IsComposing {
		t.Error("another target ending must not clear the session")
	}
	s.ComposingEnded(target)
	if ke := s.Process(keyA)[0].Event.(*event.KeyEvent); ke.IsComposing {
		t.Error("IsComposing stuck after the target ended its session")
	}
	if got := s.Process(&internal.RawComposition{Type: event.EventCompositionEnd}); len(got) != 0 {
		t.Errorf("late end = %v, want dropped: the target already ended", compositionTypes(got))
	}
}

func TestCompositionWindowBlurEndsSession(t *testing.T) {
	target := new(internaldom.Target)
	s := internal.NewSynthesizer(nil, &stubFocus{target}, internal.SynthesizerOptions{})
	s.Process(&internal.RawComposition{Type: event.EventCompositionStart})

	out := s.Process(&internal.RawFocus{Focused: false})
	want := []event.EventType{event.EventDeactivate, event.EventCompositionEnd}
	if got := compositionTypes(out); !slices.Equal(got, want) {
		t.Fatalf("blur = %v, want %v", got, want)
	}
	end := out[1].Event.(*event.CompositionEvent)
	if end.Data != "" || out[1].Destination != target {
		t.Errorf("end = %+v for %v", end, out[1].Destination)
	}
}

func TestFinishCompositionRunsOnlyForCompositionEnd(t *testing.T) {
	target := new(internaldom.Target)
	var commits []string
	internaldom.SetCompositionFinisher(target, func(commit string) {
		commits = append(commits, commit)
	})
	s := internal.NewSynthesizer(nil, &stubFocus{target}, internal.SynthesizerOptions{})

	for _, raw := range []internal.RawComposition{
		{Type: event.EventCompositionStart},
		{Type: event.EventCompositionUpdate, Data: "に"},
		{Type: event.EventCompositionEnd, Data: "日本"},
	} {
		for _, result := range s.Process(&raw) {
			internal.FinishComposition(result)
		}
	}

	if len(commits) != 1 || commits[0] != "日本" {
		t.Errorf("commits = %q, want one commit of the final text", commits)
	}
}

func TestKeyboardContextMenu(t *testing.T) {
	target := new(internaldom.Target)
	s := internal.NewSynthesizer(nil, &stubFocus{target}, internal.SynthesizerOptions{})
	for _, k := range []key.Key{{Code: key.KeyMenu}, {Code: key.KeyF10, Mod: key.ModShift}} {
		evs := s.Process(&internal.RawKey{Key: k})
		if len(evs) != 2 || evs[0].Type() != event.EventKeyDown ||
			evs[1].Type() != event.EventContextMenu || evs[1].Destination != target {
			t.Errorf("%v: want keydown then contextmenu at focus, got %v", k, evs)
		}
		if up := s.Process(&internal.RawKey{Key: k, Up: true}); len(up) != 1 {
			t.Errorf("%v release: got %v", k, up)
		}
	}
}

func TestSynthesizerHitTolerance(t *testing.T) {
	for _, tc := range []struct {
		name   string
		radius internal.HitTolerance
		click  bool
	}{
		{"cells", internal.CellTolerance, false},
		{"pixels", internal.PixelTolerance, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			hit := &stubHitTester{result: new(internaldom.Target)}
			opts := internal.SynthesizerOptions{ClickRadius: tc.radius}
			s := internal.NewSynthesizer(hit, nil, opts)
			s.Process(&internal.RawMouse{Button: mouse.ButtonLeft})
			up := &internal.RawMouse{X: 2, Button: mouse.ButtonLeft, Action: mouse.ActionUp}
			clicked := false
			for _, ev := range s.Process(up) {
				clicked = clicked || ev.Type() == event.EventClick
			}
			if clicked != tc.click {
				t.Errorf("click = %v, want %v", clicked, tc.click)
			}
		})
	}
}

func TestSynthesizer_ClickWithinTolerance(t *testing.T) {
	t.Parallel()

	target := new(internaldom.Target)
	hit := &stubHitTester{result: target}
	focus := &stubFocus{target: target}
	s := internal.NewSynthesizer(hit, focus, internal.SynthesizerOptions{ClickRadius: 3})

	// Mouse down at (5,5).
	evts := s.Process(&internal.RawMouse{X: 5, Y: 5, Button: mouse.ButtonLeft})
	hasType(t, evts, event.EventMouseDown)

	// Mouse up at (6,5) — within 3-cell tolerance → click synthesized.
	evts = s.Process(&internal.RawMouse{
		X: 6, Y: 5, Button: mouse.ButtonLeft, Action: mouse.ActionUp,
	})
	hasType(t, evts, event.EventMouseUp)
	hasType(t, evts, event.EventClick)
}

func TestSynthesizer_DragBeyondTolerance(t *testing.T) {
	t.Parallel()

	target := new(internaldom.Target)
	hit := &stubHitTester{result: target}
	focus := &stubFocus{target: target}
	s := internal.NewSynthesizer(hit, focus, internal.SynthesizerOptions{ClickRadius: 3})

	// Mouse down.
	s.Process(&internal.RawMouse{X: 0, Y: 0, Button: mouse.ButtonLeft})

	// Move beyond tolerance (>3 cells).
	evts := s.Process(&internal.RawMouse{
		X: 10, Y: 0, Button: mouse.ButtonLeft, Action: mouse.ActionMove,
	})
	hasType(t, evts, event.EventMouseMove)
	hasType(t, evts, event.EventDrag)

	// Mouse up — no click because drag cancelled it.
	evts = s.Process(&internal.RawMouse{
		X: 10, Y: 0, Button: mouse.ButtonLeft, Action: mouse.ActionUp,
	})
	hasType(t, evts, event.EventMouseUp)
	if containsType(evts, event.EventClick) {
		t.Error("click should not be synthesized after drag beyond tolerance")
	}
}

func TestSynthesizer_ResolvesHitTarget(t *testing.T) {
	t.Parallel()

	target := new(internaldom.Target)
	hit := &stubHitTester{result: target}
	focus := &stubFocus{}
	s := internal.NewSynthesizer(hit, focus, internal.SynthesizerOptions{})

	evts := s.Process(&internal.RawMouse{X: 7, Y: 6})
	if len(evts) == 0 {
		t.Fatal("expected event from synthesizer")
	}
	me, ok := evts[0].Event.(*event.MouseEvent)
	if !ok {
		t.Fatal("expected *MouseEvent")
	}
	if me.Hit.Target != target {
		t.Errorf("expected hit target to be target, got %v", me.Hit.Target)
	}
}

// stubClipboard is a simple in-memory clipboard bridge.
type stubClipboard struct {
	data      string
	requested bool
}

func (c *stubClipboard) GetClipboard() string     { return c.data }
func (c *stubClipboard) SetClipboard(text string) { c.data = text }
func (c *stubClipboard) RequestClipboard()        { c.requested = true }

func TestPaste_BracketedSequence_BecomesSingleClipboardEvent(t *testing.T) {
	t.Parallel()

	s := internal.NewSynthesizer(nil, nil, internal.SynthesizerOptions{})

	evts := s.Process(&internal.RawPaste{Text: "hello"})

	if len(evts) != 1 {
		t.Fatalf("bracketed paste produced %d events, want 1", len(evts))
	}
	paste, ok := evts[0].Event.(*event.ClipboardEvent)
	if !ok || paste.Type() != event.EventPaste || !paste.Bubbles() {
		t.Fatalf("expected a bubbling clipboard paste, got %v", evts[0])
	}
	if paste.Text() != "hello" {
		t.Errorf("paste text = %q, want hello", paste.Text())
	}
}

// stubSelectionProvider is an in-memory SelectionProvider.
type stubSelectionProvider struct {
	*internaldom.Target
	selected string
}

func (s *stubSelectionProvider) SelectedText() string { return s.selected }

func TestClipboard_CopyCut_FromSelectionProvider(t *testing.T) {
	t.Parallel()

	focusedObj := &stubSelectionProvider{
		Target:   new(internaldom.Target),
		selected: "selected text",
	}
	focus := &stubFocus{target: focusedObj}
	cb := &stubClipboard{}
	s := internal.NewSynthesizer(nil, focus, internal.SynthesizerOptions{})

	// Ctrl+C.
	evts := s.Process(&internal.RawKey{Key: key.Key{Code: 'c', Mod: key.ModCtrl}})
	var copyEvt *event.ClipboardEvent
	for _, ev := range evts {
		if ce, ok := ev.Event.(*event.ClipboardEvent); ok && ce.ClipType == event.ClipboardCopy {
			copyEvt = ce
			break
		}
	}
	if copyEvt == nil {
		t.Fatal("expected ClipboardEvent{Copy} on Ctrl+C")
	}
	if !copyEvt.Bubbles() {
		t.Error("ClipboardEvent should bubble")
	}
	if got := copyEvt.Text(); got != "selected text" {
		t.Errorf("copy text = %q, want %q", got, "selected text")
	}

	if cb.data != "" {
		t.Errorf("synthesizer should not write to clipboard directly; got %q", cb.data)
	}

	// Ctrl+X.
	evts = s.Process(&internal.RawKey{Key: key.Key{Code: 'x', Mod: key.ModCtrl}})
	var cutEvt *event.ClipboardEvent
	for _, ev := range evts {
		if ce, ok := ev.Event.(*event.ClipboardEvent); ok && ce.ClipType == event.ClipboardCut {
			cutEvt = ce
			break
		}
	}
	if cutEvt == nil {
		t.Fatal("expected ClipboardEvent{Cut} on Ctrl+X")
	}
}

func TestClipboard_Synthesizer_PlatformShortcuts(t *testing.T) {
	t.Parallel()

	focus := &stubFocus{}
	s := internal.NewSynthesizer(nil, focus, internal.SynthesizerOptions{})

	tests := []struct {
		name string
		key  key.Key
		want event.ClipboardType
	}{
		{"Cmd+C", key.Key{Code: 'c', Mod: key.ModSuper}, event.ClipboardCopy},
		{"Cmd+V", key.Key{Code: 'v', Mod: key.ModSuper}, event.ClipboardPaste},
		{"Alt+C", key.Key{Code: 'c', Mod: key.ModAlt}, event.ClipboardCopy},
		{"Alt+V", key.Key{Code: 'v', Mod: key.ModAlt}, event.ClipboardPaste},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			evts := s.Process(&internal.RawKey{Key: tt.key})
			var ce *event.ClipboardEvent
			for _, e := range evts {
				if c, ok := e.Event.(*event.ClipboardEvent); ok && c.ClipType == tt.want {
					ce = c
					break
				}
			}
			if ce == nil {
				t.Fatalf("expected ClipboardEvent{%v} for %s", tt.want, tt.name)
			}
		})
	}
}

func TestClipboard_Paste_FromCtrlV_AndBracketedPaste(t *testing.T) {
	t.Parallel()

	s := internal.NewSynthesizer(nil, nil, internal.SynthesizerOptions{})

	// Ctrl+V → emits ClipboardEvent immediately.
	evts := s.Process(&internal.RawKey{Key: key.Key{Code: 'v', Mod: key.ModCtrl}})
	var foundPaste bool
	for _, ev := range evts {
		if ce, ok := ev.Event.(*event.ClipboardEvent); ok && ce.ClipType == event.ClipboardPaste {
			if len(ce.Item) != 0 {
				t.Fatalf("expected Ctrl+V to request formats, got %q", ce.Item)
			}
			foundPaste = true

			break
		}
	}
	if !foundPaste {
		t.Fatal("expected ClipboardEvent{Paste} on Ctrl+V")
	}

	// Bracketed paste → ClipboardEvent{Paste}.
	evts = s.Process(&internal.RawPaste{Text: "pasted"})
	var pasteEvt *event.ClipboardEvent
	for _, ev := range evts {
		if ce, ok := ev.Event.(*event.ClipboardEvent); ok && ce.ClipType == event.ClipboardPaste {
			pasteEvt = ce
			break
		}
	}
	if pasteEvt == nil {
		t.Fatal("expected ClipboardEvent{Paste} from bracketed paste")
	}
	if got := pasteEvt.Text(); got != "pasted" {
		t.Errorf("paste text = %q, want %q", got, "pasted")
	}
}

func TestEngine_DispatchesResizeOnViewportChange(t *testing.T) {
	t.Parallel()

	s := internal.NewSynthesizer(nil, nil, internal.SynthesizerOptions{})
	evts := s.Process(&internal.RawResize{Width: 120, Height: 40})
	if len(evts) != 1 {
		t.Fatalf("expected 1 event for resize, got %d", len(evts))
	}
	re, ok := evts[0].Event.(*event.ResizeEvent)
	if !ok {
		t.Fatalf("expected *ResizeEvent, got %T", evts[0])
	}
	if re.Width != 120 || re.Height != 40 {
		t.Errorf("resize dimensions: got %vx%v, want 120x40", re.Width, re.Height)
	}
}

func hasType(t *testing.T, evts []internal.Result, typ event.EventType) {
	t.Helper()
	if !containsType(evts, typ) {
		t.Errorf("expected event type %q in %v", typ, typeNames(evts))
	}
}

func containsType(evts []internal.Result, typ event.EventType) bool {
	for _, e := range evts {
		if e.Type() == typ {
			return true
		}
	}
	return false
}

func typeNames(evts []internal.Result) []event.EventType {
	names := make([]event.EventType, len(evts))
	for i, e := range evts {
		names[i] = e.Type()
	}
	return names
}

type mockDomNode struct {
	dom.Node
	target event.EventTarget
	parent dom.Node
}

func (m *mockDomNode) Parent() dom.Node {
	return m.parent
}

func (m *mockDomNode) AddEventListener(
	typ event.EventType,
	fn event.Listener,
	opts ...event.ListenerOption,
) event.Subscription {
	return m.target.AddEventListener(typ, fn, opts...)
}

func TestHoverRelatedTargetHidesPrivateNodes(t *testing.T) {
	doc := internaldom.NewDocument()
	host := doc.CreateElement("button")
	private := doc.CreateElement("private")
	internaldom.AttachUARoot(host, private)
	other := doc.CreateElement("button")
	hit := &stubHitTester{result: private}
	s := internal.NewSynthesizer(hit, nil, internal.SynthesizerOptions{})
	move := &internal.RawMouse{Action: mouse.ActionMove}
	s.Process(move)

	var got []event.EventType
	for _, target := range []dom.Node{other, private} {
		hit.result = target
		for _, result := range s.Process(move) {
			if result.Destination != other || result.Type() == event.EventMouseMove {
				continue
			}
			got = append(got, result.Type())
			if result.Event.(*event.MouseEvent).RelatedTarget != host {
				t.Errorf("%s did not expose the visible host", result.Type())
			}
		}
	}
	want := []event.EventType{
		event.EventMouseOver, event.EventMouseEnter, event.EventMouseOut, event.EventMouseLeave,
	}
	if !slices.Equal(got, want) {
		t.Fatalf("hover events = %v, want %v", got, want)
	}
}

func TestMouseState(t *testing.T) {
	old, next := &mockDomNode{}, &mockDomNode{}
	hit := &stubHitTester{result: old}
	s := internal.NewSynthesizer(hit, nil, internal.SynthesizerOptions{})
	s.Process(&internal.RawMouse{Button: mouse.ButtonLeft})
	s.Process(&internal.RawMouse{Button: mouse.ButtonRight})
	hit.result = next
	results := s.Process(&internal.RawMouse{Action: mouse.ActionMove})
	if len(results) != 5 {
		t.Fatalf("unexpected hover sequence %v", typeNames(results))
	}
	for i, want := range []event.EventTarget{next, next, old, old, nil} {
		me := results[i].Event.(*event.MouseEvent)
		if me.RelatedTarget != want || me.Buttons != 3 {
			t.Errorf("%s: related=%p buttons=%d", me.Type(), me.RelatedTarget, me.Buttons)
		}
	}

	s.Process(&internal.RawMouse{Button: mouse.ButtonMiddle})
	up := s.Process(&internal.RawMouse{Button: mouse.ButtonRight, Action: mouse.ActionUp})
	if got := up[0].Event.(*event.MouseEvent).Buttons; got != 5 {
		t.Errorf("buttons after secondary release = %d, want 5", got)
	}
	wheel := func() *event.WheelEvent {
		return s.Process(&internal.RawMouse{Action: mouse.ActionWheel})[0].Event.(*event.WheelEvent)
	}
	if w := wheel(); w.Buttons != 5 || w.Hit.Target != next {
		t.Error("wheel lost button or hit state")
	}
	s.Process(&internal.RawFocus{})
	if wheel().Buttons != 0 {
		t.Error("buttons retained after window blur")
	}
}

func TestSynthesizer_HoverTransitions(t *testing.T) {
	t.Parallel()

	// Create three nodes: root -> parent -> child
	root := &mockDomNode{target: new(internaldom.Target)}
	parent := &mockDomNode{target: new(internaldom.Target), parent: root}
	child := &mockDomNode{target: new(internaldom.Target), parent: parent}

	// Another branch: root -> sibling
	sibling := &mockDomNode{target: new(internaldom.Target), parent: root}

	hit := &stubHitTester{}
	focus := &stubFocus{}
	s := internal.NewSynthesizer(hit, focus, internal.SynthesizerOptions{})

	// 1. Initial move to parent: should enter root and parent
	hit.result = parent
	evts := s.Process(&internal.RawMouse{X: 1, Y: 1, Action: mouse.ActionMove})

	// Expecting:
	// - mouseover on parent (bubbles)
	// - mouseenter on root
	// - mouseenter on parent
	// - mousemove on parent
	expectedTypes := []event.EventType{
		event.EventMouseOver,
		event.EventMouseEnter,
		event.EventMouseEnter,
		event.EventMouseMove,
	}
	for i, typ := range expectedTypes {
		if i >= len(evts) {
			t.Fatalf("expected at least %d events, got %d", len(expectedTypes), len(evts))
		}
		if evts[i].Type() != typ {
			t.Errorf("at index %d: expected %s, got %s", i, typ, evts[i].Type())
		}
	}

	// 2. Move from parent to child: should enter child only
	hit.result = child
	evts = s.Process(&internal.RawMouse{X: 1, Y: 2, Action: mouse.ActionMove})

	// Expecting:
	// - mouseout on parent
	// - mouseover on child
	// - mouseenter on child
	// - mousemove on child
	expectedTypes2 := []event.EventType{
		event.EventMouseOut,
		event.EventMouseOver,
		event.EventMouseEnter,
		event.EventMouseMove,
	}
	for i, typ := range expectedTypes2 {
		if i >= len(evts) {
			t.Fatalf("expected at least %d events, got %d", len(expectedTypes2), len(evts))
		}
		if evts[i].Type() != typ {
			t.Errorf("at index %d: expected %s, got %s", i, typ, evts[i].Type())
		}
	}

	// 3. Move from child to sibling: should leave child and parent, enter sibling
	hit.result = sibling
	evts = s.Process(&internal.RawMouse{X: 2, Y: 1, Action: mouse.ActionMove})

	// Expecting:
	// - mouseout on child
	// - mouseleave on child
	// - mouseleave on parent
	// - mouseover on sibling
	// - mouseenter on sibling
	// - mousemove on sibling
	expectedTypes3 := []event.EventType{
		event.EventMouseOut,
		event.EventMouseLeave,
		event.EventMouseLeave,
		event.EventMouseOver,
		event.EventMouseEnter,
		event.EventMouseMove,
	}
	for i, typ := range expectedTypes3 {
		if i >= len(evts) {
			t.Fatalf("expected at least %d events, got %d", len(expectedTypes3), len(evts))
		}
		if evts[i].Type() != typ {
			t.Errorf("at index %d: expected %s, got %s", i, typ, evts[i].Type())
		}
	}
}

// BenchmarkSynthesizer_ClickStream_1k measures the cost of processing 1000
// mousedown+mouseup pairs through the synthesizer.
func BenchmarkSynthesizer_ClickStream_1k(b *testing.B) {
	target := new(internaldom.Target)
	hit := &stubHitTester{result: target}
	s := internal.NewSynthesizer(hit, nil, internal.SynthesizerOptions{})

	for b.Loop() {
		for range 1000 {
			s.Process(&internal.RawMouse{X: 5, Y: 5, Button: mouse.ButtonLeft})
			s.Process(&internal.RawMouse{
				X: 5, Y: 5, Button: mouse.ButtonLeft, Action: mouse.ActionUp,
			})
		}
	}
}

// BenchmarkSynthesizer_HoverTransition_Sibling measures the cost of transitioning
// the mouse between siblings (where the common ancestor is their direct parent).
func BenchmarkSynthesizer_HoverTransition_Sibling(b *testing.B) {
	root := &mockDomNode{target: new(internaldom.Target)}
	parent := &mockDomNode{target: new(internaldom.Target), parent: root}

	siblingA := &mockDomNode{target: new(internaldom.Target), parent: parent}
	siblingB := &mockDomNode{target: new(internaldom.Target), parent: parent}

	hit := &stubHitTester{}
	s := internal.NewSynthesizer(hit, nil, internal.SynthesizerOptions{})

	b.ResetTimer()
	for i := range b.N {
		if i%2 == 0 {
			hit.result = siblingA
		} else {
			hit.result = siblingB
		}
		_ = s.Process(&internal.RawMouse{X: 1, Y: 1, Action: mouse.ActionMove})
	}
}

// BenchmarkSynthesizer_HoverTransition_DeepTree measures the cost of transitioning
// the mouse between two elements in different deep subtrees (where the common ancestor is the root).
func BenchmarkSynthesizer_HoverTransition_DeepTree(b *testing.B) {
	const depth = 16
	root := &mockDomNode{target: new(internaldom.Target)}

	// Branch A
	var lastA dom.Node = root
	for range depth {
		node := &mockDomNode{target: new(internaldom.Target), parent: lastA}
		lastA = node
	}

	// Branch B
	var lastB dom.Node = root
	for range depth {
		node := &mockDomNode{target: new(internaldom.Target), parent: lastB}
		lastB = node
	}

	hit := &stubHitTester{}
	s := internal.NewSynthesizer(hit, nil, internal.SynthesizerOptions{})

	b.ResetTimer()
	for i := range b.N {
		if i%2 == 0 {
			hit.result = lastA
		} else {
			hit.result = lastB
		}
		_ = s.Process(&internal.RawMouse{X: 1, Y: 1, Action: mouse.ActionMove})
	}
}
