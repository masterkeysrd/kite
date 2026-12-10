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

// App hosts the stage with all registered scenes.
var App = kx.FC("App", func(_ kx.NoProps) kx.Node {
	stg := kx.UseMemo(NewStage)
	return termstage.Root(stg)
})

// StageStyle holds the styles shared by the stage scenes.
type StageStyle struct {
	WrapperDark  st.Style
	WrapperLight st.Style
	Border       st.Style
}

var stageStyle = StageStyle{
	WrapperDark: st.S().
		Padding(2).
		Background(st.RGB(17, 24, 39)).
		Foreground(st.RGB(243, 244, 246)),

	WrapperLight: st.S().
		Padding(2).
		Background(st.RGB(243, 244, 246)).
		Foreground(st.RGB(17, 24, 39)),

	Border: st.S().Border(true, st.BorderDouble, st.RGB(79, 70, 229)),
}

// ButtonSceneStyle holds the styles of the button scenes.
type ButtonSceneStyle struct {
	Enabled  st.Style
	Disabled st.Style
	Danger   st.Style
}

var buttonSceneStyle = ButtonSceneStyle{
	Enabled: st.S().
		Padding(0, 2).
		Foreground(st.RGB(255, 255, 255)).
		Background(st.RGB(79, 70, 229)),

	Disabled: st.S().
		Padding(0, 2).
		Foreground(st.RGB(255, 255, 255)).
		Background(st.RGB(107, 114, 128)),

	Danger: st.S().
		Padding(0, 2).
		Background(st.RGB(220, 38, 38)).
		Foreground(st.RGB(255, 255, 255)),
}

// InputSceneStyle holds the styles of the text input scene.
type InputSceneStyle struct {
	Column st.Style
	Input  st.Style
}

var inputSceneStyle = InputSceneStyle{
	Column: st.S().
		Display(st.DisplayFlex).
		FlexDirection(st.FlexColumn).
		Width(st.Cells(40)),

	Input: st.S().
		Width(st.Pct(100)).
		Padding(0, 1).
		Border(true, st.BorderSingle, st.RGB(156, 163, 175)),
}

// BadgeSceneStyle holds the styles of the status badge scene.
type BadgeSceneStyle struct {
	Default st.Style
	Success st.Style
	Warning st.Style
	Error   st.Style
}

var badgeSceneStyle = BadgeSceneStyle{
	Default: st.S().Padding(0, 2).Foreground(st.RGB(255, 255, 255)),
	Success: st.S().Padding(0, 2).Foreground(st.RGB(255, 255, 255)).Background(st.RGB(22, 163, 74)),
	Warning: st.S().Padding(0, 2).Foreground(st.RGB(255, 255, 255)).Background(st.RGB(202, 138, 4)),
	Error:   st.S().Padding(0, 2).Foreground(st.RGB(255, 255, 255)).Background(st.RGB(220, 38, 38)),
}

// CounterSceneStyle holds the styles of the counter and progress scenes.
type CounterSceneStyle struct {
	Counter        st.Style
	CounterLabel   st.Style
	CounterActions st.Style
	Count          st.Style
	LogButton      st.Style
	Column         st.Style
	ProgressHeader st.Style
	ProgressTrack  st.Style
	BarLow         st.Style
	BarMid         st.Style
	BarHigh        st.Style
}

var counterSceneStyle = CounterSceneStyle{
	Counter: st.S().
		Display(st.DisplayFlex).
		FlexDirection(st.FlexColumn).
		AlignItems(st.AlignCenter),

	CounterLabel: st.S().
		MarginBottom(1).
		Foreground(st.RGB(156, 163, 175)),

	CounterActions: st.S().MarginTop(1),

	Count: st.S().
		Padding(0, 3).
		Background(st.RGB(79, 70, 229)).
		Foreground(st.RGB(255, 255, 255)),

	LogButton: st.S().
		Padding(0, 2).
		Border(false).
		Background(st.RGB(16, 185, 129)).
		Foreground(st.RGB(255, 255, 255)),

	Column: st.S().
		Display(st.DisplayFlex).
		FlexDirection(st.FlexColumn).
		Width(st.Cells(40)),

	ProgressHeader: st.S().
		Display(st.DisplayFlex).
		FlexDirection(st.FlexRow).
		JustifyContent(st.JustifyBetween).
		MarginBottom(1),

	ProgressTrack: st.S().
		Width(st.Pct(100)).
		Background(st.RGB(55, 65, 81)),

	BarLow:  st.S().Background(st.RGB(220, 38, 38)),
	BarMid:  st.S().Background(st.RGB(202, 138, 4)),
	BarHigh: st.S().Background(st.RGB(22, 163, 74)),
}

// CardProps are the stage-editable props of the Card scene.
type CardProps struct {
	Title       string `stage:"label:Card Title;default:Welcome to Kite"`
	Subtitle    string `stage:"label:Card Subtitle;default:A fast TUI library"`
	ShowAction  bool   `stage:"label:Show Action Button;default:true"`
	BorderWidth int    `stage:"label:Border Width;min:1;max:4;default:1"`
	Theme       string `stage:"select:Ocean,Forest,Sunset;default:Ocean"`
}

// NewStage registers every scene of the showcase.
func NewStage() *stage.Stage {
	stg := stage.New()

	stg.GlobalSelect("Theme", []string{"Light", "Dark"}, "Dark")
	stg.GlobalBool("Show Border", true)

	stg.WithContextDecorator(func(c *stage.Context, node kx.Node) kx.Node {
		theme := c.GlobalString("Theme", "Dark")
		showBorder := c.GlobalBool("Show Border", true)
		return term.Box.Style(wrapperStyle(theme, showBorder), node)
	})

	stg.Register("DesignSystem/Buttons/Button", []stage.Scene{
		{
			Name: "Interactive Button",
			Render: func(c *stage.Context) kx.Node {
				s := buttonSceneStyle
				label := c.Text("Label Text", "Submit Form")
				disabled := c.Bool("Disabled", false)

				btn := s.Enabled
				if disabled {
					btn = s.Disabled
				}

				return term.Button(term.ButtonProps{
					Disabled: disabled,
					Style:    btn,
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
				s := buttonSceneStyle
				label := c.Text("Danger Label", "Delete Account")

				return term.Button(term.ButtonProps{
					Style: s.Danger,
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
				s := inputSceneStyle
				placeholder := c.Text("Placeholder Text", "Enter username...")
				val := c.Text("Value String", "")

				return term.Box.Style(s.Column,
					term.Input(term.InputProps{
						Value:       val,
						Placeholder: placeholder,
						Style:       s.Input,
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
				s := badgeSceneStyle
				statusOptions := []string{"Success", "Warning", "Error"}
				selectedStatus := c.Select("Status Selection", statusOptions, "Success")

				badge := s.Default
				switch selectedStatus {
				case "Success":
					badge = s.Success
				case "Warning":
					badge = s.Warning
				case "Error":
					badge = s.Error
				}

				return term.Box.Style(badge,
					kx.Text(selectedStatus),
				)
			},
		},
	})

	stg.Register("Counter", []stage.Scene{
		{
			Name: "Basic Counter",
			Render: func(c *stage.Context) kx.Node {
				s := counterSceneStyle
				count := c.Int("Count", 0)

				return term.Box.Style(s.Counter,
					term.Box.Style(s.CounterLabel,
						kx.Text("Current Count"),
					),
					term.Box.Style(s.Count,
						kx.Textf("%d", count),
					),
					term.Box.Style(s.CounterActions,
						term.Button(term.ButtonProps{
							Style: s.LogButton,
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
				s := counterSceneStyle
				progress := c.Int("Progress (0-100)", 42)
				progress = max(0, min(100, progress))

				bar := s.BarHigh
				switch {
				case progress < 34:
					bar = s.BarLow
				case progress < 67:
					bar = s.BarMid
				}

				return term.Box.Style(s.Column,
					term.Box.Style(s.ProgressHeader,
						kx.Text("Progress"),
						kx.Textf("%d%%", progress),
					),

					term.Box.Style(s.ProgressTrack,
						term.Box.Style(bar.Width(st.Pct(float32(progress))),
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
			return Card.Props(CardViewProps{
				Title:      props.Title,
				Subtitle:   props.Subtitle,
				ShowAction: props.ShowAction,
				Color:      themeColor(props.Theme),
				OnAction: func() {
					c.Log("Card action clicked!")
				},
			})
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

// CardViewProps configures Card.
type CardViewProps struct {
	Title      string
	Subtitle   string
	ShowAction bool
	Color      color.Color
	OnAction   func()
}

// CardViewStyle holds the styles of Card.
type CardViewStyle struct {
	Spacer st.Style
}

var cardViewStyle = CardViewStyle{
	Spacer: st.S().Height(st.Cells(1)),
}

// Card is a themed card with an optional action button.
var Card = kx.FC("Card", func(p CardViewProps) kx.Node {
	s := cardViewStyle

	return term.Box.Style(cardStyle(p.Color),
		term.Box.Style(cardTitleStyle(p.Color),
			kx.Text(p.Title),
		),
		kx.Text(p.Subtitle),
		kx.If(p.ShowAction, func() kx.Node {
			return kx.Fragment(
				term.Box.Style(s.Spacer),
				term.Button(term.ButtonProps{
					Style: cardActionStyle(p.Color),
					OnClick: func(e *event.MouseEvent) {
						p.OnAction()
					},
				},
					kx.Text("Action"),
				),
			)
		}),
	)
})

func wrapperStyle(theme string, showBorder bool) st.Style {
	s := stageStyle
	wrapper := s.WrapperDark
	if theme == "Light" {
		wrapper = s.WrapperLight
	}
	if showBorder {
		wrapper = wrapper.Merge(s.Border)
	}
	return wrapper
}

func themeColor(theme string) color.Color {
	switch theme {
	case "Ocean":
		return st.RGB(59, 130, 246)
	case "Sunset":
		return st.RGB(239, 68, 68)
	case "Forest":
		return st.RGB(16, 185, 129)
	}
	return st.RGBA(0, 0, 0, 0)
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
