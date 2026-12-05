package lessons

import (
	"strings"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/kitex"
)

var (
	signupAccent = style.Hex("#b5adff")
	signupMuted  = style.Hex("#aeb8d2")
	signupFocus  = style.S().Border(style.BorderRounded(1, style.Hex("#ffd28c"), 7))
	signupPage   = style.S().Display(style.DisplayFlex).FlexDirection(style.FlexColumn).
			Gap(style.Gap{Row: 8}).Padding(style.EdgesAll(24)).
			Width(style.Percent(100)).Height(style.Percent(100)).
			Background(style.Hex("#171b2c")).Color(style.Hex("#f2f3ff")).FontSize(14)
	signupInput = style.S().Width(style.Percent(100)).Padding(style.EdgesXY(10, 8)).
			Background(style.Hex("#22283d")).Border(style.BorderRounded(1, style.Hex("#56617d"), 7)).
			Focus(&signupFocus)
	signupButton = style.S().Padding(style.EdgesXY(12, 7)).
			Border(style.BorderRounded(1, style.Hex("#56617d"), 7)).Focus(&signupFocus)
	signupActions = style.S().Display(style.DisplayFlex).AlignItems(style.AlignCenter).
			Gap(style.Gap{Column: 10})
)

func signupForm() kitex.Node { return signupLesson() }

var signupLesson = kitex.FC("GfxSignupForm", func(kitex.NoProps) kitex.Node {
	name, setName := kitex.UseState("")
	notes, setNotes := kitex.UseState(false)
	feedback, setFeedback := kitex.UseState("Ready to enroll. Nothing is sent.")
	feedbackColor, setFeedbackColor := kitex.UseState(signupMuted)

	submit := func() {
		cleanName := strings.TrimSpace(name())
		if cleanName == "" {
			setFeedback("Please enter your name first.")
			setFeedbackColor(style.Hex("#ffbf88"))
			return
		}
		message := "Welcome, " + cleanName + "!"
		if notes() {
			message += " Release notes enabled."
		}
		setFeedback(message)
		setFeedbackColor(style.Hex("#89e6bc"))
	}

	notesLabel := "Release notes: Off"
	notesStyle := signupButton
	if notes() {
		notesLabel = "Release notes: On"
		notesStyle = signupButton.Background(style.Hex("#373156"))
	}

	return gfx.View(gfx.ViewProps{Style: signupPage},
		gfx.View(gfx.ViewProps{Style: style.S().Color(signupAccent).FontSize(12).FontWeight(style.FontWeightBold)},
			kitex.Text("FLIGHT SCHOOL  /  ENROLL")),
		gfx.View(gfx.ViewProps{Style: style.S().FontSize(25).FontWeight(style.FontWeightBold)},
			kitex.Text("Join flight school")),
		gfx.View(gfx.ViewProps{}, kitex.Text("Display name")),
		//snippet:start gfx-forms
		gfx.TextInput(gfx.TextInputProps{
			ID: "signup-name", AccessibleLabel: "Display name", Placeholder: "Your name",
			Style: signupInput, Value: name(), OnChange: setName,
			OnKeyDown: func(e *event.KeyEvent) {
				if e.MatchString("enter") {
					e.PreventDefault()
					submit()
				}
			},
		}),
		gfx.View(gfx.ViewProps{Style: signupActions},
			gfx.Button(gfx.ButtonProps{
				ID: "signup-notes", Style: notesStyle, OnPress: func() { setNotes(!notes()) },
			}, kitex.Text(notesLabel)),
			gfx.Button(gfx.ButtonProps{
				ID: "signup-submit", Style: signupButton.Background(signupAccent).Color(style.Hex("#201936")),
				OnPress: submit,
			}, kitex.Text("Join")),
		),
		//snippet:end
		gfx.View(gfx.ViewProps{ID: "signup-feedback", Role: "status", Style: style.S().Color(feedbackColor())},
			kitex.Text(feedback())),
	)
})
