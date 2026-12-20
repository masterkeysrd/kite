package integration_test

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/dom/domtest"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/key"
	"github.com/masterkeysrd/kite/gfx/backend"
	g "github.com/masterkeysrd/kite/gfx/element"
	"github.com/masterkeysrd/kite/gfx/gfxtest"
	gui "github.com/masterkeysrd/kite/gfx/ui"
	termbackend "github.com/masterkeysrd/kite/term/backend"
	s "github.com/masterkeysrd/kite/term/element"
	"github.com/masterkeysrd/kite/term/termtest"
	tui "github.com/masterkeysrd/kite/term/ui"
)

// w3cPort is one port's harness behind the helpers every W3C scenario needs.
type w3cPort struct {
	name   string
	doc    dom.Document
	screen domtest.Screen
	user   domtest.User
	flush  func()
	keyUp  func(k key.Key)

	box   func(children ...any) dom.Element
	input func(value string) dom.Element
	mount func(el dom.Element)

	// kitexInput mounts a Kitex text field whose beforeinput handler is fn.
	kitexInput func(fn func(*event.InputEvent)) dom.Element
}

func newW3CPorts(t *testing.T) []w3cPort {
	t.Helper()

	return []w3cPort{newTermW3C(t), newGfxW3C(t)}
}

func newTermW3C(t *testing.T) w3cPort {
	env := termtest.New(t, termtest.Config{Width: 60, Height: 24})

	return w3cPort{
		name:   "terminal",
		doc:    env.Document(),
		screen: env.Screen(),
		user:   env.User(),
		flush:  env.Flush,
		keyUp: func(k key.Key) {
			env.ProcessRawEvent(&termbackend.RawKeyEvent{Key: k, Up: true})
		},
		box:   func(children ...any) dom.Element { return s.Box(children...) },
		input: func(value string) dom.Element { return s.Input(value) },
		mount: func(el dom.Element) {
			env.Mount(el)
			env.Flush()
		},
		kitexInput: func(fn func(*event.InputEvent)) dom.Element {
			root := tui.CreateRoot(env.Document().Body())
			t.Cleanup(root.Unmount)
			root.Render(tui.Input(tui.InputProps{OnBeforeInput: fn}))
			env.Flush()

			return env.Screen().GetByRole(dom.RoleTextbox, "")
		},
	}
}

func newGfxW3C(t *testing.T) w3cPort {
	env := gfxtest.New(t, gfxtest.Config{})

	return w3cPort{
		name:   "gfx",
		doc:    env.Window.Document(),
		screen: env.Screen(),
		user:   env.User(),
		flush:  env.Flush,
		keyUp: func(k key.Key) {
			env.Driver.Windows()[0].Inject(&backend.RawKeyEvent{Key: k, Up: true})
		},
		box:   func(children ...any) dom.Element { return g.Box(children...) },
		input: func(value string) dom.Element { return g.TextInput(value) },
		mount: func(el dom.Element) {
			env.Window.Body().AppendChild(el)
			env.Flush()
		},
		kitexInput: func(fn func(*event.InputEvent)) dom.Element {
			root := gui.CreateRoot(env.Window.Body())
			t.Cleanup(root.Unmount)
			root.Render(gui.TextInput(gui.TextInputProps{OnBeforeInput: fn}))
			env.Flush()

			return env.Screen().GetByRole(dom.RoleTextbox, "")
		},
	}
}

// forEachW3CPort runs fn as a subtest on a fresh harness of every port.
func forEachW3CPort(t *testing.T, fn func(t *testing.T, p w3cPort)) {
	t.Helper()

	for _, p := range newW3CPorts(t) {
		t.Run(p.name, func(t *testing.T) { fn(t, p) })
	}
}

// editRecorder logs the editing lifecycle of one field in dispatch order.
type editRecorder struct {
	log      []string
	before   *event.InputEvent
	after    *event.InputEvent
	keyDown  *event.KeyEvent
	value    func() string
	cancelBI bool
}

func recordEditing(doc dom.Document, field dom.Element, rec *editRecorder) {
	note := func(name string) {
		rec.log = append(rec.log, fmt.Sprintf("%s=%q", name, rec.value()))
	}

	field.AddEventListener(event.EventKeyDown, func(ev event.Event) {
		rec.keyDown, _ = ev.(*event.KeyEvent)
		note("keydown")
	}, event.Capture())
	field.AddEventListener(event.EventBeforeInput, func(ev event.Event) {
		rec.before, _ = ev.(*event.InputEvent)
		note("beforeinput")
		if rec.cancelBI {
			ev.PreventDefault()
		}
	})
	field.AddEventListener(event.EventInput, func(ev event.Event) {
		rec.after, _ = ev.(*event.InputEvent)
		note("input")
	})
	doc.AddEventListener(event.EventSelectionChange, func(ev event.Event) {
		if ev.Target() == event.EventTarget(doc) {
			rec.log = append(rec.log, "selectionchange")
		}
	})
	field.AddEventListener(event.EventKeyUp, func(event.Event) { note("keyup") })
}

func TestW3CEditingLifecycleOrder(t *testing.T) {
	forEachW3CPort(t, func(t *testing.T, p w3cPort) {
		field := p.input("")
		p.mount(field)
		p.user.Click(field)

		rec := &editRecorder{value: func() string { return fmt.Sprint(valueOf(field)) }}
		recordEditing(p.doc, field, rec)
		p.user.Keyboard("a")
		p.keyUp(key.Key{Code: 'a', Text: "a"})
		p.flush()

		got := strings.Join(rec.log, " ")
		want := `keydown="" beforeinput="" input="a" selectionchange keyup="a"`
		if got != want {
			t.Errorf("lifecycle = %s, want %s", got, want)
		}
		checkEditEvents(t, rec)
		domtest.Expect(t, field).ToHaveValue("a")
	})
}

func checkEditEvents(t *testing.T, rec *editRecorder) {
	t.Helper()

	if rec.keyDown == nil || !rec.keyDown.Cancelable() {
		t.Error("keydown must be cancelable")
	}
	if rec.before == nil || !rec.before.Cancelable() || !rec.before.Bubbles() {
		t.Fatalf("beforeinput must be a cancelable bubbling event: %+v", rec.before)
	}
	if rec.before.InputType != event.InputInsertText || rec.before.Data != "a" {
		t.Errorf("beforeinput = %q %q", rec.before.InputType, rec.before.Data)
	}
	if rec.before.IsComposing {
		t.Error("beforeinput outside composition must not report IsComposing")
	}
	if rec.after == nil || rec.after.Cancelable() {
		t.Fatalf("input must be a non-cancelable event: %+v", rec.after)
	}
	if rec.after.InputType != event.InputInsertText || rec.after.Data != "a" {
		t.Errorf("input = %q %q", rec.after.InputType, rec.after.Data)
	}
}

func TestW3CCanceledBeforeInputKeepsValueAndSkipsInput(t *testing.T) {
	forEachW3CPort(t, func(t *testing.T, p w3cPort) {
		field := p.input("ab")
		p.mount(field)
		p.user.Click(field)

		rec := &editRecorder{
			value:    func() string { return fmt.Sprint(valueOf(field)) },
			cancelBI: true,
		}
		recordEditing(p.doc, field, rec)
		p.user.Keyboard("{End}")
		p.flush()

		log := len(rec.log)
		p.user.Keyboard("z")
		p.keyUp(key.Key{Code: 'z', Text: "z"})
		p.flush()

		got := strings.Join(rec.log[log:], " ")
		if got != `keydown="ab" beforeinput="ab" keyup="ab"` {
			t.Errorf("canceled lifecycle = %s", got)
		}
		if rec.after != nil {
			t.Error("a canceled beforeinput must suppress input")
		}
		domtest.Expect(t, field).ToHaveValue("ab")
	})
}

func TestW3CKitexOnBeforeInputCancelsEdit(t *testing.T) {
	for _, cancel := range []bool{false, true} {
		t.Run(fmt.Sprintf("cancel=%v", cancel), func(t *testing.T) {
			forEachW3CPort(t, func(t *testing.T, p w3cPort) {
				var seen *event.InputEvent
				field := p.kitexInput(func(ev *event.InputEvent) {
					seen = ev
					if cancel {
						ev.PreventDefault()
					}
				})
				inputs := domtest.SpyEvents(t, field, event.EventInput)
				p.user.Type(field, "x")

				want, wantInputs := "x", 1
				if cancel {
					want, wantInputs = "", 0
				}
				domtest.Expect(t, field).ToHaveValue(want)
				inputs.AssertFiredCount(wantInputs)
				if seen == nil || seen.InputType != event.InputInsertText || seen.Data != "x" {
					t.Errorf("OnBeforeInput saw %+v", seen)
				}
			})
		})
	}
}

// propagationCase stops the test event at one listener.
type propagationCase struct {
	name      string
	stopAt    string
	immediate bool
	want      []string
}

func TestW3CStopPropagationVersusStopImmediate(t *testing.T) {
	cases := []propagationCase{
		{
			name: "no stop",
			want: []string{
				"outer-capture", "inner-capture", "inner-capture-2", "leaf-a", "leaf-b",
				"inner-bubble", "inner-bubble-2", "outer-bubble",
			},
		},
		{
			name:   "capture finishes the target",
			stopAt: "inner-capture",
			want:   []string{"outer-capture", "inner-capture", "inner-capture-2"},
		},
		{
			name:      "capture immediate skips siblings",
			stopAt:    "inner-capture",
			immediate: true,
			want:      []string{"outer-capture", "inner-capture"},
		},
		{
			name:   "target finishes siblings but skips bubble",
			stopAt: "leaf-a",
			want: []string{
				"outer-capture", "inner-capture", "inner-capture-2", "leaf-a", "leaf-b",
			},
		},
		{
			name:      "target immediate skips siblings",
			stopAt:    "leaf-a",
			immediate: true,
			want: []string{
				"outer-capture", "inner-capture", "inner-capture-2", "leaf-a",
			},
		},
		{
			name:   "bubble finishes its target",
			stopAt: "inner-bubble",
			want: []string{
				"outer-capture", "inner-capture", "inner-capture-2", "leaf-a", "leaf-b",
				"inner-bubble", "inner-bubble-2",
			},
		},
		{
			name:      "bubble immediate skips siblings",
			stopAt:    "inner-bubble",
			immediate: true,
			want: []string{
				"outer-capture", "inner-capture", "inner-capture-2", "leaf-a", "leaf-b",
				"inner-bubble",
			},
		},
	}

	forEachW3CPort(t, func(t *testing.T, p w3cPort) {
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) { checkPropagation(t, p, tc) })
		}
	})
}

func checkPropagation(t *testing.T, p w3cPort, tc propagationCase) {
	t.Helper()

	leaf := p.box("leaf")
	inner := p.box(leaf)
	outer := p.box(inner)
	p.mount(outer)

	var log []string
	var path []event.EventTarget
	listen := func(target event.EventTarget, name string, capture bool) {
		var opts []dom.ListenerOption
		if capture {
			opts = append(opts, dom.Capture())
		}

		target.AddEventListener(
			"w3c-probe",
			func(ev event.Event) {
				log = append(log, name)
				if name == "leaf-a" {
					path = ev.ComposedPath()
				}
				if name == tc.stopAt && tc.immediate {
					ev.StopImmediatePropagation()
				} else if name == tc.stopAt {
					ev.StopPropagation()
				}
			},
			opts...,
		)
	}

	listen(outer, "outer-capture", true)
	listen(inner, "inner-capture", true)
	listen(inner, "inner-capture-2", true)
	listen(leaf, "leaf-a", false)
	listen(leaf, "leaf-b", false)
	listen(inner, "inner-bubble", false)
	listen(inner, "inner-bubble-2", false)
	listen(outer, "outer-bubble", false)

	probe := event.New("w3c-probe", event.Init{Bubbles: true, Cancelable: true, Composed: true})
	leaf.DispatchEvent(probe)

	if !slices.Equal(log, tc.want) {
		t.Errorf("listeners ran %v, want %v", log, tc.want)
	}
	checkComposedPath(t, path, leaf, inner, outer)
}

func checkComposedPath(t *testing.T, path []event.EventTarget, want ...dom.Element) {
	t.Helper()

	if len(path) == 0 {
		return
	}
	for i, el := range want {
		if i >= len(path) || path[i] != event.EventTarget(el) {
			t.Fatalf("ComposedPath()[%d] = %v, want %v", i, path, el)
		}
	}
}

func TestW3CAbortControllerDetachesListeners(t *testing.T) {
	forEachW3CPort(t, func(t *testing.T, p w3cPort) {
		host := p.doc.Host()
		leaf := p.box("leaf")
		p.mount(p.box(leaf))
		standalone := host.NewEventTarget()
		ctl := host.NewAbortController()

		var node, plain, kept, aborts int
		sig := dom.WithSignal(ctl.Signal())
		leaf.AddEventListener("w3c-ping", func(event.Event) { node++ }, sig)
		standalone.AddEventListener("w3c-ping", func(event.Event) { plain++ }, sig)
		standalone.AddEventListener("w3c-ping", func(event.Event) { kept++ })
		ctl.Signal().AddEventListener(event.EventType("abort"), func(event.Event) { aborts++ })

		ping := func() {
			leaf.DispatchEvent(event.New("w3c-ping", event.Init{Bubbles: true}))
			standalone.DispatchEvent(event.New("w3c-ping", event.Init{}))
		}
		ping()
		if node != 1 || plain != 1 || kept != 1 {
			t.Fatalf("before abort: node=%d standalone=%d kept=%d", node, plain, kept)
		}

		ctl.Abort()
		ctl.Abort()
		ping()
		if node != 1 || plain != 1 || kept != 2 || aborts != 1 {
			t.Errorf("after abort: node=%d standalone=%d kept=%d aborts=%d",
				node, plain, kept, aborts)
		}
		if !ctl.Signal().Aborted() || !errors.Is(ctl.Signal().Reason(), dom.AbortError) {
			t.Errorf("signal reason = %v", ctl.Signal().Reason())
		}
	})
}

func TestW3CCombinedAndPreAbortedSignals(t *testing.T) {
	forEachW3CPort(t, func(t *testing.T, p w3cPort) {
		host := p.doc.Host()
		target := host.NewEventTarget()
		first, second := host.NewAbortController(), host.NewAbortController()
		combined := host.AnySignal(first.Signal(), second.Signal())

		var combinedRuns, lateRuns int
		target.AddEventListener(
			"w3c-ping",
			func(event.Event) { combinedRuns++ },
			dom.WithSignal(combined),
		)
		target.AddEventListener(
			"w3c-ping",
			func(event.Event) { lateRuns++ },
			dom.WithSignal(host.AbortedSignal()),
		)

		target.DispatchEvent(event.New("w3c-ping", event.Init{}))
		second.Abort(errors.New("stop"))
		target.DispatchEvent(event.New("w3c-ping", event.Init{}))

		if combinedRuns != 1 || lateRuns != 0 || !combined.Aborted() {
			t.Errorf("combined=%d late=%d aborted=%v", combinedRuns, lateRuns, combined.Aborted())
		}
		if combined.Reason() == nil || combined.Reason().Error() != "stop" {
			t.Errorf("combined reason = %v", combined.Reason())
		}
		if err := host.TimeoutSignal(1).ThrowIfAborted(); err != nil {
			t.Errorf("a fresh timeout signal reported %v", err)
		}
	})
}

// focusRecorder logs focus transitions of three buttons.
type focusRecorder struct {
	log []string
}

func (r *focusRecorder) watch(name string, el dom.Element, onBlur func()) {
	for _, typ := range []event.EventType{
		event.EventBlur, event.EventFocusOut, event.EventFocus, event.EventFocusIn,
	} {
		el.AddEventListener(typ, func(event.Event) {
			r.log = append(r.log, name+":"+string(typ))
			if typ == event.EventBlur && onBlur != nil {
				onBlur()
			}
		})
	}
}

func TestW3CFocusTransitionOrder(t *testing.T) {
	forEachW3CPort(t, func(t *testing.T, p w3cPort) {
		first, second := p.input("a"), p.input("b")
		p.mount(p.box(first, second))
		first.Focus()
		p.flush()

		rec := &focusRecorder{}
		rec.watch("a", first, nil)
		rec.watch("b", second, nil)
		second.Focus()
		p.flush()

		want := []string{"a:blur", "a:focusout", "b:focus", "b:focusin"}
		if !slices.Equal(rec.log, want) {
			t.Errorf("focus order = %v, want %v", rec.log, want)
		}
		domtest.Expect(t, second).ToBeFocused()
		domtest.Expect(t, first).ToNotBeFocused()
	})
}

func TestW3CFocusRedirectedDuringBlur(t *testing.T) {
	forEachW3CPort(t, func(t *testing.T, p w3cPort) {
		first, second, third := p.input("a"), p.input("b"), p.input("c")
		p.mount(p.box(first, second, third))
		first.Focus()
		p.flush()

		rec := &focusRecorder{}
		rec.watch("a", first, third.Focus)
		rec.watch("b", second, nil)
		rec.watch("c", third, nil)
		second.Focus()
		p.flush()

		if !p.doc.IsElementFocused(third) || p.doc.IsElementFocused(second) {
			t.Errorf("focus ended on the wrong element, log %v", rec.log)
		}
		if slices.Contains(rec.log, "b:focus") {
			t.Errorf("a redirected focus must not reach the original target: %v", rec.log)
		}
		if !slices.Contains(rec.log, "c:focus") || !slices.Contains(rec.log, "c:focusin") {
			t.Errorf("redirect target missed its focus events: %v", rec.log)
		}
		if !p.doc.HasFocus() {
			t.Error("Document.HasFocus() = false while an element is focused")
		}
	})
}

func TestW3CFragmentAndDirectionalSelection(t *testing.T) {
	forEachW3CPort(t, func(t *testing.T, p w3cPort) {
		line := p.box("alpha beta")
		p.mount(p.box(line))
		text := line.FirstChild()
		sel := p.doc.Selection()

		if err := sel.Collapse(text, 5); err != nil {
			t.Fatal(err)
		}
		if err := sel.Extend(text, 0); err != nil {
			t.Fatal(err)
		}
		checkSelection(t, sel, dom.SelectionDirectionBackward, 5, 0, "alpha")

		if err := sel.Extend(text, 10); err != nil {
			t.Fatal(err)
		}
		checkSelection(t, sel, dom.SelectionDirectionForward, 5, 10, " beta")

		frag := p.doc.CreateDocumentFragment()
		frag.AppendChild(p.box("one"))
		frag.AppendChild(p.box("two"))
		target := p.box()
		target.AppendChild(frag)
		moved := len(slices.Collect(target.Children()))
		if frag.HasChildNodes() || moved != 2 {
			t.Errorf("fragment kept children %v, target has %d", frag.HasChildNodes(), moved)
		}
	})
}

func checkSelection(
	t *testing.T,
	sel dom.Selection,
	direction dom.SelectionDirection,
	anchor, focus int,
	text string,
) {
	t.Helper()

	if sel.Direction() != direction || sel.AnchorOffset() != anchor || sel.FocusOffset() != focus {
		t.Errorf("selection = %v %d..%d, want %v %d..%d",
			sel.Direction(), sel.AnchorOffset(), sel.FocusOffset(), direction, anchor, focus)
	}
	if got := sel.String(); got != text {
		t.Errorf("Selection.String() = %q, want %q", got, text)
	}
}

func TestW3CCloneContentsIsPureDOMWhileSelectionHonoursUserSelect(t *testing.T) {
	for name, f := range newInteractionPorts(t) {
		t.Run(name, func(t *testing.T) {
			sel := f.doc.Selection()
			if err := sel.SelectAllChildren(f.doc.Body()); err != nil {
				t.Fatal(err)
			}
			rng := sel.GetRangeAt(0)

			clone, err := rng.CloneContents()
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(clone.TextContent(), "locked") {
				t.Errorf("CloneContents() = %q must keep locked text", clone.TextContent())
			}
			picked, pure := sel.String(), rng.String()
			if strings.Contains(picked, "locked") || !strings.Contains(pure, "locked") {
				t.Errorf("Selection %q must skip what Range %q keeps", picked, pure)
			}
		})
	}
}

func TestW3CPointerEventsAndVisibilityStayInteractive(t *testing.T) {
	for name, f := range newInteractionPorts(t) {
		t.Run(name, func(t *testing.T) {
			passive := domtest.SpyEvents(t, f.passive, event.EventClick)
			if err := f.user.TryClick(f.passive); err == nil {
				t.Error("pointer-events: none accepted a click")
			}
			passive.AssertFiredCount(0)

			hidden, _ := f.hiddenBox.GetBoundingClientRect()
			mirror, _ := f.mirrorBox.GetBoundingClientRect()
			if hidden.Size != mirror.Size {
				t.Errorf("visibility: hidden changed layout: %v vs %v", hidden.Size, mirror.Size)
			}

			shown := domtest.SpyEvents(t, f.shown, event.EventClick)
			f.user.Click(f.shown)
			shown.AssertFiredCount(1)
		})
	}
}

func TestW3CCompositionLifecycle(t *testing.T) {
	env := gfxtest.New(t, gfxtest.Config{})
	field := g.TextInput("abc")
	env.Window.Body().AppendChild(field)
	env.Flush()
	field.Focus()
	field.SetSelectionRange(1, 2)

	steps := recordCompositionSteps(field)
	sendComposition(env, composeStart())
	sendComposition(env, composeUpdate("nihon"))
	sendComposition(env, composeEnd("日本"))

	want := []compositionStep{
		{typ: event.EventCompositionStart, data: "b", value: "abc", cancelable: true},
		{typ: event.EventCompositionUpdate, data: "nihon", value: "abc"},
		{typ: event.EventBeforeInput, data: "nihon", value: "abc", composing: true},
		{typ: event.EventInput, data: "nihon", value: "abc", composing: true},
		{typ: event.EventBeforeInput, data: "日本", value: "abc", composing: true},
		{typ: event.EventInput, data: "日本", value: "a日本c", composing: true},
		{typ: event.EventCompositionEnd, data: "日本", value: "a日本c"},
	}
	checkCompositionSteps(t, *steps, want)
	domtest.Expect(t, field).ToHaveValue("a日本c")
}

func TestW3CCompositionStartPreventDefaultCancelsSession(t *testing.T) {
	env := gfxtest.New(t, gfxtest.Config{})
	field := g.TextInput("abc")
	env.Window.Body().AppendChild(field)
	env.Flush()
	field.Focus()
	field.AddEventListener(event.EventCompositionStart, func(ev event.Event) {
		ev.PreventDefault()
	})

	steps := recordCompositionSteps(field)
	sendComposition(env, composeStart())
	sendComposition(env, composeUpdate("nihon"))
	sendComposition(env, composeEnd("日本"))

	if len(*steps) != 1 || (*steps)[0].typ != event.EventCompositionStart {
		t.Errorf("a canceled compositionstart must end the session: %+v", *steps)
	}
	domtest.Expect(t, field).ToHaveValue("abc")
}

// compositionStep is one composition, beforeinput or input event with the
// field value its listener read.
type compositionStep struct {
	typ        event.EventType
	data       string
	value      string
	composing  bool
	cancelable bool
}

// recordCompositionSteps logs every IME related event dispatched to field.
func recordCompositionSteps(field dom.Element) *[]compositionStep {
	var steps []compositionStep

	for _, typ := range []event.EventType{
		event.EventCompositionStart,
		event.EventCompositionUpdate,
		event.EventCompositionEnd,
		event.EventBeforeInput,
		event.EventInput,
	} {
		field.AddEventListener(typ, func(ev event.Event) {
			step := compositionStep{
				typ:        ev.Type(),
				value:      fmt.Sprint(valueOf(field)),
				cancelable: ev.Cancelable(),
			}
			switch e := ev.(type) {
			case *event.CompositionEvent:
				step.data = e.Data
			case *event.InputEvent:
				step.data, step.composing = e.Data, e.IsComposing
			}
			steps = append(steps, step)
		})
	}

	return &steps
}

func checkCompositionSteps(t *testing.T, got, want []compositionStep) {
	t.Helper()

	if len(got) != len(want) {
		t.Fatalf("events = %+v, want %d in W3C order", got, len(want))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("event %d = %+v, want %+v", i, got[i], want[i])
		}
	}
}

func composeStart() backend.RawCompositionEvent {
	return backend.RawCompositionEvent{Phase: backend.CompositionStart}
}

func composeUpdate(preedit string) backend.RawCompositionEvent {
	return backend.RawCompositionEvent{
		Phase:   backend.CompositionUpdate,
		Preedit: preedit,
		Cursor:  len(preedit),
	}
}

func composeEnd(commit string) backend.RawCompositionEvent {
	return backend.RawCompositionEvent{Phase: backend.CompositionEnd, Commit: commit}
}

// sendComposition delivers one IME transition to the only window of env.
func sendComposition(env *gfxtest.Environment, raw backend.RawCompositionEvent) {
	env.Driver.Composition(env.Driver.Windows()[0], raw)
	env.Flush()
}

// valueOf reads the value of a text field through its public value accessor.
func valueOf(el dom.Element) any {
	return el.(dom.FormControl).Value()
}
