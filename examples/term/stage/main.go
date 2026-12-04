package main

import (
	"context"
	"errors"
	"fmt"
	"image/color"
	"os"

	termstage "github.com/masterkeysrd/kite/x/stage/term"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/devtools"
	"github.com/masterkeysrd/kite/examples/term/demoutil"
	kx "github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/kitex/kitexdt"
	"github.com/masterkeysrd/kite/term"
	"github.com/masterkeysrd/kite/term/backend/uv"
	st "github.com/masterkeysrd/kite/term/style"
	"github.com/masterkeysrd/kite/x/stage"
)

type Styles struct {
	Button         st.Style
	DangerButton   st.Style
	Column         st.Style
	Input          st.Style
	Counter        st.Style
	CounterLabel   st.Style
	CounterActions st.Style
	LogButton      st.Style
	ProgressHeader st.Style
	ProgressTrack  st.Style
	Spacer         st.Style
	Count          st.Style
}

var styles = Styles{
	Button: st.S().
		Padding(0, 2).
		Foreground(st.RGB(255, 255, 255)),

	DangerButton: st.S().
		Padding(0, 2).
		Background(st.RGB(220, 38, 38)).
		Foreground(st.RGB(255, 255, 255)),

	Column: st.S().
		Display(st.DisplayFlex).
		FlexDirection(st.FlexColumn).
		Width(st.Cells(40)),

	Input: st.S().
		Width(st.Percent(100)).
		Padding(0, 1).
		Border(true, st.BorderSingle, st.RGB(156, 163, 175)),

	Counter: st.S().
		Display(st.DisplayFlex).
		FlexDirection(st.FlexColumn).
		AlignItems(st.AlignCenter),

	CounterLabel: st.S().
		MarginBottom(1).
		Foreground(st.RGB(156, 163, 175)),

	CounterActions: st.S().
		MarginTop(1),

	LogButton: st.S().
		Padding(0, 2).
		Border(false).
		Background(st.RGB(16, 185, 129)).
		Foreground(st.RGB(255, 255, 255)),

	ProgressHeader: st.S().
		Display(st.DisplayFlex).
		FlexDirection(st.FlexRow).
		JustifyContent(st.JustifyBetween).
		MarginBottom(1),

	ProgressTrack: st.S().
		Width(st.Percent(100)).
		Background(st.RGB(55, 65, 81)),

	Spacer: st.S().
		Height(st.Cells(1)),

	Count: st.S().
		Padding(0, 3).
		Background(st.RGB(79, 70, 229)).
		Foreground(st.RGB(255, 255, 255)),
}

func wrapperStyle(theme string, showBorder bool) st.Style {
	bgColor := st.RGB(17, 24, 39)
	fgColor := st.RGB(243, 244, 246)
	if theme == "Light" {
		bgColor = st.RGB(243, 244, 246)
		fgColor = st.RGB(17, 24, 39)
	}

	wrapperStyle := st.S().
		Padding(2).
		Background(bgColor).
		Foreground(fgColor)

	if showBorder {
		wrapperStyle = wrapperStyle.
			Border(true, st.BorderDouble, st.RGB(79, 70, 229))
	}
	return wrapperStyle
}

func buttonStyle(disabled bool) st.Style {
	if disabled {
		return styles.Button.Background(st.RGB(107, 114, 128))
	}
	return styles.Button.Background(st.RGB(79, 70, 229))
}

func badgeStyle(selectedStatus string) st.Style {
	badgeStyle := styles.Button
	switch selectedStatus {
	case "Success":
		badgeStyle = badgeStyle.Background(st.RGB(22, 163, 74))
	case "Warning":
		badgeStyle = badgeStyle.Background(st.RGB(202, 138, 4))
	case "Error":
		badgeStyle = badgeStyle.Background(st.RGB(220, 38, 38))
	}
	return badgeStyle
}

func progressStyle(progress int) st.Style {
	barColor := st.RGB(22, 163, 74)
	switch {
	case progress < 34:
		barColor = st.RGB(220, 38, 38)
	case progress < 67:
		barColor = st.RGB(202, 138, 4)
	}
	return st.S().
		Width(st.Percent(float32(progress))).
		Background(barColor)
}

func cardStyle(themeColor color.Color) st.Style {
	return st.S().
		Padding(1).
		Border(true, st.BorderSingle, themeColor)
}

func cardTitleStyle(themeColor color.Color) st.Style {
	return st.S().
		Foreground(themeColor).
		Bold(true)
}

func cardActionStyle(themeColor color.Color) st.Style {
	return st.S().
		Padding(0, 1).
		Background(themeColor).
		Foreground(st.RGB(255, 255, 255))
}

type CardProps struct {
	Title       string `stage:"label:Card Title;default:Welcome to Kite"`
	Subtitle    string `stage:"label:Card Subtitle;default:A fast TUI library"`
	ShowAction  bool   `stage:"label:Show Action Button;default:true"`
	BorderWidth int    `stage:"label:Border Width;min:1;max:4;default:1"`
	Theme       string `stage:"select:Ocean,Forest,Sunset;default:Ocean"`
}

func NewStage() *stage.Stage {
	stg := stage.New()

	stg.GlobalSelect("Theme", []string{"Light", "Dark"}, "Dark")
	stg.GlobalBool("Show Border", true)

	stg.WithContextDecorator(func(c *stage.Context, node kx.Node) kx.Node {
		return term.Box.Style(wrapperStyle(c.GlobalString("Theme", "Dark"), c.GlobalBool("Show Border", true)), node)
	})

	stg.Register("DesignSystem/Buttons/Button", []stage.Scene{
		{
			Name: "Interactive Button",
			Render: func(c *stage.Context) kx.Node {
				label := c.Text("Label Text", "Submit Form")
				disabled := c.Bool("Disabled", false)

				return term.Button(
					term.ButtonProps{
						Disabled: disabled,
						Style:    buttonStyle(disabled),
						OnClick: func(e *event.MouseEvent) {
							c.Log("Primary Button clicked!")
						},
					},
					kx.Text(label),
				)
			},
		},
		{
			Name: "Danger Variation",
			Render: func(c *stage.Context) kx.Node {
				label := c.Text("Danger Label", "Delete Account")

				return term.Button(
					term.ButtonProps{
						Style: styles.DangerButton,
						OnClick: func(e *event.MouseEvent) {
							c.Log("Danger Button clicked!")
						},
					},
					kx.Text(label),
				)
			},
		},
	})

	stg.Register("Text Input", []stage.Scene{
		{
			Name: "Basic Input",
			Render: func(c *stage.Context) kx.Node {
				placeholder := c.Text("Placeholder Text", "Enter username...")
				val := c.Text("Value String", "")

				return term.Box.Style(
					styles.Column,
					term.Input(term.InputProps{
						Value:       val,
						Placeholder: placeholder,
						Style:       styles.Input,
						OnValueChange: func(val string) {
							c.Log("Input value changed to: " + val)
						},
					}),
				)
			},
		},
	})

	stg.Register("Status Badges", []stage.Scene{
		{
			Name: "Themed Badges",
			Render: func(c *stage.Context) kx.Node {
				statusOptions := []string{"Success", "Warning", "Error"}
				selectedStatus := c.Select("Status Selection", statusOptions, "Success")

				return term.Box.Style(badgeStyle(selectedStatus), kx.Text(selectedStatus))
			},
		},
	})

	stg.Register("Counter", []stage.Scene{
		{
			Name: "Basic Counter",
			Render: func(c *stage.Context) kx.Node {
				count := c.Int("Count", 0)

				return term.Box.Style(styles.Counter,
					term.Box.Style(styles.CounterLabel,
						kx.Text("Current Count"),
					),
					term.Box.Style(styles.Count, kx.Textf("%d", count)),
					term.Box.Style(styles.CounterActions,
						term.Button(
							term.ButtonProps{
								Style: styles.LogButton,
								OnClick: func(e *event.MouseEvent) {
									c.Log(fmt.Sprintf("Count is %d", count))
								},
							},
							kx.Text("Log Value"),
						),
					),
				)
			},
		},
		{
			Name: "Progress Bar",
			Render: func(c *stage.Context) kx.Node {
				progress := c.Int("Progress (0-100)", 42)
				progress = max(0, min(100, progress))

				return term.Box.Style(styles.Column,
					term.Box.Style(styles.ProgressHeader,
						kx.Text("Progress"),
						kx.Textf("%d%%", progress),
					),

					term.Box.Style(styles.ProgressTrack,
						term.Box.Style(progressStyle(progress),
							kx.Text(" "),
						),
					),
				)
			},
		},
	})

	cardRegistry := stage.NewRegistry()

	stage.Register(cardRegistry, stage.ComponentConfig[CardProps]{
		Name: "Card",
		DefaultProps: CardProps{
			Title:      "Kite TUI",
			Subtitle:   "Sleek and terminal-native",
			ShowAction: true,
			Theme:      "Ocean",
		},
		Render: func(c *stage.Context, props CardProps) kx.Node {
			themeColor := st.RGBA(0, 0, 0, 0)
			switch props.Theme {
			case "Ocean":
				themeColor = st.RGB(59, 130, 246)
			case "Sunset":
				themeColor = st.RGB(239, 68, 68)
			case "Forest":
				themeColor = st.RGB(16, 185, 129)
			}

			card := cardStyle(themeColor)

			var children []kx.Node
			children = append(children, term.Box.Style(
				cardTitleStyle(themeColor),
				kx.Text(props.Title),
			))
			children = append(children, kx.Text(props.Subtitle))

			if props.ShowAction {
				children = append(children, term.Box.Style(
					styles.Spacer,
				))
				children = append(children, term.Button(
					term.ButtonProps{
						Style: cardActionStyle(themeColor),
						OnClick: func(e *event.MouseEvent) {
							c.Log("Card action clicked!")
						},
					},
					kx.Text("Action"),
				))
			}

			return term.Box.Style(card, children...)
		},
		Scenes: []stage.SceneConfig[CardProps]{
			{
				Name: "Compact Variation",
				Props: CardProps{
					Title:      "Compact Card",
					Subtitle:   "Minimal variation",
					ShowAction: false,
					Theme:      "Forest",
				},
			},
		},
	})

	stg.Merge("DesignSystem/Layouts", cardRegistry)

	return stg
}

var App = kx.FC("App", func(_ kx.NoProps) kx.Node {
	stg := kx.UseMemo(NewStage)
	return termstage.Root(stg)
})

func main() {
	defer demoutil.SetupLogging()()

	b, err := uv.New()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return
	}

	eng := term.New(b)

	kx.EnableDevMode = true
	root := term.CreateRoot(eng)
	root.Render(App())

	ctx, cancel := demoutil.ExitContext(context.Background(), eng)
	defer cancel()

	insp, err := devtools.Install(eng, devtools.Options{})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return
	}
	kitexdt.Register(insp)

	if err := eng.Run(ctx); err != nil && !errors.Is(err, context.Canceled) {
		fmt.Fprintln(os.Stderr, err)
	}
}
