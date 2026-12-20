package ui_test

import (
	"reflect"
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
	"github.com/masterkeysrd/kite/internal/domtest"
	"github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/kitex/kitextest"
	"github.com/masterkeysrd/kite/term"
	"github.com/masterkeysrd/kite/term/ui"
)

func TestUseKeyOutsideRender(t *testing.T) {
	defer func() {
		if got := recover(); got != "UseKey must be called inside a functional component render phase" {
			t.Errorf("unexpected panic: %v", got)
		}
	}()
	ui.UseKey("", nil)
}

type mockViewportLayout struct {
	dom.Layout // stub
	size       geom.Size
}

func (v *mockViewportLayout) ViewportSize() geom.Size { return v.size }

func TestUseViewportSize(t *testing.T) {
	scheduler := new(kitextest.Scheduler)
	doc := term.NewDocument()
	window := &mockTerminal{doc: doc, scheduler: scheduler}
	window.bind()
	layout := &mockViewportLayout{size: geom.Size{Width: 80, Height: 24}}
	window.geometry = layout

	container := doc.Body()

	var size geom.Size
	comp := kitex.FC("ViewportComp", func(_ kitex.NoProps) kitex.Node {
		size = ui.UseViewportSize()
		return ui.Box(ui.BoxProps{})
	})

	// 1. Initial render
	root := ui.CreateRoot(container)
	defer root.Unmount()

	root.Render(comp())
	scheduler.Flush() // Run UseEffect which calls setSize
	scheduler.Flush() // Run re-render with the new size

	if size.Width != 80 || size.Height != 24 {
		t.Errorf("expected viewport size 80x24 on initial render, got %vx%v", size.Width, size.Height)
	}

	// 2. Change viewport size and dispatch EventResize
	layout.size = geom.Size{Width: 100, Height: 40}
	internaldom.Dispatch(
		nil,
		event.NewResizeEvent(100, 40),
		[]event.EventTarget{window},
	)
	scheduler.Flush() // Run resize listener which calls setSize
	scheduler.Flush() // Run re-render with the new size

	if size.Width != 100 || size.Height != 40 {
		t.Errorf("expected viewport size to update to 100x40, got %vx%v", size.Width, size.Height)
	}

	// 3. Unmount component
	root.Unmount()
	scheduler.Flush()
}

type mockServices struct{ term.Terminal }

type mockTerminal struct {
	mockServices
	internaldom.Target
	geometry  dom.Layout
	doc       dom.Document
	scheduler term.Scheduler
	title     string
	resume    *term.ProgramResume
	board     term.Clipboard
}

func (m *mockTerminal) bind() {
	host := domtest.NewStandaloneHost(m.doc, nil, nil)
	host.Public = m
	internaldom.BindHost(m.doc, host)
}

func (m *mockTerminal) Layout() dom.Layout { return m.geometry }

func (m *mockTerminal) SetTitle(title string) { m.title = title }

func (m *mockTerminal) SetProgramResume(resume *term.ProgramResume) { m.resume = resume }

func (m *mockTerminal) Scheduler() term.Scheduler { return m.scheduler }

func (m *mockTerminal) IsClosed() bool { return false }

func (m *mockTerminal) Clipboard() term.Clipboard { return m.board }

var _ term.Terminal = (*mockTerminal)(nil)

var _ term.Terminal = (*mockTitleBellTerminal)(nil)

// Cursor returns nil because this host does not render a hardware cursor.

func (m *mockTerminal) Cursor() term.Cursor {
	return nil
}

func (m *mockTerminal) Document() dom.Document { return m.doc }

func TestUseTerminal(t *testing.T) {
	scheduler := new(kitextest.Scheduler)
	doc := term.NewDocument()
	mockTerm := &mockTerminal{doc: doc, scheduler: scheduler}
	mockTerm.bind()
	if doc.Host() != mockTerm || mockTerm.Document() != doc {
		t.Fatal("terminal and document do not refer to each other")
	}

	container := doc.Body()

	var host term.Terminal
	comp := kitex.FC("TerminalComp", func(_ kitex.NoProps) kitex.Node {
		getTerm := ui.UseTerminal()
		host = getTerm()
		return ui.Box(ui.BoxProps{})
	})

	root := ui.CreateRoot(container)
	defer root.Unmount()

	root.Render(comp())
	scheduler.Flush()

	if host == nil {
		t.Fatalf("expected UseTerminal to return a terminal object")
	}

	host.SetTitle("Test Title")
	if mockTerm.title != "Test Title" {
		t.Errorf("expected title to be 'Test Title', got %q", mockTerm.title)
	}

	// Unmount
	root.Unmount()
	scheduler.Flush()
}

// stubClipboard is a distinct non-nil term.Clipboard for identity checks.
type stubClipboard struct{ term.Clipboard }

func TestUseClipboard(t *testing.T) {
	tests := []struct {
		name  string
		board term.Clipboard
	}{
		{name: "host clipboard", board: &stubClipboard{}},
		{name: "host without clipboard"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			scheduler := new(kitextest.Scheduler)
			doc := term.NewDocument()
			host := &mockTerminal{doc: doc, scheduler: scheduler, board: tc.board}
			host.bind()

			var got []term.Clipboard
			probe := kitex.FC("ClipboardProbe", func(_ kitex.NoProps) kitex.Node {
				got = append(got, ui.UseClipboard())

				return ui.Box(ui.BoxProps{})
			})

			root := ui.CreateRoot(doc.Body())
			defer root.Unmount()

			root.Render(probe())
			scheduler.Flush()
			root.Render(probe())
			scheduler.Flush()

			if len(got) < 2 {
				t.Fatalf("renders = %d, want at least 2", len(got))
			}

			for i, board := range got {
				if board != tc.board {
					t.Errorf("render %d: UseClipboard() = %v, want %v", i, board, tc.board)
				}
			}
		})
	}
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

func (m *mockTitleBellTerminal) SetTitle(title string) { m.title = title }

func (m *mockTitleBellTerminal) Bell() { m.bell++ }

func (m *mockTitleBellTerminal) SetProgressBar(state term.ProgressBarState, percentage int) {
	m.progressState = state
	m.progressPercent = percentage
}

func (m *mockTitleBellTerminal) SetProgramResume(resume *term.ProgramResume) { m.resume = resume }

func (m *mockTitleBellTerminal) Scheduler() term.Scheduler { return m.scheduler }

func (m *mockTitleBellTerminal) IsClosed() bool { return false }

func TestUseTitleAndUseBell(t *testing.T) {
	scheduler := new(kitextest.Scheduler)
	doc := term.NewDocument()
	mockTerm := &mockTitleBellTerminal{scheduler: scheduler}
	host := domtest.NewStandaloneHost(doc, nil, nil)
	host.Public = mockTerm
	internaldom.BindHost(doc, host)

	container := doc.Body()

	var ringBell func()
	var ringBell2 func()
	var setTitle func(string)
	var setProgress func(term.ProgressBarState, int)
	var setProgress2 func(term.ProgressBarState, int)

	comp := kitex.FC("TitleBellComp", func(_ kitex.NoProps) kitex.Node {
		_, setTitleSetter := ui.UseTitle("Initial Title")
		setTitle = setTitleSetter

		ringBell = ui.UseBell()
		ringBell2 = ui.UseBell()

		setProgress = ui.UseProgressBar()
		setProgress2 = ui.UseProgressBar()

		return ui.Box(ui.BoxProps{})
	})

	// 1. Initial render
	root := ui.CreateRoot(container)
	defer root.Unmount()

	root.Render(comp())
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
	root.Unmount()
	scheduler.Flush()
}

func TestUseWindowFocus(t *testing.T) {
	scheduler := new(kitextest.Scheduler)
	doc := term.NewDocument()
	window := &mockTerminal{doc: doc, scheduler: scheduler}
	window.bind()
	container := doc.Body()

	var isFocused bool
	comp := kitex.FC("WindowFocusComp", func(_ kitex.NoProps) kitex.Node {
		isFocused = ui.UseWindowFocus()
		return ui.Box(ui.BoxProps{})
	})

	// 1. Initial render
	root := ui.CreateRoot(container)
	defer root.Unmount()

	root.Render(comp())
	scheduler.Flush()

	// Initially, it should be true
	if !isFocused {
		t.Errorf("expected window focus to be initially true")
	}

	// 2. Dispatch blur event
	internaldom.Dispatch(
		nil,
		event.NewWindowFocusEvent(event.EventDeactivate),
		[]event.EventTarget{window},
	)
	scheduler.Flush() // runs setFocused(false)
	scheduler.Flush() // runs the re-render

	if isFocused {
		t.Errorf("expected window focus to update to false on EventDeactivate")
	}

	// 3. Dispatch focus event
	internaldom.Dispatch(
		nil,
		event.NewWindowFocusEvent(event.EventActivate),
		[]event.EventTarget{window},
	)
	scheduler.Flush() // runs setFocused(true)
	scheduler.Flush() // runs the re-render

	if !isFocused {
		t.Errorf("expected window focus to update to true on EventActivate")
	}

	// Unmount
	root.Unmount()
	scheduler.Flush()
}

func TestUseProgramResume(t *testing.T) {
	scheduler := new(kitextest.Scheduler)
	doc := term.NewDocument()
	mockTerm := &mockTerminal{doc: doc, scheduler: scheduler}
	mockTerm.bind()

	container := doc.Body()
	root := ui.CreateRoot(container)
	defer root.Unmount()

	var setResume1 func(*term.ProgramResume)
	var setResume2 func(*term.ProgramResume)

	comp := kitex.FC("ResumeComp", func(_ kitex.NoProps) kitex.Node {
		setResume1 = ui.UseProgramResume()
		setResume2 = ui.UseProgramResume()
		return ui.Box(ui.BoxProps{})
	})

	root.Render(comp())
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
