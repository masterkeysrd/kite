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

func TestUseKeyOutsideRender(t *testing.T) {
	defer func() {
		if got := recover(); got != "UseKey must be called inside a functional component render phase" {
			t.Errorf("unexpected panic: %v", got)
		}
	}()
	term.UseKey("", nil)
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

	container := term.Instantiate(term.Div(term.BoxProps{}), doc)[0].(dom.Element)

	var size geom.Size
	comp := kitex.FC("ViewportComp", func(_ kitex.NoProps) kitex.Node {
		size = term.UseViewportSize()
		return term.Box(term.BoxProps{})
	})

	// 1. Initial render
	term.Render(comp(), container)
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
	term.Render(nil, container)
	scheduler.Flush()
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

type mockTerminal struct {
	scheduler term.Scheduler
	term.Terminal
	title  string
	resume *term.ProgramResume
}

func (m *mockTerminal) SetTitle(title string) { m.title = title }

func (m *mockTerminal) SetProgramResume(resume *term.ProgramResume) { m.resume = resume }

func (m *mockTerminal) Scheduler() term.Scheduler { return m.scheduler }

func (m *mockTerminal) OnClose(fn func()) {}

func (m *mockTerminal) IsClosed() bool { return false }

var _ term.Terminal = (*mockTerminal)(nil)

var _ term.Terminal = (*mockTitleBellTerminal)(nil)

// Cursor returns nil because this host does not render a hardware cursor.

func (m *mockTerminal) Cursor() term.Cursor {
	return nil
}

// Window returns nil because this test host does not render frames.

func (m *mockTerminal) Window() term.Window {
	return nil
}

func TestUseTerminal(t *testing.T) {
	scheduler := kitextest.InstallScheduler(t)
	doc := dom.NewDocument()
	mockTerm := &mockTerminal{scheduler: scheduler}
	doc.SetHost(mockTerm)
	if doc.Host() != mockTerm {
		t.Fatal("SetOnDocument did not store the terminal directly")
	}

	container := term.Instantiate(term.Div(term.BoxProps{}), doc)[0].(dom.Element)

	var host term.Terminal
	comp := kitex.FC("TerminalComp", func(_ kitex.NoProps) kitex.Node {
		getTerm := term.UseTerminal()
		host = getTerm()
		return term.Box(term.BoxProps{})
	})

	term.Render(comp(), container)
	scheduler.Flush()

	if host == nil {
		t.Fatalf("expected UseTerminal to return a terminal object")
	}

	host.SetTitle("Test Title")
	if mockTerm.title != "Test Title" {
		t.Errorf("expected title to be 'Test Title', got %q", mockTerm.title)
	}

	// Unmount
	term.Render(nil, container)
	scheduler.Flush()
}

type mockTitleBellTerminal struct {
	scheduler term.Scheduler
	term.Terminal
	title           string
	bell            int
	progressState   term.ProgressBarState
	progressPercent int
	resume          *term.ProgramResume
}

// Cursor returns nil because this host does not render a hardware cursor.

func (m *mockTitleBellTerminal) Cursor() term.Cursor {
	return nil
}

// Window returns nil because this test host does not render frames.

func (m *mockTitleBellTerminal) Window() term.Window {
	return nil
}

func (m *mockTitleBellTerminal) SetTitle(title string) { m.title = title }

func (m *mockTitleBellTerminal) Bell() { m.bell++ }

func (m *mockTitleBellTerminal) SetProgressBar(state term.ProgressBarState, percentage int) {
	m.progressState = state
	m.progressPercent = percentage
}

func (m *mockTitleBellTerminal) SetProgramResume(resume *term.ProgramResume) { m.resume = resume }

func (m *mockTitleBellTerminal) Scheduler() term.Scheduler { return m.scheduler }

func (m *mockTitleBellTerminal) OnClose(fn func()) {}

func (m *mockTitleBellTerminal) IsClosed() bool { return false }

func TestUseTitleAndUseBell(t *testing.T) {
	scheduler := kitextest.InstallScheduler(t)
	doc := dom.NewDocument()
	mockTerm := &mockTitleBellTerminal{scheduler: scheduler}
	doc.SetHost(mockTerm)

	container := term.Instantiate(term.Div(term.BoxProps{}), doc)[0].(dom.Element)

	var ringBell func()
	var ringBell2 func()
	var setTitle func(string)
	var setProgress func(term.ProgressBarState, int)
	var setProgress2 func(term.ProgressBarState, int)

	comp := kitex.FC("TitleBellComp", func(_ kitex.NoProps) kitex.Node {
		_, setTitleSetter := term.UseTitle("Initial Title")
		setTitle = setTitleSetter

		ringBell = term.UseBell()
		ringBell2 = term.UseBell()

		setProgress = term.UseProgressBar()
		setProgress2 = term.UseProgressBar()

		return term.Box(term.BoxProps{})
	})

	// 1. Initial render
	term.Render(comp(), container)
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
	if mockTerm.progressState != term.ProgressBarHide {
		t.Errorf("expected initial progress bar state to be Hide, got %v", mockTerm.progressState)
	}
	setProgress(term.ProgressBarNormal, 80)
	if mockTerm.progressState != term.ProgressBarNormal || mockTerm.progressPercent != 80 {
		t.Errorf("expected progress bar Normal at 80%%, got %v at %d%%", mockTerm.progressState, mockTerm.progressPercent)
	}

	// Unmount
	term.Render(nil, container)
	scheduler.Flush()
}

func TestUseWindowFocus(t *testing.T) {
	scheduler := kitextest.InstallScheduler(t)
	doc := dom.NewDocument()
	container := term.Instantiate(term.Div(term.BoxProps{}), doc)[0].(dom.Element)

	var isFocused bool
	comp := kitex.FC("WindowFocusComp", func(_ kitex.NoProps) kitex.Node {
		isFocused = term.UseWindowFocus()
		return term.Box(term.BoxProps{})
	})

	// 1. Initial render
	term.Render(comp(), container)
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
	term.Render(nil, container)
	scheduler.Flush()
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

func TestUseProgramResume(t *testing.T) {
	scheduler := kitextest.InstallScheduler(t)
	doc := dom.NewDocument()
	mockTerm := &mockTerminal{scheduler: scheduler}
	doc.SetHost(mockTerm)

	container := term.Instantiate(term.Div(term.BoxProps{}), doc)[0].(dom.Element)
	defer term.Render(nil, container)

	var setResume1 func(*term.ProgramResume)
	var setResume2 func(*term.ProgramResume)

	comp := kitex.FC("ResumeComp", func(_ kitex.NoProps) kitex.Node {
		setResume1 = term.UseProgramResume()
		setResume2 = term.UseProgramResume()
		return term.Box(term.BoxProps{})
	})

	term.Render(comp(), container)
	scheduler.Flush()

	if reflect.ValueOf(setResume1).Pointer() != reflect.ValueOf(setResume2).Pointer() {
		t.Fatal("expected UseProgramResume to return a memoized callback")
	}

	want := &term.ProgramResume{Args: []string{"kite-app", "--resume"}, Dir: "/tmp"}
	setResume1(want)
	if mockTerm.resume == nil || len(mockTerm.resume.Args) != 2 || mockTerm.resume.Dir != "/tmp" {
		t.Fatalf("expected mockTerm.resume to be set, got %+v", mockTerm.resume)
	}

	setResume1(nil)
	if mockTerm.resume != nil {
		t.Fatalf("expected mockTerm.resume to be cleared, got %+v", mockTerm.resume)
	}
}
