package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/devtools"
	"github.com/masterkeysrd/kite/examples/term/demoutil"
	kx "github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/kitex/kitexdt"
	"github.com/masterkeysrd/kite/term"
	"github.com/masterkeysrd/kite/term/backend/uv"
	st "github.com/masterkeysrd/kite/term/style"
	"github.com/masterkeysrd/kite/term/ui"
)

// AppStyle holds the styles of App.
type AppStyle struct {
	Stage  st.Style
	Card   st.Style
	Hint   st.Style
	Input  st.Style
	Status st.Style
}

var appStyle = AppStyle{
	Stage: st.S().
		Display(st.DisplayFlex).
		FlexDirection(st.FlexColumn).
		AlignItems(st.AlignCenter).
		Width(st.Pct(100)).
		Padding(2, 2),

	Card:   demoutil.CardStyle.Width(st.Cells(60)),
	Hint:   demoutil.HintStyle.Margin(0, 0, 0, 0),
	Input:  demoutil.InputStyle,
	Status: st.S().Foreground(demoutil.Mint),
}

// App is a command input with an anchored suggestion menu.
var App = kx.FC("App", func(_ kx.NoProps) kx.Node {
	s := appStyle
	inputRef := kx.UseRef[dom.Element](nil)
	getQuery, setQuery := kx.UseState("")
	getMenuOpen, setMenuOpen := kx.UseState(false)
	getSelectedIndex, setSelectedIndex := kx.UseState(0)

	filtered := kx.UseMemo(func() []suggestion {
		query := strings.TrimSpace(strings.ToLower(getQuery()))
		matches := make([]suggestion, 0, len(commandSuggestions))
		for _, item := range commandSuggestions {
			label := strings.ToLower(item.Label)
			detail := strings.ToLower(item.Detail)
			if strings.Contains(label, query) || strings.Contains(detail, query) {
				matches = append(matches, item)
			}
			if len(matches) == 5 {
				break
			}
		}
		return matches
	}, getQuery())

	selectedIndex := clampIndex(getSelectedIndex(), len(filtered))

	isInputFocused := func() bool {
		if inputRef.Current == nil {
			return false
		}
		doc := inputRef.Current.OwnerDocument()

		return doc != nil && doc.IsElementFocused(inputRef.Current)
	}

	applySuggestion := func(item suggestion) {
		setMenuOpen(false)
		setSelectedIndex(0)
		setQuery(item.Label)
		if inputRef.Current != nil {
			inputRef.Current.Focus()
		}
	}

	kx.UseLayoutEffect(func() {
		if inputRef.Current != nil {
			inputRef.Current.Focus()
		}
	})

	kx.UseEffect(func() {
		if !getMenuOpen() {
			return
		}
		if len(filtered) == 0 {
			setSelectedIndex(0)
			return
		}
		if idx := getSelectedIndex(); idx != selectedIndex {
			setSelectedIndex(selectedIndex)
		}
	}, getMenuOpen(), len(filtered), getSelectedIndex(), selectedIndex)

	changeQuery := func(val string) {
		if getMenuOpen() {
			setSelectedIndex(0)
		}

		setQuery(val)
	}

	onKeyDown := func(ke *event.KeyEvent) {
		if !isInputFocused() {
			return
		}

		switch {
		case ke.MatchString("ctrl+space"):
			setMenuOpen(!getMenuOpen())
			setSelectedIndex(0)
			ke.PreventDefault()
			ke.StopPropagation()
		case getMenuOpen() && ke.MatchString("escape"):
			setMenuOpen(false)
			ke.PreventDefault()
			ke.StopPropagation()
		case getMenuOpen() && len(filtered) > 0 && ke.MatchString("down"):
			setSelectedIndex((selectedIndex + 1) % len(filtered))
			ke.PreventDefault()
			ke.StopPropagation()
		case getMenuOpen() && len(filtered) > 0 && ke.MatchString("up"):
			next := selectedIndex - 1
			if next < 0 {
				next = len(filtered) - 1
			}
			setSelectedIndex(next)
			ke.PreventDefault()
			ke.StopPropagation()
		case getMenuOpen() && len(filtered) > 0 && ke.MatchString("enter"):
			applySuggestion(filtered[selectedIndex])
			ke.PreventDefault()
			ke.StopPropagation()
		}
	}

	statusText := "Ctrl+Space opens autocomplete for the focused input."
	if len(filtered) > 0 && getMenuOpen() {
		statusText = fmt.Sprintf("Preview: %s", filtered[selectedIndex].Label)
	}

	showMenu := getMenuOpen() && inputRef.Current != nil

	return demoutil.Showcase(demoutil.ShowcaseProps{
		IDPrefix: "autocomplete",
		Title:    "Kitex Autocomplete Demo",
		Subtitle: "Anchored popover palette with live command filtering",
		Badge:    "KITE / AUTOCOMPLETE",
	},
		ui.Box.Style(s.Stage,
			ui.Box.Style(s.Card,
				ui.Box.Style(s.Hint,
					kx.Text("Type to filter shell commands. "+
						"Press Ctrl+Space while focused to open the menu."),
				),
				ui.Input(ui.InputProps{
					Ref:           inputRef,
					Value:         getQuery(),
					Placeholder:   "Try: git, go, docker, kubectl...",
					Style:         s.Input,
					OnValueChange: changeQuery,
					OnKeyDown:     onKeyDown,
				}),
				kx.If(showMenu, func() kx.Node {
					return AutocompletePopover.Props(AutocompletePopoverProps{
						Anchor:   inputRef.Current,
						Items:    filtered,
						Selected: selectedIndex,
						OnPick:   applySuggestion,
					})
				}),
				ui.Box.Style(s.Status,
					kx.Text(statusText),
				),
			),
		),
	)
})

// AutocompletePopoverStyle holds the styles of AutocompletePopover.
type AutocompletePopoverStyle struct {
	Popover st.Style
}

var autocompletePopoverStyle = AutocompletePopoverStyle{
	Popover: st.S().
		Display(st.DisplayInlineBlock).
		PositionArea(st.PositionAreaBottomStart).
		PositionTryFallbacks(st.AnchorFallbackFlipBlock),
}

// AutocompletePopoverProps configures AutocompletePopover.
type AutocompletePopoverProps struct {
	Anchor   dom.Element
	Items    []suggestion
	Selected int
	OnPick   func(suggestion)
}

// AutocompletePopover shows the suggestions below the input, flipping above
// it when space runs out.
var AutocompletePopover = kx.FC("AutocompletePopover", func(p AutocompletePopoverProps) kx.Node {
	s := autocompletePopoverStyle
	popover := kx.UseRef[dom.Element](nil)

	kx.UseLayoutEffect(func() {
		if popover.Current != nil {
			_ = popover.Current.ShowPopover(dom.PopoverOptions{Source: p.Anchor})
		}
	})

	return ui.Box(ui.BoxProps{
		Ref:     popover,
		Popover: dom.PopoverManual,
		Style:   s.Popover,
	},
		AutocompleteMenu.Props(AutocompleteMenuProps{
			Items:    p.Items,
			Selected: p.Selected,
			OnPick:   p.OnPick,
		}),
	)
})

// AutocompleteMenuStyle holds the styles of AutocompleteMenu.
type AutocompleteMenuStyle struct {
	Card         st.Style
	Title        st.Style
	NoMatch      st.Style
	List         st.Style
	Row          st.Style
	RowIdle      st.Style
	RowActive    st.Style
	Detail       st.Style
	DetailActive st.Style
}

var autocompleteMenuStyle = AutocompleteMenuStyle{
	Card: st.S().
		Width(st.Cells(46)).
		Padding(1, 1).
		Border(st.RoundedBorder().Color(demoutil.Accent)).
		Background(demoutil.HeaderBg),

	Title: st.S().
		Margin(0, 0, 1, 0).
		Foreground(demoutil.Amber).
		Bold(true),

	NoMatch: st.S().
		Padding(0, 1).
		Foreground(demoutil.Rose),

	List: st.S().
		ListStyleType(st.ListStyleNone).
		Margin(0).
		Padding(0),

	Row: st.S().
		Display(st.DisplayFlex).
		FlexDirection(st.FlexColumn).
		Margin(0, 0, 1, 0).
		Padding(0, 1),

	RowIdle: st.S().
		Background(demoutil.CardBg).
		Foreground(demoutil.White),

	RowActive: st.S().
		Background(demoutil.Accent).
		Foreground(demoutil.InkDark).
		Bold(true),

	Detail:       st.S().Foreground(demoutil.Muted),
	DetailActive: st.S().Foreground(demoutil.InkDark),
}

// AutocompleteMenuProps configures AutocompleteMenu.
type AutocompleteMenuProps struct {
	Items    []suggestion
	Selected int
	OnPick   func(suggestion)
}

// AutocompleteMenu lists suggestions and highlights the selected one.
var AutocompleteMenu = kx.FC("AutocompleteMenu", func(p AutocompleteMenuProps) kx.Node {
	s := autocompleteMenuStyle

	return ui.Box.Style(s.Card,
		ui.Box.Style(s.Title,
			kx.Text("Autocomplete"),
		),
		kx.IfElse(len(p.Items) == 0,
			ui.Box.Style(s.NoMatch,
				kx.Text("No matches for the current query."),
			),
			ui.UL.Style(s.List,
				kx.Map(p.Items, func(item suggestion, idx int) kx.Node {
					active := idx == p.Selected
					return ui.LI(ui.LIProps{
						Key:   fmt.Sprintf("%s-%d", item.Label, idx),
						Style: s.Row.Merge(s.RowIdle).When(active, s.RowActive),
						OnClick: func(*event.MouseEvent) {
							p.OnPick(item)
						},
					},
						kx.Text(item.Label),
						ui.Box.Style(s.Detail.When(active, s.DetailActive),
							kx.Text(item.Detail),
						),
					)
				}),
			),
		),
	)
})

type suggestion struct {
	Label  string
	Detail string
}

var commandSuggestions = []suggestion{
	{Label: "git status", Detail: "Show the current worktree status."},
	{Label: "git switch -c feature/autocomplete", Detail: "Create and switch to a new branch."},
	{Label: "go test ./...", Detail: "Run the full Go test suite."},
	{Label: "go test ./kitex", Detail: "Run the Kitex package tests."},
	{Label: "npm run dev", Detail: "Start the local development server."},
	{Label: "docker compose up", Detail: "Start the local service stack."},
	{Label: "kubectl get pods", Detail: "Inspect the current Kubernetes pods."},
	{Label: "gh pr create", Detail: "Open a pull request from the current branch."},
}

func clampIndex(idx, length int) int {
	if length <= 0 {
		return 0
	}
	if idx < 0 {
		return 0
	}
	if idx >= length {
		return length - 1
	}
	return idx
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
	root.Render(demoutil.KitexWithExitBar(App(),
		demoutil.H("Ctrl+Space", "open menu"),
		demoutil.H("Up/Down", "move"),
		demoutil.H("Enter", "apply"),
		demoutil.H("Esc", "close"),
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
