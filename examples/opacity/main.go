package main

import (
	"context"
	"errors"
	"fmt"
	"image/color"
	"os"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/devtools"
	"github.com/masterkeysrd/kite/examples/demoutil"
	"github.com/masterkeysrd/kite/ports/tui"
	"github.com/masterkeysrd/kite/ports/tui/backend/uv"
	el "github.com/masterkeysrd/kite/ports/tui/element"
	st "github.com/masterkeysrd/kite/ports/tui/style"
)

type Styles struct {
	HoverButton         st.Style
	Title               st.Style
	Hint                st.Style
	RedBand             st.Style
	GreenBand           st.Style
	BlueBand            st.Style
	YellowBand          st.Style
	BandsContainer      st.Style
	ButtonSectionHeader st.Style
	ButtonRow           st.Style
	Root                st.Style
	OverlayTitle        st.Style
	OverlayHint         st.Style
	OverlayWrapper      st.Style
}

var styles = Styles{
	HoverButton: st.S().
		Padding(0, 2).
		Background(color.Transparent).
		Foreground(color.White).
		Hover(st.S().
			Background(st.RGBA(255, 255, 255, 60))),

	Title: st.S().
		Padding(1).
		Background(st.RGB(50, 80, 200)).
		Bold(true).
		TextAlign(st.TextAlignCenter),

	Hint: st.S().
		Margin(1, 0, 0, 0).
		Foreground(st.RGB(148, 163, 184)).
		TextAlign(st.TextAlignCenter),

	RedBand: st.S().
		Padding(1, 2).
		Background(st.RGB(200, 50, 50)),

	GreenBand: st.S().
		Padding(1, 2).
		Background(st.RGB(50, 180, 50)),

	BlueBand: st.S().
		Padding(1, 2).
		Background(st.RGB(50, 50, 200)),

	YellowBand: st.S().
		Padding(1, 2).
		Background(st.RGB(200, 180, 50)),

	BandsContainer: st.S().
		Margin(1, 0),

	ButtonSectionHeader: st.S().
		Margin(1, 0, 0, 0).
		Bold(true),

	ButtonRow: st.S().
		Display(st.DisplayFlex).
		FlexDirection(st.FlexRow).
		Margin(0, 0, 1, 0),

	Root: st.S().
		Width(st.Percent(100)).
		Height(st.Percent(100)).
		Padding(2).
		Background(st.RGB(20, 20, 30)),

	OverlayTitle: st.S().
		Margin(0, 0, 1, 0).
		Bold(true).
		TextAlign(st.TextAlignCenter),

	OverlayHint: st.S().
		Margin(1, 0, 0, 0),

	OverlayWrapper: st.S().
		Display(st.DisplayFlex).
		JustifyContent(st.JustifyCenter).
		AlignItems(st.AlignCenter).
		Width(st.Percent(100)).
		Height(st.Percent(100)),
}

func overlayCardStyle(alpha int) st.Style {
	return st.S().
		Width(st.Cells(45)).
		Height(st.Cells(10)).
		Padding(1, 2).
		Border(st.DoubleBorder().Color(color.White)).
		Background(st.RGBA(255, 255, 255, uint8(alpha))).
		Foreground(color.Black)
}

func App() dom.Element {
	var (
		alphaText  *el.SpanElement
		dialogCard *el.BoxElement
	)
	const initialAlpha = 128

	overlay := el.Box(styles.OverlayWrapper,
		el.Box(overlayCardStyle(initialAlpha),
			el.Box(styles.OverlayTitle, "Semi-Transparent Dialog"),
			el.Span(fmt.Sprintf("Current Alpha Opacity: %d / 255", initialAlpha)).Ref(&alphaText),
			"\nNotice how the colored bands behind me\nblend through the dialog background!",
			el.Box(styles.OverlayHint,
				el.Span(st.S().Bold(true), "[+ / -]"),
				" adjust opacity",
			),
		).Ref(&dialogCard),
	)

	root := el.Box(styles.Root,
		el.Box(styles.Title, "Opacity & Color Blending Demonstration"),
		el.Box(styles.Hint,
			"Press [o] to toggle overlay · [+ / -] to adjust overlay opacity",
		),
		el.Box(styles.BandsContainer,
			el.Box(styles.RedBand, "RED BAND (Solid Background)"),
			el.Box(styles.GreenBand, "GREEN BAND (Solid Background)"),
			el.Box(styles.BlueBand, "BLUE BAND (Solid Background)"),
			el.Box(styles.YellowBand, "YELLOW BAND (Solid Background)"),
		),
		el.Box(styles.ButtonSectionHeader,
			"Hover Buttons (Blends semi-transparent white hover state on base color)",
		),
		el.Box(styles.ButtonRow,
			createHoverButton("Blue Button", st.RGB(30, 60, 180)),
			createHoverButton("Green Button", st.RGB(30, 150, 60)),
			createHoverButton("Purple Button", st.RGB(120, 30, 150)),
		),
	)

	alpha := initialAlpha
	visible := false
	var keySub event.Subscription
	root.OnConnect(func() {
		doc := root.OwnerDocument()
		keySub = doc.AddEventListener(event.EventKeyDown, func(e event.Event) {
			key, ok := e.(*event.KeyEvent)
			if !ok {
				return
			}

			switch {
			case key.MatchString("o"):
				visible = !visible
				if visible {
					doc.ShowOverlay(overlay, 100)
				} else {
					doc.HideOverlay(overlay)
				}
				return
			case !visible:
				return
			case key.MatchString("+") || key.MatchString("="):
				alpha = min(255, alpha+20)
			case key.MatchString("-"):
				alpha = max(0, alpha-20)
			default:
				return
			}
			alphaText.SetTextf("Current Alpha Opacity: %d / 255", alpha)
			dialogCard.Style(overlayCardStyle(alpha))
		})
	})
	root.OnDisconnect(func() {
		keySub.Cancel()
		if visible {
			root.OwnerDocument().HideOverlay(overlay)
			visible = false
		}
	})

	return root
}

func createHoverButton(label string, baseBg color.Color) *el.BoxElement {
	return el.Box(st.S().
		Margin(0, 1).
		Padding(0, 1).
		Border(st.SingleBorder().Color(st.RGBA(255, 255, 255, 80))).
		Background(baseBg), el.Button(styles.HoverButton, label))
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
		demoutil.H("o", "toggle overlay"),
		demoutil.H("+ / -", "adjust opacity"),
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
