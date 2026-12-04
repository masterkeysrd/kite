package core

import (
	"time"

	"github.com/masterkeysrd/kite/core/animation"
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/ports/tui/element"
	"github.com/masterkeysrd/kite/ports/tui/style"
	"github.com/masterkeysrd/kite/website/wasm/demo"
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

func WidthTween() dom.Element {
	//snippet:start doc-animation
	from := style.S().Width(style.Cells(8))
	to := style.S().Width(style.Cells(32))

	panel := element.Box("Loading").Style(
		from.
			Background(style.Hex("#0f766e")).
			Foreground(style.Hex("#f8fafc")).
			Bold(true),
	)

	var play *animation.Playback
	replay := func() {
		play.Cancel()
		opts := animation.Options{
			Duration: 1200 * time.Millisecond,
		}
		play = panel.Animate(from, to, opts)
	}

	panel.OnConnect(replay)
	button := element.Button("Replay").
		Style(demo.Default.PrimaryButton).
		OnPress(replay)
	//snippet:end

	return element.Box(panel, button).Style(demo.Default.Column())
}

func ColorTween() dom.Element {
	//snippet:start doc-animation-color
	c := demo.Default.Colors
	label := element.Text("Ready")
	badge := element.Box(label).Style(
		style.S().
			Background(c.AccentSoft).
			Padding(0, 1),
	)

	from := style.S().Background(c.AccentSoft)
	to := style.S().Background(style.Hex("#0f766e"))

	var play *animation.Playback
	replay := element.Button("Replay").Style(demo.Default.Button)
	replay.OnPress(func() {
		play.Cancel()
		label.SetData("Deploying...")

		opts := animation.Options{
			Duration: 1200 * time.Millisecond,
			Easing:   animation.EaseInOutCubic,
			OnComplete: func() {
				label.SetData("Deployment complete")
			},
		}
		play = badge.Animate(from, to, opts)
	})
	//snippet:end

	return element.Box(badge, replay).Style(demo.Default.Column())
}

func GridTrackTween() dom.Element {
	//snippet:start doc-animation-grid
	from := []style.GridTrackSize{style.Cells(7), style.Fr(1)}
	to := []style.GridTrackSize{style.Cells(18), style.Fr(1)}

	sidebar := element.Box("Sidebar").Style(
		style.S().Background(demo.Default.Colors.AccentSoft),
	)
	tracks := style.S().
		Width(style.Cells(30)).
		Display(style.DisplayGrid).
		GridTemplateColumns(from...)

	grid := element.Box(sidebar, element.Box("Content")).Style(tracks)
	toggle := element.Button("Toggle").Style(demo.Default.Button)

	var play *animation.Playback
	toggle.OnPress(func() {
		play.Cancel()
		current := grid.RawStyle().GridTemplateColumnsOpt().Value()
		opts := animation.Options{
			Duration: time.Second,
		}
		play = grid.Animate(
			style.S().GridTemplateColumns(current...),
			style.S().GridTemplateColumns(to...),
			opts,
		)
		from, to = to, from
	})
	//snippet:end

	return element.Box(grid, toggle).Style(demo.Default.Column())
}
