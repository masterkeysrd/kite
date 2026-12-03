package main

import (
	"context"
	"errors"
	"fmt"
	"image/color"
	"os"

	"github.com/masterkeysrd/kite/backend/uv"
	"github.com/masterkeysrd/kite/devtools"
	"github.com/masterkeysrd/kite/dom"
	"github.com/masterkeysrd/kite/element"
	"github.com/masterkeysrd/kite/engine"
	"github.com/masterkeysrd/kite/event"
	"github.com/masterkeysrd/kite/examples/demoutil"
	"github.com/masterkeysrd/kite/key"
	"github.com/masterkeysrd/kite/style"
)

var (
	baseStyle = style.S().
			JustifyContent(style.JustifyCenter).
			AlignItems(style.AlignCenter).
			Height(style.Cells(3)).
			Padding(0, 1).
			Border(style.SingleBorder().Color(style.RGB(70, 70, 80))).
			Background(style.RGB(30, 30, 35)).
			Foreground(style.RGB(200, 200, 200)).
			WhiteSpace(style.WhiteSpacePre).
			Hover(style.S().
				Border(style.SingleBorder().Color(style.RGB(0, 220, 255))).
				Background(style.RGB(40, 40, 50)).
				Foreground(color.White)).
			Focus(style.S().
				Border(style.DoubleBorder().Color(style.RGB(0, 220, 255))).
				Background(style.RGB(0, 50, 100)).
				Foreground(color.White).
				Bold(true))

	rootStyle = style.S().
			Display(style.DisplayFlex).
			FlexDirection(style.FlexRow).
			Width(style.Percent(100)).
			Height(style.Percent(100)).
			Padding(1, 2).
			Background(style.RGB(18, 18, 20))

	sidebarStyle = style.S().
			Display(style.DisplayFlex).
			FlexDirection(style.FlexColumn).
			Gap(1, 0).
			Width(style.Cells(22)).
			Margin(0, 2, 0, 0).
			Padding(1, 1).
			Border(style.SingleBorder().Color(style.RGB(60, 60, 70)))

	sidebarTitleStyle = style.S().
				Margin(0, 0, 1, 0).
				Foreground(style.RGB(130, 130, 140)).
				Bold(true)

	contentStyle = style.S().
			Display(style.DisplayFlex).
			FlexDirection(style.FlexColumn).
			Gap(1, 0).
			Flex(1)

	headerStyle = style.S().
			Display(style.DisplayFlex).
			FlexDirection(style.FlexRow).
			Gap(0, 2).
			Margin(0, 0, 1, 0)

	gridTitleStyle = style.S().
			Margin(0, 0, 1, 0).
			Foreground(style.RGB(160, 160, 170)).
			Bold(true)

	navHintStyle = style.S().
			Foreground(style.RGB(148, 163, 184))

	gridRowStyle = style.S().
			Display(style.DisplayFlex).
			FlexDirection(style.FlexRow).
			Gap(0, 4).
			Margin(0, 0, 1, 0)

	logPanelStyle = style.S().
			Display(style.DisplayFlex).
			FlexDirection(style.FlexRow).
			Height(style.Cells(8)).
			Margin(1, 0, 0, 0).
			Padding(1, 2).
			Border(style.SingleBorder().Color(style.RGB(60, 60, 70)))

	logBoxStyle = style.S().
			Display(style.DisplayFlex).
			FlexDirection(style.FlexColumn).
			Flex(1)

	logTitleStyle = style.S().
			Margin(0, 0, 1, 0).
			Foreground(style.RGB(130, 130, 140)).
			Bold(true)

	virtualArrowPadStyle = style.S().
				Display(style.DisplayFlex).
				FlexDirection(style.FlexColumn).
				JustifyContent(style.JustifyCenter).
				AlignItems(style.AlignCenter).
				Width(style.Cells(14)).
				Margin(0, 0, 0, 4).
				Border(style.SingleBorder().Color(style.RGB(45, 45, 50)))

	arrowNormal = style.S().Foreground(style.RGB(90, 90, 100))

	arrowActive = style.S().
			Foreground(style.RGB(0, 220, 255)).
			Bold(true)
)

// App constructs the portable spatial focus navigation demo UI tree.
func App() dom.Element {
	sidebar := element.Box(
		element.Box("  SIDEBAR MENU").Style(sidebarTitleStyle),
		element.Button("  Home  ").WithID("menu-home").Style(baseStyle),
		element.Button("  Analytics  ").WithID("menu-analytics").Style(baseStyle),
		element.Button("  Profile  ").WithID("menu-profile").Style(baseStyle),
		element.Button("  Settings  ").WithID("menu-settings").Style(baseStyle),
	).Style(sidebarStyle)

	header := element.Box(
		element.Button("  Tab One  ").
			WithID("tab-1").
			CursorNavigable(true).
			Style(baseStyle),
		element.Button("  Tab Two  ").
			WithID("tab-2").
			CursorNavigable(true).
			Style(baseStyle),
		element.Button("  Tab Three  ").
			WithID("tab-3").
			CursorNavigable(true).
			Style(baseStyle),
	).Style(headerStyle)

	row1 := element.Box(
		element.Button("   Card A   ").
			WithID("card-a").
			CursorNavigable(true).
			Style(baseStyle),
		element.Button("   Card B   ").
			WithID("card-b").
			CursorNavigable(true).
			Style(baseStyle),
	).Style(gridRowStyle)

	row2 := element.Box(
		element.Button("   Card C   ").
			WithID("card-c").
			CursorNavigable(true).
			Style(baseStyle),
		element.Button("   Card D   ").
			WithID("card-d").
			CursorNavigable(true).
			Style(baseStyle),
	).Style(gridRowStyle)

	focusText := element.Text("Focused: None")
	keyText := element.Text("Last Key: None")

	logBox := element.Box(
		element.Box("LOG CONSOLE").Style(logTitleStyle),
		element.Box(focusText),
		element.Box(keyText),
	).Style(logBoxStyle)

	arrowUp := element.Span("▲").Style(arrowNormal)
	arrowLeft := element.Span("◄ ").Style(arrowNormal)
	arrowDown := element.Span("▼").Style(arrowNormal)
	arrowRight := element.Span(" ►").Style(arrowNormal)

	arrowPad := element.Box(
		element.Box(arrowUp),
		element.Box(arrowLeft, arrowDown, arrowRight),
	).Style(virtualArrowPadStyle)

	logPanel := element.Box(logBox, arrowPad).Style(logPanelStyle)

	contentArea := element.Box(
		element.Box(
			"Arrow keys (↑↓←→): move focus · Tab: cycle · Space/Enter",
		).Style(navHintStyle),
		header,
		element.Box(
			"Action Cards Grid (Move cursor with Left/Right arrows):",
		).Style(gridTitleStyle),
		row1,
		row2,
		logPanel,
	).Style(contentStyle)

	root := element.Box(sidebar, contentArea).Style(rootStyle)

	formatFocus := func(doc dom.Document, target dom.Element) string {
		var caretStr string
		if sel := doc.Selection(); sel.RangeCount() > 0 {
			r := sel.GetRangeAt(0)
			caretStr = fmt.Sprintf(" [Caret: %d]", r.EndOffset())
		}
		return fmt.Sprintf("Focused: %s#%s%s", target.TagName(), target.ID(), caretStr)
	}

	var focusSub, keyDownSub, keyUpSub event.Subscription

	root.OnConnect(func() {
		doc := root.OwnerDocument()
		if doc == nil {
			return
		}

		focusSub = doc.AddEventListener(event.EventFocus, func(e event.Event) {
			if target, ok := e.Target().EventTarget().(dom.Element); ok {
				focusText.SetData(formatFocus(doc, target))
			}
		}, event.Capture())

		keyDownSub = doc.AddEventListener(event.EventKeyDown, func(e event.Event) {
			ke, ok := e.(*event.KeyEvent)
			if !ok {
				return
			}

			keyText.SetData(fmt.Sprintf("Last Key: %s", keyToString(ke.Key)))

			switch {
			case ke.MatchString("up"):
				arrowUp.Style(arrowActive)
			case ke.MatchString("down"):
				arrowDown.Style(arrowActive)
			case ke.MatchString("left"):
				arrowLeft.Style(arrowActive)
			case ke.MatchString("right"):
				arrowRight.Style(arrowActive)
			}

			if target := doc.CurrentFocus(); target != nil {
				focusText.SetData(formatFocus(doc, target))
			}
		})

		keyUpSub = doc.AddEventListener(event.EventKeyUp, func(e event.Event) {
			ke, ok := e.(*event.KeyEvent)
			if !ok {
				return
			}

			switch {
			case ke.MatchString("up"):
				arrowUp.Style(arrowNormal)
			case ke.MatchString("down"):
				arrowDown.Style(arrowNormal)
			case ke.MatchString("left"):
				arrowLeft.Style(arrowNormal)
			case ke.MatchString("right"):
				arrowRight.Style(arrowNormal)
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

func main() {
	defer demoutil.SetupLogging()()

	b, err := uv.New()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return
	}

	eng := engine.New(b, engine.Options{})
	eng.SetMouseMode(engine.MouseModeTrack)
	eng.Mount(App())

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
