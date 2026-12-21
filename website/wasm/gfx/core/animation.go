package core

import (
	"time"

	"github.com/masterkeysrd/kite/core/animation"
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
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
		Width(style.Pct(28)).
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
		panel     *element.BoxElement
		replayBtn *element.ButtonElement
	)

	root := element.Box(animStyles.Column,
		element.Box(animStyles.Panel, "Loading").
			Ref(&panel),
		element.Button(animStyles.Primary, "Replay").
			Ref(&replayBtn),
	)

	from := style.S().Width(style.Pct(28))
	to := style.S().Width(style.Pct(100))
	var play *animation.Animation

	replayBtn.OnPress(func() {
		if play != nil {
			play.Cancel()
		}
		play = panel.Animate(animation.FromTo(from, to), animation.KeyframeOptions{
			EffectTiming: animation.EffectTiming{
				Duration: 1200 * time.Millisecond,
				Easing:   animation.EaseOutQuad,
				Fill:     animation.FillForwards,
			},
		})
	})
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
		Background(style.Hex("#e3f1f2")).
		Color(style.Hex("#142e37"))
	to := style.S().
		Background(style.Hex("#0f766e")).
		Color(style.White)
	var play *animation.Animation

	replayBtn.OnPress(func() {
		if play != nil {
			play.Cancel()
		}
		badge.SetText("Deploying...")

		play = badge.Animate(animation.FromTo(from, to), animation.KeyframeOptions{
			EffectTiming: animation.EffectTiming{
				Duration: 1200 * time.Millisecond,
				Easing:   animation.EaseInOutCubic,
				Fill:     animation.FillForwards,
			},
		})
		play.AddEventListener(event.EventFinish, func(dom.Event) {
			badge.SetText("Deployment complete")
		})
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
			element.Box(animStyles.Content, "Content"),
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

	var play *animation.Animation

	toggleBtn.OnPress(func() {
		if play != nil {
			play.Cancel()
		}

		host := grid.OwnerDocument().Host()
		if host == nil {
			setWidth(to)
		} else {
			play = animation.New(host, animation.KeyframeEffect[float64]{
				Target:      grid,
				Keyframes:   animation.FromTo(width, to),
				Interpolate: animation.FloatInterpolator,
				Apply:       setWidth,
				Options: animation.KeyframeOptions{
					EffectTiming: animation.EffectTiming{
						Duration: time.Second,
						Fill:     animation.FillForwards,
						Easing:   animation.EaseOutQuad,
					},
				},
			})
		}
		from, to = to, from
	})
	//snippet:end

	return root
}
