package core

import (
	"strings"
	"sync"
	"time"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/term"
	"github.com/masterkeysrd/kite/term/element"
	"github.com/masterkeysrd/kite/term/style"
	"github.com/masterkeysrd/kite/website/wasm/term/demo"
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

var eventStyles = struct {
	Column  style.Style
	Row     style.Style
	Panel   style.Style
	Trace   style.Style
	Primary style.Style
	Button  style.Style
	Input   style.Style
}{
	Column: demo.Default.Column(),
	Row:    demo.Default.ButtonRow,
	Panel: style.S().
		Display(style.DisplayFlex).
		FlexDirection(style.FlexColumn).
		AlignItems(style.AlignStart),
	Trace:   style.S().Foreground(demo.Default.Colors.Accent),
	Primary: demo.Default.PrimaryButton,
	Button:  demo.Default.Button,
	Input:   demo.Default.Input,
}

func ClickPropagation() dom.Element {
	var (
		mu     sync.Mutex
		timers []*time.Timer
		sched  term.Scheduler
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
	var (
		panel *element.BoxElement
		btn   *element.ButtonElement
		trace *element.BoxElement
	)

	root := element.Box(eventStyles.Column,
		element.Box(eventStyles.Panel,
			element.Button(eventStyles.Primary, "Trace click").
				Ref(&btn),
		).Ref(&panel),
		element.Box(
			eventStyles.Trace,
			"Click Trace click to watch each phase.",
		).Ref(&trace),
	)

	var phases []string

	panel.AddEventListener(event.EventClick, func(event.Event) {
		stopTimers()
		phases = []string{"1. Capture"}
		trace.SetText("1. Capture")
	}, event.Capture())

	btn.OnClick(func(*event.MouseEvent) {
		phases = append(phases, "2. Target")
		snapshot := strings.Join(phases, " → ")
		after(450*time.Millisecond, func() {
			trace.SetText(snapshot)
		})
	})

	panel.OnClick(func(*event.MouseEvent) {
		phases = append(phases, "3. Bubble")
		snapshot := strings.Join(phases, " → ")
		after(900*time.Millisecond, func() {
			trace.SetText(snapshot)
		})
	})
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
			if term := term.TerminalFrom(doc); term != nil {
				sched = term.Scheduler()
				mu.Unlock()
				closeOnce.Do(func() {
					term.AddEventListener(event.EventStop, func(event.Event) { shutdown() })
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
	var (
		search   *element.InputElement
		clearBtn *element.ButtonElement
		status   *element.BoxElement
	)

	root := element.Box(eventStyles.Column,
		element.Input("").
			WithPlaceholder("Search").
			Style(eventStyles.Input).
			Ref(&search),
		element.Button(eventStyles.Button, "Clear").
			Ref(&clearBtn),
		element.Box("Press Enter or Esc").
			Ref(&status),
	)

	search.OnKey("esc", func(e *event.KeyEvent) {
		status.SetText("Matched Esc")
		e.StopPropagation()
	})

	search.OnKey("enter", func(e *event.KeyEvent) {
		status.SetText("Matched Enter")
		e.PreventDefault()
	})

	clearBtn.OnPress(func() {
		search.SetValue("")
		status.SetText("Cleared")
	})
	//snippet:end

	return root
}

func FocusScopeDrawer() dom.Element {
	//snippet:start doc-events-focus
	var (
		openBtn    *element.ButtonElement
		status     *element.BoxElement
		confirmBtn *element.ButtonElement
		cancelBtn  *element.ButtonElement
	)

	root := element.Box(eventStyles.Column,
		element.Button(eventStyles.Primary, "Open drawer").
			Ref(&openBtn),
		element.Box("Drawer closed").
			Ref(&status),
	)

	drawer := element.Box(eventStyles.Row,
		element.Button(eventStyles.Button, "Confirm").
			Ref(&confirmBtn),
		element.Button(eventStyles.Button, "Cancel").
			Ref(&cancelBtn),
	)

	openBtn.OnPress(func() {
		if drawer.IsConnected() {
			return
		}
		root.AddChild(drawer)
		root.OwnerDocument().PushScope(&dom.FocusScope{
			Root:      drawer,
			Autofocus: confirmBtn,
		})
		status.SetText("Drawer open")
	})

	confirmBtn.OnPress(func() {
		status.SetText("Confirmed")
	})

	cancelBtn.OnPress(func() {
		root.OwnerDocument().PopScope()
		root.RemoveChild(drawer)
		status.SetText("Drawer closed")
	})
	//snippet:end

	return root
}
