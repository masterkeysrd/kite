package term_test

import (
	"reflect"
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/key"
	"github.com/masterkeysrd/kite/core/promise"
	"github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/kitex/kitextest"
	"github.com/masterkeysrd/kite/term"
	"github.com/masterkeysrd/kite/term/element"
	"github.com/masterkeysrd/kite/term/style"

	"github.com/masterkeysrd/kite/term/termtest"
)

func TestUseKeyLifecycle(t *testing.T) {
	scheduler := kitextest.InstallScheduler(t)
	doc := dom.NewDocument()
	container := doc.CreateElement("container", nil)
	type props struct {
		Combo    string
		Version  int
		Disabled bool
	}
	var hits []int
	app := kitex.FC("Shortcut", func(p props) kitex.Node {
		handler := func() { hits = append(hits, p.Version) }
		if p.Disabled {
			handler = nil
		}
		term.UseKey(p.Combo, handler, p.Version)
		return kitex.Text("shortcut")
	})
	press := func(code rune, prevented bool) {
		ke := event.NewKeyEvent(event.EventKeyDown, key.Key{Code: code})
		if prevented {
			ke.PreventDefault()
		}
		doc.DispatchToTarget(ke)
	}
	for _, p := range []props{{"q", 1, false}, {"q", 2, false}, {"x", 2, false}, {"x", 2, true}, {"", 2, false}} {
		term.Render(app.Props(p), container)
		scheduler.Flush()
		press('q', true)
		press('q', false)
		press('x', false)
	}
	term.Render(app.Props(props{"q", 3, false}), container)
	scheduler.Flush()
	term.Render(nil, container)
	scheduler.Flush()
	press('q', false)
	if !reflect.DeepEqual(hits, []int{1, 2, 2}) {
		t.Fatalf("shortcut hits: %v", hits)
	}
}

func TestUseKeyFocusedInput(t *testing.T) {
	prev := kitex.CurrentScheduler()
	defer func() { kitex.SetScheduler(prev); promise.SetScheduler(prev) }()
	env := termtest.New(t, 30, 5)
	defer env.Close()
	container := element.Box()
	env.Mount(container)
	var quit, save int
	app := kitex.FC("Editor", func(kitex.NoProps) kitex.Node {
		term.UseKey("q", func() { quit++ })
		term.UseKey("ctrl+s", func() { save++ })
		return term.Input(term.InputProps{ID: "editor"})
	})
	term.Render(app(), container)
	defer term.Render(nil, container)
	env.Flush()
	env.Click(0, 0)
	env.Flush()
	input := env.GetNodeByID("editor")
	termtest.Expect(t, input).ToHaveFocus(env)
	env.Play("q", "<ctrl+s>")
	env.Flush()
	termtest.Expect(t, input).ToHaveValue("q")
	if quit != 0 || save != 1 {
		t.Fatalf("quit=%d, save=%d", quit, save)
	}
}

func TestUseFocus(t *testing.T) {
	scheduler := kitextest.InstallScheduler(t)
	doc := dom.NewDocument()

	type State struct {
		isFocused bool
	}

	state := &State{}

	FocusApp := kitex.FC("FocusApp", func(_ kitex.NoProps) kitex.Node {
		ref := kitex.UseRef[dom.Element](nil)

		isFocused := term.UseFocus(ref)
		state.isFocused = isFocused

		return term.Box(term.BoxProps{
			Ref: ref,
		}, kitex.Text("Focus me!"))
	})

	container := doc.CreateElement("container", nil)
	term.Render(FocusApp(), container)
	scheduler.Flush()

	term.Render(FocusApp(), container)
	scheduler.Flush()

	// TestUseFocus_InitiallyFalse
	if state.isFocused != false {
		t.Errorf("Expected isFocused to be false initially")
	}

	boxEl := container.FirstChild().(dom.Element)

	// TestUseFocus_TrueOnFocus
	focusEv := event.NewFocusEvent(event.EventFocus, nil)
	boxEl.DispatchToTarget(focusEv)

	// Since we are mocking render loop, the state update schedules a re-render.
	// We need to re-render to see the new state.
	term.Render(FocusApp(), container)

	if state.isFocused != true {
		t.Errorf("Expected isFocused to be true after focus event")
	}

	// TestUseFocus_FalseOnBlur
	blurEv := event.NewFocusEvent(event.EventBlur, nil)
	boxEl.DispatchToTarget(blurEv)

	term.Render(FocusApp(), container)

	if state.isFocused != false {
		t.Errorf("Expected isFocused to be false after blur event")
	}

	// TestUseFocus_NilRef
	// Let's create another component with a nil ref
	NilRefApp := kitex.FC("NilRefApp", func(_ kitex.NoProps) kitex.Node {
		ref := kitex.CreateRef[dom.Element]() // Empty ref
		term.UseFocus(ref)                    // Should not panic
		return term.Box(term.BoxProps{}, kitex.Text("Nil ref"))
	})

	defer func() {
		if r := recover(); r != nil {
			t.Errorf("UseFocus panicked on nil ref: %v", r)
		}
	}()
	term.Render(NilRefApp(), container)
}

func TestUseKeyboard(t *testing.T) {
	scheduler := kitextest.InstallScheduler(t)
	doc := dom.NewDocument()

	type State struct {
		lastPressed string
	}

	state := &State{}

	KeyboardApp := kitex.FC("KeyboardApp", func(_ kitex.NoProps) kitex.Node {
		term.UseKeyboard(func(e event.KeyEvent) {
			state.lastPressed = e.Text
		})

		return term.Box(term.BoxProps{}, kitex.Text("Keyboard hook app"))
	})

	// TestUseKeyboard_HandlerCalled
	// We need to simulate the macro/micro loop to flush the UseEffect
	container := doc.CreateElement("container", nil)
	term.Render(KeyboardApp(), container)
	scheduler.Flush()

	// Dispatch key press to document
	keyEv := event.NewKeyEvent(event.EventKeyDown, key.Key{Text: "A", Code: 'A'})
	doc.DispatchToTarget(keyEv)

	if state.lastPressed != "A" {
		t.Errorf("Expected lastPressed to be 'A', got %q", state.lastPressed)
	}

	// TestUseKeyboard_Cleanup
	// Unmount the component to trigger cleanup
	term.Render(nil, container)
	scheduler.Flush()

	// Dispatch another key press
	keyEv2 := event.NewKeyEvent(event.EventKeyDown, key.Key{Text: "B", Code: 'B'})
	doc.DispatchToTarget(keyEv2)

	// Since the component is unmounted and listener removed, state should not update
	if state.lastPressed == "B" {
		t.Errorf("Expected handler to be removed on unmount, but it was still called")
	}
}

func TestUseColorScheme(t *testing.T) {
	prev := kitex.CurrentScheduler()
	defer func() { kitex.SetScheduler(prev); promise.SetScheduler(prev) }()
	env := termtest.New(t, 20, 5)
	defer env.Close()
	container := element.Box()
	env.Mount(container)
	env.SetColorScheme(style.ColorSchemeDark)

	var seen []style.ColorScheme
	comp := kitex.FC("scheme", func(kitex.NoProps) kitex.Node {
		seen = append(seen, term.UseColorScheme())
		return nil
	})
	term.Render(comp(), container)
	env.Flush()
	env.SetColorScheme(style.ColorSchemeLight)
	env.Flush()
	if len(seen) != 2 || seen[0] != style.ColorSchemeDark || seen[1] != style.ColorSchemeLight {
		t.Fatalf("rendered schemes: %v", seen)
	}

	term.Render(nil, container)
	env.Flush()
	env.SetColorScheme(style.ColorSchemeDark)
	env.Flush()
	if len(seen) != 2 {
		t.Fatalf("rendered after unmount: %v", seen)
	}
}

func TestUseViewportSize_NilInitialRender(t *testing.T) {
	prevSched := kitex.CurrentScheduler()
	defer func() {
		kitex.SetScheduler(prevSched)
		promise.SetScheduler(prevSched)
	}()

	env := termtest.New(t, 80, 24)
	container := element.NewBox(env.Document())
	env.Mount(container)
	defer term.Render(nil, container)

	var (
		size     geom.Size
		setReady kitex.StateSetter[bool]
		renders  int
	)

	comp := kitex.FC("NilMountViewportComp", func(_ kitex.NoProps) kitex.Node {
		renders++
		size = term.UseViewportSize()
		ready, sr := kitex.UseState(false)
		setReady = sr
		if !ready() {
			return nil
		}
		return term.Box(term.BoxProps{ID: "viewport-ready"}, kitex.Textf("%vx%v", size.Width, size.Height))
	})

	// 1. Initial mount returns nil: UseViewportSize must still resolve 80x24 immediately.
	term.Render(comp(), container)
	if size.Width != 80 || size.Height != 24 {
		t.Fatalf("expected initial viewport size 80x24 while returning nil, got %vx%v", size.Width, size.Height)
	}
	env.Flush()

	if size.Width != 80 || size.Height != 24 {
		t.Fatalf("expected viewport size 80x24 after initial flush, got %vx%v", size.Width, size.Height)
	}

	// 2. Transition to rendering a real Box.
	setReady(true)
	env.Flush()

	if env.GetNodeByID("viewport-ready") == nil {
		t.Fatalf("expected component to render Box#viewport-ready after setReady(true)")
	}

	// 3. Resize viewport and verify the listener was registered despite nil initial render.
	rendersBeforeResize := renders
	env.Resize(100, 40)
	env.Flush()

	if renders <= rendersBeforeResize {
		t.Fatalf("expected resize event to trigger re-render (renders=%d, before=%d)", renders, rendersBeforeResize)
	}
	if size.Width != 100 || size.Height != 40 {
		t.Fatalf("expected viewport size to update to 100x40 after resize, got %vx%v", size.Width, size.Height)
	}
}

func TestUseWindowFocus_NilInitialRender(t *testing.T) {
	prevSched := kitex.CurrentScheduler()
	defer func() {
		kitex.SetScheduler(prevSched)
		promise.SetScheduler(prevSched)
	}()

	env := termtest.New(t, 80, 24)
	container := element.NewBox(env.Document())
	env.Mount(container)
	defer term.Render(nil, container)

	var (
		focused  bool
		setReady kitex.StateSetter[bool]
	)

	comp := kitex.FC("NilMountWindowFocusComp", func(_ kitex.NoProps) kitex.Node {
		focused = term.UseWindowFocus()
		ready, sr := kitex.UseState(false)
		setReady = sr
		if !ready() {
			return nil
		}
		return term.Box(term.BoxProps{ID: "focus-ready"}, kitex.Textf("focused=%v", focused))
	})

	// 1. Initial mount returns nil.
	term.Render(comp(), container)
	env.Flush()

	if !focused {
		t.Fatalf("expected initial window focus to be true")
	}

	// 2. Transition to rendering a real Box.
	setReady(true)
	env.Flush()

	if env.GetNodeByID("focus-ready") == nil {
		t.Fatalf("expected component to render Box#focus-ready after setReady(true)")
	}

	// 3. Dispatch blur and focus events and verify reactive updates.
	env.Document().DispatchTo(event.NewWindowFocusEvent(event.EventWindowBlur))
	env.Flush()

	if focused {
		t.Fatalf("expected window focus to update to false on EventWindowBlur")
	}

	env.Document().DispatchTo(event.NewWindowFocusEvent(event.EventWindowFocus))
	env.Flush()

	if !focused {
		t.Fatalf("expected window focus to update to true on EventWindowFocus")
	}
}

func TestUseDocument_NilInitialRenderNested(t *testing.T) {
	scheduler := kitextest.InstallScheduler(t)
	doc := dom.NewDocument()
	container := term.Instantiate(term.Div(term.BoxProps{}), doc)[0].(dom.Element)
	defer func() {
		term.Render(nil, container)
		scheduler.Flush()
	}()

	ctx := kitex.CreateContext("default")
	var gotDoc dom.Document

	child := kitex.FC("NilChildComp", func(_ kitex.NoProps) kitex.Node {
		getDoc := term.UseDocument()
		gotDoc = getDoc()
		return nil
	})

	parent := kitex.FC("ParentComp", func(_ kitex.NoProps) kitex.Node {
		return ctx.Provider("val", kitex.Fragment(child()))
	})

	term.Render(parent(), container)
	scheduler.Flush()

	if gotDoc != doc {
		t.Fatalf("expected UseDocument to resolve %v while returning nil inside Provider/Fragment, got %v", doc, gotDoc)
	}
}
