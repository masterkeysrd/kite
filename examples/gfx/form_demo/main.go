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

// ProfileEditorStyle holds the styles of App.
type ProfileEditorStyle struct {
	Page, Card, Eyebrow, Title style.Style
}

var profileEditorStyle = ProfileEditorStyle{
	Page:    demoutil.PageStyle,
	Card:    demoutil.PanelCardStyle,
	Eyebrow: demoutil.EyebrowStyle,
	Title:   demoutil.TitleStyle,
}

// App is a profile form with validation and submit feedback.
var App = kitex.FC("ProfileEditor", func(kitex.NoProps) kitex.Node {
	s := profileEditorStyle
	api := form.Use(form.Options[profile]{
		InitialValues: profile{Name: "Ada"},
		Validate:      validate,
	})
	name := kitex.UseRef[*element.TextInputElement](nil)
	kitex.UseLayoutEffect(func() {
		if el := name.Current; el != nil {
			el.Focus()
			el.SetSelectionRange(0, len(el.Value().(string)))
		}
	})

	state := api.State()
	values := state.Values
	feedback := feedbackFor(state)

	setName := func(value string) {
		p := api.State().Values
		p.Name = value
		api.SetValue(p)
	}

	setPassphrase := func(value string) {
		p := api.State().Values
		p.Passphrase = value
		api.SetValue(p)
	}

	return gfx.View.Style(s.Page,
		gfx.View.Style(s.Card,
			gfx.View.Style(s.Eyebrow,
				kitex.Text("WORKSPACE   /   ACCESS"),
			),
			gfx.View.Style(s.Title,
				kitex.Text("Your profile"),
			),
			ProfileField.Props(ProfileFieldProps{
				ID:          "name",
				Label:       "Display name",
				Ref:         name,
				Value:       values.Name,
				Placeholder: "Your name",
				OnChange:    setName,
			}),
			ProfileField.Props(ProfileFieldProps{
				ID:          "passphrase",
				Label:       "Passphrase",
				Value:       values.Passphrase,
				Password:    true,
				Placeholder: "At least eight characters",
				OnChange:    setPassphrase,
			}),
			ProfileActions.Props(ProfileActionsProps{
				Feedback: feedback,
				OnSubmit: api.Submit,
			}),
		),
	)
})

// ProfileFieldStyle holds the styles of ProfileField.
type ProfileFieldStyle struct {
	Label, Input style.Style
}

var profileFieldStyle = ProfileFieldStyle{
	Label: style.S().
		FontSize(14).
		FontWeight(style.FontWeightMedium),

	Input: style.S().
		Display(style.DisplayBlock).
		Width(style.Pct(100)).
		Margin(4, 0, 12, 0),
}

// ProfileFieldProps configures a ProfileField.
type ProfileFieldProps struct {
	ID          string
	Label       string
	Value       string
	Placeholder string
	Password    bool
	Ref         kitex.RefSetter
	OnChange    func(string)
}

// ProfileField is a labelled text input.
var ProfileField = kitex.FC("ProfileField", func(p ProfileFieldProps) kitex.Node {
	s := profileFieldStyle

	return kitex.Fragment(
		gfx.View.Style(s.Label,
			kitex.Text(p.Label),
		),
		gfx.TextInput(gfx.TextInputProps{
			ID:              p.ID,
			Ref:             p.Ref,
			Value:           p.Value,
			Password:        p.Password,
			Placeholder:     p.Placeholder,
			AccessibleLabel: p.Label,
			Style:           s.Input,
			OnChange:        p.OnChange,
		}),
	)
})

// ProfileActionsStyle holds the styles of ProfileActions.
type ProfileActionsStyle struct {
	Feedback, Submit style.Style
}

var profileActionsStyle = ProfileActionsStyle{
	Feedback: demoutil.MutedStyle.MarginBottom(12),
	Submit:   demoutil.PrimaryButtonStyle,
}

// ProfileActionsProps configures ProfileActions.
type ProfileActionsProps struct {
	Feedback string
	OnSubmit func()
}

// ProfileActions shows the form feedback and the save button.
var ProfileActions = kitex.FC("ProfileActions", func(p ProfileActionsProps) kitex.Node {
	s := profileActionsStyle

	return kitex.Fragment(
		gfx.View(gfx.ViewProps{ID: "feedback", Style: s.Feedback},
			kitex.Text(p.Feedback),
		),
		gfx.Button(gfx.ButtonProps{
			ID:      "save",
			Style:   s.Submit,
			OnPress: p.OnSubmit,
		},
			kitex.Text("Save profile"),
		),
	)
})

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

func feedbackFor(state form.State[profile]) string {
	if state.SubmitCount == 0 {
		return "Local preview · no credentials are sent."
	}
	switch {
	case state.Errors["name"] != "":
		return state.Errors["name"]
	case state.Errors["passphrase"] != "":
		return state.Errors["passphrase"]
	default:
		return "Profile saved for " + state.Values.Name + "."
	}
}

func main() {
	preview.Run("Profile editor", 440, 390, App())
}
