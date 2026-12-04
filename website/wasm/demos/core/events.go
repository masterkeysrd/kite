package core

import (
	"strings"
	"sync"
	"time"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/ports/tui/element"
	"github.com/masterkeysrd/kite/ports/tui/style"
	"github.com/masterkeysrd/kite/ports/tui/terminal"
	"github.com/masterkeysrd/kite/website/wasm/demo"
)

func init() {
	demo.Register(demo.Spec{
		Name:    "doc-events",
		Rows:    5,
		Element: ClickPropagation,
	})
	demo.Register(demo.Spec{
		Name:        "doc-events-key",
		Cols:        28,
		Rows:        7,
		CursorBlink: true,
		Element:     KeyMatchInput,
	})
	demo.Register(demo.Spec{
		Name:    "doc-events-focus",
		Cols:    26,
		Rows:    7,
		Element: FocusScopeDrawer,
	})
}

func ClickPropagation() dom.Element {
	var (
		mu     sync.Mutex
		timers []*time.Timer
		sched  terminal.Scheduler
		closed bool
	)

	stopTimers := func() {
		mu.Lock()
		for _, t := range timers {
			t.Stop()
		}
		timers = nil
		mu.Unlock()
	}

	after := func(d time.Duration, fn func()) {
		mu.Lock()
		defer mu.Unlock()
		if closed {
			return
		}
		t := time.AfterFunc(d, func() {
			mu.Lock()
			s := sched
			isClosed := closed
			mu.Unlock()
			if isClosed {
				return
			}
			if s == nil {
				fn()
				return
			}
			s.QueueMacrotask(func() {
				mu.Lock()
				active := !closed
				mu.Unlock()
				if active {
					fn()
				}
			})
		})
		timers = append(timers, t)
	}

	//snippet:start doc-events
	trace := element.Text("Click Trace click to watch each phase.")
	button := element.Button("Trace click").Style(demo.Default.PrimaryButton)
	panel := element.Box(button).Style(
		style.S().
			Display(style.DisplayFlex).
			FlexDirection(style.FlexColumn).
			AlignItems(style.AlignStart),
	)

	var phases []string
	panel.AddEventListener(event.EventClick, func(event.Event) {
		stopTimers()
		phases = []string{"1. Capture"}
		trace.SetData("1. Capture")
	}, event.Capture())

	button.OnClick(func(*event.MouseEvent) {
		phases = append(phases, "2. Target")
		snapshot := strings.Join(phases, " → ")
		after(450*time.Millisecond, func() {
			trace.SetData(snapshot)
		})
	})

	panel.OnClick(func(*event.MouseEvent) {
		phases = append(phases, "3. Bubble")
		snapshot := strings.Join(phases, " → ")
		after(900*time.Millisecond, func() {
			trace.SetData(snapshot)
		})
	})

	root := element.Box(
		panel,
		element.Box(trace).Style(
			style.S().Foreground(demo.Default.Colors.Accent),
		),
	).Style(demo.Default.Column())
	//snippet:end

	shutdown := func() {
		mu.Lock()
		closed = true
		mu.Unlock()
		stopTimers()
	}

	var closeOnce sync.Once
	root.OnConnect(func() {
		mu.Lock()
		closed = false
		if doc := root.OwnerDocument(); doc != nil {
			if term := terminal.FromDocument(doc); term != nil {
				sched = term.Scheduler()
				mu.Unlock()
				closeOnce.Do(func() {
					term.OnClose(shutdown)
				})
				return
			}
		}
		mu.Unlock()
	})
	root.OnDisconnect(shutdown)

	return root
}

func KeyMatchInput() dom.Element {
	//snippet:start doc-events-key
	status := element.Text("Press Enter or Esc")
	search := element.Input("").
		WithPlaceholder("Search").
		Style(demo.Default.Input)

	search.OnKey("esc", func(e *event.KeyEvent) {
		status.SetData("Matched Esc")
		e.StopPropagation()
	})
	search.OnKey("enter", func(e *event.KeyEvent) {
		status.SetData("Matched Enter")
		e.PreventDefault()
	})

	clear := element.Button("Clear").
		Style(demo.Default.Button).
		OnPress(func() {
			search.SetValue("")
			status.SetData("Cleared")
		})
	//snippet:end

	return element.Box(
		search,
		clear,
		element.Box(status),
	).Style(demo.Default.Column())
}

func FocusScopeDrawer() dom.Element {
	//snippet:start doc-events-focus
	open := element.Button("Open drawer").Style(demo.Default.PrimaryButton)
	status := element.Text("Drawer closed")
	root := element.Box(open, status).Style(demo.Default.Column())

	confirm := element.Button("Confirm").
		Style(demo.Default.Button).
		OnPress(func() { status.SetData("Confirmed") })

	cancel := element.Button("Cancel").Style(demo.Default.Button)
	drawer := element.Box(confirm, cancel).Style(demo.Default.ButtonRow)

	open.OnPress(func() {
		if drawer.IsConnected() {
			return
		}
		root.AddChild(drawer)
		root.OwnerDocument().PushScope(&dom.FocusScope{
			Root:      drawer,
			Autofocus: confirm,
		})
		status.SetData("Drawer open")
	})

	cancel.OnPress(func() {
		root.OwnerDocument().PopScope()
		root.RemoveChild(drawer)
		status.SetData("Drawer closed")
	})
	//snippet:end

	return root
}
