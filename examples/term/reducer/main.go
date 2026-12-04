package main

import (
	"context"
	"errors"
	"fmt"
	"os"

	"github.com/masterkeysrd/kite/devtools"
	"github.com/masterkeysrd/kite/examples/term/demoutil"
	kx "github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/kitex/kitexdt"
	"github.com/masterkeysrd/kite/term"
	"github.com/masterkeysrd/kite/term/backend/uv"
	st "github.com/masterkeysrd/kite/term/style"
)

type Styles struct {
	FieldRow       st.Style
	RolesContainer st.Style
	ButtonRow      st.Style
	Root           st.Style
	Card           st.Style
	Title          st.Style
	Label          st.Style
	Input          st.Style
	RoleButton     st.Style
	LastRoleButton st.Style
	Submit         st.Style
	Reset          st.Style
	Preview        st.Style
	PreviewTitle   st.Style
	Success        st.Style
	Selected       st.Style
}

var styles = Styles{
	FieldRow: st.S().
		Display(st.DisplayFlex).
		FlexDirection(st.FlexRow).
		AlignItems(st.AlignCenter).
		Width(st.Percent(100)).
		Margin(0, 0, 1, 0),

	RolesContainer: st.S().
		Display(st.DisplayFlex).
		FlexDirection(st.FlexRow).
		Flex(1),

	ButtonRow: st.S().
		Display(st.DisplayFlex).
		FlexDirection(st.FlexRow).
		JustifyContent(st.JustifyCenter).
		Width(st.Percent(100)).
		Margin(1, 0, 1, 0),

	Root: st.S().
		Display(st.DisplayFlex).
		FlexDirection(st.FlexColumn).
		JustifyContent(st.JustifyCenter).
		AlignItems(st.AlignCenter).
		Width(st.Percent(100)).
		Height(st.Percent(100)).
		Padding(1, 2).
		Background(colBG),

	Card: st.S().
		Display(st.DisplayFlex).
		FlexDirection(st.FlexColumn).
		Width(st.Percent(80)).
		Padding(1, 2).
		Border(st.DoubleBorder().Color(colBorder)).
		Background(colCard),

	Title: st.S().
		Margin(0, 0, 1, 0).
		Foreground(colHeader).
		Bold(true).
		TextAlign(st.TextAlignCenter),

	Label: st.S().
		Width(st.Cells(10)).
		Foreground(colText),

	Input: st.S().
		Flex(1).
		Padding(0, 1).
		Border(st.SingleBorder().Color(colBorder)).
		Background(colInput).
		Foreground(colText),

	RoleButton: st.S().
		Margin(0, 1, 0, 0).
		Background(colInput).
		Foreground(colText),

	LastRoleButton: st.S().
		Background(colInput).
		Foreground(colText),

	Submit: st.S().
		Margin(0, 2, 0, 0).
		Background(colButton).
		Foreground(colText),

	Reset: st.S().
		Background(colResetBtn).
		Foreground(colText),

	Preview: st.S().
		Width(st.Percent(100)).
		Padding(1, 1).
		Border(st.SingleBorder().Color(colBorder)).
		Background(colInput),

	PreviewTitle: st.S().
		Margin(0, 0, 1, 0).
		Foreground(colHeader).
		Bold(true),

	Success: st.S().
		Margin(1, 0, 0, 0).
		Foreground(colSuccess).
		Bold(true),

	Selected: st.S().
		Background(colHeader),
}

type FormState struct {
	Name      string
	Email     string
	Role      string
	Submitted bool
}

type Action struct {
	Type  string
	Value string
}

func formReducer(state FormState, action Action) FormState {
	switch action.Type {
	case "SET_NAME":
		state.Name = action.Value
		state.Submitted = false
	case "SET_EMAIL":
		state.Email = action.Value
		state.Submitted = false
	case "SET_ROLE":
		state.Role = action.Value
		state.Submitted = false
	case "SUBMIT":
		state.Submitted = true
	case "RESET":
		state.Name = ""
		state.Email = ""
		state.Role = "Developer"
		state.Submitted = false
	}
	return state
}

var (
	colBG       = st.RGB(20, 20, 30)
	colCard     = st.RGB(30, 30, 45)
	colInput    = st.RGB(40, 40, 60)
	colText     = st.RGB(220, 220, 240)
	colHeader   = st.RGB(120, 140, 255)
	colSuccess  = st.RGB(100, 220, 140)
	colButton   = st.RGB(70, 90, 200)
	colResetBtn = st.RGB(180, 60, 60)
	colBorder   = st.RGB(60, 60, 90)
)

var App = kx.FC("App", func(_ kx.NoProps) kx.Node {
	getState, dispatch := kx.UseReducer(formReducer, FormState{
		Name:      "",
		Email:     "",
		Role:      "Developer",
		Submitted: false,
	})

	state := getState()

	return term.Box.Style(styles.Root,
		term.Box.Style(styles.Card,

			term.Box.Style(styles.Title,
				kx.Text("⚡ Kitex VDOM UseReducer Form Demo ⚡"),
			),

			term.Box.Style(styles.FieldRow,
				term.Span.Style(styles.Label,
					kx.Text("Name: "),
				),
				term.Input(term.InputProps{
					Value: state.Name,
					OnValueChange: func(value string) {
						dispatch(Action{
							Type:  "SET_NAME",
							Value: value,
						})
					},
					Style: styles.Input,
				}),
			),

			term.Box.Style(styles.FieldRow,
				term.Span.Style(styles.Label,
					kx.Text("Email: "),
				),
				term.Input(term.InputProps{
					Value: state.Email,
					OnValueChange: func(value string) {
						dispatch(Action{
							Type:  "SET_EMAIL",
							Value: value,
						})
					},
					Style: styles.Input,
				}),
			),

			term.Box.Style(styles.FieldRow,
				term.Span.Style(styles.Label,
					kx.Text("Role: "),
				),
				term.Box.Style(styles.RolesContainer,
					term.Button(term.ButtonProps{
						OnPress: func() {
							dispatch(Action{
								Type:  "SET_ROLE",
								Value: "Developer",
							})
						},
						Style: styles.RoleButton.When(state.Role == "Developer", styles.Selected),
					}, kx.Text(" Developer ")),
					term.Button(term.ButtonProps{
						OnPress: func() {
							dispatch(Action{
								Type:  "SET_ROLE",
								Value: "Designer",
							})
						},
						Style: styles.RoleButton.When(state.Role == "Designer", styles.Selected),
					}, kx.Text(" Designer ")),
					term.Button(term.ButtonProps{
						OnPress: func() {
							dispatch(Action{
								Type:  "SET_ROLE",
								Value: "Manager",
							})
						},
						Style: styles.LastRoleButton.When(state.Role == "Manager", styles.Selected),
					}, kx.Text(" Manager ")),
				),
			),

			term.Box.Style(styles.ButtonRow,
				term.Button(term.ButtonProps{
					OnPress: func() {
						dispatch(Action{Type: "SUBMIT"})
					},
					Style: styles.Submit,
				}, kx.Text(" SUBMIT ")),
				term.Button(term.ButtonProps{
					OnPress: func() {
						dispatch(Action{Type: "RESET"})
					},
					Style: styles.Reset,
				}, kx.Text(" RESET ")),
			),

			term.Box.Style(styles.Preview,
				term.Box.Style(styles.PreviewTitle,
					kx.Text("State Live Preview:"),
				),
				term.Box(term.BoxProps{}, kx.Textf("Name:  %s", state.Name)),
				term.Box(term.BoxProps{}, kx.Textf("Email: %s", state.Email)),
				term.Box(term.BoxProps{}, kx.Textf("Role:  %s", state.Role)),
				func() kx.Node {
					if state.Submitted {
						return term.Box.Style(styles.Success,
							kx.Text("✓ Form Submitted Successfully!"),
						)
					}
					return nil
				}(),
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
		demoutil.H("q / Ctrl+C", "quit"),
	))

	ctx, cancel := demoutil.ExitContext(context.Background(), eng, "q", "ctrl+c")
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
