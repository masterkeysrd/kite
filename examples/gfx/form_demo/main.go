package main

import (
	"strings"
	"unicode/utf8"

	"github.com/masterkeysrd/kite/examples/gfx/demoutil"
	"github.com/masterkeysrd/kite/examples/gfx/internal/preview"
	"github.com/masterkeysrd/kite/form"
	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/element"
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/kitex"
)

type Styles struct {
	Page       style.Style
	Card       style.Style
	Eyebrow    style.Style
	Title      style.Style
	FieldLabel style.Style
	Field      style.Style
	Feedback   style.Style
	Submit     style.Style
}

var styles = Styles{
	Page: demoutil.PageStyle,

	Card: demoutil.PanelCardStyle,

	Eyebrow: demoutil.EyebrowStyle,

	Title: demoutil.TitleStyle,

	FieldLabel: style.S().
		FontSize(14).
		FontWeight(style.FontWeightMedium),

	Field: style.S().
		Display(style.DisplayBlock).
		Width(style.Pct(100)).
		Margin(4, 0, 12, 0),

	Feedback: demoutil.MutedStyle.MarginBottom(12),

	Submit: demoutil.PrimaryButtonStyle,
}

type profile struct {
	Name       string
	Passphrase string
}

func validate(p profile) map[string]string {
	errors := make(map[string]string)
	if strings.TrimSpace(p.Name) == "" {
		errors["name"] = "Enter a display name."
	}
	if utf8.RuneCountInString(p.Passphrase) < 8 {
		errors["passphrase"] = "Use at least eight characters."
	}
	return errors
}

type ProfileFieldProps struct {
	ID          string
	Label       string
	Value       string
	Placeholder string
	Password    bool
	Ref         kitex.RefSetter
	OnChange    func(string)
}

var ProfileField = kitex.FC("ProfileField", func(p ProfileFieldProps) kitex.Node {
	return kitex.Fragment(
		gfx.View(gfx.ViewProps{Style: styles.FieldLabel},
			kitex.Text(p.Label),
		),
		gfx.TextInput(gfx.TextInputProps{
			ID:              p.ID,
			Ref:             p.Ref,
			Value:           p.Value,
			Password:        p.Password,
			Placeholder:     p.Placeholder,
			AccessibleLabel: p.Label,
			Style:           styles.Field,
			OnChange:        p.OnChange,
		}),
	)
})

type ProfileActionsProps struct {
	Feedback string
	OnSubmit func()
}

var ProfileActions = kitex.FC("ProfileActions", func(p ProfileActionsProps) kitex.Node {
	return kitex.Fragment(
		gfx.View(gfx.ViewProps{ID: "feedback", Style: styles.Feedback},
			kitex.Text(p.Feedback),
		),
		gfx.Button(gfx.ButtonProps{
			ID:      "save",
			Style:   styles.Submit,
			OnPress: p.OnSubmit,
		}, kitex.Text("Save profile")),
	)
})

var App = kitex.FC("ProfileEditor", func(kitex.NoProps) kitex.Node {
	api := form.Use(form.Options[profile]{
		InitialValues: profile{Name: "Ada"},
		Validate:      validate,
	})
	state := api.State()
	values := state.Values
	name := kitex.UseRef[*element.TextInputElement](nil)
	kitex.UseLayoutEffect(func() {
		if el := name.Current; el != nil {
			el.Focus()
			el.SetSelectionRange(0, len(el.Value().(string)))
		}
	})

	feedback := "Local preview · no credentials are sent."
	if state.SubmitCount > 0 {
		switch {
		case state.Errors["name"] != "":
			feedback = state.Errors["name"]
		case state.Errors["passphrase"] != "":
			feedback = state.Errors["passphrase"]
		default:
			feedback = "Profile saved for " + values.Name + "."
		}
	}

	nameField := ProfileField.Props(ProfileFieldProps{
		ID:          "name",
		Label:       "Display name",
		Ref:         name,
		Value:       values.Name,
		Placeholder: "Your name",
		OnChange: func(value string) {
			p := api.State().Values
			p.Name = value
			api.SetValue(p)
		},
	})
	passphraseField := ProfileField.Props(ProfileFieldProps{
		ID:          "passphrase",
		Label:       "Passphrase",
		Value:       values.Passphrase,
		Password:    true,
		Placeholder: "At least eight characters",
		OnChange: func(value string) {
			p := api.State().Values
			p.Passphrase = value
			api.SetValue(p)
		},
	})

	card := gfx.View(gfx.ViewProps{Style: styles.Card},
		gfx.View(gfx.ViewProps{Style: styles.Eyebrow},
			kitex.Text("WORKSPACE   /   ACCESS"),
		),
		gfx.View(gfx.ViewProps{Style: styles.Title},
			kitex.Text("Your profile"),
		),
		nameField,
		passphraseField,
		ProfileActions.Props(ProfileActionsProps{
			Feedback: feedback,
			OnSubmit: api.Submit,
		}),
	)
	return gfx.View(gfx.ViewProps{Style: styles.Page}, card)
})

func main() {
	preview.Run("Profile editor", 440, 390, App())
}
