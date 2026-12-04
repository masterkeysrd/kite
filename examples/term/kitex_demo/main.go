package main

import (
	"context"
	"errors"
	"fmt"
	"image/color"
	"math/rand"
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
	ItemRow       st.Style
	ItemLabel     st.Style
	IncrementBtn  st.Style
	DeleteBtn     st.Style
	AppContainer  st.Style
	AppTitle      st.Style
	Instructions  st.Style
	ActionPanel   st.Style
	AddBtn        st.Style
	ReverseBtn    st.Style
	ShuffleBtn    st.Style
	ListContainer st.Style
}

var styles = Styles{
	ItemRow: st.S().
		Display(st.DisplayFlex).
		FlexDirection(st.FlexRow).
		AlignItems(st.AlignCenter).
		Margin(0, 0, 1, 0).
		Padding(0, 1).
		Border(st.SingleBorder()).
		Background(st.RGB(35, 35, 50)),

	ItemLabel: st.S().
		Width(st.Percent(40)).
		Foreground(st.RGB(220, 220, 230)),

	IncrementBtn: st.S().
		Margin(0, 1).
		Background(st.RGB(60, 120, 220)).
		Foreground(color.White).
		Hover(st.S().
			Background(st.RGB(80, 140, 240))),

	DeleteBtn: st.S().
		Margin(0, 1).
		Background(st.RGB(200, 60, 60)).
		Foreground(color.White).
		Hover(st.S().
			Background(st.RGB(240, 80, 80))),

	AppContainer: st.S().
		Display(st.DisplayFlex).
		FlexDirection(st.FlexColumn).
		Width(st.Percent(100)).
		Height(st.Percent(100)).
		Padding(1, 2).
		Background(st.RGB(20, 20, 30)),

	AppTitle: st.S().
		Margin(0, 0, 1, 0).
		Foreground(st.RGB(90, 140, 255)).
		Bold(true).
		TextAlign(st.TextAlignCenter),

	Instructions: st.S().
		Margin(0, 0, 1, 0).
		Foreground(st.RGB(150, 150, 170)),

	ActionPanel: st.S().
		Display(st.DisplayFlex).
		FlexDirection(st.FlexRow).
		Margin(0, 0, 1, 0),

	AddBtn: st.S().
		Margin(0, 1).
		Background(st.RGB(50, 180, 100)).
		Foreground(color.White).
		Hover(st.S().
			Background(st.RGB(70, 210, 120))),

	ReverseBtn: st.S().
		Margin(0, 1).
		Background(st.RGB(160, 80, 220)).
		Foreground(color.White).
		Hover(st.S().
			Background(st.RGB(190, 100, 250))),

	ShuffleBtn: st.S().
		Margin(0, 1).
		Background(st.RGB(220, 130, 40)).
		Foreground(color.White).
		Hover(st.S().
			Background(st.RGB(250, 160, 60))),

	ListContainer: st.S().
		Display(st.DisplayFlex).
		FlexDirection(st.FlexColumn).
		Padding(1, 1).
		Border(st.DoubleBorder()).
		Background(st.RGB(25, 25, 38)),
}

type ItemData struct {
	Key string
	ID  string
}

type ItemProps struct {
	Key      string
	ID       string
	OnDelete func()
}

var ListItem = kx.FC("ListItem", func(props ItemProps) kx.Node {
	getClicks, setClicks := kx.UseState(0)

	return term.Box.Style(styles.ItemRow,
		term.Span.Style(styles.ItemLabel,
			kx.Textf("Item %s (Clicks: %d)", props.ID, getClicks()),
		),

		term.Button(term.ButtonProps{
			OnPress: func() {
				setClicks.Update(func(n int) int { return n + 1 })
			},
			Style: styles.IncrementBtn,
		}, kx.Text(" +1 ")),

		term.Button(term.ButtonProps{
			OnPress: props.OnDelete,
			Style:   styles.DeleteBtn,
		}, kx.Text(" Delete ")),
	)
})

var App = kx.FC("App", func(_ kx.NoProps) kx.Node {
	getItems, setItems := kx.UseState([]ItemData{
		{
			Key: "1",
			ID:  "A",
		},
		{
			Key: "2",
			ID:  "B",
		},
		{
			Key: "3",
			ID:  "C",
		},
	})
	getNextID, setNextID := kx.UseState(4)

	handleDelete := func(key string) {
		setItems.Update(func(current []ItemData) []ItemData {
			nextItems := make([]ItemData, 0, len(current))
			for _, item := range current {
				if item.Key != key {
					nextItems = append(nextItems, item)
				}
			}
			return nextItems
		})
	}

	renderItem := func(item ItemData, _ int) kx.Node {
		k := item.Key
		return ListItem.Props(ItemProps{
			Key:      k,
			ID:       item.ID,
			OnDelete: func() { handleDelete(k) },
		})
	}

	return term.Box.Style(styles.AppContainer,
		term.Box.Style(styles.AppTitle,
			kx.Text("⚡ Kitex VDOM Reconciler Dashboard ⚡"),
		),

		term.Box.Style(styles.Instructions,
			kx.Text("Click buttons below to Add, Reverse, Shuffle, or edit items."),
		),

		term.Box.Style(styles.ActionPanel,
			term.Button(term.ButtonProps{
				OnPress: func() {
					nid := getNextID()
					label := string(rune('A' + (nid-1)%26))
					if nid > 26 {
						label = fmt.Sprintf("%s%d", label, nid)
					}
					setItems.Update(func(items []ItemData) []ItemData {
						return append(items, ItemData{
							Key: fmt.Sprintf("%d", nid),
							ID:  label,
						})
					})
					setNextID.Update(func(n int) int { return n + 1 })
				},
				Style: styles.AddBtn,
			}, kx.Text(" Add Item ")),

			term.Button(term.ButtonProps{
				OnPress: func() {
					setItems.Update(func(items []ItemData) []ItemData {
						n := len(items)
						reversed := make([]ItemData, n)
						for i, item := range items {
							reversed[n-1-i] = item
						}
						return reversed
					})
				},
				Style: styles.ReverseBtn,
			}, kx.Text(" Reverse List ")),

			term.Button(term.ButtonProps{
				OnPress: func() {
					setItems.Update(func(items []ItemData) []ItemData {
						n := len(items)
						shuffled := make([]ItemData, n)
						copy(shuffled, items)
						rand.Shuffle(n, func(i, j int) {
							shuffled[i], shuffled[j] = shuffled[j], shuffled[i]
						})
						return shuffled
					})
				},
				Style: styles.ShuffleBtn,
			}, kx.Text(" Shuffle List ")),
		),

		term.Box.Style(styles.ListContainer, kx.Map(getItems(), renderItem)),
	)
})

func main() {
	defer demoutil.SetupLogging()()

	b, err := uv.New()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return
	}

	eng := term.New(b, term.WithMouseMode(term.MouseModeTrack))

	kx.EnableDevMode = true
	root := term.CreateRoot(eng)
	defer root.Unmount()
	root.Render(demoutil.KitexWithExitBar(App(),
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
