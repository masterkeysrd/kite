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
	"github.com/masterkeysrd/kite/term/ui"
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

type scenePalette struct {
	text, muted, outline, ocean, sunset, forest, onCard color.Color
}

var (
	white        = st.RGB(255, 255, 255)
	ink          = st.RGB(13, 17, 24)
	purple       = st.RGB(79, 70, 229)
	emerald      = st.RGB(16, 185, 129)
	disabledFill = st.RGB(107, 114, 128)
	dangerFill   = st.RGB(220, 38, 38)
	successFill  = st.RGB(22, 163, 74)
	warningFill  = st.RGB(202, 138, 4)
	trackFill    = st.RGB(55, 65, 81)
	darkScene    = scenePalette{
		text: st.RGB(241, 245, 249), muted: st.RGB(156, 163, 175),
		outline: st.RGB(116, 133, 155), ocean: st.RGB(96, 165, 250),
		sunset: st.RGB(248, 113, 113), forest: emerald, onCard: ink,
	}
	lightScene = scenePalette{
		text: st.RGB(22, 32, 49), muted: st.RGB(75, 85, 99),
		outline: st.RGB(100, 116, 139), ocean: st.RGB(29, 78, 216),
		sunset: dangerFill, forest: st.RGB(4, 120, 87), onCard: white,
	}
)

var stageStyle = StageStyle{
	WrapperDark:  st.S().Padding(1, 2).Foreground(darkScene.text),
	WrapperLight: st.S().Padding(1, 2).Foreground(lightScene.text),
	Border:       st.S().Border(true, st.BorderSingle, darkScene.outline),
}

// ButtonSceneStyle holds the styles of the button scenes.
type ButtonSceneStyle struct {
	Enabled  st.Style
	Disabled st.Style
	Danger   st.Style
}

var buttonSceneStyle = ButtonSceneStyle{
	Enabled:  st.S().Padding(0, 2).Foreground(white).Background(purple),
	Disabled: st.S().Padding(0, 2).Foreground(white).Background(disabledFill),
	Danger:   st.S().Padding(0, 2).Foreground(white).Background(dangerFill),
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

	Input: st.S().Width(st.Pct(100)).Padding(0, 1),
}

// BadgeSceneStyle holds the styles of the status badge scene.
type BadgeSceneStyle struct {
	Default st.Style
	Success st.Style
	Warning st.Style
	Error   st.Style
}

var badgeSceneStyle = BadgeSceneStyle{
	Default: st.S().Padding(0, 2),
	Success: st.S().Padding(0, 2).Foreground(ink).Background(successFill),
	Warning: st.S().Padding(0, 2).Foreground(ink).Background(warningFill),
	Error:   st.S().Padding(0, 2).Foreground(white).Background(dangerFill),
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

	CounterLabel:   st.S().MarginBottom(1),
	CounterActions: st.S().MarginTop(1),
	Count:          st.S().Padding(0, 3).Background(purple).Foreground(white),
	LogButton: st.S().
		Padding(0, 2).
		Border(false).
		Background(emerald).
		Foreground(ink),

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
		Background(trackFill),

	BarLow:  st.S().Background(dangerFill),
	BarMid:  st.S().Background(warningFill),
	BarHigh: st.S().Background(successFill),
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
		return ui.Box.Style(wrapperStyle(c),
			node,
		)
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

				return ui.Button(ui.ButtonProps{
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

				return ui.Button(ui.ButtonProps{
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
				s.Input = s.Input.Border(true, st.BorderSingle, sceneColors(c).outline)
				placeholder := c.Text("Placeholder Text", "Enter username...")
				val := c.Text("Value String", "")

				return ui.Box.Style(s.Column,
					ui.Input(ui.InputProps{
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

				return ui.Box.Style(badge,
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
				s.CounterLabel = s.CounterLabel.Foreground(sceneColors(c).muted)
				count := c.Int("Count", 0)

				return ui.Box.Style(s.Counter,
					ui.Box.Style(s.CounterLabel,
						kx.Text("Current Count"),
					),
					ui.Box.Style(s.Count,
						kx.Textf("%d", count),
					),
					ui.Box.Style(s.CounterActions,
						ui.Button(ui.ButtonProps{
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

				return ui.Box.Style(s.Column,
					ui.Box.Style(s.ProgressHeader,
						kx.Text("Progress"),
						kx.Textf("%d%%", progress),
					),

					ui.Box.Style(s.ProgressTrack,
						ui.Box.Style(bar.Width(st.Pct(float32(progress))),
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
				Color:      sceneColors(c).themeColor(props.Theme),
				onCard:     sceneColors(c).onCard,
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
	onCard     color.Color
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

	return ui.Box.Style(cardStyle(p.Color),
		ui.Box.Style(cardTitleStyle(p.Color),
			kx.Text(p.Title),
		),
		kx.Text(p.Subtitle),
		kx.If(p.ShowAction, func() kx.Node {
			return kx.Fragment(
				ui.Box.Style(s.Spacer),
				ui.Button(ui.ButtonProps{
					Style: cardActionStyle(p.Color, p.onCard),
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

func sceneColors(c *stage.Context) *scenePalette {
	if c.GlobalString("Theme", "Dark") == "Light" {
		return &lightScene
	}
	return &darkScene
}

func wrapperStyle(c *stage.Context) st.Style {
	s := stageStyle
	colors := sceneColors(c)
	wrapper := s.WrapperDark
	if colors == &lightScene {
		wrapper = s.WrapperLight
		s.Border = st.S().Border(true, st.BorderSingle, colors.outline)
	}
	if c.GlobalBool("Show Border", true) {
		wrapper = wrapper.Merge(s.Border)
	}
	return wrapper
}

func (p *scenePalette) themeColor(theme string) color.Color {
	switch theme {
	case "Ocean":
		return p.ocean
	case "Sunset":
		return p.sunset
	case "Forest":
		return p.forest
	}
	return color.Transparent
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

func cardActionStyle(themeColor, foreground color.Color) st.Style {
	return st.S().
		Padding(0, 1).
		Background(themeColor).
		Foreground(foreground)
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
	root := ui.CreateRoot(eng.Document().Body())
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
