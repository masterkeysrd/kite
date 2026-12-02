//go:build js && wasm

package main

import (
	"time"

	"github.com/masterkeysrd/kite"
	"github.com/masterkeysrd/kite/animation"
	"github.com/masterkeysrd/kite/element"
	"github.com/masterkeysrd/kite/style"
)

type gridPreset struct {
	label string
	left  float32
	right float32
}

var (
	gridTileBaseStyle = style.S().
				Border(style.SingleBorder().Color(colorBorder)).
				Background(colorCardBg).
				Padding(1, 2)

	cpuAccentStyle = style.S().
			Foreground(colorAccent).
			Bold(true)

	memAccentStyle = style.S().
			Foreground(colorSuccess).
			Bold(true)
)

func buildGridTile(heading, value, bar string, accentStyle style.Style) *element.BoxElement {
	return element.Box(
		element.Box(heading).Style(mutedTextStyle),
		element.Box(value).Style(accentStyle),
		element.Box(bar).Style(accentStyle),
	).Style(gridTileBaseStyle)
}

func buildGridLayout(app *kite.Engine) *element.BoxElement {
	cpuTile := buildGridTile("CPU LOAD", "24%", "████░░░░", cpuAccentStyle)
	memTile := buildGridTile("MEMORY", "1.4 GB", "██████░░", memAccentStyle)

	grid := element.Box(cpuTile, memTile)
	tracks := []style.GridTrackSize{style.Fr(1), style.Fr(1)}

	applyTracks := func(cols []style.GridTrackSize) {
		tracks = cols
		grid.Style(
			style.S().
				Display(style.DisplayGrid).
				GridColumnGap(1).
				GridTemplateColumns(cols...).
				Width(style.Percent(100)).
				Height(style.Cells(7)).
				Margin(0, 0, 1, 0),
		)
	}
	applyTracks(tracks)

	presets := []gridPreset{
		{label: "Compact", left: 1, right: 3},
		{label: "Split", left: 1, right: 1},
		{label: "Wide", left: 3, right: 1},
	}

	buttons := make([]*element.ButtonElement, len(presets))
	activeIndex := 1
	latestAnim := 0

	refreshButtons := func() {
		for i, btn := range buttons {
			if i == activeIndex {
				btn.SetStyle(activeButtonStyle)
			} else {
				btn.SetStyle(buttonStyle)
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

			latestAnim++
			animID := latestAnim
			target := []style.GridTrackSize{
				style.Fr(preset.left),
				style.Fr(preset.right),
			}

			tween := animation.NewTween(
				tracks,
				target,
				420*time.Millisecond,
				animation.EaseInOutCubic,
				animation.InterpolateGridTracks,
				func(cols []style.GridTrackSize) {
					if animID == latestAnim {
						applyTracks(cols)
					}
				},
			)
			app.RegisterAnimation(tween)
		})

		buttons[idx] = btn
		toolbarItems = append(toolbarItems, btn)
	}
	refreshButtons()

	return element.Box(
		element.Box("CLUSTER MONITOR  ·  CSS GRID").Style(sectionLabelStyle),
		grid,
		element.Box(toolbarItems...).Style(buttonRowStyle),
	).Style(demoContainerStyle)
}
