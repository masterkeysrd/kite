package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/devtools"
	"github.com/masterkeysrd/kite/examples/term/demoutil"
	kx "github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/kitex/kitexdt"
	"github.com/masterkeysrd/kite/term"
	"github.com/masterkeysrd/kite/term/backend/uv"
	st "github.com/masterkeysrd/kite/term/style"
)

var (
	centerStageStyle = st.S().
				Display(st.DisplayFlex).
				FlexDirection(st.FlexColumn).
				AlignItems(st.AlignCenter).
				Width(st.Percent(100)).
				Padding(2, 2)

	cardWidthStyle = demoutil.CardStyle.Width(st.Cells(60))

	statusStyle = st.S().Foreground(demoutil.Mint)

	overlayCardStyle = st.S().
				Width(st.Cells(46)).
				Padding(1, 1).
				Border(st.RoundedBorder().Color(demoutil.Accent)).
				Background(demoutil.HeaderBg)

	menuTitleStyle = st.S().
			Margin(0, 0, 1, 0).
			Foreground(demoutil.Amber).
			Bold(true)

	menuListStyle = st.S().
			ListStyleType(st.ListStyleNone).
			Margin(0).
			Padding(0)

	menuRowStyle = st.S().
			Display(st.DisplayFlex).
			FlexDirection(st.FlexColumn).
			Margin(0, 0, 1, 0).
			Padding(0, 1)

	menuRowActiveStyle = st.S().
				Background(demoutil.Accent).
				Foreground(demoutil.InkDark).
				Bold(true)

	menuRowIdleStyle = st.S().
				Background(demoutil.CardBg).
				Foreground(demoutil.White)

	menuDetailStyle       = st.S().Foreground(demoutil.Muted)
	menuDetailActiveStyle = st.S().Foreground(demoutil.InkDark)

	noMatchStyle = st.S().
			Padding(0, 1).
			Foreground(demoutil.Rose)
)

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

func AutocompleteMenu(
	filtered []suggestion,
	selectedIndex int,
	applySuggestion func(suggestion),
) kx.Node {
	return term.Box.Style(overlayCardStyle,
		term.Box.Style(menuTitleStyle, kx.Text("Autocomplete")),
		kx.IfElse(len(filtered) == 0,
			term.Box.Style(noMatchStyle,
				kx.Text("No matches for the current query."),
			),
			term.UL.Style(menuListStyle,
				kx.Map(filtered, func(item suggestion, idx int) kx.Node {
					active := idx == selectedIndex
					rowStyle := menuRowStyle.
						Merge(menuRowIdleStyle).
						When(active, menuRowActiveStyle)
					detailStyle := menuDetailStyle.When(active, menuDetailActiveStyle)
					return term.LI(term.LIProps{
						Key:   fmt.Sprintf("%s-%d", item.Label, idx),
						Style: rowStyle,
						OnClick: func(*event.MouseEvent) {
							applySuggestion(item)
						},
					},
						kx.Text(item.Label),
						term.Box.Style(detailStyle, kx.Text(item.Detail)),
					)
				}),
			),
		),
	)
}

var App = kx.FC("App", func(_ kx.NoProps) kx.Node {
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
		return doc != nil && doc.CurrentFocus() == inputRef.Current
	}

	applySuggestion := func(item suggestion) {
		setMenuOpen(false)
		setSelectedIndex(0)
		setQuery(item.Label)
		if inputRef.Current != nil {
			if doc := inputRef.Current.OwnerDocument(); doc != nil {
				doc.Focus(inputRef.Current)
			}
		}
	}

	kx.UseLayoutEffect(func() {
		if inputRef.Current != nil {
			if doc := inputRef.Current.OwnerDocument(); doc != nil {
				doc.Focus(inputRef.Current)
			}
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

	statusText := "Ctrl+Space opens autocomplete for the focused input."
	if len(filtered) > 0 && getMenuOpen() {
		statusText = fmt.Sprintf("Preview: %s", filtered[selectedIndex].Label)
	}

	menu := kx.Empty()
	if getMenuOpen() && inputRef.Current != nil {
		menu = term.Overlay(term.OverlayProps{
			Anchor:    inputRef.Current,
			Placement: geom.PlacementBottom,
			Flip:      true,
			ZIndex:    100,
		}, AutocompleteMenu(filtered, selectedIndex, applySuggestion))
	}

	return demoutil.Showcase(demoutil.ShowcaseProps{
		IDPrefix: "autocomplete",
		Title:    "Kitex Autocomplete Demo",
		Subtitle: "Anchored term.Overlay palette with live command filtering",
		Badge:    "KITE / AUTOCOMPLETE",
	},
		term.Box.Style(centerStageStyle,
			term.Box.Style(cardWidthStyle,
				term.Box.Style(demoutil.HintStyle.Margin(0, 0, 0, 0),
					kx.Text("Type to filter shell commands. Press Ctrl+Space while focused to open the menu."),
				),
				term.Input(term.InputProps{
					Ref:         inputRef,
					Value:       getQuery(),
					Placeholder: "Try: git, go, docker, kubectl...",
					Style:       demoutil.InputStyle,
					OnValueChange: func(val string) {
						if getMenuOpen() {
							setSelectedIndex(0)
						}
						setQuery(val)
					},
					OnKeyDown: func(ke *event.KeyEvent) {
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
					},
				}),
				menu,
				term.Box.Style(statusStyle, kx.Text(statusText)),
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
