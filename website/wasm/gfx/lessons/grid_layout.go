package lessons

import (
	"time"

	"github.com/masterkeysrd/kite/core/animation"
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/gfx/element"
	"github.com/masterkeysrd/kite/gfx/style"
)

type gridLayoutPreset struct {
	id, label string
	cpuShare  float64
}

const gridLayoutDuration = 420 * time.Millisecond

func gridLayout() dom.Element {
	presets := []gridLayoutPreset{
		{id: "grid-compact", label: "Compact", cpuShare: 1},
		{id: "grid-split", label: "Split", cpuShare: 2},
		{id: "grid-wide", label: "Wide", cpuShare: 3},
	}
	active := 1
	cpuShare := presets[active].cpuShare
	grid := element.Box(
		gridLayoutTile("grid-cpu", "CPU LOAD", "24%", 24, style.Hex("#71d5fd")),
		gridLayoutTile("grid-memory", "MEMORY", "1.4 GB", 58, style.Hex("#91e8ce")),
	).WithID("metrics-grid")

	//snippet:start gfx-layout
	setTracks := func(share float64) {
		cpuShare = share
		grid.SetStyle(gridLayoutTracks.GridTemplateColumns(
			style.Fr(float32(share)),
			style.Fr(float32(4-share)),
		))
	}
	setTracks(cpuShare)

	var play *animation.Animation
	animateTracks := func(target float64) {
		if play != nil {
			play.Cancel()
		}

		host := grid.OwnerDocument().Host()
		if host == nil {
			setTracks(target)
			return
		}

		play = animation.New(host, animation.KeyframeEffect[float64]{
			Target:      grid,
			Keyframes:   animation.FromTo(cpuShare, target),
			Interpolate: animation.FloatInterpolator,
			Apply:       setTracks,
			Options: animation.KeyframeOptions{
				EffectTiming: animation.EffectTiming{
					Duration: gridLayoutDuration,
					Fill:     animation.FillForwards,
					Easing:   animation.EaseInOutCubic,
				},
			},
		})
	}
	//snippet:end

	buttons := make([]*element.ButtonElement, len(presets))
	items := make([]any, len(presets))
	refreshButtons := func() {
		for i, button := range buttons {
			buttonStyle := gridLayoutButton
			if i == active {
				buttonStyle = gridLayoutActiveButton
			}
			button.SetStyle(buttonStyle)
		}
	}
	for i, preset := range presets {
		button := element.Button(preset.label).WithID(preset.id)
		button.OnClick(func(_ *event.MouseEvent) {
			if i == active {
				return
			}
			active = i
			refreshButtons()
			animateTracks(preset.cpuShare)
		})
		buttons[i], items[i] = button, button
	}
	refreshButtons()

	return element.Box(
		element.Box("CLUSTER MONITOR / GRID").Style(gridLayoutHeading),
		grid,
		element.Box(items...).Style(gridLayoutToolbar),
	).Style(gridLayoutPage)
}

func gridLayoutTile(id, label, value string, fill float32, accent style.Color) *element.BoxElement {
	meter := element.Box(
		element.Box().Style(gridLayoutMeter.Width(style.Pct(fill)).Background(accent)),
	).Style(gridLayoutMeter.Background(style.Hex("#304653")))

	return element.Box(
		element.Box(label).Style(gridLayoutHeading),
		element.Box(value).Style(gridLayoutValue.Color(accent)),
		meter,
	).WithID(id).Style(gridLayoutTileStyle)
}

var (
	gridLayoutPage = style.S().
			Display(style.DisplayFlex).
			FlexDirection(style.FlexColumn).
			JustifyContent(style.JustifyCenter).
			Height(style.Pct(100)).
			RowGap(15).
			Padding(28).
			Background(style.Hex("#101820")).
			Color(style.Hex("#edf5f7"))
	gridLayoutTracks = style.S().
				Display(style.DisplayGrid).
				GridColumnGap(12)
	gridLayoutHeading = style.S().
				FontSize(12).
				FontWeight(style.FontWeightBold).
				Color(style.Hex("#9cbbc8"))
	gridLayoutTileStyle = style.S().
				Display(style.DisplayFlex).
				FlexDirection(style.FlexColumn).
				JustifyContent(style.JustifyCenter).
				RowGap(10).
				Height(style.Px(130)).
				Padding(12).
				Background(style.Hex("#172530")).
				Border(style.BorderRounded(1, style.Hex("#304b5a"), 11))
	gridLayoutValue   = style.S().FontSize(21).FontWeight(style.FontWeightBold)
	gridLayoutMeter   = style.S().Height(style.Px(6))
	gridLayoutToolbar = style.S().
				Display(style.DisplayFlex).
				FlexWrap(style.FlexWrapOn).
				Gap(6, 8)
	gridLayoutButton = style.S().
				MinWidth(style.Px(90)).
				Padding(8, 12).
				FontSize(14).
				Cursor(style.CursorPointer).
				Background(style.Hex("#253946")).
				Border(style.BorderRounded(1, style.Hex("#466475"), 7)).
				FocusVisible(&gridLayoutButtonFocus).
				Hover(&gridLayoutButtonHover)
	gridLayoutButtonFocus  = style.S().Border(style.BorderRounded(1, style.Hex("#fae3a1"), 7))
	gridLayoutButtonHover  = style.S().Color(style.Hex("#ffffff"))
	gridLayoutActiveButton = gridLayoutButton.Background(style.Hex("#1a5465"))
)
