package showcase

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
		Name:    "layout",
		Element: GridLayout,
	})
}

type gridPreset struct {
	label string
	left  float32
	right float32
}

var gridStyles = struct {
	section   style.Style
	grid      style.Style
	cpuAccent style.Style
	memAccent style.Style
}{
	section: demo.Default.SectionLabel,
	grid: style.S().
		Display(style.DisplayGrid).
		GridColumnGap(1).
		GridTemplateColumns(style.Fr(1), style.Fr(1)).
		Width(style.Pct(100)).
		Height(style.Cells(7)).
		Margin(0, 0, 1, 0),
	cpuAccent: style.S().
		Foreground(demo.Default.Colors.Accent).
		Bold(true),
	memAccent: demo.Default.StatusSuccess,
}

func GridTile(heading, value, bar string, accent style.Style) *element.BoxElement {
	return element.Box(
		element.Box(heading).Style(demo.Default.MutedText),
		element.Box(value).Style(accent),
		element.Box(bar).Style(accent),
	).Style(demo.Default.Card)
}

func GridLayout() dom.Element {
	cpuTile := GridTile("CPU LOAD", "24%", "████░░░░", gridStyles.cpuAccent)
	memTile := GridTile("MEMORY", "1.4 GB", "██████░░", gridStyles.memAccent)

	grid := element.Box(cpuTile, memTile).Style(gridStyles.grid)

	presets := []gridPreset{
		{label: "Compact", left: 1, right: 3},
		{label: "Split", left: 1, right: 1},
		{label: "Wide", left: 3, right: 1},
	}

	buttons := make([]*element.ButtonElement, len(presets))
	activeIndex := 1
	var play *animation.Animation

	refreshButtons := func() {
		for i, btn := range buttons {
			if i == activeIndex {
				btn.SetStyle(demo.Default.ActiveButton)
			} else {
				btn.SetStyle(demo.Default.Button)
			}
		}
	}

	toolbarItems := make([]any, 0, len(presets))
	for i, p := range presets {
		idx := i
		preset := p
		btn := element.Button(preset.label).OnPress(func() {
			activeIndex = idx
			refreshButtons()

			if play != nil {
				play.CommitStyles()
				play.Cancel()
			}
			current := grid.RawStyle().GridTemplateColumnsOpt().Value()
			from := style.S().GridTemplateColumns(current...)
			to := style.S().GridTemplateColumns(
				style.Fr(preset.left),
				style.Fr(preset.right),
			)
			play = grid.Animate(animation.FromTo(from, to), animation.KeyframeOptions{
				EffectTiming: animation.EffectTiming{
					Duration: 420 * time.Millisecond,
					Easing:   animation.EaseInOutCubic,
					Fill:     animation.FillForwards,
				},
			})
		})

		buttons[idx] = btn
		toolbarItems = append(toolbarItems, btn)
	}
	refreshButtons()

	return element.Box(
		element.Box("CLUSTER MONITOR  ·  CSS GRID").Style(gridStyles.section),
		grid,
		element.Box(toolbarItems...).Style(demo.Default.ButtonRow),
	).Style(demo.Default.Container)
}
