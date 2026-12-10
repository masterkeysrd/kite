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

// AppStyle holds the styles of App.
type AppStyle struct {
	Page         st.Style
	Card         st.Style
	Notification st.Style
	Divider      st.Style
}

var appStyle = AppStyle{
	Page: st.S().
		Display(st.DisplayFlex).
		FlexDirection(st.FlexColumn).
		AlignItems(st.AlignCenter).
		Width(st.Pct(100)).
		Padding(1, 2),
	Card: demoutil.CardStyle.Width(st.Cells(52)),
	Notification: st.S().
		Margin(0, 0, 1, 0).
		Padding(0, 1).
		Background(demoutil.Mint).
		Foreground(demoutil.InkDark).
		Bold(true).
		TextAlign(st.TextAlignCenter),
	Divider: st.S().
		Width(st.Pct(100)).
		Height(st.Cells(1)).
		Background(demoutil.Line),
}

// App is a profile form with typed validation.
var App = kx.FC("App", func(_ kx.NoProps) kx.Node {
	s := appStyle
	notification, setNotification := kx.UseState("")
	hasSubmitted, setHasSubmitted := kx.UseState(false)

	f := form.Use(form.Options[ProfileData]{
		InitialValues: ProfileData{
			Username:    "neo",
			AccessClass: "operator",
			Theme:       "emerald",
			Newsletter:  true,
		},
		Validate: validateProfile,
	})
	fs := f.State()

	onSubmit := func(d ProfileData) error {
		message := fmt.Sprintf("SUCCESS: Profile for '%s' initialized.", d.Username)
		setNotification(message)
		setHasSubmitted(true)

		return nil
	}

	return demoutil.Showcase(demoutil.ShowcaseProps{
		IDPrefix: "form",
		Title:    "Create Cyber Profile",
		Subtitle: "Typed validation, selects, radios, checkboxes, and submission payloads",
		Badge:    "KITE / FORM",
	},
		term.Box.Style(s.Page,
			term.Box.Style(s.Card,
				kx.If(notification() != "", func() kx.Node {
					return term.Box.Style(s.Notification,
						kx.Text(notification()),
					)
				}),
				ProfileForm.Props(ProfileFormProps{
					State:    fs,
					OnSubmit: f.HandleSubmit(onSubmit),
				}),
				term.Box.Style(s.Divider),
				PayloadView.Props(PayloadViewProps{
					State:     fs,
					Submitted: hasSubmitted(),
				}),
			),
		),
	)
})

// ProfileFormStyle holds the styles of ProfileForm.
type ProfileFormStyle struct {
	Form   st.Style
	Submit st.Style
}

var profileFormStyle = ProfileFormStyle{
	Form: st.S().
		Display(st.DisplayFlex).
		FlexDirection(st.FlexColumn),
	Submit: demoutil.BtnPrimaryStyle.
		Height(st.Cells(3)).
		Padding(0, 2).
		JustifyContent(st.JustifyCenter).
		AlignItems(st.AlignCenter),
}

// ProfileFormProps configures ProfileForm.
type ProfileFormProps struct {
	State    form.State[ProfileData]
	OnSubmit func(values map[string]any)
}

// ProfileForm is the profile form with its fields and submit button.
var ProfileForm = kx.FC("ProfileForm", func(p ProfileFormProps) kx.Node {
	s := profileFormStyle
	fs := p.State

	submitLabel := "Initialize Profile"
	if fs.IsSubmitting {
		submitLabel = "Processing..."
	}

	return term.Form(term.FormProps{
		Style:    s.Form,
		OnSubmit: p.OnSubmit,
	},
		UsernameField.Props(UsernameFieldProps{
			Value:    fs.Values.Username,
			Error:    fs.Errors["username"],
			Disabled: fs.IsSubmitting,
		}),
		AccessClassField.Props(AccessClassFieldProps{
			Value:    fs.Values.AccessClass,
			Disabled: fs.IsSubmitting,
		}),
		ThemeField.Props(ThemeFieldProps{
			Value:    fs.Values.Theme,
			Disabled: fs.IsSubmitting,
		}),
		NewsletterField.Props(NewsletterFieldProps{
			Checked:  fs.Values.Newsletter,
			Disabled: fs.IsSubmitting,
		}),
		term.Button(term.ButtonProps{
			Type:     "submit",
			Disabled: fs.IsSubmitting,
			Style:    s.Submit,
		},
			kx.Text(submitLabel),
		),
	)
})

// UsernameFieldStyle holds the styles of UsernameField.
type UsernameFieldStyle struct {
	Field st.Style
	Label st.Style
	Input st.Style
	Error st.Style
}

var usernameFieldStyle = UsernameFieldStyle{
	Field: fieldStyle,
	Label: demoutil.LabelStyle,
	Input: demoutil.InputStyle,
	Error: st.S().Foreground(demoutil.Rose),
}

// UsernameFieldProps configures UsernameField.
type UsernameFieldProps struct {
	Value    string
	Error    string
	Disabled bool
}

// UsernameField is the text input for the profile name, with its error.
var UsernameField = kx.FC("UsernameField", func(p UsernameFieldProps) kx.Node {
	s := usernameFieldStyle

	return term.Box.Style(s.Field,
		term.Span.Style(s.Label,
			kx.Text("Username"),
		),
		term.Input(term.InputProps{
			Style:    s.Input,
			Name:     "username",
			Value:    p.Value,
			Disabled: p.Disabled,
		}),
		kx.If(p.Error != "", func() kx.Node {
			return term.Span.Style(s.Error,
				kx.Text(p.Error),
			)
		}),
	)
})

// AccessClassFieldStyle holds the styles of AccessClassField.
type AccessClassFieldStyle struct {
	Field  st.Style
	Label  st.Style
	Select st.Style
}

var accessClassFieldStyle = AccessClassFieldStyle{
	Field:  fieldStyle,
	Label:  demoutil.LabelStyle,
	Select: st.S().Width(st.Pct(100)),
}

// AccessClassFieldProps configures AccessClassField.
type AccessClassFieldProps struct {
	Value    string
	Disabled bool
}

// AccessClassField is the select for the access class.
var AccessClassField = kx.FC("AccessClassField", func(p AccessClassFieldProps) kx.Node {
	s := accessClassFieldStyle

	return term.Box.Style(s.Field,
		term.Span.Style(s.Label,
			kx.Text("Access Class"),
		),
		term.Select(term.SelectProps{
			Name:     "access_class",
			Value:    p.Value,
			Disabled: p.Disabled,
			Style:    s.Select,
		},
			kx.Map(accessClasses, func(o accessClass, _ int) kx.Node {
				return term.Option(term.OptionProps{
					Key:   o.Value,
					Text:  o.Text,
					Value: o.Value,
				})
			}),
		),
	)
})

// ThemeFieldStyle holds the styles of ThemeField.
type ThemeFieldStyle struct {
	Field  st.Style
	Label  st.Style
	Radios st.Style
	Option st.Style
	Last   st.Style
	Text   st.Style
}

var themeFieldStyle = ThemeFieldStyle{
	Field:  fieldStyle,
	Label:  demoutil.LabelStyle,
	Radios: st.S().Display(st.DisplayFlex).FlexDirection(st.FlexRow),
	Option: st.S().
		Display(st.DisplayFlex).
		FlexDirection(st.FlexRow).
		AlignItems(st.AlignCenter).
		Margin(0, 2, 0, 0),
	Last: st.S().
		Display(st.DisplayFlex).
		FlexDirection(st.FlexRow).
		AlignItems(st.AlignCenter),
	Text: optionLabelStyle,
}

// ThemeFieldProps configures ThemeField.
type ThemeFieldProps struct {
	Value    string
	Disabled bool
}

// ThemeField is the radio group for the visual spectrum.
var ThemeField = kx.FC("ThemeField", func(p ThemeFieldProps) kx.Node {
	s := themeFieldStyle

	return term.Box.Style(s.Field,
		term.Span.Style(s.Label,
			kx.Text("Visual Spectrum"),
		),
		term.RadioGroup(term.RadioGroupProps{
			Value:    p.Value,
			Disabled: p.Disabled,
			Style:    s.Radios,
		},
			term.Box.Style(s.Option,
				term.Radio(term.RadioProps{Name: "theme", Value: "emerald"}),
				term.Span.Style(s.Text,
					kx.Text("Emerald"),
				),
			),
			term.Box.Style(s.Last,
				term.Radio(term.RadioProps{Name: "theme", Value: "amber"}),
				term.Span.Style(s.Text,
					kx.Text("Amber"),
				),
			),
		),
	)
})

// NewsletterFieldStyle holds the styles of NewsletterField.
type NewsletterFieldStyle struct {
	Box  st.Style
	Text st.Style
}

var newsletterFieldStyle = NewsletterFieldStyle{
	Box: st.S().
		Display(st.DisplayFlex).
		FlexDirection(st.FlexRow).
		AlignItems(st.AlignCenter).
		Margin(0, 0, 1, 0),
	Text: optionLabelStyle,
}

// NewsletterFieldProps configures NewsletterField.
type NewsletterFieldProps struct {
	Checked  bool
	Disabled bool
}

// NewsletterField is the checkbox for the intel feed subscription.
var NewsletterField = kx.FC("NewsletterField", func(p NewsletterFieldProps) kx.Node {
	s := newsletterFieldStyle

	return term.Box.Style(s.Box,
		term.Checkbox(term.CheckboxProps{
			Name:     "newsletter",
			Checked:  p.Checked,
			Disabled: p.Disabled,
		}),
		term.Span.Style(s.Text,
			kx.Text("Subscribe to intel feed"),
		),
	)
})

// PayloadViewStyle holds the styles of PayloadView.
type PayloadViewStyle struct {
	Box         st.Style
	Title       st.Style
	Value       st.Style
	Placeholder st.Style
}

var payloadViewStyle = PayloadViewStyle{
	Box:         st.S().Display(st.DisplayFlex).FlexDirection(st.FlexColumn),
	Title:       demoutil.LabelStyle,
	Value:       st.S().Foreground(demoutil.Mint).Bold(true),
	Placeholder: st.S().Foreground(demoutil.Muted).Italic(true),
}

// PayloadViewProps configures PayloadView.
type PayloadViewProps struct {
	State     form.State[ProfileData]
	Submitted bool
}

// PayloadView shows the submission payload once the form was submitted.
var PayloadView = kx.FC("PayloadView", func(p PayloadViewProps) kx.Node {
	s := payloadViewStyle

	return term.Box.Style(s.Box,
		term.Span.Style(s.Title,
			kx.Text("Decrypted Transmission Payload:"),
		),
		kx.IfElseFn(p.Submitted || p.State.IsSubmitting,
			func() kx.Node {
				return term.Span.Style(s.Value,
					kx.Text(payloadText(p.State)),
				)
			},
			func() kx.Node {
				return term.Span.Style(s.Placeholder,
					kx.Text("Awaiting submission..."),
				)
			},
		),
	)
})

// ProfileData is the form model.
type ProfileData struct {
	Username    string `json:"username"`
	AccessClass string `json:"access_class"`
	Theme       string `json:"theme"`
	Newsletter  bool   `json:"newsletter"`
}

type accessClass struct {
	Text  string
	Value string
}

var accessClasses = []accessClass{
	{"Administrator", "admin"},
	{"Operator", "operator"},
	{"Infiltrator", "infiltrator"},
}

var fieldStyle = st.S().
	Display(st.DisplayFlex).
	FlexDirection(st.FlexColumn).
	Margin(0, 0, 1, 0)

var optionLabelStyle = st.S().Margin(0, 0, 0, 1).Foreground(demoutil.White)

func validateProfile(d ProfileData) map[string]string {
	errs := make(map[string]string)
	if len(d.Username) < 3 {
		errs["username"] = "Username must be at least 3 characters."
	}
	return errs
}

func payloadText(fs form.State[ProfileData]) string {
	if fs.IsSubmitting {
		return "Encrypting packet..."
	}
	return fmt.Sprintf(
		"Username: %v | Access: %v | Spectrum: %v | Feed: %v",
		fs.Values.Username,
		fs.Values.AccessClass,
		fs.Values.Theme,
		fs.Values.Newsletter,
	)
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
