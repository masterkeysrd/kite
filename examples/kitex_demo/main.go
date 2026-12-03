package main

import (
	"context"
	"errors"
	"fmt"
	"image/color"
	"math/rand"
	"os"

	"github.com/masterkeysrd/kite"
	"github.com/masterkeysrd/kite/backend/uv"
	"github.com/masterkeysrd/kite/devtools"
	"github.com/masterkeysrd/kite/examples/demoutil"
	"github.com/masterkeysrd/kite/extras/kitex"
	"github.com/masterkeysrd/kite/extras/kitex/kitexdt"
	"github.com/masterkeysrd/kite/style"
)

var (
	itemRowStyle = style.S().
			Display(style.DisplayFlex).
			FlexDirection(style.FlexRow).
			AlignItems(style.AlignCenter).
			Margin(0, 0, 1, 0).
			Padding(0, 1).
			Border(style.SingleBorder()).
			Background(style.RGB(35, 35, 50))

	itemLabelStyle = style.S().
			Width(style.Percent(40)).
			Foreground(style.RGB(220, 220, 230))

	incrementBtnStyle = style.S().
				Margin(0, 1).
				Background(style.RGB(60, 120, 220)).
				Foreground(color.White).
				Hover(style.S().Background(style.RGB(80, 140, 240)))

	deleteBtnStyle = style.S().
			Margin(0, 1).
			Background(style.RGB(200, 60, 60)).
			Foreground(color.White).
			Hover(style.S().Background(style.RGB(240, 80, 80)))

	appContainerStyle = style.S().
				Display(style.DisplayFlex).
				FlexDirection(style.FlexColumn).
				Width(style.Percent(100)).
				Height(style.Percent(100)).
				Padding(1, 2).
				Background(style.RGB(20, 20, 30))

	appTitleStyle = style.S().
			Margin(0, 0, 1, 0).
			Foreground(style.RGB(90, 140, 255)).
			Bold(true).
			TextAlign(style.TextAlignCenter)

	instructionsStyle = style.S().
				Margin(0, 0, 1, 0).
				Foreground(style.RGB(150, 150, 170))

	actionPanelStyle = style.S().
				Display(style.DisplayFlex).
				FlexDirection(style.FlexRow).
				Margin(0, 0, 1, 0)

	addBtnStyle = style.S().
			Margin(0, 1).
			Background(style.RGB(50, 180, 100)).
			Foreground(color.White).
			Hover(style.S().Background(style.RGB(70, 210, 120)))

	reverseBtnStyle = style.S().
			Margin(0, 1).
			Background(style.RGB(160, 80, 220)).
			Foreground(color.White).
			Hover(style.S().Background(style.RGB(190, 100, 250)))

	shuffleBtnStyle = style.S().
			Margin(0, 1).
			Background(style.RGB(220, 130, 40)).
			Foreground(color.White).
			Hover(style.S().Background(style.RGB(250, 160, 60)))

	listContainerStyle = style.S().
				Display(style.DisplayFlex).
				FlexDirection(style.FlexColumn).
				Padding(1, 1).
				Border(style.DoubleBorder()).
				Background(style.RGB(25, 25, 38))
)

type ItemData struct {
	Key string
	ID  string
}

type ItemProps struct {
	Key      string
	ID       string
	OnDelete func()
}

// ListItem is a functional component representing a single row in the list.
// Interactive :hover states are handled natively by the style cascade without
// triggering VDOM re-renders.
var ListItem = kitex.FC("ListItem", func(props ItemProps) kitex.Node {
	getClicks, setClicks := kitex.UseState(0)

	return kitex.Box.Style(
		itemRowStyle,
		kitex.Span.Style(
			itemLabelStyle,
			kitex.Textf("Item %s (Clicks: %d)", props.ID, getClicks()),
		),

		kitex.Button(kitex.ButtonProps{
			OnPress: func() {
				setClicks.Update(func(n int) int { return n + 1 })
			},
			Style: incrementBtnStyle,
		}, kitex.Text(" +1 ")),

		kitex.Button(kitex.ButtonProps{
			OnPress: props.OnDelete,
			Style:   deleteBtnStyle,
		}, kitex.Text(" Delete ")),
	)
})

// App is the root functional component, maintaining list data and IDs.
var App = kitex.FC("App", func(_ kitex.NoProps) kitex.Node {
	getItems, setItems := kitex.UseState([]ItemData{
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
	getNextID, setNextID := kitex.UseState(4)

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

	renderItem := func(item ItemData, _ int) kitex.Node {
		k := item.Key
		return ListItem.Props(ItemProps{
			Key:      k,
			ID:       item.ID,
			OnDelete: func() { handleDelete(k) },
		})
	}

	return kitex.Box.Style(
		appContainerStyle,
		kitex.Box.Style(
			appTitleStyle,
			kitex.Text("⚡ Kitex VDOM Reconciler Dashboard ⚡"),
		),

		kitex.Box.Style(
			instructionsStyle,
			kitex.Text(
				"Click buttons below to Add, Reverse, Shuffle, or edit "+
					"items.",
			),
		),

		kitex.Box.Style(
			actionPanelStyle,
			kitex.Button(kitex.ButtonProps{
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
				Style: addBtnStyle,
			}, kitex.Text(" Add Item ")),

			kitex.Button(kitex.ButtonProps{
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
				Style: reverseBtnStyle,
			}, kitex.Text(" Reverse List ")),

			kitex.Button(kitex.ButtonProps{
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
				Style: shuffleBtnStyle,
			}, kitex.Text(" Shuffle List ")),
		),

		kitex.Box.Style(listContainerStyle, kitex.Map(getItems(), renderItem)),
	)
})

func main() {
	defer demoutil.SetupLogging()()

	b, err := uv.New()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return
	}

	app := kite.New(b, kite.WithMouseMode(kite.MouseModeTrack))

	kitex.EnableDevMode = true
	frame := style.S().
		Display(style.DisplayFlex).
		FlexDirection(style.FlexColumn).
		Width(style.Percent(100)).
		Height(style.Percent(100))
	root := kitex.CreateRoot(app)
	defer root.Unmount()
	root.Render(kitex.Box.Style(
		frame,
		kitex.Box.Style(style.S().Flex(1), App()),
		demoutil.KitexExitBar(
			demoutil.H("q / Ctrl+C", "quit"),
		),
	))

	ctx, cancel := demoutil.ExitContext(context.Background(), app, "q", "ctrl+c")
	defer cancel()

	insp, err := devtools.Install(app, devtools.Options{})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return
	}
	kitexdt.Register(insp)

	if err := app.Run(ctx); err != nil && !errors.Is(err, context.Canceled) {
		fmt.Fprintln(os.Stderr, err)
	}
}
