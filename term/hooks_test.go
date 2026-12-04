package term_test

import (
	"reflect"
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/kitex/kitextest"
	"github.com/masterkeysrd/kite/term"
)

func TestUseKeyOutsideRender(t *testing.T) {
	defer func() {
		if got := recover(); got != "UseKey must be called inside a functional component render phase" {
			t.Errorf("unexpected panic: %v", got)
		}
	}()
	term.UseKey("", nil)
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
