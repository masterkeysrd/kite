package core

import (
	"time"

	"github.com/masterkeysrd/kite/core/animation"
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/term/element"
	"github.com/masterkeysrd/kite/term/style"
	"github.com/masterkeysrd/kite/website/wasm/term/demo"
)

func init() {
	demo.Register(demo.Spec{
		Name:    "doc-animation",
		Rows:    5,
		Element: WidthTween,
	})
	demo.Register(demo.Spec{
		Name:    "doc-animation-color",
		Cols:    27,
		Rows:    5,
		Element: ColorTween,
	})
	demo.Register(demo.Spec{
		Name:    "doc-animation-grid",
		Cols:    34,
		Rows:    5,
		Element: GridTrackTween,
	})
}

var animStyles = struct {
	Column    style.Style
	Primary   style.Style
	Button    style.Style
	Panel     style.Style
	Badge     style.Style
	BadgeFrom style.Style
	BadgeTo   style.Style
	Grid      style.Style
	Sidebar   style.Style
}{
	Column:  demo.Default.Column(),
	Primary: demo.Default.PrimaryButton,
	Button:  demo.Default.Button,
	Panel: style.S().
		Width(style.Cells(8)).
		Background(style.Hex("#0f766e")).
		Foreground(style.Hex("#f8fafc")).
		Bold(true),
	Badge: style.S().
		Background(demo.Default.Colors.AccentSoft).
		Padding(0, 1),
	BadgeFrom: style.S().Background(demo.Default.Colors.AccentSoft),
	BadgeTo:   style.S().Background(style.Hex("#0f766e")),
	Grid: style.S().
		Width(style.Cells(30)).
		Display(style.DisplayGrid).
		GridTemplateColumns(style.Cells(7), style.Fr(1)),
	Sidebar: style.S().Background(demo.Default.Colors.AccentSoft),
}

func WidthTween() dom.Element {
	//snippet:start doc-animation
	var (
		panel     *element.BoxElement
		replayBtn *element.ButtonElement
	)

	root := element.Box(animStyles.Column,
		element.Box(animStyles.Panel, "Loading").
			Ref(&panel),
		element.Button(animStyles.Primary, "Replay").
			Ref(&replayBtn),
	)

	from := style.S().Width(style.Cells(8))
	to := style.S().Width(style.Cells(32))
	var play *animation.Playback

	replay := func() {
		play.Cancel()
		play = panel.Animate(from, to, animation.Options{
			Duration: 1200 * time.Millisecond,
		})
	}

	panel.OnConnect(replay)

	replayBtn.OnPress(replay)
	//snippet:end

	return root
}

func ColorTween() dom.Element {
	//snippet:start doc-animation-color
	var (
		badge     *element.BoxElement
		replayBtn *element.ButtonElement
	)

	root := element.Box(animStyles.Column,
		element.Box(animStyles.Badge, "Ready").
			Ref(&badge),
		element.Button(animStyles.Button, "Replay").
			Ref(&replayBtn),
	)

	from := style.S().
		Background(style.Hex("#163a59")).
		Foreground(style.Hex("#e2e8f0"))
	to := style.S().
		Background(style.Hex("#14532d")).
		Foreground(style.Hex("#ffffff"))
	var play *animation.Playback

	replayBtn.OnPress(func() {
		play.Cancel()
		badge.SetText("Deploying...")

		opts := animation.Options{
			Duration: 1200 * time.Millisecond,
			Easing:   animation.EaseInOutCubic,
			OnComplete: func() {
				badge.SetText("Deployment complete")
			},
		}
		play = badge.Animate(from, to, opts)
	})
	//snippet:end

	return root
}

func GridTrackTween() dom.Element {
	//snippet:start doc-animation-grid
	var (
		grid      *element.BoxElement
		toggleBtn *element.ButtonElement
	)

	root := element.Box(animStyles.Column,
		element.Box(animStyles.Grid,
			element.Box(animStyles.Sidebar, "Sidebar"),
			element.Box("Content"),
		).Ref(&grid),
		element.Button(animStyles.Button, "Toggle").
			Ref(&toggleBtn),
	)

	from := []style.GridTrackSize{style.Cells(7), style.Fr(1)}
	to := []style.GridTrackSize{style.Cells(18), style.Fr(1)}
	var play *animation.Playback

	toggleBtn.OnPress(func() {
		play.Cancel()
		current := grid.RawStyle().GridTemplateColumnsOpt().Value()
		play = grid.Animate(
			style.S().GridTemplateColumns(current...),
			style.S().GridTemplateColumns(to...),
			animation.Options{Duration: time.Second},
		)
		from, to = to, from
	})
	//snippet:end

	return root
}
