package main

import (
	"context"
	"errors"
	"fmt"
	"image/color"
	"os"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/devtools"
	"github.com/masterkeysrd/kite/examples/term/demoutil"
	kx "github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/kitex/kitexdt"
	"github.com/masterkeysrd/kite/term"
	"github.com/masterkeysrd/kite/term/backend/uv"
	el "github.com/masterkeysrd/kite/term/element"
	st "github.com/masterkeysrd/kite/term/style"
)

var tabs = []demoutil.TabSpec{
	{ID: "opacity", Label: "1: Opacity"},
	{ID: "overlays", Label: "2: Overlays"},
	{ID: "borders", Label: "3: Borders & Scroll"},
	{ID: "pseudo", Label: "4: Pseudo-States"},
}

// --- 1. Opacity Tab ---

var (
	opacityHoverBtn = st.S().
			Padding(0, 2).
			Background(color.Transparent).
			Foreground(demoutil.White).
			Hover(st.S().Background(st.RGBA(255, 255, 255, 60)))

	redBand    = st.S().Padding(1, 2).Background(st.RGB(200, 50, 50))
	greenBand  = st.S().Padding(1, 2).Background(st.RGB(50, 180, 50))
	blueBand   = st.S().Padding(1, 2).Background(st.RGB(50, 50, 200))
	yellowBand = st.S().Padding(1, 2).Background(st.RGB(200, 180, 50)).Foreground(demoutil.Black)

	overlayWrapperStyle = st.S().
				Display(st.DisplayFlex).
				JustifyContent(st.JustifyCenter).
				AlignItems(st.AlignCenter).
				Width(st.Percent(100)).
				Height(st.Percent(100))
)

func opacityCardStyle(alpha int) st.Style {
	return st.S().
		Width(st.Cells(46)).
		Height(st.Cells(11)).
		Padding(1, 2).
		Border(st.DoubleBorder().Color(demoutil.White)).
		Background(st.RGBA(255, 255, 255, uint8(alpha))).
		Foreground(demoutil.Black)
}

func hoverSwatch(label string, baseBg color.Color) kx.Node {
	return term.Box.Style(
		st.S().
			Margin(0, 1, 0, 0).
			Padding(0, 1).
			Border(st.SingleBorder().Color(st.RGBA(255, 255, 255, 80))).
			Background(baseBg),
		term.Button(term.ButtonProps{Style: opacityHoverBtn}, kx.Text(label)),
	)
}

var OpacityTab = kx.FC("OpacityTab", func(kx.NoProps) kx.Node {
	panelRef := kx.UseRef[dom.Element](nil)
	visible, setVisible := kx.UseState(false)
	alpha, setAlpha := kx.UseState(128)

	type opacityOverlayNodes struct {
		root      *el.BoxElement
		card      *el.BoxElement
		alphaText *el.SpanElement
	}

	nodes := kx.UseMemo(func() opacityOverlayNodes {
		var card *el.BoxElement
		var alphaText *el.SpanElement
		var closeBtn *el.ButtonElement
		root := el.Box(overlayWrapperStyle,
			el.Box(opacityCardStyle(128),
				el.Box(st.S().Margin(0, 0, 1, 0).Bold(true).TextAlign(st.TextAlignCenter), "Semi-Transparent Dialog"),
				el.Span("Current Alpha Opacity: 128 / 255").Ref(&alphaText),
				"\nColored bands behind me blend through the dialog!",
				el.Box(st.S().Margin(1, 0, 0, 0),
					el.Span(st.S().Bold(true), "[+ / -]"),
					" adjust opacity  ",
					el.Button(demoutil.BtnStyle, "Close").Ref(&closeBtn),
				),
			).Ref(&card),
		)
		closeBtn.OnPress(func() { setVisible(false) })
		return opacityOverlayNodes{root: root, card: card, alphaText: alphaText}
	})

	adjustAlpha := func(delta int) {
		setAlpha(max(0, min(255, alpha()+delta)))
	}

	term.UseKeyboard(func(e event.KeyEvent) {
		switch {
		case e.MatchString("o"):
			setVisible(!visible())
		case !visible():
			return
		case e.Text == "+" || e.Code == '+' || e.MatchString("=", "kpplus"):
			adjustAlpha(20)
		case e.Text == "-" || e.Code == '-' || e.MatchString("-", "kpminus"):
			adjustAlpha(-20)
		}
	}, visible(), alpha())

	kx.UseEffect(func() {
		nodes.alphaText.SetTextf("Current Alpha Opacity: %d / 255", alpha())
		nodes.card.Style(opacityCardStyle(alpha()))
	}, alpha())

	kx.UseEffectCleanup(func() func() {
		if panelRef.Current == nil {
			return nil
		}
		doc := panelRef.Current.OwnerDocument()
		if doc == nil {
			return nil
		}
		if visible() {
			doc.ShowOverlay(nodes.root, 100)
			return func() {
				doc.HideOverlay(nodes.root)
			}
		}
		doc.HideOverlay(nodes.root)
		return nil
	}, visible())

	return term.Box(term.BoxProps{ID: "tab-panel-opacity", Ref: panelRef, Style: demoutil.PanelStyle.Gap(1, 0)},
		demoutil.SectionCard("styling-opacity-card", "RGBA Opacity & Color Blending", "RGBA · Alpha",
			term.Box.Style(demoutil.HintStyle, kx.Text("Press [o] or click Toggle Overlay · [+ / -] to tune overlay alpha")),
			term.Box.Style(demoutil.ToolbarStyle,
				term.Button(term.ButtonProps{
					ID:      "opacity-toggle",
					Style:   demoutil.BtnStyle.When(visible(), demoutil.BtnActiveStyle),
					OnPress: func() { setVisible(!visible()) },
				}, kx.Text("Toggle Overlay")),
				term.Button(term.ButtonProps{
					ID:      "opacity-minus",
					Style:   demoutil.BtnStyle,
					OnPress: func() { adjustAlpha(-20) },
				}, kx.Text("- Alpha")),
				term.Button(term.ButtonProps{
					ID:      "opacity-plus",
					Style:   demoutil.BtnStyle,
					OnPress: func() { adjustAlpha(20) },
				}, kx.Text("+ Alpha")),
				term.Span(term.SpanProps{ID: "opacity-readout", Style: st.S().Foreground(demoutil.Amber).Padding(0, 1)},
					kx.Textf("Alpha: %d / 255", alpha())),
			),
			term.Box.Style(demoutil.StageStyle.Gap(0, 0),
				term.Box.Style(redBand, kx.Text("RED BAND (Solid Background)")),
				term.Box.Style(greenBand, kx.Text("GREEN BAND (Solid Background)")),
				term.Box.Style(blueBand, kx.Text("BLUE BAND (Solid Background)")),
				term.Box.Style(yellowBand, kx.Text("YELLOW BAND (Solid Background)")),
			),
			term.Span.Style(demoutil.LabelStyle, kx.Text("Hover Buttons (semi-transparent white overlay on base color)")),
			term.Box.Style(demoutil.RowStyle,
				hoverSwatch("Blue Button", st.RGB(30, 60, 180)),
				hoverSwatch("Green Button", st.RGB(30, 150, 60)),
				hoverSwatch("Purple Button", st.RGB(120, 30, 150)),
			),
		),
	)
})

// --- 2. Overlays Tab ---

var (
	centeredOverlayBoxStyle = st.S().
				Width(st.Cells(44)).
				Padding(1, 2).
				Border(st.DoubleBorder().Color(demoutil.Rose)).
				Background(st.RGB(72, 32, 42)).
				Foreground(demoutil.White)

	anchorStyle = st.S().
			Width(st.Cells(14)).
			Padding(1, 2).
			Border(st.SingleBorder().Color(demoutil.White)).
			Background(st.RGB(28, 120, 72)).
			Foreground(demoutil.White).
			Bold(true)

	anchoredOverlayStyle = st.S().
				Padding(0, 1).
				Border(st.DoubleBorder().Color(demoutil.Cyan)).
				Background(st.RGB(110, 28, 42)).
				Foreground(demoutil.White)
)

func placementLabel(p geom.Placement) string {
	switch p {
	case geom.PlacementTop:
		return "Top"
	case geom.PlacementBottom:
		return "Bottom"
	case geom.PlacementLeft:
		return "Left"
	case geom.PlacementRight:
		return "Right"
	default:
		return ""
	}
}

var OverlaysTab = kx.FC("OverlaysTab", func(kx.NoProps) kx.Node {
	panelRef := kx.UseRef[dom.Element](nil)
	anchorRef := kx.UseRef[dom.Element](nil)

	centeredOpen, setCenteredOpen := kx.UseState(false)
	anchoredOpen, setAnchoredOpen := kx.UseState(true)
	placement, setPlacement := kx.UseState(geom.PlacementBottom)
	flip, setFlip := kx.UseState(true)
	mounted, setMounted := kx.UseState(false)

	kx.UseLayoutEffect(func() {
		if !mounted() {
			setMounted(true)
		}
	})

	centeredOverlay := kx.UseMemo(func() *el.BoxElement {
		var closeBtn *el.ButtonElement
		box := el.Box(overlayWrapperStyle,
			el.Box(centeredOverlayBoxStyle,
				el.Box(st.S().Margin(0, 0, 1, 0).Bold(true).TextAlign(st.TextAlignCenter), "I am an Overlay!"),
				"I am rendered in the Top Layer,\nabove the normal document flow.",
				el.Box(st.S().Margin(1, 0, 0, 0),
					el.Span(st.S().Bold(true), "[o]"),
					" close overlay  ",
					el.Button(demoutil.BtnStyle, "Close Overlay").Ref(&closeBtn),
				),
			),
		)
		closeBtn.OnPress(func() { setCenteredOpen(false) })
		return box
	})

	term.UseKeyboard(func(e event.KeyEvent) {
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
		}
	}, centeredOpen(), anchoredOpen(), flip())

	kx.UseEffectCleanup(func() func() {
		if panelRef.Current == nil {
			return nil
		}
		doc := panelRef.Current.OwnerDocument()
		if doc == nil {
			return nil
		}
		if centeredOpen() {
			doc.ShowOverlay(centeredOverlay, 120)
			return func() {
				doc.HideOverlay(centeredOverlay)
			}
		}
		doc.HideOverlay(centeredOverlay)
		return nil
	}, centeredOpen())

	var anchoredNode kx.Node = kx.Empty()
	if anchoredOpen() && mounted() && anchorRef.Current != nil {
		anchoredNode = term.Overlay(term.OverlayProps{
			ID:        "overlay-anchored",
			Anchor:    anchorRef.Current,
			Placement: placement(),
			Flip:      flip(),
			ZIndex:    100,
		},
			term.Box.Style(anchoredOverlayStyle,
				term.Box.Style(st.S().Bold(true), kx.Text("I am an Overlay")),
				term.Box(term.BoxProps{}, kx.Text("Try moving me!")),
			),
		)
	}

	placementBtn := func(id, label string, p geom.Placement) kx.Node {
		s := demoutil.BtnStyle
		if placement() == p {
			s = demoutil.BtnActiveStyle
		}
		return term.Button(term.ButtonProps{
			Key:     id,
			ID:      id,
			Style:   s,
			OnPress: func() { setPlacement(p) },
		}, kx.Text(label))
	}

	return term.Box(term.BoxProps{ID: "tab-panel-overlays", Ref: panelRef, Style: demoutil.PanelStyle},
		demoutil.SectionCard("styling-overlays-card", "Top-Layer & Anchored Overlays", "ShowOverlay · term.Overlay",
			term.Box(term.BoxProps{ID: "overlay-status", Style: st.S().Foreground(demoutil.Amber).Bold(true)},
				kx.Textf("Placement: %s | Flip: %v", placementLabel(placement()), flip())),
			term.Box.Style(demoutil.HintStyle,
				kx.Text("Click controls or press [o] centered overlay, [t/b/l/r] placement, [f] flip, [a] anchored")),
			term.Box.Style(demoutil.ToolbarStyle,
				term.Button(term.ButtonProps{
					ID:      "overlay-centered-btn",
					Style:   demoutil.BtnStyle.When(centeredOpen(), demoutil.BtnActiveStyle),
					OnPress: func() { setCenteredOpen(!centeredOpen()) },
				}, kx.Text("Toggle Centered Overlay")),
				placementBtn("overlay-top", "Top", geom.PlacementTop),
				placementBtn("overlay-bottom", "Bottom", geom.PlacementBottom),
				placementBtn("overlay-left", "Left", geom.PlacementLeft),
				placementBtn("overlay-right", "Right", geom.PlacementRight),
				term.Button(term.ButtonProps{
					ID:      "overlay-flip",
					Style:   demoutil.BtnStyle.When(flip(), demoutil.BtnActiveStyle),
					OnPress: func() { setFlip(!flip()) },
				}, kx.Text("Flip")),
				term.Button(term.ButtonProps{
					ID:      "overlay-anchored-toggle",
					Style:   demoutil.BtnStyle.When(anchoredOpen(), demoutil.BtnActiveStyle),
					OnPress: func() { setAnchoredOpen(!anchoredOpen()) },
				}, kx.Text("Toggle Anchored")),
			),
			term.Box.Style(demoutil.StageStyle.Height(st.Cells(16)).JustifyContent(st.JustifyCenter).AlignItems(st.AlignCenter),
				term.Box(term.BoxProps{ID: "overlay-anchor", Ref: anchorRef, Style: anchorStyle}, kx.Text("ANCHOR")),
			),
		),
		anchoredNode,
	)
})

// --- 3. Borders & Scroll Tab ---

var BordersScrollTab = kx.FC("BordersScrollTab", func(kx.NoProps) kx.Node {
	scrollRef := kx.UseRef[dom.Element](nil)
	scrollY, setScrollY := kx.UseState(0)

	borderChip := func(id, label string, b st.Border) kx.Node {
		return term.Box(term.BoxProps{
			ID: id,
			Style: st.S().
				Padding(0, 2).
				Border(b).
				Background(demoutil.ControlBg).
				Foreground(demoutil.White),
		}, kx.Text(label))
	}

	cellStyle := st.S().Padding(0, 1).Border(st.SingleBorder().Color(demoutil.Cyan))

	var rows []kx.Node
	for i := 1; i <= 14; i++ {
		rows = append(rows, term.Box(term.BoxProps{
			Key: fmt.Sprintf("scroll-row-%d", i),
			Style: st.S().
				Padding(0, 1).
				Foreground(demoutil.White).
				Background(st.RGB(28, 32, 46)).
				When(i%2 == 0, st.S().Background(st.RGB(34, 40, 56))),
		}, kx.Textf("Log entry #%02d — overflow:auto clips cleanly to the scroll viewport", i)))
	}

	scrollBy := func(dy float32) {
		if scrollRef.Current != nil {
			scrollRef.Current.ScrollBy(0, dy)
			_, y := scrollRef.Current.Scroll()
			setScrollY(int(y))
		}
	}

	scrollTop := func() {
		if scrollRef.Current != nil {
			scrollRef.Current.ScrollTo(0, 0)
			_, y := scrollRef.Current.Scroll()
			setScrollY(int(y))
		}
	}

	return term.Box(term.BoxProps{ID: "tab-panel-borders", Style: demoutil.PanelStyle.Gap(1, 0)},
		demoutil.SectionCard("styling-borders-card", "Border Styles & Junction Merging", "BorderStyle · resolveBorders",
			term.Box.Style(demoutil.RowStyle,
				borderChip("border-single", "Single", st.SingleBorder().Color(demoutil.Accent)),
				borderChip("border-rounded", "Rounded", st.RoundedBorder().Color(demoutil.Cyan)),
				borderChip("border-double", "Double", st.DoubleBorder().Color(demoutil.Amber)),
				borderChip("border-thick", "Thick", st.SingleBorder().Style(st.BorderThick).Color(demoutil.Mint)),
				borderChip("border-ascii", "ASCII", st.SingleBorder().Style(st.BorderASCII).Color(demoutil.Muted)),
			),
			term.Box.Style(demoutil.ColumnStyle,
				term.Span.Style(demoutil.HintStyle.Margin(0, 0, 0, 0), kx.Text("Collapsed border junctions merge shared corners & tees:")),
				term.Table(term.TableProps{ID: "borders-junction-table", Style: st.S().Border(st.SingleBorder().Color(demoutil.Cyan)).BorderCollapse(st.BorderCollapse)},
					term.TR(term.TRProps{},
						term.TD(term.TDProps{Style: cellStyle}, kx.Text("Top-Left Cell")),
						term.TD(term.TDProps{Style: cellStyle}, kx.Text("Top-Right Cell")),
					),
					term.TR(term.TRProps{},
						term.TD(term.TDProps{Style: cellStyle}, kx.Text("Bottom-Left Cell")),
						term.TD(term.TDProps{Style: cellStyle}, kx.Text("Bottom-Right Cell")),
					),
				),
			),
		),
		demoutil.SectionCard("styling-scroll-card", "Overflow Clipping & Scroll Container", "OverflowAuto · ScrollBy",
			term.Box.Style(demoutil.ToolbarStyle,
				term.Button(term.ButtonProps{
					ID:      "scroll-down-btn",
					Style:   demoutil.BtnPrimaryStyle,
					OnPress: func() { scrollBy(3) },
				}, kx.Text("Scroll Down")),
				term.Button(term.ButtonProps{
					ID:      "scroll-up-btn",
					Style:   demoutil.BtnStyle,
					OnPress: func() { scrollBy(-3) },
				}, kx.Text("Scroll Up")),
				term.Button(term.ButtonProps{
					ID:      "scroll-top-btn",
					Style:   demoutil.BtnStyle,
					OnPress: scrollTop,
				}, kx.Text("Top")),
				term.Span(term.SpanProps{ID: "scroll-readout", Style: st.S().Foreground(demoutil.Amber).Padding(0, 1)},
					kx.Textf("ScrollY: %d", scrollY())),
			),
			term.Box(term.BoxProps{
				ID:    "scroll-viewport",
				Ref:   scrollRef,
				Style: st.S().Width(st.Percent(100)).Height(st.Cells(6)).Border(st.RoundedBorder(), demoutil.Line).OverflowY(st.OverflowAuto).ScrollbarY(true),
				OnScroll: func(*event.ScrollEvent) {
					if scrollRef.Current != nil {
						_, y := scrollRef.Current.Scroll()
						setScrollY(int(y))
					}
				},
			}, rows...),
		),
	)
})

// --- 4. Pseudo-States Tab ---

var PseudoStatesTab = kx.FC("PseudoStatesTab", func(kx.NoProps) kx.Node {
	presses, setPresses := kx.UseState(0)
	checked, setChecked := kx.UseState(false)
	targetDisabled, setTargetDisabled := kx.UseState(true)
	withinText, setWithinText := kx.UseState("")

	interactiveBtnStyle := st.S().
		Padding(0, 2).
		Border(st.RoundedBorder(), demoutil.Line).
		Background(demoutil.ControlBg).
		Foreground(demoutil.White).
		Hover(st.S().Background(st.RGB(56, 82, 130)).Border(st.RoundedBorder(), demoutil.Cyan)).
		Focus(st.S().Border(st.DoubleBorder(), demoutil.Amber).Bold(true)).
		Active(st.S().Background(demoutil.Mint).Foreground(demoutil.InkDark).Bold(true))

	focusWithinCard := demoutil.CardStyle.
		FocusWithin(st.S().Border(st.DoubleBorder(), demoutil.Cyan).Background(st.RGB(28, 36, 54)))

	disabledTargetStyle := st.S().
		Padding(0, 2).
		Border(st.RoundedBorder(), demoutil.Accent).
		Background(demoutil.Accent).
		Foreground(demoutil.InkDark).
		Bold(true).
		Disabled(st.S().Border(st.SingleBorder(), st.RGB(60, 64, 78)).Background(st.RGB(32, 34, 42)).Foreground(st.RGB(100, 106, 120)))

	checkboxStyle := st.S().
		Foreground(demoutil.Muted).
		Checked(st.S().Foreground(demoutil.Mint).Bold(true))

	return term.Box(term.BoxProps{ID: "tab-panel-pseudo", Style: demoutil.PanelStyle.Gap(1, 0)},
		demoutil.SectionCard("styling-pseudo-interactive", ":hover, :focus & :active", "PseudoState",
			term.Box.Style(demoutil.RowStyle,
				term.Button(term.ButtonProps{
					ID:      "pseudo-action-btn",
					Style:   interactiveBtnStyle,
					OnPress: func() { setPresses(presses() + 1) },
				}, kx.Text("Hover / Focus / Press Me")),
				term.Span(term.SpanProps{ID: "pseudo-press-count", Style: st.S().Foreground(demoutil.Amber)},
					kx.Textf("Presses: %d", presses())),
			),
		),
		term.Box(term.BoxProps{ID: "styling-pseudo-within", Style: focusWithinCard},
			term.Box.Style(demoutil.CardHeadStyle,
				term.Span.Style(demoutil.CardTitleStyle, kx.Text(":focus-within Container")),
				term.Span.Style(demoutil.CardTagStyle, kx.Text("FocusWithin")),
			),
			term.Box.Style(demoutil.HintStyle.Margin(0, 0, 0, 0),
				kx.Text("Focus the input or button below to highlight this entire card border.")),
			term.Box.Style(demoutil.RowStyle,
				term.Input(term.InputProps{
					ID:            "pseudo-within-input",
					Value:         withinText(),
					Placeholder:   "Focus here to trigger :focus-within",
					Style:         demoutil.InputStyle.Width(st.Cells(38)),
					OnValueChange: setWithinText,
				}),
				term.Button(term.ButtonProps{
					ID:      "pseudo-within-btn",
					Style:   demoutil.BtnStyle,
					OnPress: func() { setWithinText("") },
				}, kx.Text("Clear")),
			),
		),
		demoutil.SectionCard("styling-pseudo-controls", ":disabled & :checked", "Disabled · Checked",
			term.Box.Style(demoutil.RowStyle,
				term.Button(term.ButtonProps{
					ID:       "pseudo-disabled-target",
					Disabled: targetDisabled(),
					Style:    disabledTargetStyle,
					OnPress:  func() { setPresses(presses() + 1) },
				}, kx.Text(func() string {
					if targetDisabled() {
						return "Disabled Action"
					}
					return "Enabled Action"
				}())),
				term.Button(term.ButtonProps{
					ID:      "pseudo-toggle-disabled",
					Style:   demoutil.BtnStyle,
					OnPress: func() { setTargetDisabled(!targetDisabled()) },
				}, kx.Text("Toggle Disabled")),
			),
			term.Box.Style(demoutil.RowStyle,
				term.Checkbox(term.CheckboxProps{
					ID:              "pseudo-checkbox",
					Checked:         checked(),
					Style:           checkboxStyle,
					OnCheckedChange: setChecked,
				}),
				term.Label(term.LabelProps{
					For:   "pseudo-checkbox",
					Style: st.S().Foreground(demoutil.White).When(checked(), st.S().Foreground(demoutil.Mint).Bold(true)),
				}, kx.Text(func() string {
					if checked() {
						return "Notifications enabled (:checked)"
					}
					return "Enable notifications"
				}())),
			),
		),
	)
})

// App is the portable Kitex root component for the terminal styling & layers showcase.
var App = kx.FC("StylingShowcase", func(_ kx.NoProps) kx.Node {
	activeTab, setActiveTab := kx.UseState(0)
	demoutil.UseTabKeys(len(tabs), setActiveTab)

	var content kx.Node
	switch activeTab() {
	case 0:
		content = OpacityTab()
	case 1:
		content = OverlaysTab()
	case 2:
		content = BordersScrollTab()
	case 3:
		content = PseudoStatesTab()
	}

	return demoutil.Showcase(demoutil.ShowcaseProps{
		IDPrefix:  "styling",
		Title:     "Kite Term Styling",
		Subtitle:  "Styling & Layers · RGBA Opacity · Anchored Overlays · Borders & Scroll · Pseudo-States",
		Badge:     "STYLING",
		Tabs:      tabs,
		ActiveTab: activeTab(),
		OnTab:     setActiveTab,
	}, content)
})

// AppWithBar wraps App with the shared DevTools and exit shortcut bar.
func AppWithBar() kx.Node {
	return demoutil.KitexWithExitBar(App(),
		demoutil.H("1–4", "switch tab"),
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
	root := term.CreateRoot(eng)
	defer root.Unmount()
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
