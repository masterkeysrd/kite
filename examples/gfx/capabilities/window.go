package main

import (
	"fmt"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/examples/gfx/demoutil"
	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/kitex"
)

// WindowCardProps configures the cards of the Window tab.
type WindowCardProps struct {
	Store   *capabilitiesStore
	Actions hostActions
	Custom  bool
}

// ThemeBackdropCard picks the native backdrop behind the main window.
var ThemeBackdropCard = kitex.FC("ThemeBackdropCard", func(p WindowCardProps) kitex.Node {
	th := gfx.UseTheme()
	backdrop := gfx.UseBackdrop()
	getDoc := gfx.UseDocument()

	setBackdrop := func(b gfx.Backdrop) {
		active := false
		if p.Actions.SetMainBackdrop != nil {
			active = p.Actions.SetMainBackdrop(b)
		} else if doc := getDoc(); doc != nil {
			host, ok := dom.HostAs[interface{ SetBackdrop(gfx.Backdrop) bool }](doc)
			if ok {
				active = host.SetBackdrop(b)
			}
		}
		p.Store.log(fmt.Sprintf("MainWindow: backdrop -> %s (active=%v)", b, active))
	}

	accent := "default"
	if th.HasAccent() {
		accent = fmt.Sprintf("#%02x%02x%02x", th.Accent.R, th.Accent.G, th.Accent.B)
	}

	return Card.Props(CardProps{
		ID:    "card-theme-backdrop",
		Title: "Theme & backdrop",
		Tag:   Pill.Props(PillProps{ID: "cap-backdrop-pill", Text: backdropDisplayLabel(backdrop)}),
	},
		ChipRow.Props(ChipRowProps{
			Label: "Backdrop:",
			Chips: chipsOf(winBackdropChoices, backdrop, setBackdrop),
		}),
		Note.Props(NoteProps{
			Text: "Sidebar keeps only the navigation vibrant; the main pane stays opaque.",
		}),
		Readout.Props(ReadoutProps{
			ID: "appearance-theme-readout",
			Text: fmt.Sprintf("OS: %s • Active: %s • Accent: %s • RM=%v HC=%v RT=%v",
				th.SystemScheme, th.Scheme, accent,
				th.ReducedMotion, th.HighContrast, th.ReducedTransparency),
		}),
	)
})

// TransparencyCard sets the window opacity and the page background opacity.
var TransparencyCard = kitex.FC("TransparencyCard", func(p WindowCardProps) kitex.Node {
	winOpacity := gfx.UseWindowOpacity()
	bg := kitex.UseContext(bgOpacityCtx)
	getDoc := gfx.UseDocument()

	setOpacity := func(v float32) {
		if p.Actions.SetMainOpacity != nil {
			p.Actions.SetMainOpacity(v)
		} else if doc := getDoc(); doc != nil {
			if eng, ok := dom.HostAs[*gfx.Engine](doc); ok {
				eng.SetOpacity(v)
			}
		}
		p.Store.log(fmt.Sprintf("MainWindow: opacity -> %.0f%%", v*100))
	}

	setBg := func(op bgOpacity) {
		p.Store.setBgOpacity(op)
	}

	return Card.Props(CardProps{ID: "card-transparency", Title: "Transparency"},
		ChipRow.Props(ChipRowProps{
			Label: "Window:",
			Chips: chipsOf(windowOpacityChoices, winOpacity, setOpacity),
		},
			Readout.Props(ReadoutProps{
				ID:   "window-opacity-readout",
				Text: fmt.Sprintf("%.0f%%", winOpacity*100),
			}),
		),
		ChipRow.Props(ChipRowProps{
			Label: "Background:",
			Chips: chipsOf(bgChoices, bg, setBg),
		},
			Readout.Props(ReadoutProps{
				ID:   "bg-opacity-readout",
				Text: bg.readoutLabel(),
			}),
		),
		Note.Props(NoteProps{
			Text: "Window fades everything; background fades only the page tint and the " +
				"cards follow it.",
		}),
	)
})

// TitleBarCard switches the title bar mode and opens the sample window.
var TitleBarCard = kitex.FC("TitleBarCard", func(p WindowCardProps) kitex.Node {
	winCtrl := gfx.UseWindowControls()
	getDoc := gfx.UseDocument()

	setCustom := func(custom bool) {
		titleBar := gfx.TitleBarNative
		if custom {
			titleBar = gfx.TitleBarCustom
			// The custom title bar always promises the ≡ hamburger, so drop
			// back to the Auto app menu when the in-window bar was selected.
			if p.Store.snapshot().AppMenuPref == gfx.AppMenuCustom {
				resetAppMenuPreference(p.Actions, getDoc)
			}
		}
		winCtrl.SetTitleBarStyle(titleBar)
		p.Store.update(func(st *capabilitiesSnapshot) {
			st.CustomTitleBar = custom
			if custom && st.AppMenuPref == gfx.AppMenuCustom {
				st.AppMenuPref = gfx.AppMenuAuto
			}
			if custom {
				st.LastMenuEvent = "TitleBar: Custom (≡) — Kite-drawn headerbar with hamburger menu"
			} else {
				st.LastMenuEvent = "TitleBar: Native — OS chrome, no in-app headerbar"
			}
			p.Store.appendLogLocked(st, st.LastMenuEvent)
		})
	}

	openSample := func() {
		if p.Actions.ShowCustomTitleBarWindow != nil {
			p.Actions.ShowCustomTitleBarWindow()
			p.Store.log("TitleBar: revealed the sample custom-titlebar window")
		}
	}

	return Card.Props(CardProps{ID: "card-titlebar", Title: "Title bar"},
		ChipRow.Props(ChipRowProps{
			Label: "Style:",
			Chips: chipsOf(titleBarChoices, p.Custom, setCustom),
		}),
		ButtonRow(
			Action.Props(ActionProps{
				ID:      "btn-open-custom-titlebar",
				Label:   "Open sample window",
				OnPress: openSample,
			}),
		),
		Readout.Props(ReadoutProps{
			ID: "titlebar-debug",
			Text: fmt.Sprintf("Max=%v Left=%v Inset=%.0f",
				winCtrl.Maximized, winCtrl.ControlsOnLeft, winCtrl.SafeInset.Top),
		}),
	)
})

// GlassCard previews the CSS backdrop filter in a modal overlay.
var GlassCard = kitex.FC("GlassCard", func(p WindowCardProps) kitex.Node {
	open, setOpen := kitex.UseState(false)
	blur, setBlur := kitex.UseState(float32(14))

	openGlass := func() {
		setOpen(true)
		p.Store.log("MainWindow: opened CSS BackdropFilter overlay")
	}

	closeGlass := func() {
		setOpen(false)
	}

	return Card.Props(CardProps{ID: "card-glass", Title: "Glass overlay"},
		ChipRow.Props(ChipRowProps{
			Label: "Blur:",
			Chips: chipsOf(blurChoices, blur(), setBlur),
		}),
		ButtonRow(
			Action.Props(ActionProps{
				ID:      "btn-toggle-css-glass",
				Label:   "Preview overlay",
				OnPress: openGlass,
			}),
		),
		Note.Props(NoteProps{Text: "CSS BackdropFilter blurs Kite's own cards behind a modal."}),
		kitex.If(open(), func() kitex.Node {
			return GlassDialog.Props(GlassDialogProps{Blur: blur(), OnClose: closeGlass})
		}),
	)
})

func resetAppMenuPreference(actions hostActions, getDoc func() dom.Document) {
	if actions.SetAppMenuPreference != nil {
		actions.SetAppMenuPreference(gfx.AppMenuAuto)
		return
	}
	if doc := getDoc(); doc != nil {
		if eng, ok := dom.HostAs[*gfx.Engine](doc); ok {
			gfx.SetAppMenuPreference(eng, gfx.AppMenuAuto)
		}
	}
}

// GlassDialogStyle holds the styles of GlassDialog.
type GlassDialogStyle struct {
	Scrim, Card, Actions style.Style
}

var glassDialogStyle = GlassDialogStyle{
	Scrim: style.S().Background(style.RGBA(15, 23, 42, 42)),
	Card: style.S().
		Display(style.DisplayFlex).
		FlexDirection(style.FlexColumn).
		RowGap(10).
		Width(style.Px(420)).
		Padding(20).
		Background(style.RGBA(255, 255, 255, 120)).
		Color(demoutil.Ink).
		Border(style.BorderRounded(1, demoutil.LightGlassBorder, 14)).
		BoxShadow(demoutil.LightGlassCardShadow).
		Media(darkQ, style.S().
			Background(style.RGBA(20, 27, 42, 120)).
			Color(demoutil.DarkInk).
			Border(style.BorderRounded(1, demoutil.DarkGlassBorder, 14)).
			BoxShadow(demoutil.DarkGlassCardShadow)),
	Actions: controlStyle.Wrap,
}

// GlassDialogProps configures a GlassDialog.
type GlassDialogProps struct {
	Blur    float32
	OnClose func()
}

// GlassDialog is a modal whose card blurs the app behind it.
var GlassDialog = kitex.FC("GlassDialog", func(p GlassDialogProps) kitex.Node {
	s := glassDialogStyle
	cardTitle := cardStyle.Title

	scrim := s.Scrim
	card := s.Card
	if p.Blur > 0 {
		scrim = scrim.BackdropFilter(style.BackdropBlur(p.Blur).Saturate(1.25))
		card = card.BackdropFilter(style.BackdropBlur(p.Blur * 1.25).Saturate(1.35))
	}

	return gfx.Dialog(gfx.DialogProps{
		ID:              "css-glass-dialog",
		AccessibleLabel: "CSS BackdropFilter glass overlay",
		Style:           scrim,
		OnCancel:        p.OnClose,
	},
		gfx.View.Style(card,
			gfx.View.Style(cardTitle,
				kitex.Text("Layered glass preview"),
			),
			Note.Props(NoteProps{
				Text: "The OS backdrop blurs the desktop behind the window; the CSS " +
					"BackdropFilter blurs Kite's own cards behind this modal.",
			}),
			gfx.View.Style(s.Actions,
				Action.Props(ActionProps{
					ID:      "btn-close-css-glass",
					Label:   "Close overlay",
					Kind:    actionPrimary,
					OnPress: p.OnClose,
				}),
			),
		),
	)
})

// SampleWindowStyle holds the styles of SampleWindowView.
type SampleWindowStyle struct {
	Body style.Style
}

var sampleWindowStyle = SampleWindowStyle{
	Body: style.S().
		Display(style.DisplayFlex).
		FlexDirection(style.FlexColumn).
		RowGap(12).
		Padding(16),
}

// SampleWindowProps configures SampleWindowView.
type SampleWindowProps struct {
	Store   *capabilitiesStore
	Actions hostActions
}

// SampleWindowView is the second window: real OS custom title bar chrome with
// the hamburger menu of the main window and a live window-control readout.
var SampleWindowView = kitex.FC("SampleWindowView", func(p SampleWindowProps) kitex.Node {
	s := sampleWindowStyle
	snap := useCapabilitiesStore(p.Store)

	// The sample window mirrors the main window's registered AppMenu.
	gfx.UseAppMenu(buildMainMenuBar(p.Store, snap, p.Actions))

	return bgOpacityCtx.Provider(snap.BgOpacity,
		gfx.View(gfx.ViewProps{ID: "custom-titlebar-page", Style: pageStyleFor(snap.BgOpacity)},
			gfx.TitleBar.Props(gfx.TitleBarProps{
				ID:      "custom-titlebar-bar",
				Title:   "Kite Custom Titlebar",
				Leading: gfx.MenuButton.Props(gfx.MenuButtonProps{ID: "custom-titlebar-menu-btn"}),
			}),
			gfx.View.Style(s.Body,
				SampleWindowCard.Props(SampleWindowCardProps{Store: p.Store}),
			),
		),
	)
})

// SampleWindowCardProps configures SampleWindowCard.
type SampleWindowCardProps struct {
	Store *capabilitiesStore
}

// SampleWindowCard shows the live window-control state and a backdrop toggle.
var SampleWindowCard = kitex.FC("SampleWindowCard", func(p SampleWindowCardProps) kitex.Node {
	ctrl := gfx.UseWindowControls()
	backdrop := gfx.UseBackdrop()
	getDoc := gfx.UseDocument()

	setBackdrop := func(b gfx.Backdrop) {
		if doc := getDoc(); doc != nil {
			if eng, ok := dom.HostAs[*gfx.Engine](doc); ok {
				eng.SetBackdrop(b)
			}
		}
		p.Store.log(fmt.Sprintf("MainWindow: sample window backdrop -> %s", b))
	}

	status := fmt.Sprintf(
		"Maximized: %v   •   ControlsOnLeft: %v   •   "+
			"SafeInset: %.0f/%.0f/%.0f/%.0f   •   CustomTitleBar: %v",
		ctrl.Maximized, ctrl.ControlsOnLeft,
		ctrl.SafeInset.Top, ctrl.SafeInset.Right, ctrl.SafeInset.Bottom, ctrl.SafeInset.Left,
		ctrl.CustomTitleBar)

	return Card.Props(CardProps{ID: "card-custom-titlebar", Title: "Window controls"},
		Note.Props(NoteProps{
			Text: "OS-extended custom title bar: drag the bar to move, double-click to " +
				"maximize. With Backdrop None and background opacity below 100% the " +
				"desktop shows through.",
		}),
		ChipRow.Props(ChipRowProps{
			Label: "Backdrop:",
			Chips: chipsOf(customBackdropChoices, backdrop, setBackdrop),
		}),
		Readout.Props(ReadoutProps{ID: "custom-titlebar-status", Text: status}),
	)
})

var winBackdropChoices = []choice[gfx.Backdrop]{
	{"btn-win-backdrop-" + gfx.BackdropNone.String(), "None", gfx.BackdropNone},
	{"btn-win-backdrop-" + gfx.BackdropWindow.String(), "Window", gfx.BackdropWindow},
	{"btn-win-backdrop-" + gfx.BackdropSidebar.String(), "Sidebar", gfx.BackdropSidebar},
	{"btn-win-backdrop-" + gfx.BackdropPanel.String(), "Panel", gfx.BackdropPanel},
}

var titleBarChoices = []choice[bool]{
	{"btn-titlebar-native", "Native", false},
	{"btn-titlebar-custom", "Custom (≡)", true},
}

var windowOpacityChoices = []choice[float32]{
	{"btn-opacity-100", "100%", 1.0},
	{"btn-opacity-90", "90%", 0.9},
	{"btn-opacity-75", "75%", 0.75},
	{"btn-opacity-50", "50%", 0.5},
}

var bgChoices = []choice[bgOpacity]{
	{"btn-bg-opacity-auto", "Auto", bgOpacityAuto},
	{"btn-bg-opacity-100", "100%", bgOpacity100},
	{"btn-bg-opacity-85", "85%", bgOpacity85},
	{"btn-bg-opacity-65", "65%", bgOpacity65},
	{"btn-bg-opacity-40", "40%", bgOpacity40},
	{"btn-bg-opacity-0", "0%", bgOpacity0},
}

var blurChoices = []choice[float32]{
	{"btn-css-blur-0", "0px", 0},
	{"btn-css-blur-8", "8px", 8},
	{"btn-css-blur-14", "14px", 14},
	{"btn-css-blur-24", "24px", 24},
}

var customBackdropChoices = []choice[gfx.Backdrop]{
	{"custom-btn-backdrop-none", "None", gfx.BackdropNone},
	{"custom-btn-backdrop-window", "Window", gfx.BackdropWindow},
}
