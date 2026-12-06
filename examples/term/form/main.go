package main

import (
	"context"
	"errors"
	"fmt"
	"os"

	"github.com/masterkeysrd/kite/devtools"
	"github.com/masterkeysrd/kite/examples/term/demoutil"
	"github.com/masterkeysrd/kite/form"
	kx "github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/kitex/kitexdt"
	"github.com/masterkeysrd/kite/term"
	"github.com/masterkeysrd/kite/term/backend/uv"
	st "github.com/masterkeysrd/kite/term/style"
)

var (
	flexCol = st.S().
		Display(st.DisplayFlex).
		FlexDirection(st.FlexColumn)

	fieldWrapper = st.S().
			Display(st.DisplayFlex).
			FlexDirection(st.FlexColumn).
			Margin(0, 0, 1, 0)

	fullWidth = st.S().Width(st.Percent(100))

	flexRow = st.S().
		Display(st.DisplayFlex).
		FlexDirection(st.FlexRow)

	radioOptionWrapper = st.S().
				Display(st.DisplayFlex).
				FlexDirection(st.FlexRow).
				AlignItems(st.AlignCenter).
				Margin(0, 2, 0, 0)

	radioOptionAlign = st.S().
				Display(st.DisplayFlex).
				FlexDirection(st.FlexRow).
				AlignItems(st.AlignCenter)

	checkboxWrapper = st.S().
			Display(st.DisplayFlex).
			FlexDirection(st.FlexRow).
			AlignItems(st.AlignCenter).
			Margin(0, 0, 1, 0)

	pageWrap = st.S().
			Display(st.DisplayFlex).
			FlexDirection(st.FlexColumn).
			AlignItems(st.AlignCenter).
			Width(st.Percent(100)).
			Padding(1, 2)

	cardBox = demoutil.CardStyle.Width(st.Cells(52))

	notificationStyle = st.S().
				Margin(0, 0, 1, 0).
				Padding(0, 1).
				Background(demoutil.Mint).
				Foreground(demoutil.InkDark).
				Bold(true).
				TextAlign(st.TextAlignCenter)

	dividerStyle = st.S().
			Width(st.Percent(100)).
			Height(st.Cells(1)).
			Background(demoutil.Line)

	errorStyle       = st.S().Foreground(demoutil.Rose)
	optionLabelStyle = st.S().Margin(0, 0, 0, 1).Foreground(demoutil.White)
	submitBtnStyle   = demoutil.BtnPrimaryStyle.Height(st.Cells(3)).Padding(0, 2).JustifyContent(st.JustifyCenter).AlignItems(st.AlignCenter)
	payloadTitle     = demoutil.LabelStyle
	payloadStyle     = st.S().Foreground(demoutil.Mint).Bold(true)
	placeholderStyle = st.S().Foreground(demoutil.Muted).Italic(true)
)

type ProfileData struct {
	Username    string `json:"username"`
	AccessClass string `json:"access_class"`
	Theme       string `json:"theme"`
	Newsletter  bool   `json:"newsletter"`
}

var App = kx.FC("App", func(_ kx.NoProps) kx.Node {
	notification, setNotification := kx.UseState("")
	hasSubmitted, setHasSubmitted := kx.UseState(false)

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

	return demoutil.Showcase(demoutil.ShowcaseProps{
		IDPrefix: "form",
		Title:    "Create Cyber Profile",
		Subtitle: "Typed validation, selects, radios, checkboxes, and submission payloads",
		Badge:    "KITE / FORM",
	},
		term.Box.Style(pageWrap,
			term.Box.Style(cardBox,
				kx.If(notification() != "", func() kx.Node {
					return term.Box.Style(notificationStyle, kx.Text(notification()))
				}),

				term.Form(term.FormProps{
					Style:    flexCol,
					OnSubmit: f.HandleSubmit(onSubmit),
				},
					term.Box.Style(fieldWrapper,
						term.Span.Style(demoutil.LabelStyle, kx.Text("Username")),
						term.Input(term.InputProps{
							Style:    demoutil.InputStyle,
							Name:     "username",
							Value:    s.Values.Username,
							Disabled: s.IsSubmitting,
						}),
						kx.If(s.Errors["username"] != "", func() kx.Node {
							return term.Span.Style(errorStyle, kx.Text(s.Errors["username"]))
						}),
					),

					term.Box.Style(fieldWrapper,
						term.Span.Style(demoutil.LabelStyle, kx.Text("Access Class")),
						term.Select(term.SelectProps{
							Name:     "access_class",
							Value:    s.Values.AccessClass,
							Disabled: s.IsSubmitting,
							Style:    fullWidth,
						},
							term.Option(term.OptionProps{Text: "Administrator", Value: "admin"}),
							term.Option(term.OptionProps{Text: "Operator", Value: "operator"}),
							term.Option(term.OptionProps{Text: "Infiltrator", Value: "infiltrator"}),
						),
					),

					term.Box.Style(fieldWrapper,
						term.Span.Style(demoutil.LabelStyle, kx.Text("Visual Spectrum")),
						term.RadioGroup(term.RadioGroupProps{
							Value:    s.Values.Theme,
							Disabled: s.IsSubmitting,
							Style:    flexRow,
						},
							term.Box.Style(radioOptionWrapper,
								term.Radio(term.RadioProps{Name: "theme", Value: "emerald"}),
								term.Span.Style(optionLabelStyle, kx.Text("Emerald")),
							),
							term.Box.Style(radioOptionAlign,
								term.Radio(term.RadioProps{Name: "theme", Value: "amber"}),
								term.Span.Style(optionLabelStyle, kx.Text("Amber")),
							),
						),
					),

					term.Box.Style(checkboxWrapper,
						term.Checkbox(term.CheckboxProps{
							Name:     "newsletter",
							Checked:  s.Values.Newsletter,
							Disabled: s.IsSubmitting,
						}),
						term.Span.Style(optionLabelStyle, kx.Text("Subscribe to intel feed")),
					),

					term.Button(term.ButtonProps{
						Type:     "submit",
						Disabled: s.IsSubmitting,
						Style:    submitBtnStyle,
					}, kx.Text(func() string {
						if s.IsSubmitting {
							return "Processing..."
						}
						return "Initialize Profile"
					}())),
				),

				term.Box.Style(dividerStyle),

				term.Box.Style(flexCol,
					term.Span.Style(payloadTitle, kx.Text("Decrypted Transmission Payload:")),
					kx.IfElseFn(hasSubmitted() || s.IsSubmitting,
						func() kx.Node {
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
							return term.Span.Style(payloadStyle, kx.Text(msg))
						},
						func() kx.Node {
							return term.Span.Style(placeholderStyle, kx.Text("Awaiting submission..."))
						},
					),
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

	eng := term.New(b)

	kx.EnableDevMode = true
	root := term.CreateRoot(eng)
	defer root.Unmount()
	root.Render(demoutil.KitexWithExitBar(App(),
		demoutil.H("Tab", "focus"),
		demoutil.H("Ctrl+Shift+C", "pick"),
		demoutil.H("Ctrl+C", "quit"),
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
