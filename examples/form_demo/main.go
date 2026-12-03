package main

import (
	"context"
	"errors"
	"fmt"
	"os"

	"github.com/masterkeysrd/kite/backend/uv"
	"github.com/masterkeysrd/kite/devtools"
	"github.com/masterkeysrd/kite/engine"
	"github.com/masterkeysrd/kite/examples/demoutil"
	"github.com/masterkeysrd/kite/extras/form"
	"github.com/masterkeysrd/kite/extras/kitex"
	"github.com/masterkeysrd/kite/extras/kitex/kitexdt"
	"github.com/masterkeysrd/kite/style"
)

var (
	flexColStyle = style.S().
			Display(style.DisplayFlex).
			FlexDirection(style.FlexColumn)

	fieldWrapperStyle = style.S().
				Display(style.DisplayFlex).
				FlexDirection(style.FlexColumn).
				Margin(0, 0, 1, 0)

	fullWidthStyle = style.S().Width(style.Percent(100))

	flexRowStyle = style.S().
			Display(style.DisplayFlex).
			FlexDirection(style.FlexRow)

	radioOptionWrapperStyle = style.S().
				Display(style.DisplayFlex).
				FlexDirection(style.FlexRow).
				AlignItems(style.AlignCenter).
				Margin(0, 2, 0, 0)

	radioOptionAlignStyle = style.S().
				Display(style.DisplayFlex).
				FlexDirection(style.FlexRow).
				AlignItems(style.AlignCenter)

	checkboxWrapperStyle = style.S().
				Display(style.DisplayFlex).
				FlexDirection(style.FlexRow).
				AlignItems(style.AlignCenter).
				Margin(0, 0, 1, 0)
)

// Sleek dark palette
var (
	colBG        = style.Hex("#0f1016") // Deep space black
	colCard      = style.Hex("#181a25") // Matte obsidian
	colBorder    = style.Hex("#353b53") // Indigo dusk
	colInputBG   = style.Hex("#12131b") // Soft void
	colLabel     = style.Hex("#939ec3") // Blue slate
	colText      = style.Hex("#dce1f5") // Arctic white
	colAccent    = style.Hex("#4ade80") // Emerald neon
	colButtonBG  = style.Hex("#4f46e5") // Cyber indigo
	colSeparator = style.Hex("#262a3b") // Dark iron
	colError     = style.Hex("#f87171") // Red error
)

type ProfileData struct {
	Username    string `json:"username"`
	AccessClass string `json:"access_class"`
	Theme       string `json:"theme"`
	Newsletter  bool   `json:"newsletter"`
}

var App = kitex.FC("App", func(_ kitex.NoProps) kitex.Node {
	notification, setNotification := kitex.UseState("")
	hasSubmitted, setHasSubmitted := kitex.UseState(false)

	f := form.Use(form.Options[ProfileData]{
		InitialValues: ProfileData{
			Username:    "neo",
			AccessClass: "operator",
			Theme:       "emerald",
			Newsletter:  true,
		},
		Validate: func(d ProfileData) map[string]string {
			errs := make(map[string]string)
			if len(d.Username) < 3 {
				errs["username"] = "Username must be at least 3 characters."
			}
			return errs
		},
	})

	onSubmit := func(d ProfileData) error {
		message := fmt.Sprintf("SUCCESS: Profile for '%s' initialized.", d.Username)
		setNotification(message)
		setHasSubmitted(true)
		return nil
	}

	s := f.State()

	return kitex.Box.Style(
		flexColStyle.
			JustifyContent(style.JustifyCenter).
			AlignItems(style.AlignCenter).
			Width(style.Percent(100)).
			Height(style.Percent(100)).
			Background(colBG),
		kitex.Box.Style(
			flexColStyle.
				Width(style.Cells(50)).
				Padding(1, 2).
				Border(style.SingleBorder().Color(colBorder)).
				Background(colCard),
			kitex.If(notification() != "", func() kitex.Node {
				return kitex.Box.Style(
					style.S().
						Margin(0, 0, 1, 0).
						Padding(0, 1).
						Background(colAccent).
						Foreground(colBG).
						Bold(true).
						TextAlign(style.TextAlignCenter),
					kitex.Text(notification()),
				)
			}),

			kitex.Box.Style(
				style.S().
					Margin(0, 0, 1, 0).
					Foreground(colText).
					Bold(true).
					TextAlign(style.TextAlignCenter),
				kitex.Text("   Create Cyber Profile   "),
			),

			kitex.Box.Style(
				fullWidthStyle.
					Height(style.Cells(1)).
					Margin(0, 0, 1, 0).
					Background(colSeparator),
			),

			kitex.Form(kitex.FormProps{
				OnSubmit: f.HandleSubmit(onSubmit),
				Style:    flexColStyle,
			},
				kitex.Box.Style(
					fieldWrapperStyle,
					kitex.Span.Style(
						style.S().Foreground(colLabel),
						kitex.Text("Username"),
					),
					kitex.Input(kitex.InputProps{
						Name:     "username",
						Value:    s.Values.Username,
						Disabled: s.IsSubmitting,
						Style: fullWidthStyle.
							Padding(0, 1).
							Border(style.SingleBorder().Color(colBorder)).
							Background(colInputBG),
					}),
					kitex.If(s.Errors["username"] != "", func() kitex.Node {
						return kitex.Span.Style(
							style.S().Foreground(colError),
							kitex.Text(s.Errors["username"]),
						)
					}),
				),

				kitex.Box.Style(
					fieldWrapperStyle,
					kitex.Span.Style(
						style.S().Foreground(colLabel),
						kitex.Text("Access Class"),
					),
					kitex.Select(kitex.SelectProps{
						Name:     "access_class",
						Value:    s.Values.AccessClass,
						Disabled: s.IsSubmitting,
						Style:    fullWidthStyle,
					},
						kitex.Option(kitex.OptionProps{
							Text:  "Administrator",
							Value: "admin",
						}),
						kitex.Option(kitex.OptionProps{
							Text:  "Operator",
							Value: "operator",
						}),
						kitex.Option(kitex.OptionProps{
							Text:  "Infiltrator",
							Value: "infiltrator",
						}),
					),
				),

				kitex.Box.Style(
					fieldWrapperStyle,
					kitex.Span.Style(
						style.S().Foreground(colLabel),
						kitex.Text("Visual Spectrum"),
					),
					kitex.RadioGroup(kitex.RadioGroupProps{
						Value:    s.Values.Theme,
						Disabled: s.IsSubmitting,
						Style:    flexRowStyle,
					},
						kitex.Box.Style(
							radioOptionWrapperStyle,
							kitex.Radio(kitex.RadioProps{
								Name:  "theme",
								Value: "emerald",
							}),
							kitex.Span.Style(
								style.S().
									Margin(0, 0, 0, 1).
									Foreground(colText),
								kitex.Text("Emerald"),
							),
						),
						kitex.Box.Style(
							radioOptionAlignStyle,
							kitex.Radio(kitex.RadioProps{
								Name:  "theme",
								Value: "amber",
							}),
							kitex.Span.Style(
								style.S().
									Margin(0, 0, 0, 1).
									Foreground(colText),
								kitex.Text("Amber"),
							),
						),
					),
				),

				kitex.Box.Style(
					checkboxWrapperStyle,
					kitex.Checkbox(kitex.CheckboxProps{
						Name:     "newsletter",
						Checked:  s.Values.Newsletter,
						Disabled: s.IsSubmitting,
					}),
					kitex.Span.Style(
						style.S().
							Margin(0, 0, 0, 1).
							Foreground(colText),
						kitex.Text("Subscribe to intel feed"),
					),
				),

				kitex.Button(kitex.ButtonProps{
					Type:     "submit",
					Disabled: s.IsSubmitting,
					Style: style.S().
						Display(style.DisplayFlex).
						JustifyContent(style.JustifyCenter).
						AlignItems(style.AlignCenter).
						Height(style.Cells(3)).
						Margin(1, 0, 0, 0).
						Padding(0, 2).
						Border(style.SingleBorder().Color(colBorder)).
						Background(colButtonBG).
						Foreground(colText),
				}, kitex.Text(func() string {
					if s.IsSubmitting {
						return "Processing..."
					}
					return "Initialize Profile"
				}())),
			),

			kitex.Box.Style(
				fullWidthStyle.
					Height(style.Cells(1)).
					Margin(1, 0, 1, 0).
					Background(colSeparator),
			),

			kitex.Box.Style(
				flexColStyle,
				kitex.Span.Style(
					style.S().
						Foreground(colLabel).
						Bold(true),
					kitex.Text("Decrypted Transmission Payload:"),
				),

				kitex.IfElseFn(hasSubmitted() || s.IsSubmitting,
					func() kitex.Node {
						msg := fmt.Sprintf(
							"Username: %v | Access: %v | Spectrum: %v | Feed: %v",
							s.Values.Username,
							s.Values.AccessClass,
							s.Values.Theme,
							s.Values.Newsletter,
						)
						if s.IsSubmitting {
							msg = "Encrypting packet..."
						}
						return kitex.Span.Style(
							style.S().
								Foreground(colAccent).
								Bold(true),
							kitex.Text(msg),
						)
					},
					func() kitex.Node {
						return kitex.Span.Style(
							style.S().
								Foreground(colLabel).
								Italic(true),
							kitex.Text("Awaiting submission..."),
						)
					},
				),
			),
		),
	)
})

func main() {
	defer demoutil.SetupLogging()()

	b, err := uv.New()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return
	}

	eng := engine.New(b, engine.Options{})

	kitex.EnableDevMode = true
	frame := style.S().
		Display(style.DisplayFlex).
		FlexDirection(style.FlexColumn).
		Width(style.Percent(100)).
		Height(style.Percent(100))
	root := kitex.CreateRoot(eng)
	defer root.Unmount()
	root.Render(kitex.Box.Style(
		frame,
		kitex.Box.Style(style.S().Flex(1), App()),
		demoutil.KitexExitBar(),
	))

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
