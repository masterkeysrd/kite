package main

import (
	"context"
	"errors"
	"fmt"
	"os"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/key"
	"github.com/masterkeysrd/kite/devtools"
	"github.com/masterkeysrd/kite/examples/term/demoutil"
	"github.com/masterkeysrd/kite/term"
	"github.com/masterkeysrd/kite/term/backend/uv"
	el "github.com/masterkeysrd/kite/term/element"
	st "github.com/masterkeysrd/kite/term/style"
)

// AppStyle holds the styles of the navigation demo.
type AppStyle struct {
	Button          st.Style
	Layout          st.Style
	Sidebar         st.Style
	SidebarTitle    st.Style
	Content         st.Style
	Header          st.Style
	GridTitle       st.Style
	NavHint         st.Style
	GridRow         st.Style
	LogPanel        st.Style
	LogBox          st.Style
	LogTitle        st.Style
	VirtualArrowPad st.Style
	ArrowRow        st.Style
	ArrowNormal     st.Style
	ArrowActive     st.Style
}

var appStyle = AppStyle{
	Button: st.S().
		JustifyContent(st.JustifyCenter).
		AlignItems(st.AlignCenter).
		Height(st.Cells(3)).
		Padding(0, 2).
		Border(st.RoundedBorder().Color(demoutil.Line)).
		Background(demoutil.CardBg).
		Foreground(demoutil.White).
		Hover(st.S().
			Border(st.RoundedBorder().Color(demoutil.Cyan)).
			Background(demoutil.ControlHover).
			Foreground(demoutil.White)).
		Focus(st.S().
			Border(st.DoubleBorder().Color(demoutil.Cyan)).
			Background(demoutil.ControlFocus).
			Foreground(demoutil.White).
			Bold(true)),

	Layout: st.S().
		Display(st.DisplayFlex).
		FlexDirection(st.FlexRow).
		Width(st.Pct(100)).
		Flex(1).
		MinHeight(st.Cells(0)).
		Padding(1, 2),

	Sidebar: st.S().
		Display(st.DisplayFlex).
		FlexDirection(st.FlexColumn).
		Gap(1, 0).
		Width(st.Cells(20)).
		Margin(0, 2, 0, 0).
		Padding(1, 1).
		Border(st.RoundedBorder().Color(demoutil.Line)).
		Background(demoutil.PanelBg),

	SidebarTitle: st.S().
		Padding(0, 1).
		Foreground(demoutil.Amber).
		Bold(true),

	Content: st.S().
		Display(st.DisplayFlex).
		FlexDirection(st.FlexColumn).
		Gap(1, 0).
		Flex(1),

	Header: st.S().
		Display(st.DisplayFlex).
		FlexDirection(st.FlexRow).
		Gap(0, 2),

	GridTitle: st.S().
		Foreground(demoutil.Cyan).
		Bold(true),

	NavHint: st.S().
		Foreground(demoutil.Muted),

	GridRow: st.S().
		Display(st.DisplayFlex).
		FlexDirection(st.FlexRow).
		Gap(0, 2),

	LogPanel: st.S().
		Display(st.DisplayFlex).
		FlexDirection(st.FlexRow).
		Height(st.Cells(6)).
		Padding(1, 2).
		Border(st.RoundedBorder().Color(demoutil.Line)).
		Background(demoutil.StageBg),

	LogBox: st.S().
		Display(st.DisplayFlex).
		FlexDirection(st.FlexColumn).
		Flex(1),

	LogTitle: st.S().
		Foreground(demoutil.Amber).
		Bold(true),

	VirtualArrowPad: st.S().
		Display(st.DisplayFlex).
		FlexDirection(st.FlexColumn).
		JustifyContent(st.JustifyCenter).
		AlignItems(st.AlignCenter).
		Width(st.Cells(14)).
		Margin(0, 0, 0, 2).
		Border(st.RoundedBorder().Color(demoutil.Line)).
		Background(demoutil.CardBg),

	ArrowRow: st.S().
		Display(st.DisplayFlex).
		Gap(0, 1),

	ArrowNormal: st.S().
		Foreground(demoutil.Muted),

	ArrowActive: st.S().
		Foreground(demoutil.Cyan).
		Bold(true),
}

// App constructs the portable spatial focus navigation demo UI tree.
func App() dom.Element {
	s := appStyle
	var (
		focusLog, keyLog                          *el.BoxElement
		arrowUp, arrowLeft, arrowDown, arrowRight *el.SpanElement
	)

	root, body, _ := demoutil.DOMShowcase(
		"nav",
		"Spatial Focus Navigation",
		"Geometric 2D focus traversal with Arrow keys, Tab, and virtual arrow pad",
		"KITE / NAVIGATION",
		nil,
		nil,
		false,
	)

	layout := el.Box(s.Layout,
		el.Box(s.Sidebar,
			el.Box(s.SidebarTitle, "SIDEBAR MENU"),
			el.Button(s.Button, "Home").WithID("menu-home"),
			el.Button(s.Button, "Analytics").WithID("menu-analytics"),
			el.Button(s.Button, "Profile").WithID("menu-profile"),
			el.Button(s.Button, "Settings").WithID("menu-settings"),
		),
		el.Box(s.Content,
			el.Box(s.NavHint,
				"Arrow keys (↑↓←→): move focus · Tab: cycle · Space/Enter",
			),
			el.Box(s.Header,
				el.Button(s.Button, "Tab One").WithID("tab-1").CursorNavigable(true),
				el.Button(s.Button, "Tab Two").WithID("tab-2").CursorNavigable(true),
				el.Button(s.Button, "Tab Three").WithID("tab-3").CursorNavigable(true),
			),
			el.Box(s.GridTitle,
				"Action Cards Grid (Move cursor with Left/Right arrows):",
			),
			el.Box(s.GridRow,
				el.Button(s.Button, "Card A").WithID("card-a").CursorNavigable(true),
				el.Button(s.Button, "Card B").WithID("card-b").CursorNavigable(true),
			),
			el.Box(s.GridRow,
				el.Button(s.Button, "Card C").WithID("card-c").CursorNavigable(true),
				el.Button(s.Button, "Card D").WithID("card-d").CursorNavigable(true),
			),
			el.Box(s.LogPanel,
				el.Box(s.LogBox,
					el.Box(s.LogTitle, "LOG CONSOLE"),
					el.Box("Focused: None").Ref(&focusLog),
					el.Box("Last Key: None").Ref(&keyLog),
				),
				el.Box(s.VirtualArrowPad,
					el.Box(el.Span(s.ArrowNormal, "▲").Ref(&arrowUp)),
					el.Box(s.ArrowRow,
						el.Span(s.ArrowNormal, "◄").Ref(&arrowLeft),
						el.Span(s.ArrowNormal, "▼").Ref(&arrowDown),
						el.Span(s.ArrowNormal, "►").Ref(&arrowRight),
					),
				),
			),
		),
	)
	body.AddChild(layout)

	var focusSub, keyDownSub, keyUpSub event.Subscription

	root.OnConnect(func() {
		doc := root.OwnerDocument()
		if doc == nil {
			return
		}

		focusSub = doc.AddEventListener(event.EventFocus, func(e event.Event) {
			if target, ok := e.Target().EventTarget().(dom.Element); ok {
				focusLog.SetText(formatFocus(doc, target))
			}
		}, event.Capture())

		keyDownSub = doc.AddEventListener(event.EventKeyDown, func(e event.Event) {
			ke, ok := e.(*event.KeyEvent)
			if !ok {
				return
			}

			keyLog.SetTextf("Last Key: %s", keyToString(ke.Key))

			switch {
			case ke.MatchString("up"):
				arrowUp.Style(s.ArrowActive)
			case ke.MatchString("down"):
				arrowDown.Style(s.ArrowActive)
			case ke.MatchString("left"):
				arrowLeft.Style(s.ArrowActive)
			case ke.MatchString("right"):
				arrowRight.Style(s.ArrowActive)
			}

			if target := doc.CurrentFocus(); target != nil {
				focusLog.SetText(formatFocus(doc, target))
			}
		})

		keyUpSub = doc.AddEventListener(event.EventKeyUp, func(e event.Event) {
			ke, ok := e.(*event.KeyEvent)
			if !ok {
				return
			}

			switch {
			case ke.MatchString("up"):
				arrowUp.Style(s.ArrowNormal)
			case ke.MatchString("down"):
				arrowDown.Style(s.ArrowNormal)
			case ke.MatchString("left"):
				arrowLeft.Style(s.ArrowNormal)
			case ke.MatchString("right"):
				arrowRight.Style(s.ArrowNormal)
			}
		})
	})

	root.OnDisconnect(func() {
		if focusSub != nil {
			focusSub.Cancel()
			focusSub = nil
		}
		if keyDownSub != nil {
			keyDownSub.Cancel()
			keyDownSub = nil
		}
		if keyUpSub != nil {
			keyUpSub.Cancel()
			keyUpSub = nil
		}
	})

	return root
}

func formatFocus(doc dom.Document, target dom.Element) string {
	var caretStr string
	if sel := doc.Selection(); sel.RangeCount() > 0 {
		r := sel.GetRangeAt(0)
		caretStr = fmt.Sprintf(" [Caret: %d]", r.EndOffset())
	}
	return fmt.Sprintf("Focused: %s#%s%s", target.TagName(), target.ID(), caretStr)
}

func keyToString(k key.Key) string {
	if k.Text != "" {
		return k.Text
	}
	switch k.Code {
	case key.KeyUp:
		return "up"
	case key.KeyDown:
		return "down"
	case key.KeyLeft:
		return "left"
	case key.KeyRight:
		return "right"
	case key.KeyTab:
		return "tab"
	case key.KeyEscape:
		return "escape"
	case key.KeyEnter:
		return "enter"
	case key.KeySpace:
		return "space"
	case key.KeyBackspace:
		return "backspace"
	default:
		return fmt.Sprintf("Code(%d)", k.Code)
	}
}

func main() {
	defer demoutil.SetupLogging()()

	b, err := uv.New()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return
	}

	eng := term.New(b, term.WithMouseMode(term.MouseModeTrack))
	eng.Mount(demoutil.WithExitBar(App(),
		demoutil.H("Arrows", "navigate"),
		demoutil.H("Tab", "cycle"),
		demoutil.H("Space / Enter", "activate"),
		demoutil.H("Ctrl+Shift+C", "pick"),
		demoutil.H("q / Ctrl+C", "quit"),
	))

	ctx, cancel := demoutil.ExitContext(context.Background(), eng, "q", "ctrl+c")
	defer cancel()

	if _, err := devtools.Install(eng, devtools.Options{}); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return
	}

	if err := eng.Run(ctx); err != nil && !errors.Is(err, context.Canceled) {
		fmt.Fprintln(os.Stderr, err)
	}
}
