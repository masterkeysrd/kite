package core

import (
	"time"

	"github.com/masterkeysrd/kite/core/animation"
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/gfx/element"
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/website/wasm/gfx/demo"
)

func init() {
	demo.Register(demo.Spec{
		Name:    "doc-animation",
		Width:   360,
		Height:  104,
		Element: WidthTween,
	})
	demo.Register(demo.Spec{
		Name:    "doc-animation-color",
		Width:   260,
		Height:  104,
		Element: ColorTween,
	})
	demo.Register(demo.Spec{
		Name:    "doc-animation-grid",
		Width:   340,
		Height:  104,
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
	Content   style.Style
}{
	Column:  demo.Default.Column(),
	Primary: demo.Default.PrimaryButton,
	Button:  demo.Default.Button,
	Panel: style.S().
		Width(style.Percent(28)).
		Padding(6, 10).
		Background(style.Hex("#0f766e")).
		Color(style.White).
		FontWeight(style.FontWeightBold),
	Badge: style.S().
		Background(demo.Default.Colors.AccentSoft).
		Color(demo.Default.Colors.Text).
		Padding(4, 10),
	BadgeFrom: style.S().
		Background(demo.Default.Colors.AccentSoft).
		Color(demo.Default.Colors.Text),
	BadgeTo: style.S().
		Background(style.Hex("#0f766e")).
		Color(style.White),
	Grid: style.S().
		Width(style.Px(300)).
		Display(style.DisplayGrid),
	Sidebar: style.S().
		Background(demo.Default.Colors.AccentSoft).
		Padding(6, 8),
	Content: style.S().
		Background(demo.Default.Colors.CardBg).
		Padding(6, 8),
}

func WidthTween() dom.Element {
	//snippet:start doc-animation
	var (
		panel     *element.ViewElement
		replayBtn *element.ButtonElement
	)

	root := element.View(animStyles.Column,
		element.View(animStyles.Panel, "Loading").
			Ref(&panel),
		element.Button(animStyles.Primary, "Replay").
			Ref(&replayBtn),
	)

	from := style.S().Width(style.Percent(28))
	to := style.S().Width(style.Percent(100))
	var play *animation.Playback

	replayBtn.OnPress(func() {
		play.Cancel()
		play = panel.Animate(from, to, animation.Options{
			Duration: 1200 * time.Millisecond,
		})
	})
	//snippet:end

	return root
}

func ColorTween() dom.Element {
	//snippet:start doc-animation-color
	var (
		badge     *element.ViewElement
		replayBtn *element.ButtonElement
	)

	root := element.View(animStyles.Column,
		element.View(animStyles.Badge, "Ready").
			Ref(&badge),
		element.Button(animStyles.Button, "Replay").
			Ref(&replayBtn),
	)

	from := style.S().
		Background(style.Hex("#e3f1f2")).
		Color(style.Hex("#142e37"))
	to := style.S().
		Background(style.Hex("#0f766e")).
		Color(style.White)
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
		grid      *element.ViewElement
		toggleBtn *element.ButtonElement
	)

	root := element.View(animStyles.Column,
		element.View(animStyles.Grid,
			element.View(animStyles.Sidebar, "Sidebar"),
			element.View(animStyles.Content, "Content"),
		).Ref(&grid),
		element.Button(animStyles.Button, "Toggle").
			Ref(&toggleBtn),
	)

	from, to := 76.0, 180.0
	width := from
	setWidth := func(px float64) {
		width = px
		grid.SetStyle(animStyles.Grid.GridTemplateColumns(
			style.Px(float32(px)), style.Fr(1),
		))
	}
	setWidth(width)

	var play *animation.Playback

	toggleBtn.OnPress(func() {
		play.Cancel()
		host, ok := dom.HostAs[animation.FrameScheduler](grid.OwnerDocument())
		if !ok {
			setWidth(to)
		} else {
			tween := animation.Float(width, to, time.Second, func(px float64) {
				if !grid.IsConnected() {
					play.Cancel()
					return
				}
				setWidth(px)
			})
			play = animation.Play(host, tween)
		}
		from, to = to, from
	})
	//snippet:end

	return root
}
