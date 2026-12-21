package main

import (
	"fmt"
	"time"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/examples/gfx/demoutil"
	"github.com/masterkeysrd/kite/examples/gfx/internal/preview"
	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/gfx/ui"
	"github.com/masterkeysrd/kite/kitex"
)

// App is the styling showcase: one tab per compositing or styling feature.
var App = kitex.FC("StylingShowcase", func(kitex.NoProps) kitex.Node {
	active, setActive := kitex.UseState("opacity")

	cur := sectionFor(active())

	return demoutil.Showcase.Props(demoutil.ShowcaseProps{
		Brand:        "Styling",
		SidebarWidth: 204,
		Hint: "Six live tabs for RGBA opacity, GPU BackdropFilter, MixBlendMode, " +
			"Overlays, Themes, and Motion.",
		Items:    sections,
		ActiveID: cur.ID,
		OnSelect: setActive,
		Title:    cur.Title,
		Summary:  cur.Summary,
	}, tabs[cur.ID]())
})

// OpacityTabStyle holds the styles for OpacityTab.
type OpacityTabStyle struct {
	Panel style.Style
}

var opacityTabStyle = OpacityTabStyle{Panel: panelStyle}

// OpacityTab shows RGBA blending, a subtree opacity ladder and a scrim preview.
var OpacityTab = kitex.FC("OpacityTab", func(kitex.NoProps) kitex.Node {
	s := opacityTabStyle

	return ui.Box(ui.BoxProps{ID: "panel-opacity", Style: s.Panel},
		AlphaCard(),
		LadderCard(),
	)
})

// AlphaCardStyle holds the styles for AlphaCard.
type AlphaCardStyle struct {
	BandStage style.Style
}

var alphaCardStyle = AlphaCardStyle{
	BandStage: demoutil.StageStyle.
		Display(style.DisplayFlex).
		FlexDirection(style.FlexColumn).
		RowGap(6),
}

// AlphaCard lets you pick an alpha and a tint, and preview them as a scrim.
var AlphaCard = kitex.FC("AlphaCard", func(kitex.NoProps) kitex.Node {
	s := alphaCardStyle

	alpha, setAlpha := kitex.UseState(140)
	tint, setTint := kitex.UseState("white")
	scrimOpen, setScrimOpen := kitex.UseState(false)

	r, g, b, scrimFg := scrimTint(tint(), alpha())
	scrimColor := style.RGBA(r, g, b, uint8(alpha()))
	opacityVal := float32(alpha()) / 255.0

	openScrim := func() {
		setScrimOpen(true)
	}

	closeScrim := func() {
		setScrimOpen(false)
	}

	return kitex.Fragment(
		StudioCard.Props(studioCardProps{
			Title: "RGBA Color Blending & Scrim Tints",
			Aside: Note.Props(noteProps{ID: "opacity-status"},
				kitex.Textf("Alpha: %d/255 · Opacity: %.2f", alpha(), opacityVal),
			),
			Below: Controls(
				ControlLabel.Props(controlLabelProps{Text: "Alpha:"}),
				ChipRow.Props(chipRowProps{
					Chips: chipsFor(alphaOptions, alpha(), setAlpha),
				}),
				ControlLabel.Props(controlLabelProps{Text: "Tint:"}),
				ChipRow.Props(chipRowProps{
					Chips: chipsFor(tintOptions, tint(), setTint),
				}),
				demoutil.Chip.Props(demoutil.ChipProps{
					Key:     "op-scrim-open",
					ID:      "op-scrim-open",
					Label:   "Preview Scrim",
					Active:  scrimOpen(),
					OnPress: openScrim,
				}),
			),
		},
			ui.Box.Style(s.BandStage,
				kitex.Map(colorBands, func(band colorBand, _ int) kitex.Node {
					return ColorBandRow.Props(colorBandRowProps{
						Key:     band.id,
						Band:    band,
						Scrim:   scrimColor,
						ScrimFg: scrimFg,
						Alpha:   alpha(),
						Opacity: opacityVal,
					})
				}),
			),
		),
		kitex.If(scrimOpen(), func() kitex.Node {
			return ScrimDialog.Props(scrimDialogProps{
				Color:   scrimColor,
				Label:   fmt.Sprintf("Backdrop: RGBA(%d, %d, %d, %d)", r, g, b, alpha()),
				OnClose: closeScrim,
			})
		}),
	)
})

// ScrimDialogStyle holds the styles for ScrimDialog.
type ScrimDialogStyle struct {
	Panel style.Style
	Title style.Style
	Body  style.Style
}

var scrimDialogStyle = ScrimDialogStyle{
	Panel: demoutil.PanelCardStyle.Width(style.Px(340)).Padding(20),
	Title: style.S().FontSize(16).FontWeight(style.FontWeightBold),
	Body:  style.S().FontSize(12).Color(demoutil.Muted).Margin(6, 0, 14, 0),
}

type scrimDialogProps struct {
	Color   style.Color
	Label   string
	OnClose func()
}

// ScrimDialog previews a dialog whose scrim uses the chosen translucent color.
var ScrimDialog = kitex.FC("ScrimDialog", func(p scrimDialogProps) kitex.Node {
	s := scrimDialogStyle

	handleClose := func(event.Event) {
		p.OnClose()
	}

	return ui.Dialog(ui.DialogProps{
		ID:              "opacity-scrim-dialog",
		AccessibleLabel: "Translucent backdrop preview",
		Style:           style.S().Background(p.Color),
		Open:            true,
		Modal:           true,
		ClosedBy:        dom.DialogClosedByAny,
		OnClose:         handleClose,
	},
		ui.Box.Style(s.Panel,
			ui.Box.Style(s.Title,
				kitex.Text("Translucent Scrim Overlay"),
			),
			ui.Box.Style(s.Body,
				kitex.Text(p.Label),
			),
			ui.Button(ui.ButtonProps{
				ID:      "op-scrim-close",
				Style:   demoutil.ChipActiveStyle,
				OnPress: p.OnClose,
			},
				kitex.Text("Close"),
			),
		),
	)
})

// ColorBandRowStyle holds the styles for ColorBandRow.
type ColorBandRowStyle struct {
	Row    style.Style
	Label  style.Style
	Plain  style.Style
	Boxed  style.Style
	Sample style.Style
}

var colorBandRowStyle = newColorBandRowStyle()

func newColorBandRowStyle() ColorBandRowStyle {
	plain := style.S().
		Flex(1, 1, style.Px(0)).
		Padding(5, 10).
		FontSize(12).
		FontWeight(style.FontWeightBold)
	boxed := plain.Border(style.BorderRounded(0, style.Transparent, 5))

	return ColorBandRowStyle{
		Row: style.S().
			Display(style.DisplayFlex).
			AlignItems(style.AlignCenter).
			Width(style.Pct(100)).
			Padding(8, 12).
			ColumnGap(10).
			Border(style.BorderRounded(0, style.Transparent, 6)),
		Label: style.S().
			Width(style.Px(100)).
			FontSize(12).
			FontWeight(style.FontWeightBold),
		Plain:  plain,
		Boxed:  boxed,
		Sample: boxed.Background(style.Hex("#1e1b4b")).Color(demoutil.White),
	}
}

type colorBandRowProps struct {
	Key     string
	Band    colorBand
	Scrim   style.Color
	ScrimFg style.Color
	Alpha   int
	Opacity float32
}

// ColorBandRow shows a color band with background, foreground and opacity probes.
var ColorBandRow = kitex.FC("ColorBandRow", func(p colorBandRowProps) kitex.Node {
	s := colorBandRowStyle

	return ui.Box(ui.BoxProps{
		Key:   p.Band.id,
		ID:    p.Band.id,
		Style: s.Row.Background(p.Band.bg).Color(p.Band.fg),
	},
		ui.Box.Style(s.Label,
			kitex.Text(p.Band.label),
		),
		ui.Box.Style(s.Boxed.Background(p.Scrim).Color(p.ScrimFg),
			kitex.Textf("Bg RGBA(%d)", p.Alpha),
		),
		ui.Box.Style(s.Plain.Color(p.Scrim),
			kitex.Textf("Fg RGBA(%d)", p.Alpha),
		),
		ui.Box.Style(s.Sample.Opacity(p.Opacity),
			kitex.Textf("Opacity(%.2f)", p.Opacity),
		),
	)
})

// LadderCardStyle holds the styles for LadderCard.
type LadderCardStyle struct {
	StepStage style.Style
	SwatchRow style.Style
}

var ladderCardStyle = LadderCardStyle{
	StepStage: demoutil.StageStyle.
		Display(style.DisplayFlex).
		ColumnGap(10),
	SwatchRow: style.S().Display(style.DisplayFlex).ColumnGap(8),
}

// LadderCard shows a subtree opacity ladder and buttons that lighten on hover.
var LadderCard = kitex.FC("LadderCard", func(kitex.NoProps) kitex.Node {
	s := ladderCardStyle

	return StudioCard.Props(studioCardProps{Title: "Subtree Opacity Ladder & Hover Alpha"},
		ui.Box.Style(s.StepStage,
			kitex.Map(opacitySteps, func(step opacityStepProps, _ int) kitex.Node {
				return OpacityStep.Props(step)
			}),
		),
		ui.Box.Style(s.SwatchRow,
			kitex.Map(hoverSwatches, func(sw hoverSwatchProps, _ int) kitex.Node {
				return HoverSwatch.Props(sw)
			}),
		),
	)
})

// OpacityStepStyle holds the styles for OpacityStep.
type OpacityStepStyle struct {
	Card  style.Style
	Title style.Style
	Badge style.Style
}

var opacityStepStyle = OpacityStepStyle{
	Card: style.S().
		Flex(1, 1, style.Px(0)).
		Padding(10).
		Background(demoutil.Accent).
		Color(demoutil.White).
		Border(style.BorderRounded(1, demoutil.Amber, 8)),
	Title: style.S().FontSize(12).FontWeight(style.FontWeightBold),
	Badge: style.S().
		MarginTop(6).
		Padding(3, 6).
		Background(style.RGBA(255, 255, 255, 45)).
		FontSize(11).
		Border(style.BorderRounded(0, style.Transparent, 4)),
}

type opacityStepProps struct {
	ID      string
	Title   string
	Badge   string
	Opacity float32
}

// OpacityStep is one rung of the subtree opacity ladder.
var OpacityStep = kitex.FC("OpacityStep", func(p opacityStepProps) kitex.Node {
	s := opacityStepStyle

	return ui.Box(ui.BoxProps{ID: p.ID, Style: s.Card.Opacity(p.Opacity)},
		ui.Box.Style(s.Title,
			kitex.Text(p.Title),
		),
		ui.Box.Style(s.Badge,
			kitex.Text(p.Badge),
		),
	)
})

// HoverSwatchStyle holds the styles for HoverSwatch.
type HoverSwatchStyle struct {
	Button style.Style
}

var hoverSwatchStyle = newHoverSwatchStyle()

func newHoverSwatchStyle() HoverSwatchStyle {
	hoverTint := style.S().Background(style.RGBA(255, 255, 255, 65))

	return HoverSwatchStyle{
		Button: style.S().
			Flex(1, 1, style.Px(0)).
			Padding(8, 10).
			Color(demoutil.White).
			FontSize(12).
			FontWeight(style.FontWeightBold).
			Border(style.BorderRounded(1, style.RGBA(255, 255, 255, 70), 6)).
			Hover(&hoverTint),
	}
}

type hoverSwatchProps struct {
	Label string
	Color style.Color
}

// HoverSwatch is a colored button that lightens on hover.
var HoverSwatch = kitex.FC("HoverSwatch", func(p hoverSwatchProps) kitex.Node {
	s := hoverSwatchStyle

	return ui.Button.Style(s.Button.Background(p.Color),
		kitex.Text(p.Label),
	)
})

// FiltersBlendTabStyle holds the styles for FiltersBlendTab.
type FiltersBlendTabStyle struct {
	Panel style.Style
}

var filtersBlendTabStyle = FiltersBlendTabStyle{Panel: panelStyle}

// FiltersBlendTab shows BackdropFilter presets and MixBlendMode samples.
var FiltersBlendTab = kitex.FC("FiltersBlendTab", func(kitex.NoProps) kitex.Node {
	s := filtersBlendTabStyle

	return ui.Box(ui.BoxProps{ID: "panel-filters", Style: s.Panel},
		FilterCard(),
		BlendCard(),
	)
})

// FilterCardStyle holds the styles for FilterCard.
type FilterCardStyle struct {
	Stage      style.Style
	Stripes    style.Style
	Glass      style.Style
	GlassTitle style.Style
	GlassNote  style.Style
}

var filterCardStyle = FilterCardStyle{
	Stage: demoutil.StageStyle.
		Display(style.DisplayFlex).
		FlexDirection(style.FlexColumn).
		AlignItems(style.AlignCenter).
		Height(style.Px(140)).
		OverflowY(style.OverflowHidden).
		OverflowX(style.OverflowHidden),
	Stripes: style.S().
		Display(style.DisplayFlex).
		Width(style.Pct(100)).
		ColumnGap(8),
	Glass: style.S().
		Width(style.Px(290)).
		Padding(14, 16).
		Color(demoutil.Ink).
		Border(style.BorderRounded(1, style.RGBA(255, 255, 255, 195), 12)).
		BoxShadow(style.BoxShadow{OffsetY: 4, Blur: 14, Color: style.RGBA(17, 38, 45, 45)}).
		Transform(style.Translate(style.Px(0), style.Px(-74))),
	GlassTitle: style.S().FontSize(14).FontWeight(style.FontWeightBold),
	GlassNote:  style.S().FontSize(12).MarginTop(4),
}

// FilterCard previews one BackdropFilter preset on a card over color stripes.
var FilterCard = kitex.FC("FilterCard", func(kitex.NoProps) kitex.Node {
	s := filterCardStyle

	bfIdx, setBfIdx := kitex.UseState(0)
	modalOpen, setModalOpen := kitex.UseState(false)

	active := gfxFilterPresets[bfIdx()]

	glass := withBackdrop(s.Glass.Background(active.scrim), active.filter)
	if active.id == "gfx-bf-dark" {
		glass = glass.Color(demoutil.White)
	}

	openModal := func() {
		setModalOpen(true)
	}

	closeModal := func() {
		setModalOpen(false)
	}

	prevFilter := func() {
		n := len(gfxFilterPresets)
		setBfIdx((bfIdx() - 1 + n) % n)
	}

	nextFilter := func() {
		n := len(gfxFilterPresets)
		setBfIdx((bfIdx() + 1 + n) % n)
	}

	return kitex.Fragment(
		StudioCard.Props(studioCardProps{
			Title: "BackdropFilter (Blur + 7 Color-Space Ops)",
			Aside: Controls(
				ChipRow.Props(chipRowProps{
					Chips: chipsFor(filterOptions, bfIdx(), setBfIdx),
				}),
				demoutil.Chip.Props(demoutil.ChipProps{
					Key:     "gfx-bf-modal-open",
					ID:      "gfx-bf-modal-open",
					Label:   "Full-Screen Backdrop",
					Active:  modalOpen(),
					OnPress: openModal,
				}),
			),
		},
			ui.Box.Style(s.Stage,
				ui.Box.Style(s.Stripes,
					kitex.Map(colorBands, func(band colorBand, _ int) kitex.Node {
						return FilterStripe.Props(filterStripeProps{Key: band.id, Band: band})
					}),
				),
				ui.Box(ui.BoxProps{ID: "gfx-bf-card", Style: glass},
					ui.Box(ui.BoxProps{ID: "gfx-bf-label", Style: s.GlassTitle},
						kitex.Textf("Backdrop: %s", active.label),
					),
					ui.Box.Style(s.GlassNote,
						kitex.Text("Separable Gaussian blur + 4x5 color matrix on GPU."),
					),
				),
			),
		),
		kitex.If(modalOpen(), func() kitex.Node {
			return FilterModal.Props(filterModalProps{
				Preset:  active,
				OnPrev:  prevFilter,
				OnNext:  nextFilter,
				OnClose: closeModal,
			})
		}),
	)
})

// FilterStripeStyle holds the styles for FilterStripe.
type FilterStripeStyle struct {
	Stripe style.Style
}

var filterStripeStyle = FilterStripeStyle{
	Stripe: style.S().
		Flex(1, 1, style.Px(0)).
		Height(style.Px(96)).
		Padding(10).
		FontSize(12).
		FontWeight(style.FontWeightBold).
		Border(style.BorderRounded(0, style.Transparent, 8)),
}

type filterStripeProps struct {
	Key  string
	Band colorBand
}

// FilterStripe is a color stripe drawn behind the filtered glass card.
var FilterStripe = kitex.FC("FilterStripe", func(p filterStripeProps) kitex.Node {
	s := filterStripeStyle

	return ui.Box(ui.BoxProps{
		Key:   p.Key,
		Style: s.Stripe.Background(p.Band.bg).Color(p.Band.fg),
	},
		kitex.Text(p.Band.label),
	)
})

// FilterModalStyle holds the styles for FilterModal.
type FilterModalStyle struct {
	Panel style.Style
	Title style.Style
	Label style.Style
}

var filterModalStyle = FilterModalStyle{
	Panel: style.S().
		Width(style.Px(360)).
		Padding(20).
		Background(style.RGBA(255, 255, 255, 232)).
		Border(style.BorderRounded(1, demoutil.White, 14)).
		BoxShadow(style.BoxShadow{OffsetY: 10, Blur: 28, Color: style.RGBA(15, 42, 49, 75)}),
	Title: style.S().FontSize(17).FontWeight(style.FontWeightBold),
	Label: style.S().FontSize(13).Color(demoutil.Muted).Margin(6, 0, 14, 0),
}

type filterModalProps struct {
	Preset  gfxFilterPreset
	OnPrev  func()
	OnNext  func()
	OnClose func()
}

// FilterModal is a full-screen dialog whose scrim uses the active filter.
var FilterModal = kitex.FC("FilterModal", func(p filterModalProps) kitex.Node {
	s := filterModalStyle

	handleClose := func(event.Event) {
		p.OnClose()
	}

	return ui.Dialog(ui.DialogProps{
		ID:              "gfx-bf-modal",
		AccessibleLabel: "Filtered backdrop preview",
		Style:           withBackdrop(style.S().Background(p.Preset.scrim), p.Preset.filter),
		Open:            true,
		Modal:           true,
		ClosedBy:        dom.DialogClosedByAny,
		OnClose:         handleClose,
	},
		ui.Box.Style(s.Panel,
			ui.Box.Style(s.Title,
				kitex.Text("Filtered Backdrop Modal"),
			),
			ui.Box(ui.BoxProps{ID: "gfx-bf-modal-label", Style: s.Label},
				kitex.Textf("Active filter: %s", p.Preset.label),
			),
			Controls(
				demoutil.Chip.Props(demoutil.ChipProps{
					Key:     "gfx-bf-modal-prev",
					ID:      "gfx-bf-modal-prev",
					Label:   "Prev Filter",
					OnPress: p.OnPrev,
				}),
				demoutil.Chip.Props(demoutil.ChipProps{
					Key:     "gfx-bf-modal-next",
					ID:      "gfx-bf-modal-next",
					Label:   "Next Filter",
					OnPress: p.OnNext,
				}),
				demoutil.Chip.Props(demoutil.ChipProps{
					Key:     "gfx-bf-modal-close",
					ID:      "gfx-bf-modal-close",
					Label:   "Close",
					Active:  true,
					OnPress: p.OnClose,
				}),
			),
		),
	)
})

// BlendCardStyle holds the styles for BlendCard.
type BlendCardStyle struct {
	Stage style.Style
}

var blendCardStyle = BlendCardStyle{
	Stage: demoutil.StageStyle.
		Display(style.DisplayFlex).
		ColumnGap(10),
}

// BlendCard previews one MixBlendMode on samples over color stripes.
var BlendCard = kitex.FC("BlendCard", func(kitex.NoProps) kitex.Node {
	s := blendCardStyle

	bmIdx, setBmIdx := kitex.UseState(3)

	active := gfxBlendPresets[bmIdx()]

	return StudioCard.Props(studioCardProps{
		Title: "MixBlendMode (12 CSS Separable Modes)",
		Aside: Note.Props(noteProps{ID: "gfx-bm-badge"},
			kitex.Textf("Active: %s", active.mode.String()),
		),
		Below: Controls(
			ChipRow.Props(chipRowProps{
				Chips: chipsFor(blendOptions, bmIdx(), setBmIdx),
			}),
		),
	},
		ui.Box.Style(s.Stage,
			kitex.Map(colorBands, func(band colorBand, _ int) kitex.Node {
				return BlendStripe.Props(blendStripeProps{
					Key:  "bm-" + band.id,
					Band: band,
					Mode: active.mode,
				})
			}),
		),
	)
})

// BlendStripeStyle holds the styles for BlendStripe.
type BlendStripeStyle struct {
	Stripe style.Style
	Label  style.Style
	Cyan   style.Style
	Rose   style.Style
}

var blendStripeStyle = newBlendStripeStyle()

func newBlendStripeStyle() BlendStripeStyle {
	sample := style.S().
		Padding(7, 10).
		FontSize(12).
		FontWeight(style.FontWeightBold).
		Border(style.BorderRounded(0, style.Transparent, 6))

	return BlendStripeStyle{
		Stripe: style.S().
			Flex(1, 1, style.Px(0)).
			Padding(10).
			Border(style.BorderRounded(0, style.Transparent, 8)).
			Display(style.DisplayFlex).
			FlexDirection(style.FlexColumn).
			RowGap(8),
		Label: style.S().
			FontSize(11).
			FontWeight(style.FontWeightBold).
			Color(demoutil.White),
		Cyan: sample.Background(style.RGB(90, 210, 240)).Color(demoutil.Ink),
		Rose: sample.Background(style.RGB(244, 114, 182)).Color(demoutil.White),
	}
}

type blendStripeProps struct {
	Key  string
	Band colorBand
	Mode style.MixBlendMode
}

// BlendStripe shows two blended samples over a color stripe.
var BlendStripe = kitex.FC("BlendStripe", func(p blendStripeProps) kitex.Node {
	s := blendStripeStyle

	return ui.Box(ui.BoxProps{Key: p.Key, Style: s.Stripe.Background(p.Band.bg)},
		ui.Box.Style(s.Label,
			kitex.Text(p.Band.label),
		),
		ui.Box.Style(s.Cyan.MixBlendMode(p.Mode),
			kitex.Text("Cyan · "+p.Mode.String()),
		),
		ui.Box.Style(s.Rose.MixBlendMode(p.Mode),
			kitex.Text("Rose · "+p.Mode.String()),
		),
	)
})

// OverlaysTabStyle holds the styles for OverlaysTab.
type OverlaysTabStyle struct {
	Panel style.Style
}

var overlaysTabStyle = OverlaysTabStyle{Panel: panelStyle}

// OverlaysTab shows an anchored popover and a frosted modal dialog.
var OverlaysTab = kitex.FC("OverlaysTab", func(kitex.NoProps) kitex.Node {
	s := overlaysTabStyle

	return ui.Box(ui.BoxProps{ID: "panel-overlays", Style: s.Panel},
		PopoverCard(),
		FrostedCard(),
	)
})

// PopoverCardStyle holds the styles for PopoverCard.
type PopoverCardStyle struct {
	Stage   style.Style
	Anchor  style.Style
	Popover style.Style
}

var popoverCardStyle = PopoverCardStyle{
	Stage: demoutil.StageStyle.
		Display(style.DisplayFlex).
		JustifyContent(style.JustifyCenter).
		AlignItems(style.AlignCenter).
		Height(style.Px(160)),
	Anchor: style.S().
		Padding(10, 18).
		Background(demoutil.Accent).
		Color(demoutil.White).
		FontWeight(style.FontWeightBold).
		Border(style.BorderRounded(0, style.Transparent, 8)),
	Popover: style.S().
		Padding(10, 14).
		Background(style.RGBA(17, 22, 34, 225)).
		Color(demoutil.White).
		FontSize(12).
		Border(style.BorderRounded(1, demoutil.Sky, 10)).
		BoxShadow(style.BoxShadow{OffsetY: 6, Blur: 18, Color: style.RGBA(15, 23, 42, 60)}).
		BackdropFilter(style.BackdropBlur(8)),
}

// PopoverCard shows an overlay anchored to a button that flips to fit.
var PopoverCard = kitex.FC("PopoverCard", func(kitex.NoProps) kitex.Node {
	s := popoverCardStyle

	anchorRef := kitex.UseRef[dom.Element](nil)
	popoverOpen, setPopoverOpen := kitex.UseState(true)
	placement, setPlacement := kitex.UseState(geom.PlacementBottom)

	togglePopover := func() {
		setPopoverOpen(!popoverOpen())
	}

	return kitex.Fragment(
		StudioCard.Props(studioCardProps{
			Title: "Anchored Overlay Popover (Smart Flip)",
			Aside: Controls(
				demoutil.Chip.Props(demoutil.ChipProps{
					Key:     "ov-toggle",
					ID:      "ov-toggle",
					Label:   "Toggle Popover",
					Active:  popoverOpen(),
					OnPress: togglePopover,
				}),
				ChipRow.Props(chipRowProps{
					Chips: chipsFor(placementOptions, placement(), setPlacement),
				}),
			),
		},
			ui.Box.Style(s.Stage,
				ui.Button(ui.ButtonProps{
					ID:      "ov-anchor",
					Ref:     anchorRef,
					Style:   s.Anchor,
					OnPress: togglePopover,
				},
					kitex.Text("Anchor Button"),
				),
			),
		),
		kitex.If(popoverOpen() && anchorRef.Current != nil, func() kitex.Node {
			return AnchoredPopover.Props(AnchoredPopoverProps{
				Anchor:    anchorRef.Current,
				Placement: placement(),
				Style:     s.Popover,
				Label:     "Anchored popover (" + placementName(placement()) + ")",
			})
		}),
	)
})

// AnchoredPopoverProps configures an AnchoredPopover.
type AnchoredPopoverProps struct {
	Anchor    dom.Element
	Placement geom.Placement
	Style     style.Style
	Label     string
}

// AnchoredPopover is a popover shown on one side of its anchor that flips to
// the opposite side when it overflows.
var AnchoredPopover = kitex.FC("AnchoredPopover", func(p AnchoredPopoverProps) kitex.Node {
	popover := kitex.UseRef[dom.Element](nil)

	kitex.UseLayoutEffect(func() {
		if popover.Current != nil {
			_ = popover.Current.ShowPopover(dom.PopoverOptions{Source: p.Anchor})
		}
	})

	return ui.Box(ui.BoxProps{
		ID:      "anchored-popover",
		Role:    "tooltip",
		Ref:     popover,
		Popover: dom.PopoverManual,
		Style:   placePopover(p.Style, p.Placement),
	},
		kitex.Text(p.Label),
	)
})

// FrostedCardStyle holds the styles for FrostedCard.
type FrostedCardStyle struct {
	Scrim       style.Style
	DialogPanel style.Style
	DialogTitle style.Style
	DialogBody  style.Style
}

var frostedCardStyle = FrostedCardStyle{
	Scrim: style.S().
		Background(style.RGBA(15, 23, 42, 95)).
		BackdropFilter(style.BackdropBlur(8).Brightness(0.8)),
	DialogPanel: style.S().
		Width(style.Px(340)).
		Padding(20).
		Background(style.RGBA(255, 255, 255, 232)).
		Color(demoutil.Ink).
		Border(style.BorderRounded(1, demoutil.White, 14)).
		BoxShadow(style.BoxShadow{OffsetY: 10, Blur: 28, Color: style.RGBA(15, 23, 42, 70)}).
		BackdropFilter(style.BackdropBlur(12).Saturate(1.2)),
	DialogTitle: style.S().FontSize(17).FontWeight(style.FontWeightBold),
	DialogBody:  style.S().FontSize(13).Color(demoutil.Muted).Margin(8, 0, 16, 0),
}

// FrostedCard opens a modal dialog with a frosted scrim and panel.
var FrostedCard = kitex.FC("FrostedCard", func(kitex.NoProps) kitex.Node {
	s := frostedCardStyle

	modalOpen, setModalOpen := kitex.UseState(false)

	openModal := func() {
		setModalOpen(true)
	}

	closeModal := func() {
		setModalOpen(false)
	}

	handleClose := func(event.Event) {
		closeModal()
	}

	return kitex.Fragment(
		StudioCard.Props(studioCardProps{
			Title: "Frosted-Glass Modal Dialog",
			Aside: demoutil.Chip.Props(demoutil.ChipProps{
				Key:     "open-frosted-modal",
				ID:      "open-frosted-modal",
				Label:   "Open Frosted Dialog",
				Active:  modalOpen(),
				OnPress: openModal,
			}),
			Below: Note.Props(noteProps{},
				kitex.Text("Traps keyboard focus via dom.FocusScope and blurs the underlying "+
					"scene via BackdropBlur(8)."),
			),
		}),
		kitex.If(modalOpen(), func() kitex.Node {
			return ui.Dialog(ui.DialogProps{
				ID:              "frosted-dialog",
				AccessibleLabel: "Frosted dialog",
				Style:           s.Scrim,
				Open:            true,
				Modal:           true,
				ClosedBy:        dom.DialogClosedByAny,
				OnClose:         handleClose,
			},
				ui.Box.Style(s.DialogPanel,
					ui.Box.Style(s.DialogTitle,
						kitex.Text("Frosted Glass Modal"),
					),
					ui.Box.Style(s.DialogBody,
						kitex.Text("Both the scrim and panel use GPU BackdropFilter."),
					),
					ui.Button(ui.ButtonProps{
						ID:      "close-frosted-modal",
						Style:   demoutil.ChipActiveStyle,
						OnPress: closeModal,
					},
						kitex.Text("Close"),
					),
				),
			)
		}),
	)
})

// SurfacesTabStyle holds the styles for SurfacesTab.
type SurfacesTabStyle struct {
	Panel style.Style
}

var surfacesTabStyle = SurfacesTabStyle{Panel: panelStyle}

// SurfacesTab shows shadows, corner radii, outline rings and styled scrollbars.
var SurfacesTab = kitex.FC("SurfacesTab", func(kitex.NoProps) kitex.Node {
	s := surfacesTabStyle

	return ui.Box(ui.BoxProps{ID: "panel-surfaces", Style: s.Panel},
		ShadowsCard(),
		OutlineCard(),
		ScrollbarCard(),
	)
})

// ShadowsCardStyle holds the styles for ShadowsCard.
type ShadowsCardStyle struct {
	Stage  style.Style
	Low    style.Style
	Medium style.Style
	High   style.Style
}

var shadowsCardStyle = newShadowsCardStyle()

func newShadowsCardStyle() ShadowsCardStyle {
	tile := demoutil.TileStyle.
		Flex(1, 1, style.Px(0)).
		Padding(14)

	return ShadowsCardStyle{
		Stage: demoutil.StageStyle.
			Display(style.DisplayFlex).
			ColumnGap(16).
			Padding(18),
		Low: tile.
			Border(style.BorderRounded(1, demoutil.Line, 6)).
			BoxShadow(style.BoxShadow{OffsetY: 2, Blur: 6, Color: style.RGBA(15, 23, 42, 22)}).
			Media(demoutil.DarkQuery, style.S().
				Border(style.BorderRounded(1, demoutil.DarkLine, 6)).
				BoxShadow(style.BoxShadow{OffsetY: 2, Blur: 8, Color: style.RGBA(0, 0, 0, 96)})),
		Medium: tile.
			Border(style.BorderRounded(1, demoutil.Line, 14)).
			BoxShadow(style.BoxShadow{OffsetY: 6, Blur: 16, Color: style.RGBA(15, 23, 42, 36)}).
			Media(demoutil.DarkQuery, style.S().
				Border(style.BorderRounded(1, demoutil.DarkLine, 14)).
				BoxShadow(style.BoxShadow{OffsetY: 6, Blur: 18, Color: style.RGBA(0, 0, 0, 128)})),
		High: tile.
			Border(style.BorderRounded(2, demoutil.Accent, 22)).
			BoxShadow(style.BoxShadow{
				OffsetY: 10,
				Blur:    24,
				Spread:  1,
				Color:   style.RGBA(2, 132, 199, 55),
			}).
			Media(demoutil.DarkQuery, style.S().
				Border(style.BorderRounded(2, demoutil.Sky, 22)).
				BoxShadow(style.BoxShadow{
					OffsetY: 10,
					Blur:    24,
					Spread:  1,
					Color:   style.RGBA(56, 189, 248, 65),
				})),
	}
}

// ShadowsCard shows three elevation levels with different corner radii.
var ShadowsCard = kitex.FC("ShadowsCard", func(kitex.NoProps) kitex.Node {
	s := shadowsCardStyle

	return StudioCard.Props(studioCardProps{Title: "Elevation Shadows & Corner Radii"},
		ui.Box.Style(s.Stage,
			ui.Box(ui.BoxProps{ID: "shadow-low", Style: s.Low},
				kitex.Text("Low · r=6"),
			),
			ui.Box(ui.BoxProps{ID: "shadow-medium", Style: s.Medium},
				kitex.Text("Medium · r=14"),
			),
			ui.Box(ui.BoxProps{ID: "shadow-high", Style: s.High},
				kitex.Text("High · r=22"),
			),
		),
	)
})

// OutlineCardStyle holds the styles for OutlineCard.
type OutlineCardStyle struct {
	Stage  style.Style
	Ring   style.Style
	RingOn style.Style
}

var outlineCardStyle = newOutlineCardStyle()

func newOutlineCardStyle() OutlineCardStyle {
	ring := demoutil.TileStyle.
		Flex(1, 1, style.Px(0)).
		Padding(14).
		Border(style.BorderRounded(1, demoutil.Line, 10)).
		Media(demoutil.DarkQuery, style.S().
			Border(style.BorderRounded(1, demoutil.DarkLine, 10)))

	return OutlineCardStyle{
		Stage: demoutil.StageStyle.
			Display(style.DisplayFlex).
			ColumnGap(16).
			Padding(18),
		Ring: ring,
		RingOn: ring.
			Outline(style.Outline{Width: 3, Offset: 3, Color: demoutil.Accent}).
			Media(demoutil.DarkQuery, style.S().
				Outline(style.Outline{Width: 3, Offset: 3, Color: demoutil.Sky})),
	}
}

// OutlineCard shows that an outline ring never shifts its neighbors.
var OutlineCard = kitex.FC("OutlineCard", func(kitex.NoProps) kitex.Node {
	s := outlineCardStyle

	outlined, setOutlined := kitex.UseState(true)

	ring := s.Ring
	if outlined() {
		ring = s.RingOn
	}

	toggleOutline := func() {
		setOutlined(!outlined())
	}

	return StudioCard.Props(studioCardProps{
		Title: "Layout-Neutral Outline Rings",
		Aside: demoutil.Chip.Props(demoutil.ChipProps{
			Key:     "toggle-outline",
			ID:      "toggle-outline",
			Label:   fmt.Sprintf("Outline: %v", outlined()),
			Active:  outlined(),
			OnPress: toggleOutline,
		}),
	},
		ui.Box.Style(s.Stage,
			ui.Box(ui.BoxProps{ID: "outline-card", Style: ring},
				kitex.Text("Toggling this 3px ring never shifts neighbors."),
			),
			ui.Box(ui.BoxProps{ID: "outline-neighbor", Style: s.Ring},
				kitex.Text("Neighbor stays locked in place."),
			),
		),
	)
})

// ScrollbarCardStyle holds the styles for ScrollbarCard.
type ScrollbarCardStyle struct {
	Viewport style.Style
	Row      style.Style
}

var scrollbarCardStyle = ScrollbarCardStyle{
	Viewport: demoutil.StageStyle.
		Height(style.Px(140)).
		OverflowY(style.OverflowAuto).
		OverflowX(style.OverflowHidden),
	Row: demoutil.TileStyle.
		Padding(6, 10).
		MarginBottom(4).
		Border(style.BorderRounded(1, demoutil.Line, 6)).
		FontSize(12).
		Media(demoutil.DarkQuery, style.S().
			Border(style.BorderRounded(1, demoutil.DarkLine, 6))),
}

// ScrollbarCard shows a custom styled scrollbar in classic or overlay mode.
var ScrollbarCard = kitex.FC("ScrollbarCard", func(kitex.NoProps) kitex.Node {
	s := scrollbarCardStyle

	overlay, setOverlay := kitex.UseState(false)

	mode := style.ScrollbarClassic
	if overlay() {
		mode = style.ScrollbarOverlay
	}
	light, dark := surfaceScrollbars(mode)
	viewport := s.Viewport.
		Scrollbar(light).
		Media(demoutil.DarkQuery, style.S().Scrollbar(dark))

	return StudioCard.Props(studioCardProps{
		Title: "Custom Scrollbar Styling",
		Aside: Controls(
			ChipRow.Props(chipRowProps{
				Chips: chipsFor(overlayOptions, overlay(), setOverlay),
			}),
		),
	},
		ui.Box.Style(viewport,
			kitex.Map(surfaceRows, func(_ struct{}, i int) kitex.Node {
				return ui.Box(ui.BoxProps{
					Key:   fmt.Sprintf("sb-row-%d", i),
					Style: s.Row,
				},
					kitex.Textf("Styled scroll row #%02d", i+1),
				)
			}),
		),
	)
})

// PseudoThemesTabStyle holds the styles for PseudoThemesTab.
type PseudoThemesTabStyle struct {
	Panel style.Style
}

var pseudoThemesTabStyle = PseudoThemesTabStyle{Panel: panelStyle}

// PseudoThemesTab shows OS theme state, pseudo-states, contexts and inheritance.
var PseudoThemesTab = kitex.FC("PseudoThemesTab", func(kitex.NoProps) kitex.Node {
	s := pseudoThemesTabStyle

	return ui.Box(ui.BoxProps{ID: "panel-pseudo", Style: s.Panel},
		OSThemeCard(),
		PseudoStateCard(),
		ThemeContextCard(),
		CascadeCard(),
	)
})

// OSThemeCardStyle holds the styles for OSThemeCard.
type OSThemeCardStyle struct {
	Adaptive   style.Style
	Swatch     style.Style
	InfoColumn style.Style
	Summary    style.Style
	Accessible style.Style
}

var osThemeCardStyle = OSThemeCardStyle{
	Adaptive: demoutil.TileStyle.
		Padding(12, 16).
		Background(demoutil.PageBg).
		Border(style.BorderRounded(1, demoutil.Line, 10)).
		Media(demoutil.DarkQuery, style.S().
			Background(demoutil.DarkPanelBg).
			Color(demoutil.DarkInk).
			Border(style.BorderRounded(1, demoutil.DarkLine, 10))).
		Display(style.DisplayFlex).
		AlignItems(style.AlignCenter).
		Gap(14),
	Swatch: style.S().
		Width(style.Px(34)).
		Height(style.Px(34)).
		Border(style.BorderRounded(1, demoutil.Line, 8)),
	InfoColumn: style.S().
		Display(style.DisplayFlex).
		FlexDirection(style.FlexColumn).
		RowGap(3),
	Summary:    style.S().FontWeight(style.FontWeightBold).FontSize(13),
	Accessible: style.S().FontSize(12).Opacity(0.8),
}

// OSThemeCard shows the OS theme and lets you override the color scheme.
var OSThemeCard = kitex.FC("OSThemeCard", func(kitex.NoProps) kitex.Node {
	s := osThemeCardStyle

	getDoc := ui.UseDocument()
	osTheme := ui.UseTheme()

	accentColor := demoutil.Accent
	accentLabel := "default"
	if osTheme.HasAccent() {
		accentColor = style.ColorFromStd(osTheme.Accent)
		accentLabel = accentColor.String()
	}

	setPref := func(pref gfx.Preference) {
		if h := gfx.WindowOf(getDoc()); h != nil {
			h.SetColorSchemePreference(pref)
		}
	}

	return StudioCard.Props(studioCardProps{
		Title: "OS Theme & Color Scheme (UseTheme)",
		Aside: Controls(
			ChipRow.Props(chipRowProps{
				Chips: chipsFor(prefOptions, osTheme.Preference, setPref),
			}),
		),
	},
		ui.Box(ui.BoxProps{ID: "os-theme-adaptive", Style: s.Adaptive},
			ui.Box(ui.BoxProps{
				ID:    "os-accent-swatch",
				Style: s.Swatch.Background(accentColor),
			}),
			ui.Box.Style(s.InfoColumn,
				ui.Box(ui.BoxProps{ID: "os-theme-summary", Style: s.Summary},
					kitex.Textf("Effective: %s · Preference: %s · OS: %s",
						osTheme.Scheme, osTheme.Preference, osTheme.SystemScheme),
				),
				ui.Box(ui.BoxProps{ID: "os-theme-a11y", Style: s.Accessible},
					kitex.Textf("Accent: %s · Reduced motion: %v · High contrast: %v",
						accentLabel, osTheme.ReducedMotion, osTheme.HighContrast),
				),
			),
		),
	)
})

// PseudoStateCardStyle holds the styles for PseudoStateCard.
type PseudoStateCardStyle struct {
	Stage      style.Style
	Action     style.Style
	CheckLabel style.Style
}

var pseudoStateCardStyle = newPseudoStateCardStyle()

func newPseudoStateCardStyle() PseudoStateCardStyle {
	hover := style.S().Background(style.Hex("#0369a1"))
	pressed := style.S().Background(style.Hex("#075985"))
	disabled := style.S().Opacity(0.45)

	return PseudoStateCardStyle{
		Stage: demoutil.StageStyle.
			Display(style.DisplayFlex).
			AlignItems(style.AlignCenter).
			Gap(16),
		Action: style.S().
			Padding(9, 16).
			Background(demoutil.Accent).
			Color(demoutil.White).
			FontWeight(style.FontWeightBold).
			Border(style.BorderRounded(0, style.Transparent, 8)).
			Hover(&hover).
			Active(&pressed).
			FocusVisible(&demoutil.FocusRing).
			Disabled(&disabled),
		CheckLabel: style.S().
			Display(style.DisplayFlex).
			AlignItems(style.AlignCenter).
			ColumnGap(8),
	}
}

// PseudoStateCard shows hover, active, focus, disabled and checked states.
var PseudoStateCard = kitex.FC("PseudoStateCard", func(kitex.NoProps) kitex.Node {
	s := pseudoStateCardStyle

	presses, setPresses := kitex.UseState(0)
	disabled, setDisabled := kitex.UseState(false)
	checked, setChecked := kitex.UseState(true)

	toggleDisabled := func() {
		setDisabled(!disabled())
	}

	press := func() {
		setPresses(presses() + 1)
	}

	return StudioCard.Props(studioCardProps{
		Title: "Interactive Pseudo-States",
		Aside: demoutil.Chip.Props(demoutil.ChipProps{
			Key:     "pseudo-disable",
			ID:      "pseudo-disable",
			Label:   "Toggle Disabled",
			Active:  disabled(),
			OnPress: toggleDisabled,
		}),
	},
		ui.Box.Style(s.Stage,
			ui.Button(ui.ButtonProps{
				ID:       "pseudo-action",
				Disabled: disabled(),
				Style:    s.Action,
				OnPress:  press,
			},
				kitex.Textf("Presses: %d", presses()),
			),
			ui.Label.Style(s.CheckLabel,
				ui.Checkbox(ui.CheckboxProps{
					ID:       "pseudo-check",
					Checked:  checked(),
					OnChange: setChecked,
				}),
				kitex.Text("Checked state (:checked)"),
			),
		),
	)
})

// ThemeContextCardStyle holds the styles for ThemeContextCard.
type ThemeContextCardStyle struct {
	Stage style.Style
}

var themeContextCardStyle = ThemeContextCardStyle{
	Stage: style.S().Padding(14),
}

// ThemeContextCard provides one of several themes through a Kitex context.
var ThemeContextCard = kitex.FC("ThemeContextCard", func(kitex.NoProps) kitex.Node {
	s := themeContextCardStyle

	themeIdx, setThemeIdx := kitex.UseState(0)

	active := demoThemes[themeIdx()]

	stage := s.Stage.
		Background(active.bg).
		Border(style.BorderRounded(1, active.border, 10))

	return StudioCard.Props(studioCardProps{
		Title: "Theme Context Provider",
		Aside: Controls(
			ChipRow.Props(chipRowProps{
				Chips: chipsFor(themeOptions, themeIdx(), setThemeIdx),
			}),
		),
	},
		ui.Box.Style(stage,
			themeCtx.Provider(active, ThemedCard()),
		),
	)
})

// ThemedCardStyle holds the styles for ThemedCard.
type ThemedCardStyle struct {
	Surface style.Style
	Name    style.Style
	Detail  style.Style
	Ping    style.Style
}

var themedCardStyle = ThemedCardStyle{
	Surface: style.S().
		Display(style.DisplayFlex).
		JustifyContent(style.JustifyBetween).
		AlignItems(style.AlignCenter).
		Padding(14, 16),
	Name:   style.S().FontSize(14).FontWeight(style.FontWeightBold),
	Detail: style.S().FontSize(12).Opacity(0.8).MarginTop(2),
	Ping: style.S().
		Padding(7, 14).
		Color(style.Hex("#0f172a")).
		FontWeight(style.FontWeightBold).
		Border(style.BorderRounded(0, style.Transparent, 7)),
}

// ThemedCard reads the theme from context and counts button pings.
var ThemedCard = kitex.FC("ThemedCard", func(kitex.NoProps) kitex.Node {
	s := themedCardStyle

	th := kitex.UseContext(themeCtx)
	pings, setPings := kitex.UseState(0)

	ping := func() {
		setPings(pings() + 1)
	}

	return ui.Box(ui.BoxProps{
		ID: "themed-surface",
		Style: s.Surface.
			Background(th.panel).
			Color(th.fg).
			Border(style.BorderRounded(1, th.border, 10)),
	},
		ui.Box(ui.BoxProps{},
			ui.Box(ui.BoxProps{ID: "theme-name", Style: s.Name},
				kitex.Textf("Theme: %s", th.name),
			),
			ui.Box.Style(s.Detail,
				kitex.Text("Provided via kitex.CreateContext + kitex.UseContext."),
			),
		),
		ui.Button(ui.ButtonProps{
			ID:      "theme-ping-btn",
			Style:   s.Ping.Background(th.accent),
			OnPress: ping,
		},
			kitex.Textf("Pings: %d", pings()),
		),
	)
})

// CascadeCardStyle holds the styles for CascadeCard.
type CascadeCardStyle struct {
	Cascade style.Style
	Coral   style.Style
	Forest  style.Style
}

var cascadeCardStyle = CascadeCardStyle{
	Cascade: demoutil.StageStyle.
		Color(demoutil.Accent).
		FontWeight(style.FontWeightBold).
		FontSize(13),
	Coral:  style.S().Color(demoutil.Coral),
	Forest: style.S().Color(demoutil.Emerald).FontWeight(style.FontWeightNormal),
}

// CascadeCard shows how text styles inherit and can be overridden.
var CascadeCard = kitex.FC("CascadeCard", func(kitex.NoProps) kitex.Node {
	s := cascadeCardStyle

	return StudioCard.Props(studioCardProps{Title: "Cascade & Text Inheritance"},
		ui.Box.Style(s.Cascade,
			ui.Span(ui.SpanProps{},
				kitex.Text("Parent sets Teal + Bold -> "),
			),
			ui.Span.Style(s.Coral,
				kitex.Text("Child overrides Coral (inherits Bold) -> "),
			),
			ui.Span.Style(s.Forest,
				kitex.Text("Child resets Normal weight"),
			),
		),
	)
})

// MotionTabStyle holds the styles for MotionTab.
type MotionTabStyle struct {
	Panel style.Style
}

var motionTabStyle = MotionTabStyle{Panel: panelStyle}

// MotionTab shows a hit-testable paint transform and a declarative animation.
var MotionTab = kitex.FC("MotionTab", func(kitex.NoProps) kitex.Node {
	s := motionTabStyle

	return ui.Box(ui.BoxProps{ID: "panel-motion", Style: s.Panel},
		TransformCard(),
		AnimationCard(),
	)
})

// TransformCardStyle holds the styles for TransformCard.
type TransformCardStyle struct {
	Stage       style.Style
	Transformed style.Style
}

var transformCardStyle = TransformCardStyle{
	Stage: demoutil.StageStyle.Padding(16),
	Transformed: style.S().
		Width(style.Px(240)).
		Padding(10, 16).
		Background(demoutil.Ocean).
		Color(demoutil.White).
		FontWeight(style.FontWeightBold).
		Border(style.BorderRounded(0, style.Transparent, 8)),
}

// TransformCard shows a translated button that stays clickable where it is drawn.
var TransformCard = kitex.FC("TransformCard", func(kitex.NoProps) kitex.Node {
	s := transformCardStyle

	offsetX, setOffsetX := kitex.UseState(float32(0))
	hits, setHits := kitex.UseState(0)

	hit := func() {
		setHits(hits() + 1)
	}

	button := s.Transformed.Transform(style.Translate(style.Px(offsetX()), style.Px(0)))

	return StudioCard.Props(studioCardProps{
		Title: "Paint-Only Transform (Unified Hit-Testing)",
		Aside: Controls(
			ChipRow.Props(chipRowProps{
				Chips: chipsFor(offsetOptions, offsetX(), setOffsetX),
			}),
		),
	},
		ui.Box.Style(s.Stage,
			ui.Button(ui.ButtonProps{
				ID:      "transformed-btn",
				Style:   button,
				OnPress: hit,
			},
				kitex.Textf("Click transformed button (%d)", hits()),
			),
		),
	)
})

// AnimationCardStyle holds the styles for AnimationCard.
type AnimationCardStyle struct {
	Stage style.Style
	Pill  style.Style
}

var animationCardStyle = AnimationCardStyle{
	Stage: demoutil.StageStyle.Padding(16),
	Pill: style.S().
		Width(style.Px(180)).
		Padding(10, 14).
		Background(demoutil.Amber).
		Color(demoutil.White).
		FontWeight(style.FontWeightBold).
		Border(style.BorderRounded(0, style.Transparent, 20)).
		Animation(pulseAnim),
}

// AnimationCard shows a declarative animation that runs while visible.
var AnimationCard = kitex.FC("AnimationCard", func(kitex.NoProps) kitex.Node {
	s := animationCardStyle

	return StudioCard.Props(studioCardProps{Title: "Declarative Visibility-Gated Animation"},
		ui.Box.Style(s.Stage,
			ui.Box(ui.BoxProps{ID: "animated-pill", Style: s.Pill},
				kitex.Text("Paint-only glide"),
			),
		),
	)
})

// StudioCardStyle holds the styles for StudioCard.
type StudioCardStyle struct {
	Card   style.Style
	Header style.Style
	Title  style.Style
}

var studioCardStyle = StudioCardStyle{
	Card:   demoutil.CardStyle,
	Header: demoutil.CardHeaderStyle,
	Title:  demoutil.CardTitleStyle,
}

type studioCardProps struct {
	Title string
	Aside kitex.Node
	Below kitex.Node
}

// StudioCard is a titled card. Aside sits beside the title in a header row and
// Below sits between the header and the body.
var StudioCard = kitex.FCC("StudioCard", func(
	p studioCardProps,
	body ...kitex.Node,
) kitex.Node {
	s := studioCardStyle

	return ui.Box.Style(s.Card,
		kitex.IfElseFn(p.Aside != nil,
			func() kitex.Node {
				return ui.Box.Style(s.Header,
					ui.Box.Style(s.Title,
						kitex.Text(p.Title),
					),
					p.Aside,
				)
			},
			func() kitex.Node {
				return ui.Box.Style(s.Title,
					kitex.Text(p.Title),
				)
			},
		),
		p.Below,
		kitex.Fragment(body...),
	)
})

// ControlsStyle holds the styles for Controls.
type ControlsStyle struct {
	Row style.Style
}

var controlsStyle = ControlsStyle{Row: demoutil.ControlsStyle.Gap(6)}

// Controls lays its children out as a wrapping strip of controls.
var Controls = kitex.FCC("Controls", func(
	_ kitex.NoProps,
	children ...kitex.Node,
) kitex.Node {
	s := controlsStyle

	return ui.Box.Style(s.Row,
		kitex.Fragment(children...),
	)
})

// NoteStyle holds the styles for Note.
type NoteStyle struct {
	Text style.Style
}

var noteStyle = NoteStyle{Text: demoutil.CardNoteStyle}

type noteProps struct {
	ID string
}

// Note renders small muted text under or beside a card title.
var Note = kitex.FCC("Note", func(p noteProps, children ...kitex.Node) kitex.Node {
	s := noteStyle

	return ui.Box(ui.BoxProps{ID: p.ID, Style: s.Text},
		kitex.Fragment(children...),
	)
})

// ControlLabelStyle holds the styles for ControlLabel.
type ControlLabelStyle struct {
	Label style.Style
}

var controlLabelStyle = ControlLabelStyle{Label: demoutil.ChipLabelStyle}

type controlLabelProps struct {
	Text string
}

// ControlLabel names a group of chips.
var ControlLabel = kitex.FC("ControlLabel", func(p controlLabelProps) kitex.Node {
	s := controlLabelStyle

	return ui.Box.Style(s.Label,
		kitex.Text(p.Text),
	)
})

type chipRowProps struct {
	Chips []demoutil.ChipProps
}

// ChipRow renders a group of selectable chips side by side.
var ChipRow = kitex.FC("ChipRow", func(p chipRowProps) kitex.Node {
	return kitex.Map(p.Chips, func(c demoutil.ChipProps, _ int) kitex.Node {
		return demoutil.Chip.Props(c)
	})
})

var panelStyle = style.S().
	Display(style.DisplayFlex).
	FlexDirection(style.FlexColumn).
	Width(style.Pct(100)).
	RowGap(16)

var sections = []demoutil.NavItem{
	{
		ID:    "opacity",
		Label: "1. Opacity",
		Title: "RGBA Blending & Subtree Opacity",
		Summary: "Interactive alpha presets, tint picker, Bg/Fg RGBA bands, " +
			"subtree opacity ladder, and scrim overlay.",
	},
	{
		ID:    "filters",
		Label: "2. Filters & Blend",
		Title: "BackdropFilter & MixBlendMode",
		Summary: "GPU Gaussian blur + 7 color-space filters, live frosted modal " +
			"backdrop, and all 12 CSS blend modes.",
	},
	{
		ID:    "overlays",
		Label: "3. Overlays",
		Title: "Modal Dialogs & Anchored Popovers",
		Summary: "Top-layer frosted Dialog scrims and anchored Overlay popovers " +
			"with placement switching.",
	},
	{
		ID:    "surfaces",
		Label: "4. Surfaces",
		Title: "Borders, Shadows, Outlines & Scroll",
		Summary: "Corner radii, elevation shadows, layout-neutral outlines, and " +
			"custom styled scrollbars.",
	},
	{
		ID:    "pseudo",
		Label: "5. Pseudo & Themes",
		Title: "Pseudo-States & Theme Context",
		Summary: "Interactive :hover/:active/:focus-visible/:disabled/:checked, " +
			"live Kitex themes, and inheritance.",
	},
	{
		ID:    "motion",
		Label: "6. Motion",
		Title: "Transforms & Animations",
		Summary: "Paint-only Transform translations (hit-testable) and declarative " +
			"visibility-gated Animation.",
	},
}

var tabs = map[string]kitex.Component[kitex.NoProps]{
	"opacity":  OpacityTab,
	"filters":  FiltersBlendTab,
	"overlays": OverlaysTab,
	"surfaces": SurfacesTab,
	"pseudo":   PseudoThemesTab,
	"motion":   MotionTab,
}

func sectionFor(id string) demoutil.NavItem {
	for _, sec := range sections {
		if sec.ID == id {
			return sec
		}
	}

	return sections[0]
}

type option[T comparable] struct {
	ID    string
	Label string
	Value T
}

func chipsFor[T comparable](
	options []option[T],
	current T,
	set func(T),
) []demoutil.ChipProps {
	chips := make([]demoutil.ChipProps, len(options))
	for i, o := range options {
		chips[i] = demoutil.ChipProps{
			Key:    o.ID,
			ID:     o.ID,
			Label:  o.Label,
			Active: o.Value == current,
			OnPress: func() {
				set(o.Value)
			},
		}
	}

	return chips
}

func indexOptions[T any](items []T, describe func(T) (id, label string)) []option[int] {
	options := make([]option[int], len(items))
	for i, item := range items {
		id, label := describe(item)
		options[i] = option[int]{ID: id, Label: label, Value: i}
	}

	return options
}

func scrimTint(name string, alpha int) (r, g, b uint8, fg style.Color) {
	switch name {
	case "dark":
		return 15, 32, 42, demoutil.White
	case "cyan":
		if alpha >= 130 {
			return 34, 211, 238, demoutil.Ink
		}

		return 34, 211, 238, demoutil.White
	case "rose":
		return 244, 63, 94, demoutil.White
	default:
		if alpha >= 110 {
			return 255, 255, 255, demoutil.Ink
		}

		return 255, 255, 255, demoutil.White
	}
}

func withBackdrop(s style.Style, filter style.BackdropFilter) style.Style {
	if filter.IsZero() {
		return s
	}

	return s.BackdropFilter(filter)
}

// placePopover positions a popover on the given side of its anchor and lets it
// flip to the opposite side when it would overflow.
func placePopover(base style.Style, p geom.Placement) style.Style {
	area, fallback := style.PositionAreaBottomStart, style.AnchorFallbackFlipBlock

	switch p {
	case geom.PlacementTop:
		area = style.PositionAreaTopStart
	case geom.PlacementLeft:
		area, fallback = style.PositionAreaLeftStart, style.AnchorFallbackFlipInline
	case geom.PlacementRight:
		area, fallback = style.PositionAreaRightStart, style.AnchorFallbackFlipInline
	}

	return base.
		Display(style.DisplayInlineBlock).
		PositionArea(area).
		PositionTryFallbacks(fallback)
}

func placementName(p geom.Placement) string {
	switch p {
	case geom.PlacementTop:
		return "Top"
	case geom.PlacementLeft:
		return "Left"
	case geom.PlacementRight:
		return "Right"
	default:
		return "Bottom"
	}
}

func surfaceScrollbars(mode style.ScrollbarMode) (light, dark style.Scrollbar) {
	light = style.Scrollbar{
		Mode:             style.Some(mode),
		Width:            style.Some(float32(10)),
		Radius:           style.Some(float32(5)),
		TrackColor:       style.Some(demoutil.AccentSoft),
		TrackBorderColor: style.Some(style.Hex("#bae6fd")),
		ThumbColor:       style.Some(demoutil.Ocean),
	}
	dark = style.Scrollbar{
		Mode:             style.Some(mode),
		Width:            style.Some(float32(10)),
		Radius:           style.Some(float32(5)),
		TrackColor:       style.Some(demoutil.DarkControlBg),
		TrackBorderColor: style.Some(demoutil.SidebarBorder),
		ThumbColor:       style.Some(demoutil.Sky),
	}

	return light, dark
}

type colorBand struct {
	id    string
	label string
	bg    style.Color
	fg    style.Color
}

var colorBands = []colorBand{
	{"band-teal", "TEAL BAND", demoutil.Accent, demoutil.White},
	{"band-coral", "CORAL BAND", demoutil.Coral, demoutil.White},
	{"band-amber", "AMBER BAND", demoutil.Amber, demoutil.White},
	{"band-indigo", "INDIGO BAND", demoutil.Indigo, demoutil.White},
}

var alphaOptions = []option[int]{
	{"op-p0", "0%", 0},
	{"op-p25", "25%", 64},
	{"op-p55", "55%", 140},
	{"op-p85", "85%", 217},
	{"op-p100", "100%", 255},
}

var tintOptions = []option[string]{
	{"tint-white", "White", "white"},
	{"tint-dark", "Dark", "dark"},
	{"tint-cyan", "Cyan", "cyan"},
	{"tint-rose", "Rose", "rose"},
}

var opacitySteps = []opacityStepProps{
	{ID: "op-step-100", Title: "Opacity 1.00", Badge: "FULL", Opacity: 1.00},
	{ID: "op-step-075", Title: "Opacity 0.75", Badge: "CHILD", Opacity: 0.75},
	{ID: "op-step-050", Title: "Opacity 0.50", Badge: "CHILD", Opacity: 0.50},
	{ID: "op-step-025", Title: "Opacity 0.25", Badge: "CHILD", Opacity: 0.25},
	{ID: "op-step-000", Title: "Opacity 0.00", Badge: "KEEPS SPACE", Opacity: 0.00},
}

var hoverSwatches = []hoverSwatchProps{
	{Label: "Hover Teal", Color: demoutil.Accent},
	{Label: "Hover Coral", Color: demoutil.Coral},
	{Label: "Hover Indigo", Color: demoutil.Indigo},
}

type gfxFilterPreset struct {
	id     string
	label  string
	filter style.BackdropFilter
	scrim  style.Color
}

var gfxFilterPresets = []gfxFilterPreset{
	{
		"gfx-bf-frosted", "Frosted 10px",
		style.BackdropBlur(10).Saturate(1.3).Brightness(1.06),
		style.RGBA(255, 255, 255, 105),
	},
	{
		"gfx-bf-dark", "Dark Glass",
		style.BackdropBlur(8).Brightness(0.62).Contrast(1.15),
		style.RGBA(15, 42, 49, 125),
	},
	{
		"gfx-bf-gray", "Gray + Blur",
		style.BackdropBlur(6).Grayscale(1),
		style.RGBA(255, 255, 255, 95),
	},
	{
		"gfx-bf-sepia", "Sepia",
		style.BackdropSepia(1),
		style.RGBA(255, 248, 235, 55),
	},
	{
		"gfx-bf-invert", "Invert",
		style.BackdropInvert(1),
		style.RGBA(255, 255, 255, 20),
	},
	{
		"gfx-bf-contrast", "Contrast",
		style.BackdropContrast(1.6),
		style.RGBA(255, 255, 255, 40),
	},
	{
		"gfx-bf-hue", "Hue 140°",
		style.BackdropHueRotate(140),
		style.RGBA(255, 255, 255, 45),
	},
	{
		"gfx-bf-none", "None",
		style.BackdropFilter{},
		style.RGBA(255, 255, 255, 105),
	},
}

var filterOptions = indexOptions(gfxFilterPresets, func(p gfxFilterPreset) (string, string) {
	return p.id, p.label
})

type gfxBlendPreset struct {
	id    string
	label string
	mode  style.MixBlendMode
}

var gfxBlendPresets = []gfxBlendPreset{
	{"gfx-bm-normal", "normal", style.BlendNormal},
	{"gfx-bm-multiply", "multiply", style.BlendMultiply},
	{"gfx-bm-screen", "screen", style.BlendScreen},
	{"gfx-bm-overlay", "overlay", style.BlendOverlay},
	{"gfx-bm-darken", "darken", style.BlendDarken},
	{"gfx-bm-lighten", "lighten", style.BlendLighten},
	{"gfx-bm-dodge", "dodge", style.BlendColorDodge},
	{"gfx-bm-burn", "burn", style.BlendColorBurn},
	{"gfx-bm-hard", "hard-light", style.BlendHardLight},
	{"gfx-bm-soft", "soft-light", style.BlendSoftLight},
	{"gfx-bm-diff", "difference", style.BlendDifference},
	{"gfx-bm-excl", "exclusion", style.BlendExclusion},
}

var blendOptions = indexOptions(gfxBlendPresets, func(p gfxBlendPreset) (string, string) {
	return p.id, p.label
})

var placementOptions = []option[geom.Placement]{
	{"ov-bottom", "Bottom", geom.PlacementBottom},
	{"ov-top", "Top", geom.PlacementTop},
	{"ov-left", "Left", geom.PlacementLeft},
	{"ov-right", "Right", geom.PlacementRight},
}

var overlayOptions = []option[bool]{
	{"surf-sb-classic", "Classic", false},
	{"surf-sb-overlay", "Overlay", true},
}

var surfaceRows = make([]struct{}, 14)

var prefOptions = []option[gfx.Preference]{
	{"os-pref-" + gfx.PreferenceSystem.String(), "System", gfx.PreferenceSystem},
	{"os-pref-" + gfx.PreferenceLight.String(), "Light", gfx.PreferenceLight},
	{"os-pref-" + gfx.PreferenceDark.String(), "Dark", gfx.PreferenceDark},
}

type demoTheme struct {
	name   string
	bg     style.Color
	panel  style.Color
	fg     style.Color
	accent style.Color
	border style.Color
}

var demoThemes = []demoTheme{
	{
		"Midnight",
		style.Hex("#0f172a"), style.Hex("#1e293b"), style.Hex("#f8fafc"),
		style.Hex("#38bdf8"), style.Hex("#334155"),
	},
	{
		"Ocean",
		style.Hex("#082f49"), style.Hex("#0c4a6e"), style.Hex("#f0f9ff"),
		style.Hex("#2dd4bf"), style.Hex("#0369a1"),
	},
	{
		"Forest",
		style.Hex("#052e16"), style.Hex("#14532d"), style.Hex("#f0fdf4"),
		style.Hex("#4ade80"), style.Hex("#166534"),
	},
	{
		"Light",
		style.Hex("#f8fafc"), style.Hex("#ffffff"), style.Hex("#0f172a"),
		style.Hex("#0f766e"), style.Hex("#cbd5e1"),
	},
}

var themeOptions = indexOptions(demoThemes, func(t demoTheme) (string, string) {
	return "theme-" + t.name, t.name
})

var themeCtx = kitex.CreateContext(demoThemes[0])

var offsetOptions = []option[float32]{
	{"tx-0", "0 px", 0},
	{"tx-80", "+80 px", 80},
	{"tx-180", "+180 px", 180},
}

var pulseAnim = &style.Animation{
	From:      style.S().TranslateX(style.Px(0)).Opacity(0.55),
	To:        style.S().TranslateX(style.Px(36)).Opacity(1.0),
	Duration:  1200 * time.Millisecond,
	Direction: style.AnimationAlternate,
	Infinite:  true,
}

func main() {
	preview.Run("Styling & compositing", 960, 680, App())
}
