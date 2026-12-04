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

type Styles struct {
	Root          st.Style
	Card          st.Style
	Title         st.Style
	BodyText      st.Style
	Input         st.Style
	Status        st.Style
	OverlayCard   st.Style
	MenuTitle     st.Style
	MenuList      st.Style
	MenuRow       st.Style
	MenuRowActive st.Style
	MenuRowIdle   st.Style
	MenuDetail    st.Style
	NoMatch       st.Style
}

var styles = Styles{
	Root: st.S().
		Display(st.DisplayFlex).
		FlexDirection(st.FlexColumn).
		JustifyContent(st.JustifyCenter).
		AlignItems(st.AlignCenter).
		Width(st.Percent(100)).
		Height(st.Percent(100)).
		Background(st.Hex("#11141c")),

	Card: st.S().
		Display(st.DisplayFlex).
		FlexDirection(st.FlexColumn).
		Width(st.Cells(58)).
		Background(st.Hex("#1c202c")).
		Border(st.DoubleBorder().Color(st.Hex("#56658c"))).
		Padding(1, 2),

	Title: st.S().
		Margin(0, 0, 1, 0).
		Foreground(st.Hex("#c9d6ff")).
		Bold(true),

	BodyText: st.S().
		Margin(0, 0, 1, 0).
		Foreground(st.Hex("#96a0be")),

	Input: st.S().
		Width(st.Percent(100)).
		Padding(0, 1).
		Border(st.SingleBorder().Color(st.Hex("#586896"))).
		Background(st.Hex("#141822")).
		Foreground(st.Hex("#ebeeff")),

	Status: st.S().
		Margin(1, 0, 0, 0).
		Foreground(st.Hex("#7bcda5")),

	OverlayCard: st.S().
		Width(st.Cells(42)).
		Padding(0, 1).
		Border(st.SingleBorder().Color(st.Hex("#6c7cab"))).
		Background(st.Hex("#181c26")),

	MenuTitle: st.S().
		Margin(0, 0, 1, 0).
		Foreground(st.Hex("#b0bcdc")).
		Bold(true),

	MenuList: st.S().
		ListStyleType(st.ListStyleNone).
		Margin(0).
		Padding(0),

	MenuRow: st.S().
		Display(st.DisplayFlex).
		FlexDirection(st.FlexColumn).
		Margin(0, 0, 1, 0).
		Padding(0, 1),

	MenuRowActive: st.S().
		Background(st.Hex("#3f5491")).
		Foreground(st.Hex("#f5f8ff")),

	MenuRowIdle: st.S().
		Background(st.Hex("#212634")).
		Foreground(st.Hex("#e2e7f8")),

	MenuDetail: st.S().
		Foreground(st.Hex("#8e97b2")),

	NoMatch: st.S().
		Padding(0, 1).
		Foreground(st.Hex("#c49797")),
}

type suggestion struct {
	Label  string
	Detail string
}

var commandSuggestions = []suggestion{
	{
		Label:  "git status",
		Detail: "Show the current worktree status.",
	},
	{
		Label:  "git switch -c feature/autocomplete",
		Detail: "Create and switch to a new branch.",
	},
	{
		Label:  "go test ./...",
		Detail: "Run the full Go test suite.",
	},
	{
		Label:  "go test ./extras/kitex",
		Detail: "Run the Kitex package tests.",
	},
	{
		Label:  "npm run dev",
		Detail: "Start the local development server.",
	},
	{
		Label:  "docker compose up",
		Detail: "Start the local service stack.",
	},
	{
		Label:  "kubectl get pods",
		Detail: "Inspect the current Kubernetes pods.",
	},
	{
		Label:  "gh pr create",
		Detail: "Open a pull request from the current branch.",
	},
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
	return term.Box.Style(styles.OverlayCard,
		term.Box.Style(styles.MenuTitle, kx.Text("Autocomplete")),
		kx.IfElse(len(filtered) == 0,
			term.Box.Style(styles.NoMatch,
				kx.Text("No matches for the current query."),
			),
			term.UL.Style(styles.MenuList,
				kx.Map(filtered, func(item suggestion, idx int) kx.Node {
					rowStyle := styles.MenuRow.
						Merge(styles.MenuRowIdle).
						When(idx == selectedIndex, styles.MenuRowActive)
					return term.LI(term.LIProps{
						Key:   fmt.Sprintf("%s-%d", item.Label, idx),
						Style: rowStyle,
						OnClick: func(*event.MouseEvent) {
							applySuggestion(item)
						},
					},
						kx.Text(item.Label),
						term.Box.Style(styles.MenuDetail, kx.Text(item.Detail)),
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

	return term.Box.Style(styles.Root,
		term.Box.Style(styles.Card,
			term.Box.Style(styles.Title, kx.Text("Kitex Autocomplete Demo")),
			term.Box.Style(styles.BodyText,
				kx.Text(
					"Type to filter shell-style commands. Press Ctrl+Space "+
						"while the input is focused to open the autocomplete "+
						"menu.",
				),
			),
			term.Input(term.InputProps{
				Ref:         inputRef,
				Value:       getQuery(),
				Placeholder: "Try: git, go, docker, kubectl...",
				Style:       styles.Input,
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

			term.Box.Style(styles.Status, kx.Text(statusText)),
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
		demoutil.H("Up/Down", "move selection"),
		demoutil.H("Enter", "apply suggestion"),
		demoutil.H("Esc", "close menu"),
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
