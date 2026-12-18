package lessons

import (
	"strconv"

	"github.com/masterkeysrd/kite/core/menu"
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/gfx/ui"
	"github.com/masterkeysrd/kite/kitex"
)

type counterWindowStyle struct {
	Home, Away, Score style.Style
}

var counterPage = style.S().Display(style.DisplayFlex).FlexDirection(style.FlexColumn).
	Height(style.Pct(100)).AlignItems(style.AlignCenter).JustifyContent(style.JustifyCenter).
	Color(style.Hex("#ffffff"))

var counterStyle = counterWindowStyle{
	Home:  counterPage.Background(style.Hex("#174c62")),
	Away:  counterPage.Background(style.Hex("#563565")),
	Score: style.S().FontSize(48).FontWeight(style.FontWeightBold),
}

type counterProps struct {
	Team  string
	Style style.Style
}

//snippet:start gfx-windows
var counterWindow = kitex.FC("CounterWindow", func(p counterProps) kitex.Node {
	s := counterStyle
	score, setScore := kitex.UseState(0)
	points := strconv.Itoa(score())
	add := func() {
		setScore(score() + 1)
	}

	reset := func() {
		setScore(0)
	}

	actions := menu.New(
		menu.Item{ID: "add", Label: "Add point", OnClick: add},
		menu.Item{ID: "reset", Label: "Reset", OnClick: reset},
	)

	return ui.ContextMenu.Props(ui.ContextMenuProps{Menu: actions, Style: p.Style},
		kitex.Text(p.Team),
		ui.Text.Style(s.Score,
			kitex.Text(points),
		),
		kitex.Text("Right-click"),
	)
})

//snippet:end
