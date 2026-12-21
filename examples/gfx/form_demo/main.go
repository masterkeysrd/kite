package main

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/examples/gfx/demoutil"
	"github.com/masterkeysrd/kite/examples/gfx/internal/preview"
	"github.com/masterkeysrd/kite/form"
	"github.com/masterkeysrd/kite/gfx/element"
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/gfx/ui"
	"github.com/masterkeysrd/kite/kitex"
)

// ProfileEditorStyle holds the styles of App.
type ProfileEditorStyle struct {
	Page, Card, Eyebrow, Title style.Style
}

var profileEditorStyle = ProfileEditorStyle{
	Page:    demoutil.PageStyle.OverflowY(style.OverflowAuto),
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

	return ui.Box.Style(s.Page,
		ui.Box.Style(s.Card,
			ui.Box.Style(s.Eyebrow,
				kitex.Text("WORKSPACE   /   ACCESS"),
			),
			ui.Box.Style(s.Title,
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
		AccountCard.Props(kitex.NoProps{}),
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
		ui.Box.Style(s.Label,
			kitex.Text(p.Label),
		),
		ui.TextInput(ui.TextInputProps{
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
		ui.Box(ui.BoxProps{ID: "feedback", Style: s.Feedback},
			kitex.Text(p.Feedback),
		),
		ui.Button(ui.ButtonProps{
			ID:      "save",
			Style:   s.Submit,
			OnPress: p.OnSubmit,
		},
			kitex.Text("Save profile"),
		),
	)
})

const (
	// formWindowWidth and formWindowHeight size the preview window so both
	// cards fit without scrolling, in px.
	formWindowWidth  = 440
	formWindowHeight = 800

	// usernameMinLength is the minlength the username field enforces.
	usernameMinLength = "3"

	// reservedNameMessage is the custom validity message of the reserved toggle.
	reservedNameMessage = "That name is reserved."
)

// AccountCardStyle holds the styles of AccountCard.
type AccountCardStyle struct {
	Card, Eyebrow, Title, Note, Field, Row, Action, Readout style.Style
}

var accountCardStyle = newAccountCardStyle()

func newAccountCardStyle() AccountCardStyle {
	valid := style.S().Border(style.BorderRounded(1, demoutil.Success, 7))
	invalid := style.S().Border(style.BorderRounded(1, demoutil.Warning, 7))
	userInvalid := style.S().Border(style.BorderRounded(2, demoutil.Danger, 7))

	return AccountCardStyle{
		Card:    demoutil.PanelCardStyle.MarginTop(16),
		Eyebrow: demoutil.EyebrowStyle,
		Title:   style.S().FontSize(20).FontWeight(style.FontWeightBold),
		Note:    demoutil.MutedStyle.FontSize(12).Margin(4, 0, 12, 0),
		Field: profileFieldStyle.Input.
			Padding(6, 8).
			Border(style.BorderRounded(1, demoutil.Line, 7)).
			Valid(&valid).
			Invalid(&invalid).
			UserInvalid(&userInvalid),
		Row:     demoutil.RowStyle.FlexWrap(style.FlexWrapOn).Margin(0, 0, 8, 0),
		Action:  demoutil.QuietButtonStyle,
		Readout: demoutil.HintStyle.MarginBottom(2),
	}
}

// constraintReading is what AccountCard reads back from its username field.
type constraintReading struct {
	Validity   dom.ValidityState
	Message    string
	Interacted bool
	Invalids   int
	Last       string
}

func (r constraintReading) stateText() string {
	return fmt.Sprintf(
		"ValidityState: valueMissing=%t tooShort=%t customError=%t valid=%t",
		r.Validity.ValueMissing,
		r.Validity.TooShort,
		r.Validity.CustomError,
		r.Validity.Valid(),
	)
}

func (r constraintReading) messageText() string {
	return fmt.Sprintf("ValidationMessage: %q", r.Message)
}

func (r constraintReading) pseudoText() string {
	if r.Validity.Valid() {
		return "Pseudo-state: :valid"
	}

	if r.Interacted {
		return "Pseudo-state: :invalid :user-invalid"
	}

	return "Pseudo-state: :invalid"
}

func (r constraintReading) lastText() string {
	if r.Last == "" {
		return fmt.Sprintf("Last check: none yet (invalid events: %d)", r.Invalids)
	}

	return fmt.Sprintf("Last check: %s (invalid events: %d)", r.Last, r.Invalids)
}

// readConstraints reads the live constraint state of the username field.
func readConstraints(
	field *element.TextInputElement,
	previous constraintReading,
) constraintReading {
	if field == nil {
		return previous
	}

	previous.Validity = field.Validity()
	previous.Message = field.ValidationMessage()
	previous.Interacted = field.UserInteracted()

	return previous
}

// AccountCard validates a required, minlength username with the HTML
// constraint validation API and a custom validity toggle, next to a required
// e-mail field. The username field mirrors its live state below.
var AccountCard = kitex.FC("AccountCard", func(kitex.NoProps) kitex.Node {
	s := accountCardStyle

	username := kitex.UseRef[*element.TextInputElement](nil)
	email := kitex.UseRef[*element.TextInputElement](nil)
	reading, setReading := kitex.UseState(constraintReading{})
	reserved, setReserved := kitex.UseState(false)

	kitex.UseLayoutEffect(func() {
		if field := username.Current; field != nil {
			field.SetAttribute("required", "")
			field.SetAttribute("minlength", usernameMinLength)
			setReading(readConstraints(field, reading()))
		}

		if field := email.Current; field != nil {
			field.SetAttribute("type", "email")
			field.SetAttribute("required", "")
		}
	})

	refresh := func() {
		setReading(readConstraints(username.Current, reading()))
	}

	onChange := func(string) {
		refresh()
	}

	onInvalid := func(event.Event) {
		next := reading()
		next.Invalids++
		setReading(next)
	}

	toggleReserved := func() {
		field := username.Current
		if field == nil {
			return
		}

		message := ""
		if !reserved() {
			message = reservedNameMessage
		}

		field.SetCustomValidity(message)
		setReserved(message != "")
		refresh()
	}

	check := func() {
		field := username.Current
		if field == nil {
			return
		}

		ok := field.CheckValidity()
		next := readConstraints(field, reading())
		next.Last = fmt.Sprintf("CheckValidity() = %t", ok)
		setReading(next)
	}

	report := func() {
		field := username.Current
		if field == nil {
			return
		}

		ok := field.ReportValidity()
		next := readConstraints(field, reading())
		next.Last = fmt.Sprintf("ReportValidity() = %t", ok)
		setReading(next)
	}

	reservedLabel := "Set custom validity"
	if reserved() {
		reservedLabel = "Clear custom validity"
	}

	return ui.Box.Style(s.Card,
		ui.Box.Style(s.Eyebrow,
			kitex.Text("CONSTRAINT VALIDATION"),
		),
		ui.Box.Style(s.Title,
			kitex.Text("Create an account"),
		),
		ui.Box.Style(s.Note,
			kitex.Text("Username is required with minlength 3; e-mail must be valid."),
		),
		ui.TextInput(ui.TextInputProps{
			ID:              "account-username",
			Ref:             username,
			Placeholder:     "Username (3+ characters)",
			AccessibleLabel: "Username",
			Style:           s.Field,
			OnChange:        onChange,
			OnInvalid:       onInvalid,
		}),
		ui.TextInput(ui.TextInputProps{
			ID:              "account-email",
			Ref:             email,
			Placeholder:     "name@example.com",
			AccessibleLabel: "E-mail",
			Style:           s.Field,
		}),
		ui.Box.Style(s.Row,
			ui.Button(ui.ButtonProps{
				ID:      "account-check",
				Style:   s.Action,
				OnPress: check,
			},
				kitex.Text("Check"),
			),
			ui.Button(ui.ButtonProps{
				ID:      "account-report",
				Style:   s.Action,
				OnPress: report,
			},
				kitex.Text("Report"),
			),
			ui.Button(ui.ButtonProps{
				ID:      "account-reserved",
				Style:   s.Action,
				OnPress: toggleReserved,
			},
				kitex.Text(reservedLabel),
			),
		),
		ui.Box(ui.BoxProps{ID: "account-state", Style: s.Readout},
			kitex.Text(reading().stateText()),
		),
		ui.Box(ui.BoxProps{ID: "account-message", Style: s.Readout},
			kitex.Text(reading().messageText()),
		),
		ui.Box(ui.BoxProps{ID: "account-pseudo", Style: s.Readout},
			kitex.Text(reading().pseudoText()),
		),
		ui.Box(ui.BoxProps{ID: "account-last", Style: s.Readout},
			kitex.Text(reading().lastText()),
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
	preview.Run("Profile editor", formWindowWidth, formWindowHeight, App())
}
