package main

import (
	"context"
	"errors"
	"fmt"
	"image/color"
	"os"
	"time"

	"github.com/masterkeysrd/kite/core/animation"
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/theme"
	"github.com/masterkeysrd/kite/devtools"
	"github.com/masterkeysrd/kite/examples/term/demoutil"
	kx "github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/kitex/kitexdt"
	"github.com/masterkeysrd/kite/term"
	"github.com/masterkeysrd/kite/term/backend/uv"
	st "github.com/masterkeysrd/kite/term/style"
	"github.com/masterkeysrd/kite/term/ui"
)

// App is the portable Kitex root component for the terminal styling & layers showcase.
var App = kx.FC("StylingShowcase", func(_ kx.NoProps) kx.Node {
	activeTab, setActiveTab := kx.UseState(0)
	demoutil.UseTabKeys(len(tabs), setActiveTab)

	return demoutil.Showcase(demoutil.ShowcaseProps{
		IDPrefix: "styling",
		Title:    "Kite Term Styling",
		Subtitle: "RGBA Blending · Overlays · Borders · Pseudo · Themes · Filters · Motion",
		Badge:    "STYLING",
		Tabs:     tabs,

		ActiveTab: activeTab(),
		OnTab:     setActiveTab,
	},
		kx.If(activeTab() == 0, func() kx.Node {
			return OpacityTab()
		}),
		kx.If(activeTab() == 1, func() kx.Node {
			return OverlaysTab()
		}),
		kx.If(activeTab() == 2, func() kx.Node {
			return BordersScrollTab()
		}),
		kx.If(activeTab() == 3, func() kx.Node {
			return PseudoStatesTab()
		}),
		kx.If(activeTab() == 4, func() kx.Node {
			return ThemesCascadeTab()
		}),
		kx.If(activeTab() == 5, func() kx.Node {
			return FiltersBlendTab()
		}),
		kx.If(activeTab() == 6, func() kx.Node {
			return MotionTab()
		}),
	)
})

// OpacityTabStyle holds the styles of OpacityTab.
type OpacityTabStyle struct {
	Panel st.Style
	Stage st.Style
}

var opacityTabStyle = OpacityTabStyle{
	Panel: demoutil.PanelStyle.Padding(0, 2).Gap(1, 0),
	Stage: demoutil.StageStyle.Padding(0, 0).Gap(0, 0),
}

// OpacityTab demonstrates RGBA blending, subtree opacity and translucent backdrops.
var OpacityTab = kx.FC("OpacityTab", func(kx.NoProps) kx.Node {
	s := opacityTabStyle
	alpha, setAlpha := kx.UseState(140)
	tint, setTint := kx.UseState("white")
	backdropOpen, setBackdropOpen := kx.UseState(false)

	adjustAlpha := func(delta int) {
		setAlpha(max(0, min(255, alpha()+delta)))
	}

	ui.UseKeyboard(func(e event.KeyEvent) {
		switch {
		case e.MatchString("o"):
			setBackdropOpen(!backdropOpen())
		case e.MatchString("esc") && backdropOpen():
			setBackdropOpen(false)
		case e.Text == "+" || e.Code == '+' || e.MatchString("=", "kpplus"):
			adjustAlpha(25)
		case e.Text == "-" || e.Code == '-' || e.MatchString("-", "kpminus"):
			adjustAlpha(-25)
		}
	}, alpha(), backdropOpen())

	opacity := float32(alpha()) / 255.0
	scrim := scrimTintFor(tint(), alpha())

	toggleBackdrop := func() {
		setBackdropOpen(!backdropOpen())
	}

	closeBackdrop := func() {
		setBackdropOpen(false)
	}

	return ui.Box(ui.BoxProps{ID: "tab-panel-opacity", Style: s.Panel},
		demoutil.SectionCard(
			"styling-opacity-card",
			"RGBA Color Blending & Scrim Tints",
			"RGBA · Bg/Fg Blend",
			AlphaToolbar.Props(AlphaToolbarProps{
				Alpha:   alpha(),
				Opacity: opacity,
				OnShift: adjustAlpha,
				OnSet:   setAlpha,
			}),
			TintToolbar.Props(TintToolbarProps{
				Tint:           tint(),
				BackdropOpen:   backdropOpen(),
				OnTint:         setTint,
				OnToggleDialog: toggleBackdrop,
			}),
			ui.Box(ui.BoxProps{ID: "opacity-bands-stage", Style: s.Stage},
				kx.Map(colorBands, func(band colorBandSpec, _ int) kx.Node {
					return OpacityBand.Props(OpacityBandProps{
						Band:    band,
						Alpha:   alpha(),
						Opacity: opacity,
						Scrim:   scrim,
					})
				}),
			),
		),
		SubtreeOpacityCard.Props(SubtreeOpacityCardProps{Opacity: opacity}),
		kx.If(backdropOpen(), func() kx.Node {
			return OpacityBackdrop.Props(OpacityBackdropProps{
				Scrim:   scrim,
				Alpha:   alpha(),
				OnShift: adjustAlpha,
				OnClose: closeBackdrop,
			})
		}),
	)
})

// SubtreeOpacityCardStyle holds the styles of SubtreeOpacityCard.
type SubtreeOpacityCardStyle struct {
	Row st.Style
}

var subtreeOpacityCardStyle = SubtreeOpacityCardStyle{
	Row: demoutil.RowStyle,
}

// SubtreeOpacityCardProps configures SubtreeOpacityCard.
type SubtreeOpacityCardProps struct {
	Opacity float32
}

// SubtreeOpacityCard compares fixed opacities and hover alpha blends.
var SubtreeOpacityCard = kx.FC("SubtreeOpacityCard", func(p SubtreeOpacityCardProps) kx.Node {
	s := subtreeOpacityCardStyle

	return demoutil.SectionCard(
		"styling-colors-card",
		"Subtree Opacity & Hover Alpha Blends",
		"Opacity(v) · RGBA Hover",
		ui.Box.Style(s.Row,
			kx.Map(opacitySteps(p.Opacity), func(step opacityStepSpec, _ int) kx.Node {
				return OpacityStep.Props(OpacityStepProps{
					Key:     step.ID,
					ID:      step.ID,
					Title:   step.Title,
					Badge:   step.Badge,
					Opacity: step.Opacity,
				})
			}),
		),
		ui.Box.Style(s.Row,
			kx.Map(hoverSwatches, func(sw hoverSwatchSpec, _ int) kx.Node {
				return HoverSwatch.Props(HoverSwatchProps{
					Key:   sw.Label,
					Label: sw.Label,
					Bg:    sw.Bg,
				})
			}),
		),
	)
})

// AlphaToolbarStyle holds the styles of AlphaToolbar.
type AlphaToolbarStyle struct {
	Bar     st.Style
	Btn     st.Style
	Readout st.Style
}

var alphaToolbarStyle = AlphaToolbarStyle{
	Bar:     demoutil.ToolbarStyle.Margin(0, 0, 0, 0),
	Btn:     demoutil.BtnStyle,
	Readout: st.S().Foreground(demoutil.Amber).Padding(0, 1),
}

// AlphaToolbarProps configures AlphaToolbar.
type AlphaToolbarProps struct {
	Alpha   int
	Opacity float32
	OnShift func(delta int)
	OnSet   func(alpha int)
}

// AlphaToolbar adjusts the scrim alpha by steps or presets.
var AlphaToolbar = kx.FC("AlphaToolbar", func(p AlphaToolbarProps) kx.Node {
	s := alphaToolbarStyle

	decrease := func() {
		p.OnShift(-25)
	}

	increase := func() {
		p.OnShift(25)
	}

	return ui.Box.Style(s.Bar,
		ui.Button(ui.ButtonProps{
			ID:      "opacity-minus",
			Style:   s.Btn,
			OnPress: decrease,
		},
			kx.Text("- Alpha"),
		),
		ui.Button(ui.ButtonProps{
			ID:      "opacity-plus",
			Style:   s.Btn,
			OnPress: increase,
		},
			kx.Text("+ Alpha"),
		),
		kx.Map(alphaPresets, func(a alphaPreset, _ int) kx.Node {
			return Chip.Props(ChipProps{
				Key:    a.ID,
				ID:     a.ID,
				Label:  a.Label,
				Active: p.Alpha >= a.Low && p.Alpha <= a.High,
				OnPress: func() {
					p.OnSet(a.Value)
				},
			})
		}),
		ui.Span(ui.SpanProps{ID: "opacity-readout", Style: s.Readout},
			kx.Textf("Alpha: %d/255 · Opacity: %.2f", p.Alpha, p.Opacity),
		),
	)
})

// TintToolbarStyle holds the styles of TintToolbar.
type TintToolbarStyle struct {
	Bar   st.Style
	Label st.Style
}

var tintToolbarStyle = TintToolbarStyle{
	Bar:   demoutil.ToolbarStyle.Margin(0, 0, 0, 0),
	Label: demoutil.LabelStyle,
}

// TintToolbarProps configures TintToolbar.
type TintToolbarProps struct {
	Tint           string
	BackdropOpen   bool
	OnTint         func(tint string)
	OnToggleDialog func()
}

// TintToolbar picks the scrim tint and toggles the backdrop dialog.
var TintToolbar = kx.FC("TintToolbar", func(p TintToolbarProps) kx.Node {
	s := tintToolbarStyle

	return ui.Box.Style(s.Bar,
		ui.Span.Style(s.Label,
			kx.Text("Tint:"),
		),
		kx.Map(tints, func(t tintSpec, _ int) kx.Node {
			return Chip.Props(ChipProps{
				Key:    t.ID,
				ID:     t.ID,
				Label:  t.Label,
				Active: p.Tint == t.Value,
				OnPress: func() {
					p.OnTint(t.Value)
				},
			})
		}),
		Chip.Props(ChipProps{
			ID:      "opacity-backdrop-btn",
			Label:   "Backdrop [o]",
			Active:  p.BackdropOpen,
			OnPress: p.OnToggleDialog,
		}),
	)
})

// OpacityBandStyle holds the styles of OpacityBand.
type OpacityBandStyle struct {
	Band st.Style
	Cell st.Style
	Fade st.Style
}

var opacityBandStyle = OpacityBandStyle{
	Band: st.S().Height(st.Cells(2)),
	Cell: st.S().Flex(1).Padding(0, 1),
	Fade: st.S().Background(st.RGB(44, 34, 86)).Foreground(demoutil.White),
}

// OpacityBandProps configures OpacityBand.
type OpacityBandProps struct {
	Band    colorBandSpec
	Alpha   int
	Opacity float32
	Scrim   scrimTint
}

// OpacityBand shows a color band with background, foreground and subtree blends.
var OpacityBand = kx.FC("OpacityBand", func(p OpacityBandProps) kx.Node {
	s := opacityBandStyle
	scrim := p.Scrim.Color(p.Alpha)

	return Band.Props(BandProps{
		Key:   p.Band.id,
		ID:    p.Band.id,
		Label: p.Band.label,
		Bg:    p.Band.bg,
		Fg:    p.Band.fg,
		Style: s.Band,
	},
		ui.Box.Style(s.Cell.Background(scrim).Foreground(p.Scrim.Fg).Bold(true),
			kx.Textf("Bg RGBA(%d)", p.Alpha),
		),
		ui.Box.Style(s.Cell.Foreground(scrim).Bold(true),
			kx.Textf("Fg RGBA(%d)", p.Alpha),
		),
		ui.Box.Style(s.Cell.Merge(s.Fade).Opacity(p.Opacity),
			kx.Textf("Opacity(%.2f)", p.Opacity),
		),
	)
})

// OpacityStepStyle holds the styles of OpacityStep.
type OpacityStepStyle struct {
	Box   st.Style
	Title st.Style
	Badge st.Style
}

var opacityStepStyle = OpacityStepStyle{
	Box: st.S().
		Flex(1).
		Display(st.DisplayFlex).
		FlexDirection(st.FlexColumn).
		Padding(0, 1).
		Border(st.RoundedBorder(), demoutil.Amber).
		Background(st.RGB(44, 36, 78)).
		Foreground(demoutil.White),
	Title: st.S().Bold(true),
	Badge: st.S().
		Padding(0, 1).
		Background(demoutil.Cyan).
		Foreground(demoutil.InkDark).
		Bold(true),
}

// OpacityStepProps configures OpacityStep.
type OpacityStepProps struct {
	Key     string
	ID      string
	Title   string
	Badge   string
	Opacity float32
}

// OpacityStep renders a card whose whole subtree is drawn at a given opacity.
var OpacityStep = kx.FC("OpacityStep", func(p OpacityStepProps) kx.Node {
	s := opacityStepStyle

	return ui.Box(ui.BoxProps{ID: p.ID, Style: s.Box.Opacity(p.Opacity)},
		ui.Span.Style(s.Title,
			kx.Text(p.Title),
		),
		ui.Span.Style(s.Badge,
			kx.Text(p.Badge),
		),
	)
})

// HoverSwatchStyle holds the styles of HoverSwatch.
type HoverSwatchStyle struct {
	Box st.Style
	Btn st.Style
}

var hoverSwatchStyle = HoverSwatchStyle{
	Box: st.S().
		Flex(1).
		Padding(0, 1).
		Border(st.SingleBorder().Color(st.RGBA(255, 255, 255, 80))),
	Btn: st.S().
		Width(st.Pct(100)).
		Border(st.EmptyBorder()).
		Padding(0, 2).
		TextAlign(st.TextAlignCenter).
		Background(color.Transparent).
		Foreground(demoutil.White).
		Hover(st.S().Background(st.RGBA(255, 255, 255, 70))),
}

// HoverSwatchProps configures HoverSwatch.
type HoverSwatchProps struct {
	Key   string
	Label string
	Bg    color.Color
}

// HoverSwatch is a colored box with a button that blends white on hover.
var HoverSwatch = kx.FC("HoverSwatch", func(p HoverSwatchProps) kx.Node {
	s := hoverSwatchStyle

	return ui.Box.Style(s.Box.Background(p.Bg),
		ui.Button.Style(s.Btn,
			kx.Text(p.Label),
		),
	)
})

// OpacityBackdropStyle holds the styles of OpacityBackdrop.
type OpacityBackdropStyle struct {
	Card    st.Style
	Title   st.Style
	Info    st.Style
	Note    st.Style
	Actions st.Style
	Btn     st.Style
	Primary st.Style
}

var opacityBackdropStyle = OpacityBackdropStyle{
	Card: st.S().
		Width(st.Cells(52)).
		Padding(1, 2).
		Border(st.DoubleBorder().Color(demoutil.White)).
		Background(demoutil.HeaderBg).
		Foreground(demoutil.White),
	Title:   st.S().Margin(0, 0, 1, 0).Bold(true).TextAlign(st.TextAlignCenter),
	Info:    st.S().Foreground(demoutil.Cyan),
	Note:    st.S().Margin(0, 0, 1, 0),
	Actions: demoutil.RowStyle,
	Btn:     demoutil.BtnStyle,
	Primary: demoutil.BtnPrimaryStyle,
}

// OpacityBackdropProps configures OpacityBackdrop.
type OpacityBackdropProps struct {
	Scrim   scrimTint
	Alpha   int
	OnShift func(delta int)
	OnClose func()
}

// OpacityBackdrop is a dialog with a translucent scrim over the page.
var OpacityBackdrop = kx.FC("OpacityBackdrop", func(p OpacityBackdropProps) kx.Node {
	s := opacityBackdropStyle

	handleClose := func(event.Event) {
		p.OnClose()
	}

	decrease := func() {
		p.OnShift(-25)
	}

	increase := func() {
		p.OnShift(25)
	}

	return ui.Dialog(ui.DialogProps{
		ID:      "opacity-backdrop-dialog",
		Style:   st.S().Background(p.Scrim.Color(p.Alpha)),
		Open:    true,
		Modal:   true,
		ZIndex:  120,
		OnClose: handleClose,
	},
		ui.Box.Style(s.Card,
			ui.Box.Style(s.Title,
				kx.Text("Translucent Backdrop Overlay"),
			),
			ui.Box.Style(s.Info,
				kx.Textf("Backdrop: RGBA(%d, %d, %d, %d)",
					p.Scrim.R, p.Scrim.G, p.Scrim.B, p.Alpha),
			),
			ui.Box.Style(s.Note,
				kx.Text("Blends bands, borders, and text underneath."),
			),
			ui.Box.Style(s.Actions,
				ui.Button(ui.ButtonProps{
					ID:      "opacity-backdrop-minus",
					Style:   s.Btn,
					OnPress: decrease,
				},
					kx.Text("- Alpha"),
				),
				ui.Button(ui.ButtonProps{
					ID:      "opacity-backdrop-plus",
					Style:   s.Btn,
					OnPress: increase,
				},
					kx.Text("+ Alpha"),
				),
				ui.Button(ui.ButtonProps{
					ID:      "opacity-backdrop-close",
					Style:   s.Primary,
					OnPress: p.OnClose,
				},
					kx.Text("Close [o]"),
				),
			),
		),
	)
})

// OverlaysTabStyle holds the styles of OverlaysTab.
type OverlaysTabStyle struct {
	Panel       st.Style
	Status      st.Style
	Hint        st.Style
	Anchor      st.Style
	StageCenter st.Style
	StageEdge   st.Style
}

var overlaysTabStyle = OverlaysTabStyle{
	Panel:  demoutil.PanelStyle,
	Status: st.S().Foreground(demoutil.Amber).Bold(true),
	Hint:   demoutil.HintStyle,
	Anchor: st.S().
		Width(st.Cells(14)).
		Padding(1, 2).
		Border(st.SingleBorder().Color(demoutil.White)).
		Background(st.RGB(28, 120, 72)).
		Foreground(demoutil.White).
		Bold(true),
	StageCenter: demoutil.StageStyle.
		Height(st.Cells(15)).
		JustifyContent(st.JustifyCenter).
		AlignItems(st.AlignCenter),
	StageEdge: demoutil.StageStyle.
		Height(st.Cells(15)).
		JustifyContent(st.JustifyEnd).
		AlignItems(st.AlignEnd),
}

// OverlaysTab demonstrates top-layer dialogs and anchored overlays.
var OverlaysTab = kx.FC("OverlaysTab", func(kx.NoProps) kx.Node {
	s := overlaysTabStyle
	anchorRef := kx.UseRef[dom.Element](nil)

	centeredOpen, setCenteredOpen := kx.UseState(false)
	anchoredOpen, setAnchoredOpen := kx.UseState(true)
	placement, setPlacement := kx.UseState(geom.PlacementBottom)
	flip, setFlip := kx.UseState(true)
	edgeAnchor, setEdgeAnchor := kx.UseState(false)
	mounted, setMounted := kx.UseState(false)

	kx.UseLayoutEffect(func() {
		if !mounted() {
			setMounted(true)
		}
	})

	ui.UseKeyboard(func(e event.KeyEvent) {
		switch {
		case e.MatchString("o"):
			setCenteredOpen(!centeredOpen())
		case e.MatchString("a"):
			setAnchoredOpen(!anchoredOpen())
		case e.MatchString("t"):
			setPlacement(geom.PlacementTop)
		case e.MatchString("b"):
			setPlacement(geom.PlacementBottom)
		case e.MatchString("l"):
			setPlacement(geom.PlacementLeft)
		case e.MatchString("r"):
			setPlacement(geom.PlacementRight)
		case e.MatchString("f"):
			setFlip(!flip())
		case e.MatchString("e"):
			setEdgeAnchor(!edgeAnchor())
		}
	}, centeredOpen(), anchoredOpen(), flip(), edgeAnchor())

	stageStyle := s.StageCenter
	anchorMode := "Center"
	if edgeAnchor() {
		stageStyle = s.StageEdge
		anchorMode = "Right Edge"
	}

	showAnchored := anchoredOpen() && mounted() && anchorRef.Current != nil

	toggleCentered := func() {
		setCenteredOpen(!centeredOpen())
	}

	closeCentered := func() {
		setCenteredOpen(false)
	}

	toggleEdge := func() {
		setEdgeAnchor(!edgeAnchor())
	}

	toggleFlip := func() {
		setFlip(!flip())
	}

	toggleAnchored := func() {
		setAnchoredOpen(!anchoredOpen())
	}

	return ui.Box(ui.BoxProps{ID: "tab-panel-overlays", Style: s.Panel},
		demoutil.SectionCard(
			"styling-overlays-card",
			"Top-Layer Dialog & Anchored Overlays",
			"ui.Dialog · popover",
			ui.Box(ui.BoxProps{ID: "overlay-status", Style: s.Status},
				kx.Textf("Anchor: %s | Placement: %s | Flip: %v",
					anchorMode, placementLabel(placement()), flip()),
			),
			ui.Box.Style(s.Hint,
				kx.Text("Keys: [o] dialog · [t/b/l/r] placement · "+
					"[e] edge anchor (tests Flip on Right) · [f] flip · [a] anchored"),
			),
			OverlayToolbar.Props(OverlayToolbarProps{
				Centered:         centeredOpen(),
				Placement:        placement(),
				EdgeAnchor:       edgeAnchor(),
				Flip:             flip(),
				Anchored:         anchoredOpen(),
				OnToggleCentered: toggleCentered,
				OnPlacement:      setPlacement,
				OnToggleEdge:     toggleEdge,
				OnToggleFlip:     toggleFlip,
				OnToggleAnchored: toggleAnchored,
			}),
			ui.Box.Style(stageStyle,
				ui.Box(ui.BoxProps{ID: "overlay-anchor", Ref: anchorRef, Style: s.Anchor},
					kx.Text("ANCHOR"),
				),
			),
		),
		kx.If(centeredOpen(), func() kx.Node {
			return CenteredDialog.Props(CenteredDialogProps{OnClose: closeCentered})
		}),
		kx.If(showAnchored, func() kx.Node {
			return AnchoredPopover.Props(AnchoredPopoverProps{
				Anchor:    anchorRef.Current,
				Placement: placement(),
				Flip:      flip(),
			})
		}),
	)
})

// OverlayToolbarProps configures OverlayToolbar.
type OverlayToolbarProps struct {
	Centered         bool
	Placement        geom.Placement
	EdgeAnchor       bool
	Flip             bool
	Anchored         bool
	OnToggleCentered func()
	OnPlacement      func(geom.Placement)
	OnToggleEdge     func()
	OnToggleFlip     func()
	OnToggleAnchored func()
}

// OverlayToolbarStyle holds the styles of OverlayToolbar.
type OverlayToolbarStyle struct {
	Bar st.Style
}

var overlayToolbarStyle = OverlayToolbarStyle{
	Bar: demoutil.ToolbarStyle,
}

// OverlayToolbar toggles the dialog, picks a placement and flips the anchor.
var OverlayToolbar = kx.FC("OverlayToolbar", func(p OverlayToolbarProps) kx.Node {
	s := overlayToolbarStyle

	return ui.Box.Style(s.Bar,
		Chip.Props(ChipProps{
			ID:      "overlay-centered-btn",
			Label:   "Centered Dialog",
			Active:  p.Centered,
			OnPress: p.OnToggleCentered,
		}),
		kx.Map(placements, func(pl placementSpec, _ int) kx.Node {
			return Chip.Props(ChipProps{
				Key:    pl.ID,
				ID:     pl.ID,
				Label:  pl.Label,
				Active: p.Placement == pl.Value,
				OnPress: func() {
					p.OnPlacement(pl.Value)
				},
			})
		}),
		Chip.Props(ChipProps{
			ID:      "overlay-edge",
			Label:   "Right Edge",
			Active:  p.EdgeAnchor,
			OnPress: p.OnToggleEdge,
		}),
		Chip.Props(ChipProps{
			ID:      "overlay-flip",
			Label:   "Flip",
			Active:  p.Flip,
			OnPress: p.OnToggleFlip,
		}),
		Chip.Props(ChipProps{
			ID:      "overlay-anchored-toggle",
			Label:   "Anchored",
			Active:  p.Anchored,
			OnPress: p.OnToggleAnchored,
		}),
	)
})

// CenteredDialogStyle holds the styles of CenteredDialog.
type CenteredDialogStyle struct {
	Backdrop st.Style
	Card     st.Style
	Title    st.Style
	Actions  st.Style
	Key      st.Style
	Close    st.Style
}

var centeredDialogStyle = CenteredDialogStyle{
	Backdrop: st.S().Background(st.RGBA(10, 14, 24, 170)),
	Card: st.S().
		Width(st.Cells(48)).
		Padding(1, 2).
		Border(st.DoubleBorder().Color(demoutil.Rose)).
		Background(st.RGB(58, 28, 38)).
		Foreground(demoutil.White),
	Title: st.S().Margin(0, 0, 1, 0).Bold(true).TextAlign(st.TextAlignCenter),
	Actions: st.S().
		Margin(1, 0, 0, 0).
		Display(st.DisplayFlex).
		FlexDirection(st.FlexRow).
		AlignItems(st.AlignCenter).
		Gap(0, 2),
	Key:   st.S().Bold(true),
	Close: demoutil.BtnPrimaryStyle,
}

// CenteredDialogProps configures CenteredDialog.
type CenteredDialogProps struct {
	OnClose func()
}

// CenteredDialog is a top-layer dialog with a translucent backdrop.
var CenteredDialog = kx.FC("CenteredDialog", func(p CenteredDialogProps) kx.Node {
	s := centeredDialogStyle

	handleClose := func(event.Event) {
		p.OnClose()
	}

	return ui.Dialog(ui.DialogProps{
		ID:      "overlay-centered-dialog",
		Style:   s.Backdrop,
		Open:    true,
		Modal:   true,
		ZIndex:  120,
		OnClose: handleClose,
	},
		ui.Box.Style(s.Card,
			ui.Box.Style(s.Title,
				kx.Text("I am a Top-Layer Dialog!"),
			),
			ui.Span.Style(st.S(),
				kx.Text("Rendered in the top layer with a translucent RGBA "+
					"backdrop and focus trap."),
			),
			ui.Box.Style(s.Actions,
				ui.Span.Style(s.Key,
					kx.Text("[o] close"),
				),
				ui.Button(ui.ButtonProps{
					ID:      "overlay-dialog-close",
					Style:   s.Close,
					OnPress: p.OnClose,
				},
					kx.Text("Close Overlay"),
				),
			),
		),
	)
})

// AnchoredPopoverStyle holds the styles of AnchoredPopover.
type AnchoredPopoverStyle struct {
	Box   st.Style
	Title st.Style
}

var anchoredPopoverStyle = AnchoredPopoverStyle{
	Box: st.S().
		Display(st.DisplayInlineBlock).
		Padding(0, 1).
		Border(st.DoubleBorder().Color(demoutil.Cyan)).
		Background(st.RGB(110, 28, 42)).
		Foreground(demoutil.White),
	Title: st.S().Bold(true),
}

// AnchoredPopoverProps configures AnchoredPopover.
type AnchoredPopoverProps struct {
	Anchor    dom.Element
	Placement geom.Placement
	Flip      bool
}

// AnchoredPopover is a small popover attached to an anchor element.
var AnchoredPopover = kx.FC("AnchoredPopover", func(p AnchoredPopoverProps) kx.Node {
	s := anchoredPopoverStyle
	popover := kx.UseRef[dom.Element](nil)

	kx.UseLayoutEffect(func() {
		if popover.Current != nil {
			_ = popover.Current.ShowPopover(dom.PopoverOptions{Source: p.Anchor})
		}
	})

	return ui.Box(ui.BoxProps{
		ID:      "overlay-anchored",
		Ref:     popover,
		Popover: dom.PopoverManual,
		Style:   placePopover(s.Box, p.Placement, p.Flip),
	},
		ui.Box.Style(s.Title,
			kx.Text("I am a Popover"),
		),
		ui.Box(ui.BoxProps{},
			kx.Text("Smart flip on edge!"),
		),
	)
})

// BordersScrollTabStyle holds the styles of BordersScrollTab.
type BordersScrollTabStyle struct {
	Panel st.Style
}

var bordersScrollTabStyle = BordersScrollTabStyle{
	Panel: demoutil.PanelStyle.Gap(1, 0),
}

// BordersScrollTab demonstrates border styles and custom scrollbars.
var BordersScrollTab = kx.FC("BordersScrollTab", func(kx.NoProps) kx.Node {
	s := bordersScrollTabStyle

	return ui.Box(ui.BoxProps{ID: "tab-panel-borders", Style: s.Panel},
		BorderStylesCard(),
		ScrollbarCard(),
	)
})

// BorderStylesCardStyle holds the styles of BorderStylesCard.
type BorderStylesCardStyle struct {
	Row     st.Style
	Toolbar st.Style
}

var borderStylesCardStyle = BorderStylesCardStyle{
	Row:     demoutil.RowStyle,
	Toolbar: demoutil.ToolbarStyle.Margin(0, 0, 0, 0),
}

// BorderStylesCard shows border kinds and how collapsed borders resolve.
var BorderStylesCard = kx.FC("BorderStylesCard", func(kx.NoProps) kx.Node {
	s := borderStylesCardStyle
	collapseOn, setCollapseOn := kx.UseState(true)
	mixedBorders, setMixedBorders := kx.UseState(true)

	toggleCollapse := func() {
		setCollapseOn(!collapseOn())
	}

	toggleMixed := func() {
		setMixedBorders(!mixedBorders())
	}

	return demoutil.SectionCard(
		"styling-borders-card",
		"Border Styles, Custom Glyphs & Precedence",
		"BorderStyle · BorderCollapse",
		ui.Box.Style(s.Row,
			kx.Map(borderSamples, func(b borderSample, _ int) kx.Node {
				return BorderSample.Props(BorderSampleProps{
					Key:   b.ID,
					ID:    b.ID,
					Label: b.Label,
					Style: b.Style,
				})
			}),
		),
		ui.Box.Style(s.Toolbar,
			Chip.Props(ChipProps{
				ID:      "border-collapse-toggle",
				Label:   "BorderCollapse",
				Active:  collapseOn(),
				OnPress: toggleCollapse,
			}),
			Chip.Props(ChipProps{
				ID:      "border-mixed-toggle",
				Label:   "Double > Single Precedence",
				Active:  mixedBorders(),
				OnPress: toggleMixed,
			}),
		),
		JunctionTable.Props(JunctionTableProps{Collapse: collapseOn(), Mixed: mixedBorders()}),
	)
})

// JunctionTableStyle holds the styles of JunctionTable.
type JunctionTableStyle struct {
	Table  st.Style
	Cell   st.Style
	Winner st.Style
}

var junctionTableStyle = JunctionTableStyle{
	Table:  st.S().Border(st.SingleBorder().Color(demoutil.Cyan)),
	Cell:   st.S().Padding(0, 1).Border(st.SingleBorder().Color(demoutil.Cyan)),
	Winner: st.S().Padding(0, 1).Border(st.DoubleBorder().Color(demoutil.Amber)),
}

// JunctionTableProps configures JunctionTable.
type JunctionTableProps struct {
	Collapse bool
	Mixed    bool
}

// JunctionTable shows how double and single borders resolve where cells meet.
var JunctionTable = kx.FC("JunctionTable", func(p JunctionTableProps) kx.Node {
	s := junctionTableStyle

	collapseMode := st.BorderSeparate
	if p.Collapse {
		collapseMode = st.BorderCollapse
	}

	winnerCell := s.Cell
	if p.Mixed {
		winnerCell = s.Winner
	}

	return ui.Table(ui.TableProps{
		ID:    "borders-junction-table",
		Style: s.Table.BorderCollapse(collapseMode),
	},
		ui.TR(ui.TRProps{},
			ui.TD.Style(winnerCell,
				kx.Text("Top-Left (Double)"),
			),
			ui.TD.Style(s.Cell,
				kx.Text("Top-Right Cell"),
			),
		),
		ui.TR(ui.TRProps{},
			ui.TD.Style(s.Cell,
				kx.Text("Bottom-Left Cell"),
			),
			ui.TD.Style(s.Cell,
				kx.Text("Bottom-Right Cell"),
			),
		),
	)
})

// BorderSampleStyle holds the styles of BorderSample.
type BorderSampleStyle struct {
	Box st.Style
}

var borderSampleStyle = BorderSampleStyle{
	Box: st.S().
		MinWidth(st.Cells(10)).
		TextAlign(st.TextAlignCenter).
		Padding(0, 1).
		Background(demoutil.ControlBg).
		Foreground(demoutil.White),
}

// BorderSampleProps configures BorderSample.
type BorderSampleProps struct {
	Key   string
	ID    string
	Label string
	Style st.Style
}

// BorderSample is a labelled box drawn with the border style it is given.
var BorderSample = kx.FC("BorderSample", func(p BorderSampleProps) kx.Node {
	s := borderSampleStyle

	return ui.Box(ui.BoxProps{ID: p.ID, Style: s.Box.Merge(p.Style)},
		kx.Text(p.Label),
	)
})

// ScrollbarCardStyle holds the styles of ScrollbarCard.
type ScrollbarCardStyle struct {
	Viewport st.Style
	Row      st.Style
	AltRow   st.Style
}

var scrollbarCardStyle = ScrollbarCardStyle{
	Viewport: st.S().
		Width(st.Pct(100)).
		Height(st.Cells(5)).
		Border(st.RoundedBorder(), demoutil.Line).
		OverflowY(st.OverflowAuto).
		ScrollbarY(true),
	Row: st.S().
		Padding(0, 1).
		Foreground(demoutil.White).
		Background(st.RGB(28, 32, 46)),
	AltRow: st.S().Background(st.RGB(34, 40, 56)),
}

// ScrollbarCard styles a scroll viewport and drives it from buttons.
var ScrollbarCard = kx.FC("ScrollbarCard", func(kx.NoProps) kx.Node {
	s := scrollbarCardStyle
	scrollRef := kx.UseRef[dom.Element](nil)
	scrollY, setScrollY := kx.UseState(0)
	scrollTheme, setScrollTheme := kx.UseState("neon")

	viewport := s.Viewport
	switch scrollTheme() {
	case "neon":
		viewport = viewport.
			ScrollbarColor(demoutil.Cyan, st.RGB(34, 44, 62)).
			ScrollbarThumbHover(demoutil.Amber).
			ScrollbarThumbActive(demoutil.White)
	case "glyphs":
		viewport = viewport.
			ScrollbarThumb('▓', demoutil.Mint).
			ScrollbarTrack('░', demoutil.Line).
			ScrollbarThumbHover(demoutil.Amber).
			ScrollbarThumbActive(demoutil.White)
	}

	scrollBy := func(dy float32) {
		if scrollRef.Current != nil {
			scrollRef.Current.ScrollBy(0, dy)
			_, y := scrollRef.Current.Scroll()
			setScrollY(int(y))
		}
	}

	scrollDown := func() {
		scrollBy(3)
	}

	scrollUp := func() {
		scrollBy(-3)
	}

	scrollTop := func() {
		if scrollRef.Current != nil {
			scrollRef.Current.ScrollTo(0, 0)
			_, y := scrollRef.Current.Scroll()
			setScrollY(int(y))
		}
	}

	syncScroll := func(*event.ScrollEvent) {
		if scrollRef.Current != nil {
			_, y := scrollRef.Current.Scroll()
			setScrollY(int(y))
		}
	}

	return demoutil.SectionCard(
		"styling-scroll-card",
		"Custom Scrollbar Styling & Overflow Clipping",
		"ScrollbarColor · Thumb/Track",
		ScrollToolbar.Props(ScrollToolbarProps{
			Theme:   scrollTheme(),
			ScrollY: scrollY(),
			OnTheme: setScrollTheme,
			OnDown:  scrollDown,
			OnUp:    scrollUp,
			OnTop:   scrollTop,
		}),
		ui.Box(ui.BoxProps{
			ID:       "scroll-viewport",
			Ref:      scrollRef,
			Style:    viewport,
			OnScroll: syncScroll,
		},
			kx.Map(indexes(14), func(i int, _ int) kx.Node {
				n := i + 1

				return ui.Box(ui.BoxProps{
					Key:   fmt.Sprintf("scroll-row-%d", n),
					Style: s.Row.When(n%2 == 0, s.AltRow),
				},
					kx.Textf("Log entry #%02d — overflow:auto clips cleanly "+
						"to the styled scroll viewport", n),
				)
			}),
		),
	)
})

// ScrollToolbarStyle holds the styles of ScrollToolbar.
type ScrollToolbarStyle struct {
	Bar     st.Style
	Primary st.Style
	Btn     st.Style
	Readout st.Style
}

var scrollToolbarStyle = ScrollToolbarStyle{
	Bar:     demoutil.ToolbarStyle.Margin(0, 0, 0, 0),
	Primary: demoutil.BtnPrimaryStyle,
	Btn:     demoutil.BtnStyle,
	Readout: st.S().Foreground(demoutil.Amber).Padding(0, 1),
}

// ScrollToolbarProps configures ScrollToolbar.
type ScrollToolbarProps struct {
	Theme   string
	ScrollY int
	OnTheme func(theme string)
	OnDown  func()
	OnUp    func()
	OnTop   func()
}

// ScrollToolbar picks a scrollbar theme and scrolls the viewport.
var ScrollToolbar = kx.FC("ScrollToolbar", func(p ScrollToolbarProps) kx.Node {
	s := scrollToolbarStyle

	return ui.Box.Style(s.Bar,
		kx.Map(scrollThemes, func(t scrollThemeSpec, _ int) kx.Node {
			return Chip.Props(ChipProps{
				Key:    t.ID,
				ID:     t.ID,
				Label:  t.Label,
				Active: p.Theme == t.Value,
				OnPress: func() {
					p.OnTheme(t.Value)
				},
			})
		}),
		ui.Button(ui.ButtonProps{
			ID:      "scroll-down-btn",
			Style:   s.Primary,
			OnPress: p.OnDown,
		},
			kx.Text("Scroll Down"),
		),
		ui.Button(ui.ButtonProps{
			ID:      "scroll-up-btn",
			Style:   s.Btn,
			OnPress: p.OnUp,
		},
			kx.Text("Scroll Up"),
		),
		ui.Button(ui.ButtonProps{
			ID:      "scroll-top-btn",
			Style:   s.Btn,
			OnPress: p.OnTop,
		},
			kx.Text("Top"),
		),
		ui.Span(ui.SpanProps{ID: "scroll-readout", Style: s.Readout},
			kx.Textf("ScrollY: %d", p.ScrollY),
		),
	)
})

// PseudoStatesTabStyle holds the styles of PseudoStatesTab.
type PseudoStatesTabStyle struct {
	Panel st.Style
}

var pseudoStatesTabStyle = PseudoStatesTabStyle{
	Panel: demoutil.PanelStyle.Gap(1, 0),
}

// PseudoStatesTab demonstrates :hover, :focus, :focus-within, :disabled and :checked.
var PseudoStatesTab = kx.FC("PseudoStatesTab", func(kx.NoProps) kx.Node {
	s := pseudoStatesTabStyle
	presses, setPresses := kx.UseState(0)

	press := func() {
		setPresses(presses() + 1)
	}

	return ui.Box(ui.BoxProps{ID: "tab-panel-pseudo", Style: s.Panel},
		PseudoInteractiveCard.Props(PseudoInteractiveCardProps{
			Presses: presses(),
			OnPress: press,
		}),
		FocusWithinCard(),
		PseudoControlsCard.Props(PseudoControlsCardProps{OnPress: press}),
	)
})

// PseudoInteractiveCardStyle holds the styles of PseudoInteractiveCard.
type PseudoInteractiveCardStyle struct {
	Hint         st.Style
	Row          st.Style
	Interactive  st.Style
	FocusVisible st.Style
	Count        st.Style
}

var pseudoInteractiveCardStyle = PseudoInteractiveCardStyle{
	Hint: demoutil.HintStyle.Margin(0, 0, 0, 0),
	Row:  demoutil.RowStyle,
	Interactive: st.S().
		Padding(0, 2).
		Border(st.RoundedBorder(), demoutil.Line).
		Background(demoutil.ControlBg).
		Foreground(demoutil.White).
		Hover(st.S().
			Background(st.RGB(56, 82, 130)).
			Border(st.RoundedBorder(), demoutil.Cyan)).
		Focus(st.S().Border(st.DoubleBorder(), demoutil.Amber).Bold(true)).
		Pseudo(st.PseudoHover|st.PseudoFocus, st.S().
			Background(st.RGB(72, 60, 128)).
			Border(st.DoubleBorder(), demoutil.Cyan)).
		Active(st.S().Background(demoutil.Mint).Foreground(demoutil.InkDark).Bold(true)),
	FocusVisible: st.S().
		Padding(0, 2).
		Border(st.RoundedBorder(), demoutil.Line).
		Background(demoutil.ControlBg).
		Foreground(demoutil.White).
		Hover(st.S().Background(demoutil.ControlHover)).
		FocusVisible(st.S().
			Border(st.DoubleBorder(), demoutil.Mint).
			Foreground(demoutil.Mint).
			Bold(true)).
		Active(st.S().Background(demoutil.Accent).Foreground(demoutil.InkDark).Bold(true)),
	Count: st.S().Foreground(demoutil.Amber),
}

// PseudoInteractiveCardProps configures PseudoInteractiveCard.
type PseudoInteractiveCardProps struct {
	Presses int
	OnPress func()
}

// PseudoInteractiveCard shows hover, focus, focus-visible and active styling.
var PseudoInteractiveCard = kx.FC("PseudoInteractiveCard", func(
	p PseudoInteractiveCardProps,
) kx.Node {
	s := pseudoInteractiveCardStyle

	return demoutil.SectionCard(
		"styling-pseudo-interactive",
		":hover, :focus, :focus-visible & :active",
		"PseudoState · Pseudo()",
		ui.Box.Style(s.Hint,
			kx.Text("Left uses :focus + :hover|:focus compound rule; "+
				"right uses :focus-visible (Tab vs click)."),
		),
		ui.Box.Style(s.Row,
			ui.Button(ui.ButtonProps{
				ID:      "pseudo-action-btn",
				Style:   s.Interactive,
				OnPress: p.OnPress,
			},
				kx.Text("Hover / Focus / Press Me"),
			),
			ui.Button(ui.ButtonProps{
				ID:      "pseudo-focus-visible-btn",
				Style:   s.FocusVisible,
				OnPress: p.OnPress,
			},
				kx.Text(":focus-visible Only (Tab)"),
			),
			ui.Span(ui.SpanProps{ID: "pseudo-press-count", Style: s.Count},
				kx.Textf("Presses: %d", p.Presses),
			),
		),
	)
})

// FocusWithinCardStyle holds the styles of FocusWithinCard.
type FocusWithinCardStyle struct {
	Card  st.Style
	Head  st.Style
	Title st.Style
	Tag   st.Style
	Hint  st.Style
	Row   st.Style
	Input st.Style
	Btn   st.Style
}

var focusWithinCardStyle = FocusWithinCardStyle{
	Card: demoutil.CardStyle.FocusWithin(st.S().
		Border(st.DoubleBorder(), demoutil.Cyan).
		Background(st.RGB(28, 36, 54))),
	Head:  demoutil.CardHeadStyle,
	Title: demoutil.CardTitleStyle,
	Tag:   demoutil.CardTagStyle,
	Hint:  demoutil.HintStyle.Margin(0, 0, 0, 0),
	Row:   demoutil.RowStyle,
	Input: demoutil.InputStyle.Width(st.Cells(38)),
	Btn:   demoutil.BtnStyle,
}

// FocusWithinCard highlights its border while a descendant has focus.
var FocusWithinCard = kx.FC("FocusWithinCard", func(kx.NoProps) kx.Node {
	s := focusWithinCardStyle
	withinText, setWithinText := kx.UseState("")

	clearText := func() {
		setWithinText("")
	}

	return ui.Box(ui.BoxProps{ID: "styling-pseudo-within", Style: s.Card},
		ui.Box.Style(s.Head,
			ui.Span.Style(s.Title,
				kx.Text(":focus-within Container"),
			),
			ui.Span.Style(s.Tag,
				kx.Text("FocusWithin"),
			),
		),
		ui.Box.Style(s.Hint,
			kx.Text("Focus the input or button below to highlight this entire card border."),
		),
		ui.Box.Style(s.Row,
			ui.Input(ui.InputProps{
				ID:            "pseudo-within-input",
				Value:         withinText(),
				Placeholder:   "Focus here to trigger :focus-within",
				Style:         s.Input,
				OnValueChange: setWithinText,
			}),
			ui.Button(ui.ButtonProps{
				ID:      "pseudo-within-btn",
				Style:   s.Btn,
				OnPress: clearText,
			},
				kx.Text("Clear"),
			),
		),
	)
})

// PseudoControlsCardStyle holds the styles of PseudoControlsCard.
type PseudoControlsCardStyle struct {
	Row          st.Style
	Target       st.Style
	Btn          st.Style
	Checkbox     st.Style
	Label        st.Style
	LabelChecked st.Style
}

var pseudoControlsCardStyle = PseudoControlsCardStyle{
	Row: demoutil.RowStyle,
	Target: st.S().
		Padding(0, 2).
		Border(st.RoundedBorder(), demoutil.Accent).
		Background(demoutil.Accent).
		Foreground(demoutil.InkDark).
		Bold(true).
		Disabled(st.S().
			Border(st.SingleBorder(), st.RGB(60, 64, 78)).
			Background(st.RGB(32, 34, 42)).
			Foreground(st.RGB(100, 106, 120))),
	Btn: demoutil.BtnStyle,
	Checkbox: st.S().
		Foreground(demoutil.Muted).
		Checked(st.S().Foreground(demoutil.Mint).Bold(true)),
	Label:        st.S().Foreground(demoutil.White),
	LabelChecked: st.S().Foreground(demoutil.Mint).Bold(true),
}

// PseudoControlsCardProps configures PseudoControlsCard.
type PseudoControlsCardProps struct {
	OnPress func()
}

// PseudoControlsCard shows :disabled and :checked styling.
var PseudoControlsCard = kx.FC("PseudoControlsCard", func(p PseudoControlsCardProps) kx.Node {
	s := pseudoControlsCardStyle
	checked, setChecked := kx.UseState(false)
	targetDisabled, setTargetDisabled := kx.UseState(true)

	targetLabel := "Enabled Action"
	if targetDisabled() {
		targetLabel = "Disabled Action"
	}

	checkLabel := "Enable notifications"
	if checked() {
		checkLabel = "Notifications enabled (:checked)"
	}

	toggleDisabled := func() {
		setTargetDisabled(!targetDisabled())
	}

	return demoutil.SectionCard(
		"styling-pseudo-controls",
		":disabled & :checked",
		"Disabled · Checked",
		ui.Box.Style(s.Row,
			ui.Button(ui.ButtonProps{
				ID:       "pseudo-disabled-target",
				Disabled: targetDisabled(),
				Style:    s.Target,
				OnPress:  p.OnPress,
			},
				kx.Text(targetLabel),
			),
			ui.Button(ui.ButtonProps{
				ID:      "pseudo-toggle-disabled",
				Style:   s.Btn,
				OnPress: toggleDisabled,
			},
				kx.Text("Toggle Disabled"),
			),
		),
		ui.Box.Style(s.Row,
			ui.Checkbox(ui.CheckboxProps{
				ID:              "pseudo-checkbox",
				Checked:         checked(),
				Style:           s.Checkbox,
				OnCheckedChange: setChecked,
			}),
			ui.Label(ui.LabelProps{
				For:   "pseudo-checkbox",
				Style: s.Label.When(checked(), s.LabelChecked),
			},
				kx.Text(checkLabel),
			),
		),
	)
})

// ThemesCascadeTabStyle holds the styles of ThemesCascadeTab.
type ThemesCascadeTabStyle struct {
	Panel st.Style
}

var themesCascadeTabStyle = ThemesCascadeTabStyle{
	Panel: demoutil.PanelStyle.Padding(0, 2).Gap(1, 0),
}

// ThemesCascadeTab demonstrates theme contexts, color-scheme media and the cascade.
var ThemesCascadeTab = kx.FC("ThemesCascadeTab", func(_ kx.NoProps) kx.Node {
	s := themesCascadeTabStyle

	return ui.Box(ui.BoxProps{ID: "tab-panel-themes", Style: s.Panel},
		ThemeContextCard(),
		ColorSchemeCard(),
		CascadeCard(),
	)
})

// ThemeContextCardStyle holds the styles of ThemeContextCard.
type ThemeContextCardStyle struct {
	Bar st.Style
}

var themeContextCardStyle = ThemeContextCardStyle{
	Bar: demoutil.ToolbarStyle.Margin(0, 0, 0, 0),
}

// ThemeContextCard switches the theme provided to a preview card.
var ThemeContextCard = kx.FC("ThemeContextCard", func(_ kx.NoProps) kx.Node {
	s := themeContextCardStyle
	themeID, setThemeID := kx.UseState("midnight")

	return demoutil.SectionCard(
		"styling-theme-ctx",
		"Theme Context Provider",
		"kitex.CreateContext",
		ui.Box.Style(s.Bar,
			kx.Map(themeChoices, func(c themeChoice, _ int) kx.Node {
				return Chip.Props(ChipProps{
					Key:    c.ID,
					ID:     "theme-" + c.ID,
					Label:  c.Theme.Name,
					Active: themeID() == c.ID,
					OnPress: func() {
						setThemeID(c.ID)
					},
				})
			}),
		),
		demoThemeCtx.Provider(themeByID(themeID()), ThemedPreviewCard()),
	)
})

// ThemedPreviewCardStyle holds the styles of ThemedPreviewCard.
type ThemedPreviewCardStyle struct {
	Row  st.Style
	Text st.Style
}

var themedPreviewCardStyle = ThemedPreviewCardStyle{
	Row:  demoutil.RowStyle,
	Text: st.S(),
}

// ThemedPreviewCard reads its colors from the theme context.
var ThemedPreviewCard = kx.FC("ThemedPreviewCard", func(_ kx.NoProps) kx.Node {
	s := themedPreviewCardStyle
	theme := kx.UseContext(demoThemeCtx)
	pings, setPings := kx.UseState(0)

	ping := func() {
		setPings(pings() + 1)
	}

	return ui.Box(ui.BoxProps{ID: "theme-preview-card", Style: theme.Card},
		ui.Box.Style(s.Row,
			ui.Span(ui.SpanProps{ID: "theme-active-badge", Style: theme.Badge},
				kx.Textf("Theme: %s", theme.Name),
			),
			ui.Span.Style(s.Text,
				kx.Text("Descendants read styles via kitex.UseContext without prop drilling."),
			),
		),
		ui.Box.Style(s.Row,
			ui.Button(ui.ButtonProps{
				ID:      "theme-ping-btn",
				Style:   theme.Button,
				OnPress: ping,
			},
				kx.Text("Themed Action"),
			),
			ui.Span.Style(s.Text,
				kx.Textf("Pings: %d", pings()),
			),
		),
	)
})

// ColorSchemeCardStyle holds the styles of ColorSchemeCard.
type ColorSchemeCardStyle struct {
	Bar     st.Style
	Readout st.Style
	Preview st.Style
}

var colorSchemeCardStyle = ColorSchemeCardStyle{
	Bar:     demoutil.ToolbarStyle.Margin(0, 0, 0, 0),
	Readout: st.S().Foreground(demoutil.Amber).Padding(0, 1),
	Preview: st.S().
		Padding(0, 2).
		Border(st.RoundedBorder(), demoutil.Line).
		Background(st.RGB(20, 24, 36)).
		Foreground(demoutil.White).
		Media(st.Q().Dark(), st.S().
			Background(st.RGB(17, 26, 46)).
			Border(st.RoundedBorder(), demoutil.Cyan).
			Foreground(st.Hex("#e2e8f0"))).
		Media(st.Q().Light(), st.S().
			Background(st.Hex("#f1f5f9")).
			Border(st.RoundedBorder(), st.RGB(50, 90, 160)).
			Foreground(st.Hex("#1e293b"))),
}

// ColorSchemeCard simulates the host color scheme to trigger media rules.
var ColorSchemeCard = kx.FC("ColorSchemeCard", func(_ kx.NoProps) kx.Node {
	s := colorSchemeCardStyle
	scheme := ui.UseColorScheme()
	getDoc := ui.UseDocument()

	simulateDark := func() {
		setHostColorScheme(getDoc(), theme.PreferenceDark)
	}

	simulateLight := func() {
		setHostColorScheme(getDoc(), theme.PreferenceLight)
	}

	return demoutil.SectionCard(
		"styling-color-scheme",
		"Host ColorScheme Media Rules",
		"MediaQuery.ColorScheme",
		ui.Box.Style(s.Bar,
			Chip.Props(ChipProps{
				ID:      "scheme-dark",
				Label:   "Simulate Dark",
				Active:  scheme == st.ColorSchemeDark,
				OnPress: simulateDark,
			}),
			Chip.Props(ChipProps{
				ID:      "scheme-light",
				Label:   "Simulate Light",
				Active:  scheme == st.ColorSchemeLight,
				OnPress: simulateLight,
			}),
			ui.Span(ui.SpanProps{ID: "scheme-readout", Style: s.Readout},
				kx.Textf("Host Scheme: %s", colorSchemeLabel(scheme)),
			),
		),
		ui.Box(ui.BoxProps{ID: "scheme-preview-box", Style: s.Preview},
			kx.Textf("Media(ColorScheme) adaptive panel — active scheme: %s",
				colorSchemeLabel(scheme)),
		),
	)
})

// CascadeCardStyle holds the styles of CascadeCard.
type CascadeCardStyle struct {
	Row        st.Style
	Badge      st.Style
	BadgeAlert st.Style
	Parent     st.Style
	Plain      st.Style
	Override   st.Style
	Reset      st.Style
}

var cascadeCardStyle = CascadeCardStyle{
	Row: demoutil.RowStyle,
	Badge: st.S().
		Padding(0, 1).
		Background(st.RGB(32, 98, 68)).
		Foreground(demoutil.White).
		Bold(true),
	BadgeAlert: st.S().Background(st.RGB(185, 58, 72)).Foreground(demoutil.White),
	Parent: st.S().
		Padding(0, 1).
		Border(st.SingleBorder(), demoutil.Line).
		Background(demoutil.StageBg).
		Foreground(demoutil.Cyan).
		Bold(true).
		Italic(true),
	Plain:    st.S(),
	Override: st.S().Foreground(demoutil.Mint),
	Reset:    st.S().Foreground(demoutil.White).Bold(false).Italic(false),
}

// CascadeCard shows inheritance, overrides and conditional style merges.
var CascadeCard = kx.FC("CascadeCard", func(_ kx.NoProps) kx.Node {
	s := cascadeCardStyle
	alertMode, setAlertMode := kx.UseState(false)

	badgeLabel := "BUILD PASSING (When=false)"
	if alertMode() {
		badgeLabel = "BUILD FAILED (When=true)"
	}

	toggleAlert := func() {
		setAlertMode(!alertMode())
	}

	return demoutil.SectionCard(
		"styling-cascade-card",
		"Cascade, Inheritance & Conditional Merge",
		"Inherit · When · Optional",
		ui.Box.Style(s.Row,
			Chip.Props(ChipProps{
				ID:      "cascade-alert-toggle",
				Label:   "Alert Mode (.When)",
				Active:  alertMode(),
				OnPress: toggleAlert,
			}),
			ui.Span(ui.SpanProps{
				ID:    "cascade-status-badge",
				Style: s.Badge.When(alertMode(), s.BadgeAlert),
			},
				kx.Text(badgeLabel),
			),
		),
		ui.Box.Style(s.Parent,
			ui.Span.Style(s.Plain,
				kx.Text("Parent sets Cyan + Bold + Italic -> "),
			),
			ui.Span.Style(s.Override,
				kx.Text("Child overrides Mint (inherits Bold+Italic) -> "),
			),
			ui.Span.Style(s.Reset,
				kx.Text("Child resets Bold(false)+Italic(false)"),
			),
		),
	)
})

// FiltersBlendTabStyle holds the styles of FiltersBlendTab.
type FiltersBlendTabStyle struct {
	Panel st.Style
}

var filtersBlendTabStyle = FiltersBlendTabStyle{
	Panel: st.S().
		Display(st.DisplayFlex).
		FlexDirection(st.FlexColumn).
		Width(st.Pct(100)).
		Gap(1, 0),
}

// FiltersBlendTab demonstrates backdrop filters and mix-blend modes.
var FiltersBlendTab = kx.FC("FiltersBlendTab", func(_ kx.NoProps) kx.Node {
	s := filtersBlendTabStyle
	filterIdx, setFilterIdx := kx.UseState(2)
	backdropOpen, setBackdropOpen := kx.UseState(false)

	ui.UseKeyboard(func(e event.KeyEvent) {
		switch {
		case e.MatchString("f"):
			setBackdropOpen(!backdropOpen())
		case e.MatchString("esc") && backdropOpen():
			setBackdropOpen(false)
		}
	}, backdropOpen())

	cycleFilter := func(delta int) {
		n := len(termFilterPresets)
		setFilterIdx((filterIdx() + delta + n) % n)
	}

	previousFilter := func() {
		cycleFilter(-1)
	}

	nextFilter := func() {
		cycleFilter(1)
	}

	toggleBackdrop := func() {
		setBackdropOpen(!backdropOpen())
	}

	closeBackdrop := func() {
		setBackdropOpen(false)
	}

	return ui.Box.Style(s.Panel,
		BackdropFilterCard.Props(BackdropFilterCardProps{
			Active:         filterIdx(),
			BackdropOpen:   backdropOpen(),
			OnSelect:       setFilterIdx,
			OnToggleDialog: toggleBackdrop,
		}),
		BlendModeCard(),
		kx.If(backdropOpen(), func() kx.Node {
			return FilterDialog.Props(FilterDialogProps{
				Preset:  termFilterPresets[filterIdx()],
				OnPrev:  previousFilter,
				OnNext:  nextFilter,
				OnClose: closeBackdrop,
			})
		}),
	)
})

// BackdropFilterCardStyle holds the styles of BackdropFilterCard.
type BackdropFilterCardStyle struct {
	Buttons st.Style
	Bands   st.Style
	Preview st.Style
}

var backdropFilterCardStyle = BackdropFilterCardStyle{
	Buttons: st.S().
		Display(st.DisplayFlex).
		FlexDirection(st.FlexRow).
		FlexWrap(st.FlexWrapOn).
		Gap(0, 1),
	Bands: st.S().
		Display(st.DisplayFlex).
		FlexDirection(st.FlexColumn).
		Width(st.Pct(100)),
	Preview: st.S().
		Flex(1).
		Padding(0, 1).
		Border(st.RoundedBorder().Color(demoutil.Cyan)).
		Background(st.RGBA(20, 28, 36, 60)).
		Foreground(demoutil.White),
}

// BackdropFilterCardProps configures BackdropFilterCard.
type BackdropFilterCardProps struct {
	Active         int
	BackdropOpen   bool
	OnSelect       func(index int)
	OnToggleDialog func()
}

// BackdropFilterCard previews each backdrop filter over four color bands.
var BackdropFilterCard = kx.FC("BackdropFilterCard", func(p BackdropFilterCardProps) kx.Node {
	s := backdropFilterCardStyle
	active := termFilterPresets[p.Active]

	preview := s.Preview
	if !active.filter.IsZero() {
		preview = preview.BackdropFilter(active.filter)
	}

	return demoutil.SectionCard(
		"styling-backdrop-filter-card",
		"Cell-Level BackdropFilter (7 Color-Space Ops)",
		active.label,
		ui.Box.Style(s.Buttons,
			kx.Map(termFilterPresets, func(f termFilterPreset, i int) kx.Node {
				return Chip.Props(ChipProps{
					Key:    f.id,
					ID:     f.id,
					Label:  f.label,
					Active: p.Active == i,
					OnPress: func() {
						p.OnSelect(i)
					},
				})
			}),
			Chip.Props(ChipProps{
				ID:      "bf-backdrop-open",
				Label:   "Overlay [f]",
				Active:  p.BackdropOpen,
				OnPress: p.OnToggleDialog,
			}),
		),
		ui.Box.Style(s.Bands,
			kx.Map(colorBands, func(band colorBandSpec, _ int) kx.Node {
				return Band.Props(BandProps{
					Key:   band.id,
					Label: band.label,
					Bg:    band.bg,
					Fg:    band.fg,
				},
					ui.Box(ui.BoxProps{ID: "bf-preview-" + band.id, Style: preview},
						kx.Textf("Backdrop: %s", active.label),
					),
				)
			}),
		),
	)
})

// BlendModeCardStyle holds the styles of BlendModeCard.
type BlendModeCardStyle struct {
	Buttons st.Style
	Bands   st.Style
	Cyan    st.Style
	Rose    st.Style
}

var blendModeCardStyle = BlendModeCardStyle{
	Buttons: st.S().
		Display(st.DisplayFlex).
		FlexDirection(st.FlexRow).
		FlexWrap(st.FlexWrapOn).
		Gap(0, 1),
	Bands: st.S().
		Display(st.DisplayFlex).
		FlexDirection(st.FlexColumn).
		Width(st.Pct(100)),
	Cyan: st.S().
		Flex(1).
		Padding(0, 1).
		Background(st.RGB(70, 190, 235)).
		Foreground(demoutil.White).
		Bold(true),
	Rose: st.S().
		Flex(1).
		Padding(0, 1).
		Background(st.RGB(235, 95, 145)).
		Foreground(demoutil.White).
		Bold(true),
}

// BlendModeCard previews each mix-blend mode over four color bands.
var BlendModeCard = kx.FC("BlendModeCard", func(_ kx.NoProps) kx.Node {
	s := blendModeCardStyle
	blendIdx, setBlendIdx := kx.UseState(3)
	active := termBlendPresets[blendIdx()]

	return demoutil.SectionCard(
		"styling-blend-mode-card",
		"CSS MixBlendMode (12 Separable Modes)",
		active.mode.String(),
		ui.Box.Style(s.Buttons,
			kx.Map(termBlendPresets, func(b termBlendPreset, i int) kx.Node {
				return Chip.Props(ChipProps{
					Key:    b.id,
					ID:     b.id,
					Label:  b.label,
					Active: blendIdx() == i,
					OnPress: func() {
						setBlendIdx(i)
					},
				})
			}),
		),
		ui.Box.Style(s.Bands,
			kx.Map(colorBands, func(band colorBandSpec, _ int) kx.Node {
				return Band.Props(BandProps{
					Key:   band.id,
					Label: band.label,
					Bg:    band.bg,
					Fg:    band.fg,
				},
					ui.Box.Style(s.Cyan.MixBlendMode(active.mode),
						kx.Textf("Cyan (%s)", active.mode.String()),
					),
					ui.Box.Style(s.Rose.MixBlendMode(active.mode),
						kx.Textf("Rose (%s)", active.mode.String()),
					),
				)
			}),
		),
	)
})

// FilterDialogStyle holds the styles of FilterDialog.
type FilterDialogStyle struct {
	Backdrop st.Style
	Card     st.Style
	Title    st.Style
	Info     st.Style
	Note     st.Style
	Actions  st.Style
	Btn      st.Style
	Primary  st.Style
}

var filterDialogStyle = FilterDialogStyle{
	Backdrop: st.S().Background(st.RGBA(12, 18, 26, 70)),
	Card: st.S().
		Width(st.Cells(56)).
		Padding(1, 2).
		Border(st.DoubleBorder().Color(demoutil.Cyan)).
		Background(demoutil.HeaderBg).
		Foreground(demoutil.White),
	Title:   st.S().Margin(0, 0, 1, 0).Bold(true).TextAlign(st.TextAlignCenter),
	Info:    st.S().Foreground(demoutil.Cyan),
	Note:    st.S().Margin(0, 0, 1, 0),
	Actions: demoutil.RowStyle,
	Btn:     demoutil.BtnStyle,
	Primary: demoutil.BtnPrimaryStyle,
}

// FilterDialogProps configures FilterDialog.
type FilterDialogProps struct {
	Preset  termFilterPreset
	OnPrev  func()
	OnNext  func()
	OnClose func()
}

// FilterDialog is a dialog whose backdrop applies the active filter.
var FilterDialog = kx.FC("FilterDialog", func(p FilterDialogProps) kx.Node {
	s := filterDialogStyle

	backdrop := s.Backdrop
	if !p.Preset.filter.IsZero() {
		backdrop = backdrop.BackdropFilter(p.Preset.filter)
	}

	handleClose := func(event.Event) {
		p.OnClose()
	}

	return ui.Dialog(ui.DialogProps{
		ID:      "bf-backdrop-dialog",
		Style:   backdrop,
		Open:    true,
		Modal:   true,
		ZIndex:  120,
		OnClose: handleClose,
	},
		ui.Box.Style(s.Card,
			ui.Box.Style(s.Title,
				kx.Text("Filtered Backdrop Overlay"),
			),
			ui.Box.Style(s.Info,
				kx.Textf("Active Filter: %s (%s)", p.Preset.label, p.Preset.filter.String()),
			),
			ui.Box.Style(s.Note,
				kx.Text("Transforms underlying bands, borders, and glyphs live."),
			),
			ui.Box.Style(s.Actions,
				ui.Button(ui.ButtonProps{
					ID:      "bf-backdrop-prev",
					Style:   s.Btn,
					OnPress: p.OnPrev,
				},
					kx.Text("Prev Filter"),
				),
				ui.Button(ui.ButtonProps{
					ID:      "bf-backdrop-next",
					Style:   s.Btn,
					OnPress: p.OnNext,
				},
					kx.Text("Next Filter"),
				),
				ui.Button(ui.ButtonProps{
					ID:      "bf-backdrop-close",
					Style:   s.Primary,
					OnPress: p.OnClose,
				},
					kx.Text("Close [f]"),
				),
			),
		),
	)
})

// MotionTabStyle holds the styles of MotionTab.
type MotionTabStyle struct {
	Panel st.Style
}

var motionTabStyle = MotionTabStyle{
	Panel: demoutil.PanelStyle.Padding(0, 2).Gap(1, 0),
}

// MotionTab demonstrates paint-only transforms and declarative animation.
var MotionTab = kx.FC("MotionTab", func(kx.NoProps) kx.Node {
	s := motionTabStyle

	return ui.Box(ui.BoxProps{ID: "tab-panel-motion", Style: s.Panel},
		TransformCard(),
		AnimationCard(),
	)
})

// TransformCardStyle holds the styles of TransformCard.
type TransformCardStyle struct {
	Bar     st.Style
	Stage   st.Style
	Sibling st.Style
	Target  st.Style
	Note    st.Style
}

var transformCardStyle = TransformCardStyle{
	Bar: demoutil.ToolbarStyle.Margin(0, 0, 0, 0),
	Stage: st.S().
		Display(st.DisplayFlex).
		FlexDirection(st.FlexRow).
		AlignItems(st.AlignCenter).
		Gap(0, 2).
		Padding(1, 1).
		Border(st.SingleBorder().Color(demoutil.Muted)),
	Sibling: st.S().
		Width(st.Cells(18)).
		Padding(0, 1).
		Border(st.SingleBorder().Color(demoutil.Muted)).
		Background(st.RGB(28, 34, 48)).
		Foreground(demoutil.White),
	Target: st.S().
		Width(st.Cells(18)).
		Padding(0, 1).
		Border(st.SingleBorder().Color(demoutil.Cyan)).
		Background(st.RGB(26, 68, 96)).
		Foreground(demoutil.White).
		Bold(true).
		Hover(st.S().Background(st.RGB(38, 98, 136))),
	Note: st.S().Foreground(demoutil.Muted),
}

// TransformCard shows that transforms move paint and hit testing, not layout.
var TransformCard = kx.FC("TransformCard", func(kx.NoProps) kx.Node {
	s := transformCardStyle
	presetIdx, setPresetIdx := kx.UseState(0)
	hits, setHits := kx.UseState(0)

	active := transformPresets[presetIdx()]

	hit := func() {
		setHits(hits() + 1)
	}

	return demoutil.SectionCard(
		"styling-motion-transform-card",
		"Paint-Only Transform (Zero Layout Shift & Border Isolation)",
		active.transform.String(),
		ui.Box.Style(s.Bar,
			kx.Map(transformPresets, func(t transformPreset, i int) kx.Node {
				return Chip.Props(ChipProps{
					Key:    t.id,
					ID:     t.id,
					Label:  t.label,
					Active: presetIdx() == i,
					OnPress: func() {
						setPresetIdx(i)
					},
				})
			}),
		),
		ui.Box.Style(s.Stage,
			ui.Box(ui.BoxProps{ID: "motion-anchor-box", Style: s.Sibling},
				kx.Text("Static Sibling"),
			),
			ui.Button(ui.ButtonProps{
				ID:      "motion-target-btn",
				Style:   s.Target.Transform(active.transform),
				OnPress: hit,
			},
				kx.Textf("Hit Me (%d)", hits()),
			),
			ui.Box(ui.BoxProps{ID: "motion-trailing-box", Style: s.Sibling},
				kx.Text("Unshifted Right"),
			),
		),
		ui.Box.Style(s.Note,
			kx.Textf("Transform: %s · Hits: %d (click at translated bounds; "+
				"borders stay isolated)", active.transform.String(), hits()),
		),
	)
})

// AnimationCardStyle holds the styles of AnimationCard.
type AnimationCardStyle struct {
	Bar    st.Style
	Toggle st.Style
	Track  st.Style
	Mover  st.Style
	Note   st.Style
}

var animationCardStyle = AnimationCardStyle{
	Bar:    demoutil.ToolbarStyle.Margin(0, 0, 0, 0),
	Toggle: demoutil.BtnPrimaryStyle,
	Track: st.S().
		Width(st.Pct(100)).
		Padding(0, 1).
		OverflowX(st.OverflowHidden).
		Border(st.SingleBorder().Color(demoutil.Muted)).
		Background(st.RGB(22, 26, 38)),
	Mover: st.S().
		Width(st.Cells(16)).
		Padding(0, 1).
		Border(st.RoundedBorder().Color(demoutil.Cyan)).
		Background(st.RGB(42, 72, 118)).
		Foreground(demoutil.White).
		Bold(true),
	Note: st.S().Foreground(demoutil.Muted),
}

// AnimationCard plays a declarative animation that can be paused and swapped.
var AnimationCard = kx.FC("AnimationCard", func(kx.NoProps) kx.Node {
	s := animationCardStyle
	playing, setPlaying := kx.UseState(true)
	animMode, setAnimMode := kx.UseState("shimmer")

	bar := s.Mover
	if playing() {
		bar = bar.Animation(animationFor(animMode()))
	}

	stateLabel := "Playing"
	if !playing() {
		stateLabel = "Paused"
	}

	toggle := func() {
		setPlaying(!playing())
	}

	return demoutil.SectionCard(
		"styling-motion-anim-card",
		"Declarative Visibility-Gated style.Animation",
		fmt.Sprintf("%s · %s", animMode(), stateLabel),
		ui.Box.Style(s.Bar,
			kx.Map(animModes, func(m animModeSpec, _ int) kx.Node {
				return Chip.Props(ChipProps{
					Key:    m.ID,
					ID:     m.ID,
					Label:  m.Label,
					Active: animMode() == m.Value,
					OnPress: func() {
						setAnimMode(m.Value)
					},
				})
			}),
			ui.Button(ui.ButtonProps{
				ID:      "motion-anim-toggle",
				Style:   s.Toggle,
				OnPress: toggle,
			},
				kx.Text(stateLabel),
			),
		),
		ui.Box(ui.BoxProps{ID: "motion-anim-track", Style: s.Track},
			ui.Box(ui.BoxProps{ID: "motion-anim-bar", Style: bar},
				kx.Text("Animated Bar"),
			),
		),
		ui.Box.Style(s.Note,
			kx.Text("Offscreen or hidden elements skip animation frames "+
				"automatically (zero idle CPU)."),
		),
	)
})

// ChipStyle holds the styles of Chip.
type ChipStyle struct {
	Btn    st.Style
	Active st.Style
}

var chipStyle = ChipStyle{
	Btn:    demoutil.BtnStyle,
	Active: demoutil.BtnActiveStyle,
}

// ChipProps configures Chip.
type ChipProps struct {
	Key     string
	ID      string
	Label   string
	Active  bool
	OnPress func()
}

// Chip is a toggle-style button used in showcase toolbars.
var Chip = kx.FC("Chip", func(p ChipProps) kx.Node {
	s := chipStyle

	style := s.Btn
	if p.Active {
		style = s.Active
	}

	return ui.Button(ui.ButtonProps{
		Key:     p.ID,
		ID:      p.ID,
		Style:   style,
		OnPress: p.OnPress,
	},
		kx.Text(p.Label),
	)
})

// BandStyle holds the styles of Band.
type BandStyle struct {
	Row   st.Style
	Label st.Style
}

var bandStyle = BandStyle{
	Row: st.S().
		Display(st.DisplayFlex).
		FlexDirection(st.FlexRow).
		AlignItems(st.AlignCenter).
		Width(st.Pct(100)).
		Padding(0, 1).
		Gap(0, 2),
	Label: st.S().Width(st.Cells(11)).Bold(true),
}

// BandProps configures Band.
type BandProps struct {
	Key   string
	ID    string
	Label string
	Bg    color.Color
	Fg    color.Color
	Style st.Style
}

// Band is a full-width colored row with a label followed by its children.
var Band = kx.FCC("Band", func(p BandProps, children ...kx.Node) kx.Node {
	s := bandStyle

	return ui.Box(ui.BoxProps{
		ID:    p.ID,
		Style: s.Row.Background(p.Bg).Foreground(p.Fg).Merge(p.Style),
	},
		ui.Span.Style(s.Label,
			kx.Text(p.Label),
		),
		kx.Fragment(children...),
	)
})

var tabs = []demoutil.TabSpec{
	{ID: "opacity", Label: "1: Opacity"},
	{ID: "overlays", Label: "2: Overlays"},
	{ID: "borders", Label: "3: Borders"},
	{ID: "pseudo", Label: "4: Pseudo"},
	{ID: "themes", Label: "5: Themes"},
	{ID: "filters", Label: "6: Filters"},
	{ID: "motion", Label: "7: Motion"},
}

type colorBandSpec struct {
	id    string
	label string
	bg    color.Color
	fg    color.Color
}

var colorBands = []colorBandSpec{
	{id: "band-red", label: "RED BAND", bg: st.RGB(190, 48, 48), fg: demoutil.White},
	{id: "band-green", label: "GREEN BAND", bg: st.RGB(44, 155, 58), fg: demoutil.White},
	{id: "band-blue", label: "BLUE BAND", bg: st.RGB(48, 72, 195), fg: demoutil.White},
	{id: "band-amber", label: "AMBER BAND", bg: st.RGB(205, 175, 45), fg: demoutil.Black},
}

type scrimTint struct {
	R, G, B uint8
	Fg      color.Color
}

func (t scrimTint) Color(alpha int) color.Color {
	return st.RGBA(t.R, t.G, t.B, uint8(alpha))
}

func scrimTintFor(tint string, alpha int) scrimTint {
	switch tint {
	case "black":
		return scrimTint{R: 0, G: 0, B: 0, Fg: demoutil.White}
	case "cyan":
		t := scrimTint{R: 40, G: 220, B: 245, Fg: demoutil.White}
		if alpha >= 140 {
			t.Fg = demoutil.InkDark
		}

		return t
	case "rose":
		return scrimTint{R: 240, G: 80, B: 130, Fg: demoutil.White}
	default:
		t := scrimTint{R: 255, G: 255, B: 255, Fg: demoutil.White}
		if alpha >= 120 {
			t.Fg = demoutil.InkDark
		}

		return t
	}
}

type alphaPreset struct {
	ID    string
	Label string
	Value int
	Low   int
	High  int
}

var alphaPresets = []alphaPreset{
	{"opacity-p25", "25%", 64, 55, 75},
	{"opacity-p50", "55%", 140, 120, 150},
	{"opacity-p80", "80%", 204, 195, 215},
	{"opacity-p100", "100%", 255, 255, 255},
}

type tintSpec struct {
	ID    string
	Label string
	Value string
}

var tints = []tintSpec{
	{"tint-white", "White", "white"},
	{"tint-black", "Black", "black"},
	{"tint-cyan", "Cyan", "cyan"},
	{"tint-rose", "Rose", "rose"},
}

type opacityStepSpec struct {
	ID      string
	Title   string
	Badge   string
	Opacity float32
}

func opacitySteps(live float32) []opacityStepSpec {
	return []opacityStepSpec{
		{"opacity-step-100", "Opacity 1.00", "CHILD BADGE", 1.0},
		{"opacity-step-live", fmt.Sprintf("Live %.2f", live), "CHILD BADGE", live},
		{"opacity-step-035", "Opacity 0.35", "CHILD BADGE", 0.35},
		{"opacity-step-000", "Opacity 0.00", "KEEPS SPACE", 0.0},
	}
}

type hoverSwatchSpec struct {
	Label string
	Bg    color.Color
}

var hoverSwatches = []hoverSwatchSpec{
	{"Blue Hover", st.RGB(30, 60, 180)},
	{"Green Hover", st.RGB(30, 150, 60)},
	{"Purple Hover", st.RGB(120, 30, 150)},
}

type placementSpec struct {
	ID    string
	Label string
	Value geom.Placement
}

var placements = []placementSpec{
	{"overlay-top", "Top", geom.PlacementTop},
	{"overlay-bottom", "Bottom", geom.PlacementBottom},
	{"overlay-left", "Left", geom.PlacementLeft},
	{"overlay-right", "Right", geom.PlacementRight},
}

// placePopover positions a popover on the given side of its anchor and, when
// flip is set, lets it move to the opposite side if it would overflow.
func placePopover(base st.Style, p geom.Placement, flip bool) st.Style {
	area, fallback := st.PositionAreaBottomStart, st.AnchorFallbackFlipBlock

	switch p {
	case geom.PlacementTop:
		area = st.PositionAreaTopStart
	case geom.PlacementLeft:
		area, fallback = st.PositionAreaLeftStart, st.AnchorFallbackFlipInline
	case geom.PlacementRight:
		area, fallback = st.PositionAreaRightStart, st.AnchorFallbackFlipInline
	}

	base = base.PositionArea(area)
	if !flip {
		return base
	}

	return base.PositionTryFallbacks(fallback)
}

func placementLabel(p geom.Placement) string {
	for _, spec := range placements {
		if spec.Value == p {
			return spec.Label
		}
	}

	return ""
}

type borderSample struct {
	ID    string
	Label string
	Style st.Style
}

var customGlyphs = st.BorderGlyphs{
	H: "~", V: "!", TL: "+", TR: "+", BL: "+", BR: "+",
}

var borderSamples = []borderSample{
	{"border-single", "Single", st.S().Border(st.SingleBorder().Color(demoutil.Accent))},
	{"border-rounded", "Rounded", st.S().Border(st.RoundedBorder().Color(demoutil.Cyan))},
	{"border-double", "Double", st.S().Border(st.DoubleBorder().Color(demoutil.Amber))},
	{
		"border-thick",
		"Thick",
		st.S().Border(st.SingleBorder().Style(st.BorderThick).Color(demoutil.Mint)),
	},
	{
		"border-ascii",
		"ASCII",
		st.S().Border(st.SingleBorder().Style(st.BorderASCII).Color(demoutil.Muted)),
	},
	{"border-custom", "Custom", st.S().Border(true, customGlyphs, demoutil.Rose)},
	{
		"border-per-edge",
		"Per-Edge",
		st.S().
			Border(st.EmptyBorder()).
			BorderTop(true, st.BorderSingle, demoutil.Muted).
			BorderBottom(true, st.BorderDouble, demoutil.Cyan).
			BorderLeft(true, st.BorderThick, demoutil.Amber),
	},
}

type scrollThemeSpec struct {
	ID    string
	Label string
	Value string
}

var scrollThemes = []scrollThemeSpec{
	{"scroll-theme-default", "Default", "default"},
	{"scroll-theme-neon", "Neon", "neon"},
	{"scroll-theme-glyphs", "▓/░ Glyphs", "glyphs"},
}

type demoTheme struct {
	Name   string
	Card   st.Style
	Badge  st.Style
	Button st.Style
}

type themeChoice struct {
	ID    string
	Theme demoTheme
}

var (
	themeMidnight = makeDemoTheme(
		"Midnight",
		st.RGB(24, 32, 52),
		st.RGB(74, 98, 148),
		demoutil.White,
		demoutil.Cyan,
		st.RGB(22, 58, 90),
	)
	themeOcean = makeDemoTheme(
		"Ocean",
		st.RGB(18, 52, 64),
		st.RGB(60, 150, 175),
		demoutil.White,
		demoutil.Mint,
		st.RGB(24, 78, 86),
	)
	themeSunset = makeDemoTheme(
		"Sunset",
		st.RGB(58, 28, 42),
		st.RGB(190, 96, 120),
		demoutil.White,
		demoutil.Amber,
		st.RGB(98, 46, 54),
	)

	demoThemeCtx = kx.CreateContext(themeMidnight)
)

var themeChoices = []themeChoice{
	{"midnight", themeMidnight},
	{"ocean", themeOcean},
	{"sunset", themeSunset},
}

func themeByID(id string) demoTheme {
	for _, c := range themeChoices {
		if c.ID == id {
			return c.Theme
		}
	}

	return themeMidnight
}

func makeDemoTheme(
	name string,
	surface, border, text, accent, accentBg color.Color,
) demoTheme {
	return demoTheme{
		Name: name,
		Card: st.S().
			Display(st.DisplayFlex).
			FlexDirection(st.FlexColumn).
			Gap(0, 0).
			Padding(0, 2).
			Border(st.RoundedBorder(), border).
			Background(surface).
			Foreground(text),
		Badge: st.S().
			Padding(0, 1).
			Background(accentBg).
			Foreground(accent).
			Bold(true),
		Button: st.S().
			Border(st.EmptyBorder()).
			Padding(0, 1).
			Background(accent).
			Foreground(demoutil.InkDark).
			Bold(true).
			Hover(st.S().Background(text).Foreground(demoutil.InkDark)),
	}
}

func colorSchemeLabel(s st.ColorScheme) string {
	switch s {
	case st.ColorSchemeDark:
		return "Dark"
	case st.ColorSchemeLight:
		return "Light"
	default:
		return "Unknown"
	}
}

func setHostColorScheme(doc dom.Document, pref theme.Preference) {
	if host := term.TerminalFrom(doc); host != nil {
		host.SetColorSchemePreference(pref)
	}
}

type termFilterPreset struct {
	id     string
	label  string
	filter st.BackdropFilter
}

var termFilterPresets = []termFilterPreset{
	{"bf-none", "None", st.BF()},
	{"bf-dim", "Dim 0.5", st.BackdropBrightness(0.5)},
	{"bf-gray", "Gray", st.BackdropGrayscale(1)},
	{"bf-sepia", "Sepia", st.BackdropSepia(1)},
	{"bf-invert", "Invert", st.BackdropInvert(1)},
	{"bf-contrast", "Contrast", st.BackdropContrast(1.6)},
	{"bf-saturate", "Saturate", st.BackdropSaturate(2.0)},
	{"bf-hue", "Hue 140°", st.BackdropHueRotate(140)},
	{"bf-chain", "Dim+Gray", st.BF().Brightness(0.6).Grayscale(0.8)},
}

type termBlendPreset struct {
	id    string
	label string
	mode  st.MixBlendMode
}

var termBlendPresets = []termBlendPreset{
	{"bm-normal", "normal", st.BlendNormal},
	{"bm-multiply", "multiply", st.BlendMultiply},
	{"bm-screen", "screen", st.BlendScreen},
	{"bm-overlay", "overlay", st.BlendOverlay},
	{"bm-darken", "darken", st.BlendDarken},
	{"bm-lighten", "lighten", st.BlendLighten},
	{"bm-dodge", "dodge", st.BlendColorDodge},
	{"bm-burn", "burn", st.BlendColorBurn},
	{"bm-hard", "hard-light", st.BlendHardLight},
	{"bm-soft", "soft-light", st.BlendSoftLight},
	{"bm-diff", "difference", st.BlendDifference},
	{"bm-excl", "exclusion", st.BlendExclusion},
}

type transformPreset struct {
	id        string
	label     string
	transform st.Transform
}

var transformPresets = []transformPreset{
	{id: "motion-tr-none", label: "Reset (0, 0)", transform: st.TransformNone},
	{id: "motion-tr-right", label: "Cells(+4, 0)", transform: st.TranslateX(st.Cells(4))},
	{id: "motion-tr-pct", label: "Percent(+50%, 0)", transform: st.TranslateX(st.Pct(50))},
	{
		id:        "motion-tr-float",
		label:     "Float(+6, -1)",
		transform: st.Translate(st.Cells(6), st.Cells(-1)),
	},
}

type animModeSpec struct {
	ID    string
	Label string
	Value string
}

var animModes = []animModeSpec{
	{"motion-anim-shimmer", "Shimmer", "shimmer"},
	{"motion-anim-pulse", "Pulse", "pulse"},
	{"motion-anim-keyframes", "Keyframes", "keyframes"},
}

var (
	motionShimmerAnim = &st.Animation{
		From:      st.S().TranslateX(st.Pct(0)).Opacity(0.45),
		To:        st.S().TranslateX(st.Pct(220)).Opacity(1.0),
		Duration:  1200 * time.Millisecond,
		Ease:      animation.EaseInOutCubic,
		Direction: st.AnimationAlternate,
		Infinite:  true,
	}
	motionPulseAnim = &st.Animation{
		From: st.S().
			Background(st.RGB(36, 62, 110)).
			Border(st.RoundedBorder().Color(demoutil.Cyan)).
			Opacity(0.6),
		To: st.S().
			Background(st.RGB(84, 52, 138)).
			Border(st.RoundedBorder().Color(demoutil.Amber)).
			Opacity(1.0),
		Duration:  900 * time.Millisecond,
		Ease:      animation.EaseOutQuad,
		Direction: st.AnimationAlternate,
		Infinite:  true,
	}
	motionKeyframeAnim = &st.Animation{
		Keyframes: []st.Keyframe{
			{Offset: 0.0, Style: st.S().TranslateX(st.Cells(0)).Foreground(demoutil.Cyan)},
			{Offset: 0.5, Style: st.S().TranslateX(st.Cells(10)).Foreground(demoutil.Amber)},
			{Offset: 1.0, Style: st.S().TranslateX(st.Cells(0)).Foreground(demoutil.Mint)},
		},
		Duration: 1500 * time.Millisecond,
		Ease:     animation.EaseInOutCubic,
		Infinite: true,
	}
)

func animationFor(mode string) *st.Animation {
	switch mode {
	case "pulse":
		return motionPulseAnim
	case "keyframes":
		return motionKeyframeAnim
	default:
		return motionShimmerAnim
	}
}

func indexes(n int) []int {
	out := make([]int, n)
	for i := range out {
		out[i] = i
	}

	return out
}

// AppWithBar wraps App with the shared DevTools and exit shortcut bar.
func AppWithBar() kx.Node {
	return demoutil.KitexWithExitBar(App(),
		demoutil.H("1–7", "switch tab"),
		demoutil.H("Tab", "focus"),
		demoutil.H("Ctrl+Shift+C", "pick"),
		demoutil.H("Ctrl+C", "quit"),
	)
}

func main() {
	defer demoutil.SetupLogging()()

	b, err := uv.New()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return
	}

	eng := term.New(b, term.WithMouseMode(term.MouseModeTrack))

	kx.EnableDevMode = true
	root := ui.CreateRoot(eng.Document().Body())
	root.Render(AppWithBar())

	ctx, cancel := demoutil.ExitContext(context.Background(), eng, "ctrl+c")
	defer cancel()

	insp, err := devtools.Install(eng, devtools.Options{})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return
	}
	kitexdt.Register(insp)

	if err := eng.Run(ctx); err != nil && !errors.Is(err, context.Canceled) {
		fmt.Fprintln(os.Stderr, err)
	}
}
