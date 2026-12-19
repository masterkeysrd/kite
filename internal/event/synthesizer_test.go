package event_test

import (
	"slices"
	"testing"
	"time"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/key"
	"github.com/masterkeysrd/kite/core/theme"
	internal "github.com/masterkeysrd/kite/internal/event"
	"github.com/masterkeysrd/kite/internal/event/interest"
)

func TestSynthesizerDocumentFacts(t *testing.T) {
	state := internal.EventWindowStateChange
	color := event.EventColorSchemeChange
	dark := theme.Theme{SystemScheme: theme.SchemeDark, Scheme: theme.SchemeDark}
	for _, tc := range []struct {
		name string
		raw  internal.RawInput
		want []event.EventType
	}{
		{"focus", &internal.RawFocus{Focused: true}, []event.EventType{event.EventWindowFocus}},
		{"blur", &internal.RawFocus{Focused: false}, []event.EventType{event.EventWindowBlur}},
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
				if len(got) == 0 || got[len(got)-1].Type() != internal.EventWindowStateChange {
					t.Fatalf("missing state change: %v", got)
				}
				got = got[:len(got)-1]
			}
			if !tc.changed && len(got) != 0 || tc.changed && len(got) != 1 {
				t.Fatalf("got %v, expected change: %v", got, tc.changed)
			}
			if tc.changed {
				v, ok := got[0].(*event.VisibilityEvent)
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
	button event.MouseButton
	x      float32
	gap    time.Duration
	count  int
	click  event.EventType
}

func TestSynthesizerClicks(t *testing.T) {
	for _, timing := range []event.MouseAction{event.MouseDown, event.MouseUp} {
		clock := new(pressClock)
		hit := &stubHitTester{result: event.NewTarget()}
		s := internal.NewSynthesizer(hit, nil, internal.SynthesizerOptions{
			Clock: clock, ContextMenuAction: timing, DoubleClickInterval: 100 * time.Millisecond,
		})
		s.Process(&internal.RawMouse{Action: event.MouseMove})
		for _, tc := range []clickCase{
			{"first", event.ButtonLeft, 0, 0, 1, event.EventClick},
			{"double", event.ButtonLeft, 2, 99, 2, event.EventClick},
			{"triple", event.ButtonLeft, 4, 1, 3, event.EventClick},
			{"distance", event.ButtonLeft, 9, 1, 1, event.EventClick},
			{"timeout", event.ButtonLeft, 9, 101, 1, event.EventClick},
			{"middle", event.ButtonMiddle, 9, 1, 1, event.EventAuxClick},
			{"right", event.ButtonRight, 9, 1, 1, event.EventAuxClick},
			{"right twice", event.ButtonRight, 9, 1, 2, event.EventAuxClick},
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
	timing event.MouseAction,
	tc clickCase,
) {
	clock.now = clock.now.Add(tc.gap * time.Millisecond)

	var got, want []event.EventType
	for _, action := range []event.MouseAction{event.MouseDown, event.MouseUp} {
		raw := &internal.RawMouse{Button: tc.button, X: tc.x, Action: action}
		for _, ev := range s.Process(raw) {
			got = append(got, ev.Type())
			checkClickEvent(t, ev, hit.result, tc.button, tc.count)
		}
		if action == event.MouseDown {
			want = append(want, event.EventMouseDown)
		} else {
			want = append(want, event.EventMouseUp)
		}
		if tc.button == event.ButtonRight && action == timing {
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
	ev event.Event,
	target event.EventTarget,
	button event.MouseButton,
	count int,
) {
	t.Helper()

	m, ok := ev.(*event.MouseEvent)
	if !ok || m.Target() != target || m.Button != button {
		t.Fatalf("unexpected event: %+v", ev)
	}
	if ev.Type() != event.EventContextMenu && m.ClickCount != count {
		t.Errorf("%s count = %d, want %d", ev.Type(), m.ClickCount, count)
	}
}

func TestClickRequiresSameTarget(t *testing.T) {
	for _, button := range []event.MouseButton{event.ButtonLeft, event.ButtonRight} {
		hit := &stubHitTester{result: event.NewTarget()}
		s := internal.NewSynthesizer(hit, nil, internal.SynthesizerOptions{})
		s.Process(&internal.RawMouse{Button: button})
		hit.result = event.NewTarget()
		up := s.Process(&internal.RawMouse{Button: button, Action: event.MouseUp})
		if containsType(up, event.EventClick) || containsType(up, event.EventAuxClick) {
			t.Errorf("button %v clicked a different target", button)
		}
	}
}

func TestComposition(t *testing.T) {
	target := event.NewTarget()
	s := internal.NewSynthesizer(nil, &stubFocus{target}, internal.SynthesizerOptions{})
	for _, raw := range []internal.RawComposition{
		{Type: event.EventCompositionStart},
		{Type: event.EventCompositionUpdate, Data: "日本", Cursor: 3,
			Clauses: []event.CompositionClause{{End: 3, Kind: event.ClauseTarget}}},
		{Type: event.EventCompositionEnd, Data: "日本"},
	} {
		out := s.Process(&raw)
		if len(out) != 1 {
			t.Fatalf("%s: got %d events", raw.Type, len(out))
		}
		ce, ok := out[0].(*event.CompositionEvent)
		if !ok || ce.Type() != raw.Type || ce.Data != raw.Data || ce.Cursor != raw.Cursor ||
			!slices.Equal(ce.Clauses, raw.Clauses) || ce.Target() != target || !ce.Bubbles() {
			t.Errorf("%s: got %#v", raw.Type, out[0])
		}
		out = s.Process(&internal.RawKey{Key: key.Key{Code: 'v', Mod: key.ModCtrl}})
		active := raw.Type != event.EventCompositionEnd
		if len(out) == 0 || (len(out) == 1) != active {
			t.Fatalf("%s: paste synthesis %v", raw.Type, out)
		}
		if ke, ok := out[0].(*event.KeyEvent); !ok || ke.IsComposing != active {
			t.Errorf("%s: got %#v", raw.Type, out[0])
		}
	}
}

func TestKeyboardContextMenu(t *testing.T) {
	target := event.NewTarget()
	s := internal.NewSynthesizer(nil, &stubFocus{target}, internal.SynthesizerOptions{})
	for _, k := range []key.Key{{Code: key.KeyMenu}, {Code: key.KeyF10, Mod: key.ModShift}} {
		evs := s.Process(&internal.RawKey{Key: k})
		if len(evs) != 2 || evs[0].Type() != event.EventKeyDown ||
			evs[1].Type() != event.EventContextMenu || evs[1].Target() != target {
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
			hit := &stubHitTester{result: event.NewTarget()}
			opts := internal.SynthesizerOptions{ClickRadius: tc.radius}
			s := internal.NewSynthesizer(hit, nil, opts)
			s.Process(&internal.RawMouse{Button: event.ButtonLeft})
			up := &internal.RawMouse{X: 2, Button: event.ButtonLeft, Action: event.MouseUp}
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

	target := event.NewTarget()
	hit := &stubHitTester{result: target}
	focus := &stubFocus{target: target}
	s := internal.NewSynthesizer(hit, focus, internal.SynthesizerOptions{ClickRadius: 3})

	// Mouse down at (5,5).
	evts := s.Process(&internal.RawMouse{X: 5, Y: 5, Button: event.ButtonLeft})
	hasType(t, evts, event.EventMouseDown)

	// Mouse up at (6,5) — within 3-cell tolerance → click synthesized.
	evts = s.Process(&internal.RawMouse{
		X: 6, Y: 5, Button: event.ButtonLeft, Action: event.MouseUp,
	})
	hasType(t, evts, event.EventMouseUp)
	hasType(t, evts, event.EventClick)
}

func TestSynthesizer_DragBeyondTolerance(t *testing.T) {
	t.Parallel()

	target := event.NewTarget()
	hit := &stubHitTester{result: target}
	focus := &stubFocus{target: target}
	s := internal.NewSynthesizer(hit, focus, internal.SynthesizerOptions{ClickRadius: 3})

	// Mouse down.
	s.Process(&internal.RawMouse{X: 0, Y: 0, Button: event.ButtonLeft})

	// Move beyond tolerance (>3 cells).
	evts := s.Process(&internal.RawMouse{
		X: 10, Y: 0, Button: event.ButtonLeft, Action: event.MouseMove,
	})
	hasType(t, evts, event.EventMouseMove)
	hasType(t, evts, event.EventDrag)

	// Mouse up — no click because drag cancelled it.
	evts = s.Process(&internal.RawMouse{
		X: 10, Y: 0, Button: event.ButtonLeft, Action: event.MouseUp,
	})
	hasType(t, evts, event.EventMouseUp)
	if containsType(evts, event.EventClick) {
		t.Error("click should not be synthesized after drag beyond tolerance")
	}
}

func TestSynthesizer_ResolvesHitTarget(t *testing.T) {
	t.Parallel()

	target := event.NewTarget()
	hit := &stubHitTester{result: target}
	focus := &stubFocus{}
	s := internal.NewSynthesizer(hit, focus, internal.SynthesizerOptions{})

	evts := s.Process(&internal.RawMouse{X: 7, Y: 6})
	if len(evts) == 0 {
		t.Fatal("expected event from synthesizer")
	}
	me, ok := evts[0].(*event.MouseEvent)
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

func TestPaste_BracketedSequence_BecomesSinglePasteEvent(t *testing.T) {
	t.Parallel()

	s := internal.NewSynthesizer(nil, nil, internal.SynthesizerOptions{})

	evts := s.Process(&internal.RawPaste{Text: "hello"})

	var pasteEvt *event.PasteEvent
	for _, ev := range evts {
		if pe, ok := ev.(*event.PasteEvent); ok {
			pasteEvt = pe
			break
		}
	}
	if pasteEvt == nil {
		t.Fatal("expected a PasteEvent from bracketed paste sequence")
	}
	if pasteEvt.Text != "hello" {
		t.Errorf("PasteEvent.Text = %q, want %q", pasteEvt.Text, "hello")
	}
}

// stubSelectionProvider is an in-memory SelectionProvider.
type stubSelectionProvider struct {
	*event.Target
	selected string
}

func (s *stubSelectionProvider) EventTarget() event.EventTarget { return s }
func (s *stubSelectionProvider) SelectedText() string           { return s.selected }

func TestClipboard_CopyCut_FromSelectionProvider(t *testing.T) {
	t.Parallel()

	focusedObj := &stubSelectionProvider{
		Target:   event.NewTarget(),
		selected: "selected text",
	}
	focus := &stubFocus{target: focusedObj}
	cb := &stubClipboard{}
	s := internal.NewSynthesizer(nil, focus, internal.SynthesizerOptions{})

	// Ctrl+C.
	evts := s.Process(&internal.RawKey{Key: key.Key{Code: 'c', Mod: key.ModCtrl}})
	var copyEvt *event.ClipboardEvent
	for _, ev := range evts {
		if ce, ok := ev.(*event.ClipboardEvent); ok && ce.ClipType == event.ClipboardCopy {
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
	// Note: Synthesizer no longer calls SetClipboard; Document handler does.
	if cb.data != "" {
		t.Errorf("synthesizer should not write to clipboard directly; got %q", cb.data)
	}

	// Ctrl+X.
	evts = s.Process(&internal.RawKey{Key: key.Key{Code: 'x', Mod: key.ModCtrl}})
	var cutEvt *event.ClipboardEvent
	for _, ev := range evts {
		if ce, ok := ev.(*event.ClipboardEvent); ok && ce.ClipType == event.ClipboardCut {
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
				if c, ok := e.(*event.ClipboardEvent); ok && c.ClipType == tt.want {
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
		if ce, ok := ev.(*event.ClipboardEvent); ok && ce.ClipType == event.ClipboardPaste {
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
		if ce, ok := ev.(*event.ClipboardEvent); ok && ce.ClipType == event.ClipboardPaste {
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
	re, ok := evts[0].(*event.ResizeEvent)
	if !ok {
		t.Fatalf("expected *ResizeEvent, got %T", evts[0])
	}
	if re.Width != 120 || re.Height != 40 {
		t.Errorf("resize dimensions: got %vx%v, want 120x40", re.Width, re.Height)
	}
}

func hasType(t *testing.T, evts []event.Event, typ event.EventType) {
	t.Helper()
	if !containsType(evts, typ) {
		t.Errorf("expected event type %q in %v", typ, typeNames(evts))
	}
}

func containsType(evts []event.Event, typ event.EventType) bool {
	for _, e := range evts {
		if e.Type() == typ {
			return true
		}
	}
	return false
}

func typeNames(evts []event.Event) []event.EventType {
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

func (m *mockDomNode) EventTarget() event.EventTarget {
	return m
}

func (m *mockDomNode) AddEventListener(typ event.EventType, fn event.Listener, opts ...event.Option) event.Subscription {
	return m.target.AddEventListener(typ, fn, opts...)
}

func (m *mockDomNode) ListenerSnapshot(
	typ event.EventType,
) interest.Snapshot[event.Listener] {
	return m.target.ListenerSnapshot(typ)
}

func (m *mockDomNode) RemoveRegistration(id uint64) {
	m.target.RemoveRegistration(id)
}

func TestSynthesizer_HoverTransitions(t *testing.T) {
	t.Parallel()

	// Create three nodes: root -> parent -> child
	root := &mockDomNode{target: event.NewTarget()}
	parent := &mockDomNode{target: event.NewTarget(), parent: root}
	child := &mockDomNode{target: event.NewTarget(), parent: parent}

	// Another branch: root -> sibling
	sibling := &mockDomNode{target: event.NewTarget(), parent: root}

	hit := &stubHitTester{}
	focus := &stubFocus{}
	s := internal.NewSynthesizer(hit, focus, internal.SynthesizerOptions{})

	// 1. Initial move to parent: should enter root and parent
	hit.result = parent
	evts := s.Process(&internal.RawMouse{X: 1, Y: 1, Action: event.MouseMove})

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
	evts = s.Process(&internal.RawMouse{X: 1, Y: 2, Action: event.MouseMove})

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
	evts = s.Process(&internal.RawMouse{X: 2, Y: 1, Action: event.MouseMove})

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
	target := event.NewTarget()
	hit := &stubHitTester{result: target}
	s := internal.NewSynthesizer(hit, nil, internal.SynthesizerOptions{})

	for b.Loop() {
		for range 1000 {
			s.Process(&internal.RawMouse{X: 5, Y: 5, Button: event.ButtonLeft})
			s.Process(&internal.RawMouse{
				X: 5, Y: 5, Button: event.ButtonLeft, Action: event.MouseUp,
			})
		}
	}
}

// BenchmarkSynthesizer_HoverTransition_Sibling measures the cost of transitioning
// the mouse between siblings (where the common ancestor is their direct parent).
func BenchmarkSynthesizer_HoverTransition_Sibling(b *testing.B) {
	root := &mockDomNode{target: event.NewTarget()}
	parent := &mockDomNode{target: event.NewTarget(), parent: root}

	siblingA := &mockDomNode{target: event.NewTarget(), parent: parent}
	siblingB := &mockDomNode{target: event.NewTarget(), parent: parent}

	hit := &stubHitTester{}
	s := internal.NewSynthesizer(hit, nil, internal.SynthesizerOptions{})

	b.ResetTimer()
	for i := range b.N {
		if i%2 == 0 {
			hit.result = siblingA
		} else {
			hit.result = siblingB
		}
		_ = s.Process(&internal.RawMouse{X: 1, Y: 1, Action: event.MouseMove})
	}
}

// BenchmarkSynthesizer_HoverTransition_DeepTree measures the cost of transitioning
// the mouse between two elements in different deep subtrees (where the common ancestor is the root).
func BenchmarkSynthesizer_HoverTransition_DeepTree(b *testing.B) {
	const depth = 16
	root := &mockDomNode{target: event.NewTarget()}

	// Branch A
	var lastA dom.Node = root
	for range depth {
		node := &mockDomNode{target: event.NewTarget(), parent: lastA}
		lastA = node
	}

	// Branch B
	var lastB dom.Node = root
	for range depth {
		node := &mockDomNode{target: event.NewTarget(), parent: lastB}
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
		_ = s.Process(&internal.RawMouse{X: 1, Y: 1, Action: event.MouseMove})
	}
}
