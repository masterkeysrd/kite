package main

import (
	"context"
	"errors"
	"fmt"
	"os"

	"github.com/masterkeysrd/kite/devtools"
	"github.com/masterkeysrd/kite/examples/demoutil"
	kx "github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/kitex/kitexdt"
	"github.com/masterkeysrd/kite/ports/tui"
	"github.com/masterkeysrd/kite/ports/tui/backend/uv"
	st "github.com/masterkeysrd/kite/ports/tui/style"
	"github.com/masterkeysrd/kite/x/form"
)

type Styles struct {
	FlexCol            st.Style
	FieldWrapper       st.Style
	FullWidth          st.Style
	FlexRow            st.Style
	RadioOptionWrapper st.Style
	RadioOptionAlign   st.Style
	CheckboxWrapper    st.Style
	Page               st.Style
	Card               st.Style
	Notification       st.Style
	Title              st.Style
	TopDivider         st.Style
	Label              st.Style
	Input              st.Style
	Error              st.Style
	OptionLabel        st.Style
	Submit             st.Style
	BottomDivider      st.Style
	PayloadTitle       st.Style
	Payload            st.Style
	Placeholder        st.Style
}

var styles = Styles{
	FlexCol: st.S().
		Display(st.DisplayFlex).
		FlexDirection(st.FlexColumn),

	FieldWrapper: st.S().
		Display(st.DisplayFlex).
		FlexDirection(st.FlexColumn).
		Margin(0, 0, 1, 0),

	FullWidth: st.S().
		Width(st.Percent(100)),

	FlexRow: st.S().
		Display(st.DisplayFlex).
		FlexDirection(st.FlexRow),

	RadioOptionWrapper: st.S().
		Display(st.DisplayFlex).
		FlexDirection(st.FlexRow).
		AlignItems(st.AlignCenter).
		Margin(0, 2, 0, 0),

	RadioOptionAlign: st.S().
		Display(st.DisplayFlex).
		FlexDirection(st.FlexRow).
		AlignItems(st.AlignCenter),

	CheckboxWrapper: st.S().
		Display(st.DisplayFlex).
		FlexDirection(st.FlexRow).
		AlignItems(st.AlignCenter).
		Margin(0, 0, 1, 0),

	Page: st.S().
		Display(st.DisplayFlex).
		FlexDirection(st.FlexColumn).
		JustifyContent(st.JustifyCenter).
		AlignItems(st.AlignCenter).
		Width(st.Percent(100)).
		Height(st.Percent(100)).
		Background(colBG),

	Card: st.S().
		Display(st.DisplayFlex).
		FlexDirection(st.FlexColumn).
		Width(st.Cells(50)).
		Padding(1, 2).
		Border(st.SingleBorder().Color(colBorder)).
		Background(colCard),

	Notification: st.S().
		Margin(0, 0, 1, 0).
		Padding(0, 1).
		Background(colAccent).
		Foreground(colBG).
		Bold(true).
		TextAlign(st.TextAlignCenter),

	Title: st.S().
		Margin(0, 0, 1, 0).
		Foreground(colText).
		Bold(true).
		TextAlign(st.TextAlignCenter),

	TopDivider: st.S().
		Width(st.Percent(100)).
		Height(st.Cells(1)).
		Margin(0, 0, 1, 0).
		Background(colSeparator),

	Label: st.S().
		Foreground(colLabel),

	Input: st.S().
		Width(st.Percent(100)).
		Padding(0, 1).
		Border(st.SingleBorder().Color(colBorder)).
		Background(colInputBG),

	Error: st.S().
		Foreground(colError),

	OptionLabel: st.S().
		Margin(0, 0, 0, 1).
		Foreground(colText),

	Submit: st.S().
		Display(st.DisplayFlex).
		JustifyContent(st.JustifyCenter).
		AlignItems(st.AlignCenter).
		Height(st.Cells(3)).
		Margin(1, 0, 0, 0).
		Padding(0, 2).
		Border(st.SingleBorder().Color(colBorder)).
		Background(colButtonBG).
		Foreground(colText),

	BottomDivider: st.S().
		Width(st.Percent(100)).
		Height(st.Cells(1)).
		Margin(1, 0, 1, 0).
		Background(colSeparator),

	PayloadTitle: st.S().
		Foreground(colLabel).
		Bold(true),

	Payload: st.S().
		Foreground(colAccent).
		Bold(true),

	Placeholder: st.S().
		Foreground(colLabel).
		Italic(true),
}

var (
	colBG        = st.Hex("#0f1016")
	colCard      = st.Hex("#181a25")
	colBorder    = st.Hex("#353b53")
	colInputBG   = st.Hex("#12131b")
	colLabel     = st.Hex("#939ec3")
	colText      = st.Hex("#dce1f5")
	colAccent    = st.Hex("#4ade80")
	colButtonBG  = st.Hex("#4f46e5")
	colSeparator = st.Hex("#262a3b")
	colError     = st.Hex("#f87171")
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

	return tui.Box.Style(styles.Page,
		tui.Box.Style(styles.Card,
			kx.If(notification() != "", func() kx.Node {
				return tui.Box.Style(styles.Notification,
					kx.Text(notification()),
				)
			}),

			tui.Box.Style(styles.Title,
				kx.Text("   Create Cyber Profile   "),
			),

			tui.Box.Style(styles.TopDivider),

			tui.Form(tui.FormProps{
				Style:    styles.FlexCol,
				OnSubmit: f.HandleSubmit(onSubmit),
			},
				tui.Box.Style(styles.FieldWrapper,
					tui.Span.Style(styles.Label,
						kx.Text("Username"),
					),
					tui.Input(tui.InputProps{
						Style:    styles.Input,
						Name:     "username",
						Value:    s.Values.Username,
						Disabled: s.IsSubmitting,
					}),
					kx.If(s.Errors["username"] != "", func() kx.Node {
						return tui.Span.Style(styles.Error,
							kx.Text(s.Errors["username"]),
						)
					}),
				),

				tui.Box.Style(styles.FieldWrapper,
					tui.Span.Style(styles.Label,
						kx.Text("Access Class"),
					),
					tui.Select(tui.SelectProps{
						Name:     "access_class",
						Value:    s.Values.AccessClass,
						Disabled: s.IsSubmitting,
						Style:    styles.FullWidth,
					},
						tui.Option(tui.OptionProps{
							Text:  "Administrator",
							Value: "admin",
						}),
						tui.Option(tui.OptionProps{
							Text:  "Operator",
							Value: "operator",
						}),
						tui.Option(tui.OptionProps{
							Text:  "Infiltrator",
							Value: "infiltrator",
						}),
					),
				),

				tui.Box.Style(styles.FieldWrapper,
					tui.Span.Style(styles.Label,
						kx.Text("Visual Spectrum"),
					),
					tui.RadioGroup(tui.RadioGroupProps{
						Value:    s.Values.Theme,
						Disabled: s.IsSubmitting,
						Style:    styles.FlexRow,
					},
						tui.Box.Style(styles.RadioOptionWrapper,
							tui.Radio(tui.RadioProps{
								Name:  "theme",
								Value: "emerald",
							}),
							tui.Span.Style(styles.OptionLabel,
								kx.Text("Emerald"),
							),
						),
						tui.Box.Style(styles.RadioOptionAlign,
							tui.Radio(tui.RadioProps{
								Name:  "theme",
								Value: "amber",
							}),
							tui.Span.Style(styles.OptionLabel,
								kx.Text("Amber"),
							),
						),
					),
				),

				tui.Box.Style(styles.CheckboxWrapper,
					tui.Checkbox(tui.CheckboxProps{
						Name:     "newsletter",
						Checked:  s.Values.Newsletter,
						Disabled: s.IsSubmitting,
					}),
					tui.Span.Style(styles.OptionLabel,
						kx.Text("Subscribe to intel feed"),
					),
				),

				tui.Button(tui.ButtonProps{
					Type:     "submit",
					Disabled: s.IsSubmitting,
					Style:    styles.Submit,
				}, kx.Text(func() string {
					if s.IsSubmitting {
						return "Processing..."
					}
					return "Initialize Profile"
				}())),
			),

			tui.Box.Style(styles.BottomDivider),

			tui.Box.Style(styles.FlexCol,
				tui.Span.Style(styles.PayloadTitle,
					kx.Text("Decrypted Transmission Payload:"),
				),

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
						return tui.Span.Style(styles.Payload,
							kx.Text(msg),
						)
					},
					func() kx.Node {
						return tui.Span.Style(styles.Placeholder,
							kx.Text("Awaiting submission..."),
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

	eng := tui.New(b)

	kx.EnableDevMode = true
	root := tui.CreateRoot(eng)
	defer root.Unmount()
	root.Render(demoutil.KitexWithExitBar(App()))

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
