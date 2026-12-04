package main

import (
	"context"
	"errors"
	"fmt"
	"image/color"
	"os"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/key"
	"github.com/masterkeysrd/kite/devtools"
	"github.com/masterkeysrd/kite/examples/demoutil"
	"github.com/masterkeysrd/kite/ports/tui"
	"github.com/masterkeysrd/kite/ports/tui/backend/uv"
	el "github.com/masterkeysrd/kite/ports/tui/element"
	st "github.com/masterkeysrd/kite/ports/tui/style"
)

type Styles struct {
	Button          st.Style
	Root            st.Style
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

var styles = Styles{
	Button: st.S().
		JustifyContent(st.JustifyCenter).
		AlignItems(st.AlignCenter).
		Height(st.Cells(3)).
		Padding(0, 2).
		Border(st.SingleBorder().Color(st.RGB(70, 70, 80))).
		Background(st.RGB(30, 30, 35)).
		Foreground(st.RGB(200, 200, 200)).
		Hover(st.S().
			Border(st.SingleBorder().Color(st.RGB(0, 220, 255))).
			Background(st.RGB(40, 40, 50)).
			Foreground(color.White)).
		Focus(st.S().
			Border(st.DoubleBorder().Color(st.RGB(0, 220, 255))).
			Background(st.RGB(0, 50, 100)).
			Foreground(color.White).
			Bold(true)),

	Root: st.S().
		Display(st.DisplayFlex).
		FlexDirection(st.FlexRow).
		Width(st.Percent(100)).
		Height(st.Percent(100)).
		OverflowY(st.OverflowAuto).
		Padding(1, 2).
		Background(st.RGB(18, 18, 20)),

	Sidebar: st.S().
		Display(st.DisplayFlex).
		FlexDirection(st.FlexColumn).
		Gap(1, 0).
		Width(st.Cells(22)).
		Margin(0, 2, 0, 0).
		Padding(1, 1).
		Border(st.SingleBorder().Color(st.RGB(60, 60, 70))),

	SidebarTitle: st.S().
		Padding(0, 2).
		Margin(0, 0, 1, 0).
		Foreground(st.RGB(130, 130, 140)).
		Bold(true),

	Content: st.S().
		Display(st.DisplayFlex).
		FlexDirection(st.FlexColumn).
		Gap(1, 0).
		Flex(1),

	Header: st.S().
		Display(st.DisplayFlex).
		FlexDirection(st.FlexRow).
		Gap(0, 2).
		Margin(0, 0, 1, 0),

	GridTitle: st.S().
		Margin(0, 0, 1, 0).
		Foreground(st.RGB(160, 160, 170)).
		Bold(true),

	NavHint: st.S().
		Foreground(st.RGB(148, 163, 184)),

	GridRow: st.S().
		Display(st.DisplayFlex).
		FlexDirection(st.FlexRow).
		Gap(0, 4).
		Margin(0, 0, 1, 0),

	LogPanel: st.S().
		Display(st.DisplayFlex).
		FlexDirection(st.FlexRow).
		Height(st.Cells(8)).
		Margin(1, 0, 0, 0).
		Padding(1, 2).
		Border(st.SingleBorder().Color(st.RGB(60, 60, 70))),

	LogBox: st.S().
		Display(st.DisplayFlex).
		FlexDirection(st.FlexColumn).
		Flex(1),

	LogTitle: st.S().
		Margin(0, 0, 1, 0).
		Foreground(st.RGB(130, 130, 140)).
		Bold(true),

	VirtualArrowPad: st.S().
		Display(st.DisplayFlex).
		FlexDirection(st.FlexColumn).
		JustifyContent(st.JustifyCenter).
		AlignItems(st.AlignCenter).
		Width(st.Cells(14)).
		Margin(0, 0, 0, 4).
		Border(st.SingleBorder().Color(st.RGB(45, 45, 50))),

	ArrowRow: st.S().
		Display(st.DisplayFlex).
		Gap(0, 1),

	ArrowNormal: st.S().
		Foreground(st.RGB(90, 90, 100)),

	ArrowActive: st.S().
		Foreground(st.RGB(0, 220, 255)).
		Bold(true),
}

// App constructs the portable spatial focus navigation demo UI tree.
func App() dom.Element {
	var (
		focusLog, keyLog                          *el.BoxElement
		arrowUp, arrowLeft, arrowDown, arrowRight *el.SpanElement
	)

	root := el.Box(styles.Root,
		el.Box(styles.Sidebar,
			el.Box(styles.SidebarTitle, "SIDEBAR MENU"),
			el.Button(styles.Button, "Home").WithID("menu-home"),
			el.Button(styles.Button, "Analytics").WithID("menu-analytics"),
			el.Button(styles.Button, "Profile").WithID("menu-profile"),
			el.Button(styles.Button, "Settings").WithID("menu-settings"),
		),
		el.Box(styles.Content,
			el.Box(styles.NavHint,
				"Arrow keys (↑↓←→): move focus · Tab: cycle · Space/Enter",
			),
			el.Box(styles.Header,
				el.Button(styles.Button, "Tab One").WithID("tab-1").CursorNavigable(true),
				el.Button(styles.Button, "Tab Two").WithID("tab-2").CursorNavigable(true),
				el.Button(styles.Button, "Tab Three").WithID("tab-3").CursorNavigable(true),
			),
			el.Box(styles.GridTitle,
				"Action Cards Grid (Move cursor with Left/Right arrows):",
			),
			el.Box(styles.GridRow,
				el.Button(styles.Button, "Card A").WithID("card-a").CursorNavigable(true),
				el.Button(styles.Button, "Card B").WithID("card-b").CursorNavigable(true),
			),
			el.Box(styles.GridRow,
				el.Button(styles.Button, "Card C").WithID("card-c").CursorNavigable(true),
				el.Button(styles.Button, "Card D").WithID("card-d").CursorNavigable(true),
			),
			el.Box(styles.LogPanel,
				el.Box(styles.LogBox,
					el.Box(styles.LogTitle, "LOG CONSOLE"),
					el.Box("Focused: None").Ref(&focusLog),
					el.Box("Last Key: None").Ref(&keyLog),
				),
				el.Box(styles.VirtualArrowPad,
					el.Box(el.Span(styles.ArrowNormal, "▲").Ref(&arrowUp)),
					el.Box(styles.ArrowRow,
						el.Span(styles.ArrowNormal, "◄").Ref(&arrowLeft),
						el.Span(styles.ArrowNormal, "▼").Ref(&arrowDown),
						el.Span(styles.ArrowNormal, "►").Ref(&arrowRight),
					),
				),
			),
		),
	)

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
				arrowUp.Style(styles.ArrowActive)
			case ke.MatchString("down"):
				arrowDown.Style(styles.ArrowActive)
			case ke.MatchString("left"):
				arrowLeft.Style(styles.ArrowActive)
			case ke.MatchString("right"):
				arrowRight.Style(styles.ArrowActive)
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
				arrowUp.Style(styles.ArrowNormal)
			case ke.MatchString("down"):
				arrowDown.Style(styles.ArrowNormal)
			case ke.MatchString("left"):
				arrowLeft.Style(styles.ArrowNormal)
			case ke.MatchString("right"):
				arrowRight.Style(styles.ArrowNormal)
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

	eng := tui.New(b, tui.WithMouseMode(tui.MouseModeTrack))
	eng.Mount(demoutil.WithExitBar(App(),
		demoutil.H("Arrows", "navigate"),
		demoutil.H("Tab", "cycle"),
		demoutil.H("Space / Enter", "activate"),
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
