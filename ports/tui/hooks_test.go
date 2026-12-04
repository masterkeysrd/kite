package tui_test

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
	"github.com/masterkeysrd/kite/ports/tui"
	"github.com/masterkeysrd/kite/ports/tui/element"
	"github.com/masterkeysrd/kite/ports/tui/style"
	"github.com/masterkeysrd/kite/ports/tui/terminal"
	"github.com/masterkeysrd/kite/ports/tui/tuitest"
)

func TestUseKeyOutsideRender(t *testing.T) {
	defer func() {
		if got := recover(); got != "UseKey must be called inside a functional component render phase" {
			t.Errorf("unexpected panic: %v", got)
		}
	}()
	tui.UseKey("", nil)
}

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
		tui.UseKey(p.Combo, handler, p.Version)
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
		tui.Render(app.Props(p), container)
		scheduler.Flush()
		press('q', true)
		press('q', false)
		press('x', false)
	}
	tui.Render(app.Props(props{"q", 3, false}), container)
	scheduler.Flush()
	tui.Render(nil, container)
	scheduler.Flush()
	press('q', false)
	if !reflect.DeepEqual(hits, []int{1, 2, 2}) {
		t.Fatalf("shortcut hits: %v", hits)
	}
}

func TestUseKeyFocusedInput(t *testing.T) {
	prev := kitex.CurrentScheduler()
	defer func() { kitex.SetScheduler(prev); promise.SetScheduler(prev) }()
	env := tuitest.New(t, 30, 5)
	defer env.Close()
	container := element.Box()
	env.Mount(container)
	var quit, save int
	app := kitex.FC("Editor", func(kitex.NoProps) kitex.Node {
		tui.UseKey("q", func() { quit++ })
		tui.UseKey("ctrl+s", func() { save++ })
		return tui.Input(tui.InputProps{ID: "editor"})
	})
	tui.Render(app(), container)
	defer tui.Render(nil, container)
	env.Flush()
	env.Click(0, 0)
	env.Flush()
	input := env.GetNodeByID("editor")
	tuitest.Expect(t, input).ToHaveFocus(env)
	env.Play("q", "<ctrl+s>")
	env.Flush()
	tuitest.Expect(t, input).ToHaveValue("q")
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

		isFocused := tui.UseFocus(ref)
		state.isFocused = isFocused

		return tui.Box(tui.BoxProps{
			Ref: ref,
		}, kitex.Text("Focus me!"))
	})

	container := doc.CreateElement("container", nil)
	tui.Render(FocusApp(), container)
	scheduler.Flush()

	tui.Render(FocusApp(), container)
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
	tui.Render(FocusApp(), container)

	if state.isFocused != true {
		t.Errorf("Expected isFocused to be true after focus event")
	}

	// TestUseFocus_FalseOnBlur
	blurEv := event.NewFocusEvent(event.EventBlur, nil)
	boxEl.DispatchToTarget(blurEv)

	tui.Render(FocusApp(), container)

	if state.isFocused != false {
		t.Errorf("Expected isFocused to be false after blur event")
	}

	// TestUseFocus_NilRef
	// Let's create another component with a nil ref
	NilRefApp := kitex.FC("NilRefApp", func(_ kitex.NoProps) kitex.Node {
		ref := kitex.CreateRef[dom.Element]() // Empty ref
		tui.UseFocus(ref)                     // Should not panic
		return tui.Box(tui.BoxProps{}, kitex.Text("Nil ref"))
	})

	defer func() {
		if r := recover(); r != nil {
			t.Errorf("UseFocus panicked on nil ref: %v", r)
		}
	}()
	tui.Render(NilRefApp(), container)
}

func TestUseKeyboard(t *testing.T) {
	scheduler := kitextest.InstallScheduler(t)
	doc := dom.NewDocument()

	type State struct {
		lastPressed string
	}

	state := &State{}

	KeyboardApp := kitex.FC("KeyboardApp", func(_ kitex.NoProps) kitex.Node {
		tui.UseKeyboard(func(e event.KeyEvent) {
			state.lastPressed = e.Text
		})

		return tui.Box(tui.BoxProps{}, kitex.Text("Keyboard hook app"))
	})

	// TestUseKeyboard_HandlerCalled
	// We need to simulate the macro/micro loop to flush the UseEffect
	container := doc.CreateElement("container", nil)
	tui.Render(KeyboardApp(), container)
	scheduler.Flush()

	// Dispatch key press to document
	keyEv := event.NewKeyEvent(event.EventKeyDown, key.Key{Text: "A", Code: 'A'})
	doc.DispatchToTarget(keyEv)

	if state.lastPressed != "A" {
		t.Errorf("Expected lastPressed to be 'A', got %q", state.lastPressed)
	}

	// TestUseKeyboard_Cleanup
	// Unmount the component to trigger cleanup
	tui.Render(nil, container)
	scheduler.Flush()

	// Dispatch another key press
	keyEv2 := event.NewKeyEvent(event.EventKeyDown, key.Key{Text: "B", Code: 'B'})
	doc.DispatchToTarget(keyEv2)

	// Since the component is unmounted and listener removed, state should not update
	if state.lastPressed == "B" {
		t.Errorf("Expected handler to be removed on unmount, but it was still called")
	}
}

type mockViewportView struct {
	dom.View // stub
	size     geom.Size
}

func (v *mockViewportView) ViewportSize() geom.Size { return v.size }

func TestUseViewportSize(t *testing.T) {
	scheduler := kitextest.InstallScheduler(t)
	doc := dom.NewDocument()
	view := &mockViewportView{size: geom.Size{Width: 80, Height: 24}}
	if setter, ok := doc.(interface{ SetDefaultView(dom.View) }); ok {
		setter.SetDefaultView(view)
	}

	container := tui.Instantiate(tui.Div(tui.BoxProps{}), doc)[0].(dom.Element)

	var size geom.Size
	comp := kitex.FC("ViewportComp", func(_ kitex.NoProps) kitex.Node {
		size = tui.UseViewportSize()
		return tui.Box(tui.BoxProps{})
	})

	// 1. Initial render
	tui.Render(comp(), container)
	scheduler.Flush() // Run UseEffect which calls setSize
	scheduler.Flush() // Run re-render with the new size

	if size.Width != 80 || size.Height != 24 {
		t.Errorf("expected viewport size 80x24 on initial render, got %vx%v", size.Width, size.Height)
	}

	// 2. Change viewport size and dispatch EventResize
	view.size = geom.Size{Width: 100, Height: 40}
	doc.DispatchTo(event.NewResizeEvent(100, 40))
	scheduler.Flush() // Run resize listener which calls setSize
	scheduler.Flush() // Run re-render with the new size

	if size.Width != 100 || size.Height != 40 {
		t.Errorf("expected viewport size to update to 100x40, got %vx%v", size.Width, size.Height)
	}

	// 3. Unmount component
	tui.Render(nil, container)
	scheduler.Flush()
}

func TestUseColorScheme(t *testing.T) {
	prev := kitex.CurrentScheduler()
	defer func() { kitex.SetScheduler(prev); promise.SetScheduler(prev) }()
	env := tuitest.New(t, 20, 5)
	defer env.Close()
	container := element.Box()
	env.Mount(container)
	env.SetColorScheme(style.ColorSchemeDark)

	var seen []style.ColorScheme
	comp := kitex.FC("scheme", func(kitex.NoProps) kitex.Node {
		seen = append(seen, tui.UseColorScheme())
		return nil
	})
	tui.Render(comp(), container)
	env.Flush()
	env.SetColorScheme(style.ColorSchemeLight)
	env.Flush()
	if len(seen) != 2 || seen[0] != style.ColorSchemeDark || seen[1] != style.ColorSchemeLight {
		t.Fatalf("rendered schemes: %v", seen)
	}

	tui.Render(nil, container)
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

	env := tuitest.New(t, 80, 24)
	container := element.NewBox(env.Document())
	env.Mount(container)
	defer tui.Render(nil, container)

	var (
		size     geom.Size
		setReady kitex.StateSetter[bool]
		renders  int
	)

	comp := kitex.FC("NilMountViewportComp", func(_ kitex.NoProps) kitex.Node {
		renders++
		size = tui.UseViewportSize()
		ready, sr := kitex.UseState(false)
		setReady = sr
		if !ready() {
			return nil
		}
		return tui.Box(tui.BoxProps{ID: "viewport-ready"}, kitex.Textf("%vx%v", size.Width, size.Height))
	})

	// 1. Initial mount returns nil: UseViewportSize must still resolve 80x24 immediately.
	tui.Render(comp(), container)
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

type mockTerminal struct {
	scheduler terminal.Scheduler
	terminal.Terminal
	title  string
	resume *terminal.ProgramResume
}

func (m *mockTerminal) SetTitle(title string) { m.title = title }

func (m *mockTerminal) SetProgramResume(resume *terminal.ProgramResume) { m.resume = resume }

func (m *mockTerminal) Scheduler() terminal.Scheduler { return m.scheduler }

func (m *mockTerminal) OnClose(fn func()) {}

func (m *mockTerminal) IsClosed() bool { return false }

var _ terminal.Terminal = (*mockTerminal)(nil)

var _ terminal.Terminal = (*mockTitleBellTerminal)(nil)

// Cursor returns nil because this host does not render a hardware cursor.

func (m *mockTerminal) Cursor() terminal.Cursor {
	return nil
}

// Window returns nil because this test host does not render frames.

func (m *mockTerminal) Window() terminal.Window {
	return nil
}

func TestUseTerminal(t *testing.T) {
	scheduler := kitextest.InstallScheduler(t)
	doc := dom.NewDocument()
	mockTerm := &mockTerminal{scheduler: scheduler}
	terminal.SetOnDocument(doc, mockTerm)
	if doc.Host() != mockTerm {
		t.Fatal("SetOnDocument did not store the terminal directly")
	}

	container := tui.Instantiate(tui.Div(tui.BoxProps{}), doc)[0].(dom.Element)

	var term terminal.Terminal
	comp := kitex.FC("TerminalComp", func(_ kitex.NoProps) kitex.Node {
		getTerm := tui.UseTerminal()
		term = getTerm()
		return tui.Box(tui.BoxProps{})
	})

	tui.Render(comp(), container)
	scheduler.Flush()

	if term == nil {
		t.Fatalf("expected UseTerminal to return a terminal object")
	}

	term.SetTitle("Test Title")
	if mockTerm.title != "Test Title" {
		t.Errorf("expected title to be 'Test Title', got %q", mockTerm.title)
	}

	// Unmount
	tui.Render(nil, container)
	scheduler.Flush()
}

type mockTitleBellTerminal struct {
	scheduler terminal.Scheduler
	terminal.Terminal
	title           string
	bell            int
	progressState   terminal.ProgressBarState
	progressPercent int
	resume          *terminal.ProgramResume
}

// Cursor returns nil because this host does not render a hardware cursor.

func (m *mockTitleBellTerminal) Cursor() terminal.Cursor {
	return nil
}

// Window returns nil because this test host does not render frames.

func (m *mockTitleBellTerminal) Window() terminal.Window {
	return nil
}

func (m *mockTitleBellTerminal) SetTitle(title string) { m.title = title }

func (m *mockTitleBellTerminal) Bell() { m.bell++ }

func (m *mockTitleBellTerminal) SetProgressBar(state terminal.ProgressBarState, percentage int) {
	m.progressState = state
	m.progressPercent = percentage
}

func (m *mockTitleBellTerminal) SetProgramResume(resume *terminal.ProgramResume) { m.resume = resume }

func (m *mockTitleBellTerminal) Scheduler() terminal.Scheduler { return m.scheduler }

func (m *mockTitleBellTerminal) OnClose(fn func()) {}

func (m *mockTitleBellTerminal) IsClosed() bool { return false }

func TestUseTitleAndUseBell(t *testing.T) {
	scheduler := kitextest.InstallScheduler(t)
	doc := dom.NewDocument()
	mockTerm := &mockTitleBellTerminal{scheduler: scheduler}
	terminal.SetOnDocument(doc, mockTerm)

	container := tui.Instantiate(tui.Div(tui.BoxProps{}), doc)[0].(dom.Element)

	var ringBell func()
	var ringBell2 func()
	var setTitle func(string)
	var setProgress func(terminal.ProgressBarState, int)
	var setProgress2 func(terminal.ProgressBarState, int)

	comp := kitex.FC("TitleBellComp", func(_ kitex.NoProps) kitex.Node {
		_, setTitleSetter := tui.UseTitle("Initial Title")
		setTitle = setTitleSetter

		ringBell = tui.UseBell()
		ringBell2 = tui.UseBell()

		setProgress = tui.UseProgressBar()
		setProgress2 = tui.UseProgressBar()

		return tui.Box(tui.BoxProps{})
	})

	// 1. Initial render
	tui.Render(comp(), container)
	scheduler.Flush() // runs UseEffect which sets the initial title

	if mockTerm.title != "Initial Title" {
		t.Errorf("expected title to be 'Initial Title', got %q", mockTerm.title)
	}

	// Verify that UseBell returns a memoized function
	if reflect.ValueOf(ringBell).Pointer() != reflect.ValueOf(ringBell2).Pointer() {
		t.Errorf("expected UseBell to return memoized function")
	}

	// Verify that UseProgressBar returns a memoized function
	if reflect.ValueOf(setProgress).Pointer() != reflect.ValueOf(setProgress2).Pointer() {
		t.Errorf("expected UseProgressBar to return memoized function")
	}

	// 2. Update title state
	setTitle("Updated Title")
	scheduler.Flush() // runs the re-render and UseEffect with the new title

	if mockTerm.title != "Updated Title" {
		t.Errorf("expected title to be updated to 'Updated Title', got %q", mockTerm.title)
	}

	// 3. Ring bell
	if mockTerm.bell != 0 {
		t.Errorf("expected bell to not have rung yet, got %d", mockTerm.bell)
	}
	ringBell()
	if mockTerm.bell != 1 {
		t.Errorf("expected bell to have rung once, got %d", mockTerm.bell)
	}

	// 4. Update progress bar
	if mockTerm.progressState != terminal.ProgressBarHide {
		t.Errorf("expected initial progress bar state to be Hide, got %v", mockTerm.progressState)
	}
	setProgress(terminal.ProgressBarNormal, 80)
	if mockTerm.progressState != terminal.ProgressBarNormal || mockTerm.progressPercent != 80 {
		t.Errorf("expected progress bar Normal at 80%%, got %v at %d%%", mockTerm.progressState, mockTerm.progressPercent)
	}

	// Unmount
	tui.Render(nil, container)
	scheduler.Flush()
}

func TestUseWindowFocus(t *testing.T) {
	scheduler := kitextest.InstallScheduler(t)
	doc := dom.NewDocument()
	container := tui.Instantiate(tui.Div(tui.BoxProps{}), doc)[0].(dom.Element)

	var isFocused bool
	comp := kitex.FC("WindowFocusComp", func(_ kitex.NoProps) kitex.Node {
		isFocused = tui.UseWindowFocus()
		return tui.Box(tui.BoxProps{})
	})

	// 1. Initial render
	tui.Render(comp(), container)
	scheduler.Flush()

	// Initially, it should be true
	if !isFocused {
		t.Errorf("expected window focus to be initially true")
	}

	// 2. Dispatch blur event
	doc.DispatchTo(event.NewWindowFocusEvent(event.EventWindowBlur))
	scheduler.Flush() // runs setFocused(false)
	scheduler.Flush() // runs the re-render

	if isFocused {
		t.Errorf("expected window focus to update to false on EventWindowBlur")
	}

	// 3. Dispatch focus event
	doc.DispatchTo(event.NewWindowFocusEvent(event.EventWindowFocus))
	scheduler.Flush() // runs setFocused(true)
	scheduler.Flush() // runs the re-render

	if !isFocused {
		t.Errorf("expected window focus to update to true on EventWindowFocus")
	}

	// Unmount
	tui.Render(nil, container)
	scheduler.Flush()
}

func TestUseWindowFocus_NilInitialRender(t *testing.T) {
	prevSched := kitex.CurrentScheduler()
	defer func() {
		kitex.SetScheduler(prevSched)
		promise.SetScheduler(prevSched)
	}()

	env := tuitest.New(t, 80, 24)
	container := element.NewBox(env.Document())
	env.Mount(container)
	defer tui.Render(nil, container)

	var (
		focused  bool
		setReady kitex.StateSetter[bool]
	)

	comp := kitex.FC("NilMountWindowFocusComp", func(_ kitex.NoProps) kitex.Node {
		focused = tui.UseWindowFocus()
		ready, sr := kitex.UseState(false)
		setReady = sr
		if !ready() {
			return nil
		}
		return tui.Box(tui.BoxProps{ID: "focus-ready"}, kitex.Textf("focused=%v", focused))
	})

	// 1. Initial mount returns nil.
	tui.Render(comp(), container)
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
	container := tui.Instantiate(tui.Div(tui.BoxProps{}), doc)[0].(dom.Element)
	defer func() {
		tui.Render(nil, container)
		scheduler.Flush()
	}()

	ctx := kitex.CreateContext("default")
	var gotDoc dom.Document

	child := kitex.FC("NilChildComp", func(_ kitex.NoProps) kitex.Node {
		getDoc := tui.UseDocument()
		gotDoc = getDoc()
		return nil
	})

	parent := kitex.FC("ParentComp", func(_ kitex.NoProps) kitex.Node {
		return ctx.Provider("val", kitex.Fragment(child()))
	})

	tui.Render(parent(), container)
	scheduler.Flush()

	if gotDoc != doc {
		t.Fatalf("expected UseDocument to resolve %v while returning nil inside Provider/Fragment, got %v", doc, gotDoc)
	}
}

func TestUseProgramResume(t *testing.T) {
	scheduler := kitextest.InstallScheduler(t)
	doc := dom.NewDocument()
	mockTerm := &mockTerminal{scheduler: scheduler}
	terminal.SetOnDocument(doc, mockTerm)

	container := tui.Instantiate(tui.Div(tui.BoxProps{}), doc)[0].(dom.Element)
	defer tui.Render(nil, container)

	var setResume1 func(*terminal.ProgramResume)
	var setResume2 func(*terminal.ProgramResume)

	comp := kitex.FC("ResumeComp", func(_ kitex.NoProps) kitex.Node {
		setResume1 = tui.UseProgramResume()
		setResume2 = tui.UseProgramResume()
		return tui.Box(tui.BoxProps{})
	})

	tui.Render(comp(), container)
	scheduler.Flush()

	if reflect.ValueOf(setResume1).Pointer() != reflect.ValueOf(setResume2).Pointer() {
		t.Fatal("expected UseProgramResume to return a memoized callback")
	}

	want := &terminal.ProgramResume{Args: []string{"kite-app", "--resume"}, Dir: "/tmp"}
	setResume1(want)
	if mockTerm.resume == nil || len(mockTerm.resume.Args) != 2 || mockTerm.resume.Dir != "/tmp" {
		t.Fatalf("expected mockTerm.resume to be set, got %+v", mockTerm.resume)
	}

	setResume1(nil)
	if mockTerm.resume != nil {
		t.Fatalf("expected mockTerm.resume to be cleared, got %+v", mockTerm.resume)
	}
}
