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

// App is the portable Kitex root component for the terminal capabilities showcase.
var App = kx.FC("CapabilitiesShowcase", func(_ kx.NoProps) kx.Node {
	activeTab, setActiveTab := kx.UseState(0)
	demoutil.UseTabKeys(len(tabs), setActiveTab)

	return demoutil.Showcase(demoutil.ShowcaseProps{
		IDPrefix: "cap",
		Title:    "Terminal Protocol & Host Capabilities",
		Subtitle: "BEL Bell · OSC 9;4 Progress · OSC 2 Title · Viewport · " +
			"Input & Mouse",
		Badge:     "KITE / CAPABILITIES",
		Tabs:      tabs,
		ActiveTab: activeTab(),
		OnTab:     setActiveTab,
	},
		kx.If(activeTab() == 0, func() kx.Node {
			return BellProgressTab()
		}),
		kx.If(activeTab() == 1, func() kx.Node {
			return TitleViewportTab()
		}),
		kx.If(activeTab() == 2, func() kx.Node {
			return InputMouseTab()
		}),
	)
})

// BellProgressTabStyle holds the styles of BellProgressTab.
type BellProgressTabStyle struct {
	Panel st.Style
}

var bellProgressTabStyle = BellProgressTabStyle{
	Panel: demoutil.PanelStyle.Gap(1, 0),
}

// BellProgressTab demonstrates the terminal bell and native progress bar.
var BellProgressTab = kx.FC("BellProgressTab", func(kx.NoProps) kx.Node {
	s := bellProgressTabStyle

	return term.Box(term.BoxProps{ID: "tab-panel-bell-progress", Style: s.Panel},
		BellCard(),
		ProgressCard(),
	)
})

// BellCardStyle holds the styles of BellCard.
type BellCardStyle struct {
	Hint  st.Style
	Row   st.Style
	Ring  st.Style
	Count st.Style
}

var bellCardStyle = BellCardStyle{
	Hint:  demoutil.HintStyle.Margin(0, 0, 0, 0),
	Row:   demoutil.RowStyle,
	Ring:  demoutil.BtnPrimaryStyle,
	Count: st.S().Foreground(demoutil.Amber).Bold(true).Padding(0, 1),
}

// BellCard rings the host terminal bell and counts the rings.
var BellCard = kx.FC("BellCard", func(kx.NoProps) kx.Node {
	s := bellCardStyle
	ringBell := term.UseBell()
	bellCount, setBellCount := kx.UseState(0)

	ring := func() {
		ringBell()
		setBellCount(bellCount() + 1)
	}

	return demoutil.SectionCard(
		"cap-bell-card",
		"Terminal Bell (BEL)",
		"BEL · \\x07",
		term.Box.Style(s.Hint,
			kx.Text("Triggers the terminal host bell (audio beep or visual "+
				"flash depending on terminal settings)."),
		),
		term.Box.Style(s.Row,
			term.Button(term.ButtonProps{
				ID:      "cap-bell-btn",
				Style:   s.Ring,
				OnPress: ring,
			},
				kx.Text("Ring Terminal Bell"),
			),
			term.Span(term.SpanProps{ID: "cap-bell-count", Style: s.Count},
				kx.Textf("Rings: %d", bellCount()),
			),
		),
	)
})

// ProgressCardStyle holds the styles of ProgressCard.
type ProgressCardStyle struct {
	Hint      st.Style
	Readout   st.Style
	Row       st.Style
	Btn       st.Style
	BtnActive st.Style
	Stage     st.Style
}

var progressCardStyle = ProgressCardStyle{
	Hint:      demoutil.HintStyle.Margin(0, 0, 0, 0),
	Readout:   st.S().Foreground(demoutil.Amber).Bold(true),
	Row:       demoutil.RowStyle,
	Btn:       demoutil.BtnStyle,
	BtnActive: demoutil.BtnActiveStyle,
	Stage:     demoutil.StageStyle,
}

// ProgressCard drives the host terminal's native progress indicator.
var ProgressCard = kx.FC("ProgressCard", func(kx.NoProps) kx.Node {
	s := progressCardStyle
	setProgressBar := term.UseProgressBar()
	progState, setProgState := kx.UseState(term.ProgressBarHide)
	progPct, setProgPct := kx.UseState(40)

	kx.UseEffectCleanup(func() func() {
		return func() {
			setProgressBar(term.ProgressBarHide, 0)
		}
	})

	previewText, previewStyle := progressBarPreview(progState(), progPct())

	applyProgress := func(state term.ProgressBarState, pct int) {
		clamped := max(0, min(100, pct))
		setProgState(state)
		setProgPct(clamped)
		setProgressBar(state, clamped)
	}

	return demoutil.SectionCard(
		"cap-progress-card",
		"Native Progress Bar (OSC 9;4)",
		"UseProgressBar",
		term.Box.Style(s.Hint,
			kx.Text("Controls the host terminal tab/taskbar progress indicator "+
				"across all five OSC 9;4 states."),
		),
		term.Box(term.BoxProps{ID: "cap-prog-readout", Style: s.Readout},
			kx.Textf("State: %s | Progress: %d%%",
				progressStateLabel(progState()), progPct()),
		),
		term.Box.Style(s.Row,
			kx.Map(progressStates, func(p progressStateSpec, _ int) kx.Node {
				style := s.Btn
				if progState() == p.State {
					style = s.BtnActive
				}

				return term.Button(term.ButtonProps{
					Key:   p.ID,
					ID:    p.ID,
					Style: style,
					OnPress: func() {
						applyProgress(p.State, progPct())
					},
				},
					kx.Text(p.Label),
				)
			}),
		),
		term.Box.Style(s.Row,
			kx.Map(progressActions, func(a progressAction, _ int) kx.Node {
				return term.Button(term.ButtonProps{
					Key:   a.ID,
					ID:    a.ID,
					Style: s.Btn,
					OnPress: func() {
						applyProgress(term.ProgressBarNormal, a.Next(progPct()))
					},
				},
					kx.Text(a.Label),
				)
			}),
		),
		term.Box(term.BoxProps{ID: "cap-prog-preview", Style: s.Stage},
			term.Span.Style(previewStyle,
				kx.Text(previewText),
			),
		),
	)
})

// TitleViewportTabStyle holds the styles of TitleViewportTab.
type TitleViewportTabStyle struct {
	Panel st.Style
}

var titleViewportTabStyle = TitleViewportTabStyle{
	Panel: demoutil.PanelStyle.Gap(1, 0),
}

// TitleViewportTab demonstrates window title, viewport and backend capabilities.
var TitleViewportTab = kx.FC("TitleViewportTab", func(kx.NoProps) kx.Node {
	s := titleViewportTabStyle

	return term.Box(term.BoxProps{ID: "tab-panel-title-viewport", Style: s.Panel},
		TitleCard(),
		BackendCapsCard(),
	)
})

// TitleCardStyle holds the styles of TitleCard.
type TitleCardStyle struct {
	Title     st.Style
	Row       st.Style
	Btn       st.Style
	BtnActive st.Style
	Input     st.Style
	Viewport  st.Style
	Focus     st.Style
}

var titleCardStyle = TitleCardStyle{
	Title:     st.S().Foreground(demoutil.Amber).Bold(true),
	Row:       demoutil.RowStyle,
	Btn:       demoutil.BtnStyle,
	BtnActive: demoutil.BtnActiveStyle,
	Input:     demoutil.InputStyle,
	Viewport:  st.S().Foreground(demoutil.Cyan).Bold(true),
	Focus:     st.S().Foreground(demoutil.Muted),
}

// TitleCard edits the window title and reads viewport, focus and color scheme.
var TitleCard = kx.FC("TitleCard", func(kx.NoProps) kx.Node {
	s := titleCardStyle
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

	return demoutil.SectionCard(
		"cap-title-card",
		"Window Title (OSC 2) & Viewport",
		"UseTitle · UseViewportSize",
		term.Box(term.BoxProps{ID: "cap-title-readout", Style: s.Title},
			kx.Textf("Active Title: %s", title()),
		),
		term.Box.Style(s.Row,
			kx.Map(titlePresets, func(p titlePreset, _ int) kx.Node {
				style := s.Btn
				if title() == p.Value {
					style = s.BtnActive
				}

				return term.Button(term.ButtonProps{
					Key:   p.ID,
					ID:    p.ID,
					Style: style,
					OnPress: func() {
						setTitle(p.Value)
					},
				},
					kx.Text(p.Value),
				)
			}),
		),
		term.Input(term.InputProps{
			ID:            "cap-title-input",
			Value:         title(),
			Placeholder:   "Type a custom terminal window title...",
			Style:         s.Input,
			OnValueChange: setTitle,
		}),
		term.Box.Style(s.Row,
			term.Span(term.SpanProps{ID: "cap-viewport-readout", Style: s.Viewport},
				kx.Textf("Viewport: %d x %d cells",
					int(viewport.Width), int(viewport.Height)),
			),
			term.Span(term.SpanProps{ID: "cap-focus-readout", Style: s.Focus},
				kx.Textf("· Window: %s · ColorScheme: %s", focusLabel, schemeLabel),
			),
		),
	)
})

// BackendCapsCardStyle holds the styles of BackendCapsCard.
type BackendCapsCardStyle struct {
	List st.Style
	Row  st.Style
	Head st.Style
	Name st.Style
	Seq  st.Style
	Info st.Style
}

var backendCapsCardStyle = BackendCapsCardStyle{
	List: demoutil.StageStyle.Gap(0, 0),
	Row:  demoutil.RowStyle.JustifyContent(st.JustifyBetween),
	Head: demoutil.RowStyle,
	Name: st.S().Foreground(demoutil.Mint).Bold(true),
	Seq:  st.S().Foreground(demoutil.Cyan),
	Info: st.S().Foreground(demoutil.Muted),
}

// BackendCapsCard lists the escape sequences and features the backend supports.
var BackendCapsCard = kx.FC("BackendCapsCard", func(kx.NoProps) kx.Node {
	s := backendCapsCardStyle

	return demoutil.SectionCard(
		"cap-summary-card",
		"Kite Terminal Backend Capabilities",
		"backend.Caps",
		term.Box.Style(s.List,
			kx.Map(backendCapRows, func(row capSummaryRow, _ int) kx.Node {
				return term.Box(term.BoxProps{Key: row.Name, Style: s.Row},
					term.Box.Style(s.Head,
						term.Span.Style(s.Name,
							kx.Text("● "+row.Name),
						),
						term.Span.Style(s.Seq,
							kx.Text("["+row.Seq+"]"),
						),
					),
					term.Span.Style(s.Info,
						kx.Text(row.Details),
					),
				)
			}),
		),
	)
})

// InputMouseTabStyle holds the styles of InputMouseTab.
type InputMouseTabStyle struct {
	Panel       st.Style
	Hint        st.Style
	LastKey     st.Style
	LastMouse   st.Style
	Target      st.Style
	TargetTitle st.Style
	Clicks      st.Style
}

var inputMouseTabStyle = InputMouseTabStyle{
	Panel:     demoutil.PanelStyle.Gap(1, 0),
	Hint:      demoutil.HintStyle.Margin(0, 0, 0, 0),
	LastKey:   st.S().Foreground(demoutil.Amber).Bold(true),
	LastMouse: st.S().Foreground(demoutil.Cyan).Bold(true),
	Target: st.S().
		Width(st.Pct(100)).
		Height(st.Cells(7)).
		Padding(1, 2).
		JustifyContent(st.JustifyCenter).
		AlignItems(st.AlignCenter).
		Border(st.RoundedBorder(), demoutil.Line).
		Background(demoutil.StageBg).
		Foreground(demoutil.White).
		Hover(st.S().
			Border(st.RoundedBorder(), demoutil.Cyan).
			Background(st.RGB(26, 32, 48))),
	TargetTitle: st.S().Bold(true),
	Clicks:      st.S().Foreground(demoutil.Mint),
}

// InputMouseTab demonstrates keyboard, mouse and wheel event monitoring.
var InputMouseTab = kx.FC("InputMouseTab", func(kx.NoProps) kx.Node {
	s := inputMouseTabStyle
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

		setLastMouse(fmt.Sprintf(
			"Event: %s | Pos: (%.0f, %.0f) | Local: (%.0f, %.0f) | "+
				"Button: %s | Mods: %s",
			kind, e.Screen.X, e.Screen.Y, e.Local.X, e.Local.Y,
			formatMouseButton(e.Button), formatMods(e.Mods)))
	}

	click := func(e *event.MouseEvent) {
		setTargetClicks(targetClicks() + 1)
		recordMouse("click", e)
	}

	mouseDown := func(e *event.MouseEvent) {
		recordMouse("mousedown", e)
	}

	mouseUp := func(e *event.MouseEvent) {
		recordMouse("mouseup", e)
	}

	mouseMove := func(e *event.MouseEvent) {
		recordMouse("mousemove", e)
	}

	wheel := func(e *event.WheelEvent) {
		if e == nil {
			return
		}

		setLastMouse(fmt.Sprintf(
			"Event: wheel | Pos: (%.0f, %.0f) | Delta: (%.0f, %.0f) | Mods: %s",
			e.Screen.X, e.Screen.Y, e.DeltaX, e.DeltaY, formatMods(e.Mods)))
	}

	return term.Box(term.BoxProps{ID: "tab-panel-input-mouse", Style: s.Panel},
		demoutil.SectionCard(
			"cap-input-card",
			"Keyboard & Mouse Event Monitor",
			"UseKeyboard · MouseEvent · WheelEvent",
			term.Box.Style(s.Hint,
				kx.Text("Press any key (with Ctrl/Alt/Shift) or click, move, and "+
					"scroll inside the target box below."),
			),
			term.Box(term.BoxProps{ID: "cap-last-key", Style: s.LastKey},
				kx.Textf("Last Keyboard -> %s", lastKey()),
			),
			term.Box(term.BoxProps{ID: "cap-last-mouse", Style: s.LastMouse},
				kx.Textf("Last Mouse    -> %s", lastMouse()),
			),
			term.Box(term.BoxProps{
				ID:          "cap-mouse-target",
				Style:       s.Target,
				OnClick:     click,
				OnMouseDown: mouseDown,
				OnMouseUp:   mouseUp,
				OnMouseMove: mouseMove,
				OnWheel:     wheel,
			},
				term.Span.Style(s.TargetTitle,
					kx.Text("Interactive Mouse Target — Click, Move, or Scroll Here"),
				),
				term.Span(term.SpanProps{ID: "cap-mouse-clicks", Style: s.Clicks},
					kx.Textf("Target Clicks: %d", targetClicks()),
				),
			),
		),
	)
})

var tabs = []demoutil.TabSpec{
	{ID: "bell-progress", Label: "1: Bell & Progress"},
	{ID: "title-viewport", Label: "2: Title & Viewport"},
	{ID: "input-mouse", Label: "3: Input & Mouse"},
}

type progressStateSpec struct {
	ID    string
	Label string
	State term.ProgressBarState
}

var progressStates = []progressStateSpec{
	{"cap-prog-normal", "Normal", term.ProgressBarNormal},
	{"cap-prog-indeterminate", "Indeterminate", term.ProgressBarIndeterminate},
	{"cap-prog-error", "Error", term.ProgressBarError},
	{"cap-prog-paused", "Paused", term.ProgressBarPaused},
	{"cap-prog-hide", "Hide", term.ProgressBarHide},
}

type progressAction struct {
	ID       string
	Label    string
	Value    int
	Relative bool
}

func (a progressAction) Next(pct int) int {
	if a.Relative {
		return pct + a.Value
	}

	return a.Value
}

var progressActions = []progressAction{
	{"cap-prog-dec", "-20%", -20, true},
	{"cap-prog-inc", "+20%", 20, true},
	{"cap-prog-50", "Set 50%", 50, false},
	{"cap-prog-100", "Set 100%", 100, false},
}

type titlePreset struct {
	ID    string
	Value string
}

var titlePresets = []titlePreset{
	{"cap-title-default", "Kite Capabilities"},
	{"cap-title-build", "Build Running…"},
	{"cap-title-done", "All Checks Passed"},
}

type capSummaryRow struct {
	Name    string
	Seq     string
	Details string
}

var backendCapRows = []capSummaryRow{
	{
		Name:    "BEL Audio/Visual Bell",
		Seq:     "BEL (0x07)",
		Details: "term.UseBell() triggers host alert",
	},
	{
		Name:    "Native Progress Bar",
		Seq:     "OSC 9;4",
		Details: "Normal, Indeterminate, Error, Paused, Hide",
	},
	{
		Name:    "Window Title",
		Seq:     "OSC 2",
		Details: "term.UseTitle() updates terminal/tab title",
	},
	{
		Name:    "System Clipboard",
		Seq:     "OSC 52 / Native",
		Details: "Async read/write via Clipboard()",
	},
	{
		Name:    "24-bit TrueColor",
		Seq:     "SGR 38;2 / 48;2",
		Details: "Full RGB & RGBA alpha compositing",
	},
	{
		Name:    "Mouse Tracking",
		Seq:     "SGR 1000..1006",
		Details: "Click, drag, hover motion & scroll wheel",
	},
	{
		Name:    "Alt Screen & Inline",
		Seq:     "DECSET 1049 / trail",
		Details: "Fullscreen alt-screen or inline scrollback",
	},
}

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

func fillBar(pct, width int) string {
	filled := (pct * width) / 100

	return "[" + strings.Repeat("█", filled) + strings.Repeat("░", width-filled) + "]"
}

func progressBarPreview(state term.ProgressBarState, pct int) (string, st.Style) {
	const width = 28

	switch state {
	case term.ProgressBarHide:
		return "[" + strings.Repeat("·", width) + "] hidden",
			st.S().Foreground(demoutil.Muted)
	case term.ProgressBarIndeterminate:
		const seg = "▓████▓"
		const segRunes = 6
		left := (width - segRunes) / 2
		right := width - segRunes - left

		return "[" + strings.Repeat("░", left) + seg + strings.Repeat("░", right) + "] busy",
			st.S().Foreground(demoutil.Cyan).Bold(true)
	case term.ProgressBarError:
		return fmt.Sprintf("%s %d%% (error)", fillBar(pct, width), pct),
			st.S().Foreground(demoutil.Rose).Bold(true)
	case term.ProgressBarPaused:
		return fmt.Sprintf("%s %d%% (paused)", fillBar(pct, width), pct),
			st.S().Foreground(demoutil.Amber).Bold(true)
	default:
		return fmt.Sprintf("%s %d%%", fillBar(pct, width), pct),
			st.S().Foreground(demoutil.Mint).Bold(true)
	}
}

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
