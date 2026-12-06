package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"unicode"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/key"
	"github.com/masterkeysrd/kite/devtools"
	"github.com/masterkeysrd/kite/examples/term/demoutil"
	kx "github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/kitex/kitexdt"
	"github.com/masterkeysrd/kite/term"
	"github.com/masterkeysrd/kite/term/backend/uv"
	st "github.com/masterkeysrd/kite/term/style"
)

var tabs = []demoutil.TabSpec{
	{ID: "bell-progress", Label: "1: Bell & Progress"},
	{ID: "title-viewport", Label: "2: Title & Viewport"},
	{ID: "input-mouse", Label: "3: Input & Mouse"},
}

// --- 1. Bell & Progress Tab ---

func progressStateLabel(s term.ProgressBarState) string {
	switch s {
	case term.ProgressBarHide:
		return "Hide"
	case term.ProgressBarNormal:
		return "Normal"
	case term.ProgressBarError:
		return "Error"
	case term.ProgressBarIndeterminate:
		return "Indeterminate"
	case term.ProgressBarPaused:
		return "Paused"
	default:
		return "Unknown"
	}
}

func progressBarPreview(state term.ProgressBarState, pct int) (string, st.Style) {
	const width = 28
	switch state {
	case term.ProgressBarHide:
		return "[" + strings.Repeat("·", width) + "] hidden", st.S().Foreground(demoutil.Muted)
	case term.ProgressBarIndeterminate:
		const seg = "▓████▓"
		const segRunes = 6
		left := (width - segRunes) / 2
		right := width - segRunes - left
		return "[" + strings.Repeat("░", left) + seg + strings.Repeat("░", right) + "] busy",
			st.S().Foreground(demoutil.Cyan).Bold(true)
	case term.ProgressBarError:
		filled := (pct * width) / 100
		return fmt.Sprintf("[%s%s] %d%% (error)", strings.Repeat("█", filled), strings.Repeat("░", width-filled), pct),
			st.S().Foreground(demoutil.Rose).Bold(true)
	case term.ProgressBarPaused:
		filled := (pct * width) / 100
		return fmt.Sprintf("[%s%s] %d%% (paused)", strings.Repeat("█", filled), strings.Repeat("░", width-filled), pct),
			st.S().Foreground(demoutil.Amber).Bold(true)
	default:
		filled := (pct * width) / 100
		return fmt.Sprintf("[%s%s] %d%%", strings.Repeat("█", filled), strings.Repeat("░", width-filled), pct),
			st.S().Foreground(demoutil.Mint).Bold(true)
	}
}

var BellProgressTab = kx.FC("BellProgressTab", func(kx.NoProps) kx.Node {
	ringBell := term.UseBell()
	setProgressBar := term.UseProgressBar()

	bellCount, setBellCount := kx.UseState(0)
	progState, setProgState := kx.UseState(term.ProgressBarHide)
	progPct, setProgPct := kx.UseState(40)

	applyProgress := func(state term.ProgressBarState, pct int) {
		clamped := max(0, min(100, pct))
		setProgState(state)
		setProgPct(clamped)
		setProgressBar(state, clamped)
	}

	kx.UseEffectCleanup(func() func() {
		return func() {
			setProgressBar(term.ProgressBarHide, 0)
		}
	})

	stateBtn := func(id, label string, s term.ProgressBarState) kx.Node {
		style := demoutil.BtnStyle
		if progState() == s {
			style = demoutil.BtnActiveStyle
		}
		return term.Button(term.ButtonProps{
			Key:   id,
			ID:    id,
			Style: style,
			OnPress: func() {
				applyProgress(s, progPct())
			},
		}, kx.Text(label))
	}

	previewText, previewStyle := progressBarPreview(progState(), progPct())

	return term.Box(term.BoxProps{ID: "tab-panel-bell-progress", Style: demoutil.PanelStyle.Gap(1, 0)},
		demoutil.SectionCard("cap-bell-card", "Terminal Bell (BEL)", "BEL · \\x07",
			term.Box.Style(demoutil.HintStyle.Margin(0, 0, 0, 0),
				kx.Text("Triggers the terminal host bell (audio beep or visual flash depending on terminal settings).")),
			term.Box.Style(demoutil.RowStyle,
				term.Button(term.ButtonProps{
					ID:    "cap-bell-btn",
					Style: demoutil.BtnPrimaryStyle,
					OnPress: func() {
						ringBell()
						setBellCount(bellCount() + 1)
					},
				}, kx.Text("Ring Terminal Bell")),
				term.Span(term.SpanProps{ID: "cap-bell-count", Style: st.S().Foreground(demoutil.Amber).Bold(true).Padding(0, 1)},
					kx.Textf("Rings: %d", bellCount())),
			),
		),
		demoutil.SectionCard("cap-progress-card", "Native Progress Bar (OSC 9;4)", "UseProgressBar",
			term.Box.Style(demoutil.HintStyle.Margin(0, 0, 0, 0),
				kx.Text("Controls the host terminal tab/taskbar progress indicator across all five OSC 9;4 states.")),
			term.Box(term.BoxProps{ID: "cap-prog-readout", Style: st.S().Foreground(demoutil.Amber).Bold(true)},
				kx.Textf("State: %s | Progress: %d%%", progressStateLabel(progState()), progPct())),
			term.Box.Style(demoutil.RowStyle,
				stateBtn("cap-prog-normal", "Normal", term.ProgressBarNormal),
				stateBtn("cap-prog-indeterminate", "Indeterminate", term.ProgressBarIndeterminate),
				stateBtn("cap-prog-error", "Error", term.ProgressBarError),
				stateBtn("cap-prog-paused", "Paused", term.ProgressBarPaused),
				stateBtn("cap-prog-hide", "Hide", term.ProgressBarHide),
			),
			term.Box.Style(demoutil.RowStyle,
				term.Button(term.ButtonProps{
					ID:      "cap-prog-dec",
					Style:   demoutil.BtnStyle,
					OnPress: func() { applyProgress(term.ProgressBarNormal, progPct()-20) },
				}, kx.Text("-20%")),
				term.Button(term.ButtonProps{
					ID:      "cap-prog-inc",
					Style:   demoutil.BtnStyle,
					OnPress: func() { applyProgress(term.ProgressBarNormal, progPct()+20) },
				}, kx.Text("+20%")),
				term.Button(term.ButtonProps{
					ID:      "cap-prog-50",
					Style:   demoutil.BtnStyle,
					OnPress: func() { applyProgress(term.ProgressBarNormal, 50) },
				}, kx.Text("Set 50%")),
				term.Button(term.ButtonProps{
					ID:      "cap-prog-100",
					Style:   demoutil.BtnStyle,
					OnPress: func() { applyProgress(term.ProgressBarNormal, 100) },
				}, kx.Text("Set 100%")),
			),
			term.Box(term.BoxProps{ID: "cap-prog-preview", Style: demoutil.StageStyle},
				term.Span.Style(previewStyle, kx.Text(previewText)),
			),
		),
	)
})

// --- 2. Title & Viewport Tab ---

type capSummaryRow struct {
	Name    string
	Seq     string
	Details string
}

var backendCapRows = []capSummaryRow{
	{Name: "BEL Audio/Visual Bell", Seq: "BEL (0x07)", Details: "term.UseBell() triggers host alert"},
	{Name: "Native Progress Bar", Seq: "OSC 9;4", Details: "Normal, Indeterminate, Error, Paused, Hide"},
	{Name: "Window Title", Seq: "OSC 2", Details: "term.UseTitle() updates terminal/tab title"},
	{Name: "System Clipboard", Seq: "OSC 52 / Native", Details: "Async read/write via Clipboard()"},
	{Name: "24-bit TrueColor", Seq: "SGR 38;2 / 48;2", Details: "Full RGB & RGBA alpha compositing"},
	{Name: "Mouse Tracking", Seq: "SGR 1000..1006", Details: "Click, drag, hover motion & scroll wheel"},
	{Name: "Alt Screen & Inline", Seq: "DECSET 1049 / trail", Details: "Fullscreen alt-screen or inline scrollback"},
}

var TitleViewportTab = kx.FC("TitleViewportTab", func(kx.NoProps) kx.Node {
	title, setTitle := term.UseTitle("Kite Capabilities")
	viewport := term.UseViewportSize()
	windowFocused := term.UseWindowFocus()
	scheme := term.UseColorScheme()

	focusLabel := "Focused"
	if !windowFocused {
		focusLabel = "Blurred"
	}

	schemeLabel := "Unknown"
	switch scheme {
	case st.ColorSchemeDark:
		schemeLabel = "Dark"
	case st.ColorSchemeLight:
		schemeLabel = "Light"
	}

	presetBtn := func(id, value string) kx.Node {
		s := demoutil.BtnStyle
		if title() == value {
			s = demoutil.BtnActiveStyle
		}
		return term.Button(term.ButtonProps{
			Key:     id,
			ID:      id,
			Style:   s,
			OnPress: func() { setTitle(value) },
		}, kx.Text(value))
	}

	capList := make([]kx.Node, 0, len(backendCapRows))
	for _, row := range backendCapRows {
		capList = append(capList, term.Box(term.BoxProps{
			Key:   row.Name,
			Style: demoutil.RowStyle.JustifyContent(st.JustifyBetween),
		},
			term.Box.Style(demoutil.RowStyle,
				term.Span.Style(st.S().Foreground(demoutil.Mint).Bold(true), kx.Text("● "+row.Name)),
				term.Span.Style(st.S().Foreground(demoutil.Cyan), kx.Text("["+row.Seq+"]")),
			),
			term.Span.Style(st.S().Foreground(demoutil.Muted), kx.Text(row.Details)),
		))
	}

	return term.Box(term.BoxProps{ID: "tab-panel-title-viewport", Style: demoutil.PanelStyle.Gap(1, 0)},
		demoutil.SectionCard("cap-title-card", "Window Title (OSC 2) & Viewport", "UseTitle · UseViewportSize",
			term.Box(term.BoxProps{ID: "cap-title-readout", Style: st.S().Foreground(demoutil.Amber).Bold(true)},
				kx.Textf("Active Title: %s", title())),
			term.Box.Style(demoutil.RowStyle,
				presetBtn("cap-title-default", "Kite Capabilities"),
				presetBtn("cap-title-build", "Build Running…"),
				presetBtn("cap-title-done", "All Checks Passed"),
			),
			term.Input(term.InputProps{
				ID:            "cap-title-input",
				Value:         title(),
				Placeholder:   "Type a custom terminal window title...",
				Style:         demoutil.InputStyle,
				OnValueChange: setTitle,
			}),
			term.Box.Style(demoutil.RowStyle,
				term.Span(term.SpanProps{ID: "cap-viewport-readout", Style: st.S().Foreground(demoutil.Cyan).Bold(true)},
					kx.Textf("Viewport: %d x %d cells", int(viewport.Width), int(viewport.Height))),
				term.Span(term.SpanProps{ID: "cap-focus-readout", Style: st.S().Foreground(demoutil.Muted)},
					kx.Textf("· Window: %s · ColorScheme: %s", focusLabel, schemeLabel)),
			),
		),
		demoutil.SectionCard("cap-summary-card", "Kite Terminal Backend Capabilities", "backend.Caps",
			term.Box.Style(demoutil.StageStyle.Gap(0, 0), capList...),
		),
	)
})

// --- 3. Input & Mouse Tab ---

func formatKeyName(k key.Key) string {
	switch k.Code {
	case key.KeyEnter:
		return "Enter"
	case key.KeyTab:
		return "Tab"
	case key.KeyEscape:
		return "Esc"
	case key.KeyBackspace:
		return "Backspace"
	case key.KeySpace:
		return "Space"
	case key.KeyUp:
		return "Up"
	case key.KeyDown:
		return "Down"
	case key.KeyLeft:
		return "Left"
	case key.KeyRight:
		return "Right"
	case key.KeyHome:
		return "Home"
	case key.KeyEnd:
		return "End"
	case key.KeyPgUp:
		return "PgUp"
	case key.KeyPgDown:
		return "PgDown"
	case key.KeyInsert:
		return "Insert"
	case key.KeyDelete:
		return "Delete"
	case key.KeyExtended:
		if k.Text != "" {
			return k.Text
		}
		return "Extended"
	}
	if k.Code >= key.KeyF1 && k.Code <= key.KeyF63 {
		return fmt.Sprintf("F%d", k.Code-key.KeyF1+1)
	}
	if k.Code > 0 && k.Code < key.KeyExtended && unicode.IsPrint(k.Code) {
		return string(k.Code)
	}
	if k.Text != "" {
		return k.Text
	}
	return fmt.Sprintf("0x%x", k.Code)
}

func formatMods(m key.Mod) string {
	var parts []string
	if m&key.ModCtrl != 0 {
		parts = append(parts, "Ctrl")
	}
	if m&key.ModAlt != 0 {
		parts = append(parts, "Alt")
	}
	if m&key.ModShift != 0 {
		parts = append(parts, "Shift")
	}
	if m&key.ModMeta != 0 {
		parts = append(parts, "Meta")
	}
	if len(parts) == 0 {
		return "None"
	}
	return strings.Join(parts, "+")
}

func formatMouseButton(b event.MouseButton) string {
	switch b {
	case event.ButtonLeft:
		return "Left"
	case event.ButtonMiddle:
		return "Middle"
	case event.ButtonRight:
		return "Right"
	default:
		return "None"
	}
}

var mouseTargetStyle = st.S().
	Width(st.Percent(100)).
	Height(st.Cells(7)).
	Padding(1, 2).
	JustifyContent(st.JustifyCenter).
	AlignItems(st.AlignCenter).
	Border(st.RoundedBorder(), demoutil.Line).
	Background(demoutil.StageBg).
	Foreground(demoutil.White).
	Hover(st.S().Border(st.RoundedBorder(), demoutil.Cyan).Background(st.RGB(26, 32, 48)))

var InputMouseTab = kx.FC("InputMouseTab", func(kx.NoProps) kx.Node {
	lastKey, setLastKey := kx.UseState("None")
	lastMouse, setLastMouse := kx.UseState("None")
	targetClicks, setTargetClicks := kx.UseState(0)

	term.UseKeyboard(func(e event.KeyEvent) {
		runes := e.Text
		if runes == "" {
			runes = "-"
		}
		setLastKey(fmt.Sprintf("Key: %s | Runes: %q | Mods: %s",
			formatKeyName(e.Key), runes, formatMods(e.Mod)))
	})

	recordMouse := func(kind string, e *event.MouseEvent) {
		if e == nil {
			return
		}
		setLastMouse(fmt.Sprintf("Event: %s | Pos: (%.0f, %.0f) | Local: (%.0f, %.0f) | Button: %s | Mods: %s",
			kind, e.Screen.X, e.Screen.Y, e.Local.X, e.Local.Y, formatMouseButton(e.Button), formatMods(e.Mods)))
	}

	return term.Box(term.BoxProps{ID: "tab-panel-input-mouse", Style: demoutil.PanelStyle.Gap(1, 0)},
		demoutil.SectionCard("cap-input-card", "Keyboard & Mouse Event Monitor", "UseKeyboard · MouseEvent · WheelEvent",
			term.Box.Style(demoutil.HintStyle.Margin(0, 0, 0, 0),
				kx.Text("Press any key (with Ctrl/Alt/Shift) or click, move, and scroll inside the target box below.")),
			term.Box(term.BoxProps{ID: "cap-last-key", Style: st.S().Foreground(demoutil.Amber).Bold(true)},
				kx.Textf("Last Keyboard -> %s", lastKey())),
			term.Box(term.BoxProps{ID: "cap-last-mouse", Style: st.S().Foreground(demoutil.Cyan).Bold(true)},
				kx.Textf("Last Mouse    -> %s", lastMouse())),
			term.Box(term.BoxProps{
				ID:    "cap-mouse-target",
				Style: mouseTargetStyle,
				OnClick: func(e *event.MouseEvent) {
					setTargetClicks(targetClicks() + 1)
					recordMouse("click", e)
				},
				OnMouseDown: func(e *event.MouseEvent) { recordMouse("mousedown", e) },
				OnMouseUp:   func(e *event.MouseEvent) { recordMouse("mouseup", e) },
				OnMouseMove: func(e *event.MouseEvent) { recordMouse("mousemove", e) },
				OnWheel: func(e *event.WheelEvent) {
					if e == nil {
						return
					}
					setLastMouse(fmt.Sprintf("Event: wheel | Pos: (%.0f, %.0f) | Delta: (%.0f, %.0f) | Mods: %s",
						e.Screen.X, e.Screen.Y, e.DeltaX, e.DeltaY, formatMods(e.Mods)))
				},
			},
				term.Span.Style(st.S().Bold(true), kx.Text("Interactive Mouse Target — Click, Move, or Scroll Here")),
				term.Span(term.SpanProps{ID: "cap-mouse-clicks", Style: st.S().Foreground(demoutil.Mint)},
					kx.Textf("Target Clicks: %d", targetClicks())),
			),
		),
	)
})

// App is the portable Kitex root component for the terminal capabilities showcase.
var App = kx.FC("CapabilitiesShowcase", func(_ kx.NoProps) kx.Node {
	activeTab, setActiveTab := kx.UseState(0)
	demoutil.UseTabKeys(len(tabs), setActiveTab)

	var content kx.Node
	switch activeTab() {
	case 0:
		content = BellProgressTab()
	case 1:
		content = TitleViewportTab()
	case 2:
		content = InputMouseTab()
	}

	return demoutil.Showcase(demoutil.ShowcaseProps{
		IDPrefix:  "cap",
		Title:     "Terminal Protocol & Host Capabilities",
		Subtitle:  "BEL Bell · OSC 9;4 Progress · OSC 2 Title · Viewport · Input & Mouse",
		Badge:     "KITE / CAPABILITIES",
		Tabs:      tabs,
		ActiveTab: activeTab(),
		OnTab:     setActiveTab,
	}, content)
})

// AppWithBar wraps App with the shared DevTools and exit shortcut bar.
func AppWithBar() kx.Node {
	return demoutil.KitexWithExitBar(App(),
		demoutil.H("1–3", "switch tab"),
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
