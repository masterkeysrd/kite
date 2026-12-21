package termtest

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"image/color"
	"iter"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/masterkeysrd/kite/core/clipboard"
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/dom/domtest"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/key"
	"github.com/masterkeysrd/kite/core/mouse"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
	"github.com/masterkeysrd/kite/internal/testutil"
	"github.com/masterkeysrd/kite/term"
	"github.com/masterkeysrd/kite/term/backend"
	"github.com/masterkeysrd/kite/term/backend/headless"
	"github.com/masterkeysrd/kite/term/style"
)

var (
	update = flag.Bool("update", false, "update golden files")
	print  = flag.Bool("print", false, "print current frame to ANSI to stdout on MatchGolden")
)

// Environment provides ergonomic tools for testing Kite components headless.
type Environment struct {
	domtest.Queries
	*term.App
	Backend       *headless.Backend
	cleanups      []func()
	pressedButton mouse.Button
	tb            testing.TB
	user          domtest.User
	memory        *clipboard.Memory
}

// MemoryClipboard returns the single-format clipboard provider installed by
// the harness, or nil for a supplied provider or an existing app.
func (e *Environment) MemoryClipboard() *clipboard.Memory { return e.memory }

// Clipboard returns the W3C clipboard the terminal exposes to documents.
func (e *Environment) Clipboard() clipboard.Clipboard {
	return term.TerminalFrom(e.Document()).Clipboard()
}

// Screen searches the terminal document and its overlays.
func (e *Environment) Screen() domtest.Screen { return e.Queries.Bind(e.tb) }

// SetColorScheme changes the simulated terminal scheme.
func (e *Environment) SetColorScheme(scheme style.ColorScheme) {
	e.App.ProcessRawEvent(&backend.RawColorSchemeEvent{Scheme: scheme})
}

// DispatchKey sends a key down event to the target EventTarget by building
// the ancestor path (root -> target) and dispatching through the event
// system. Useful for tests to simulate keyboard input against nodes.
func (e *Environment) DispatchKey(target event.EventTarget, k key.Key) {
	ev := event.NewKeyEvent(event.EventKeyDown, k)

	var path []event.EventTarget
	curr := target
	for curr != nil {
		path = append(path, curr)
		if n, ok := curr.(dom.Node); ok {
			p := n.Parent()
			if p == nil {
				break
			}
			curr = p
		} else {
			break
		}
	}

	// Reverse to root -> target
	for i, j := 0, len(path)-1; i < j; i, j = i+1, j-1 {
		path[i], path[j] = path[j], path[i]
	}

	internaldom.Dispatch(e.Document(), ev, path)
}

// Config sets the mock viewport and capabilities. Zero dimensions use 80×24.
type Config struct {
	// Width is the number of columns.
	Width int
	// Height is the number of rows.
	Height int
	// Caps describes the simulated terminal.
	Caps backend.Caps
	// Clock optionally controls host deadlines and frame timestamps.
	Clock term.Clock
	// Clipboard overrides the single-format in-memory clipboard provider.
	Clipboard term.ClipboardProvider
}

// New creates a headless terminal. Without a test, the caller must call Close.
func New(t testing.TB, cfg Config) *Environment {
	if cfg.Width == 0 {
		cfg.Width = 80
	}
	if cfg.Height == 0 {
		cfg.Height = 24
	}

	b := headless.NewWithCaps(cfg.Width, cfg.Height, cfg.Caps)

	return bind(t, nil, b, cfg.Clipboard, cfg.Clock)
}

// Bind drives an existing app without changing its clipboard. A nil app
// creates one with unlimited task duration and a single-format memory
// clipboard. Test cleanup stops the app.
func Bind(t testing.TB, app *term.App, b *headless.Backend) *Environment {
	return bind(t, app, b, nil, nil)
}

func bind(
	t testing.TB,
	app *term.App,
	b *headless.Backend,
	board term.ClipboardProvider,
	clock term.Clock,
) *Environment {
	var memory *clipboard.Memory
	if app == nil {
		if board == nil {
			memory = clipboard.NewMemory(clipboard.SingleFormat)
			board = memory
		}
		app = term.New(b, term.WithOptions(term.Options{
			Clock:             clock,
			MacroTaskDuration: term.UnlimitedMacroTaskDuration,
			Clipboard:         board,
		}))
	}

	env := &Environment{
		App:     app,
		Backend: b,
		tb:      t,
		memory:  memory,
	}

	env.Queries = domtest.ForDocument(env.Document(), env.Flush)
	if t != nil {
		t.Cleanup(env.Close)
	}

	return env
}

// Cleanup registers a function to be executed when the environment is torn down.
func (e *Environment) Cleanup(fn func()) {
	if fn != nil {
		e.cleanups = append(e.cleanups, fn)
	}
}

// Teardown gracefully stops the app and runs all registered cleanups.
func (e *Environment) Teardown() {
	for _, v := range slices.Backward(e.cleanups) {
		v()
	}
	e.cleanups = nil
	e.Stop()
}

// Close is an alias for Teardown.
func (e *Environment) Close() {
	e.Teardown()
}

// Document returns the logical document root.
func (e *Environment) Document() dom.Document {
	return e.App.Document()
}

// Mount appends n as the body of the document.
func (e *Environment) Mount(n dom.Node) {
	if el, ok := n.(dom.Element); ok {
		e.App.Mount(el)
	}
}

// Resize sends a terminal resize event in cells.
func (e *Environment) Resize(width, height int) {
	e.ProcessRawEvent(&backend.RawResizeEvent{
		Width:  width,
		Height: height,
	})
}

const maxFlushPasses = 16

// Flush blocks until the app completes a frame and drains any follow-up
// pending tasks (such as passive effects queued during reconciliation),
// bounded by maxFlushPasses to prevent infinite loops.
func (e *Environment) Flush() {
	e.Frame()
	for range maxFlushPasses - 1 {
		select {
		case <-e.Done():
			return
		default:
		}
		if !e.HasPendingTasks() {
			break
		}
		e.Frame()
	}
}

// RenderFrame is an alias for Flush.
func (e *Environment) RenderFrame() {
	e.Flush()
}

// QuerySelector returns the first element matching the selector.
// Supports simple tag name ("div"), ID ("#id"), and class (".class") matching.
func (e *Environment) QuerySelector(selector string) dom.Element {
	return e.App.Document().QuerySelector(selector)
}

// SendKey simulates a key event.
func (e *Environment) SendKey(k key.Key) {
	e.ProcessRawEvent(&backend.RawKeyEvent{
		Key: k,
	})
}

// Press simulates a key press by string name (e.g. "left", "a") with optional modifiers.
func (e *Environment) Press(keyOrChar string, mods ...key.Mod) {
	e.SendKey(testutil.TerminalKey(keyOrChar, mods...))
}

// HasFocus reports whether the given logical node currently has focus.
func (e *Environment) HasFocus(n dom.Node) bool {
	el, ok := n.(dom.Element)

	return ok && e != nil && e.App != nil && e.Document().IsElementFocused(el)
}

// ActiveElement returns the focused element or the document body when unfocused.
func (e *Environment) ActiveElement() dom.Element {
	if e == nil || e.App == nil {
		return nil
	}

	return e.App.Document().ActiveElement()
}

// Type simulates typing the given text.
func (e *Environment) Type(text string) {
	testutil.TypeText(text, e.SendKey)
}

// Click simulates a mouse click at (x, y).
func (e *Environment) Click(x, y int) {
	e.MouseDown(x, y, mouse.ButtonLeft)
	e.MouseUp(x, y, mouse.ButtonLeft)
}

// MouseDown simulates a mouse button press at (x, y).
func (e *Environment) MouseDown(x, y int, button mouse.Button) {
	e.pressedButton = button
	e.ProcessRawEvent(&backend.RawMouseEvent{
		X:      x,
		Y:      y,
		Button: button,
	})
}

// MouseMove simulates a mouse move to (x, y).
func (e *Environment) MouseMove(x, y int) {
	e.ProcessRawEvent(&backend.RawMouseEvent{
		X:      x,
		Y:      y,
		Button: e.pressedButton,
		Action: mouse.ActionMove,
	})
}

// MouseUp simulates a mouse button release at (x, y).
func (e *Environment) MouseUp(x, y int, button mouse.Button) {
	if e.pressedButton == button {
		e.pressedButton = mouse.ButtonNone
	}
	e.ProcessRawEvent(&backend.RawMouseEvent{
		X:      x,
		Y:      y,
		Button: button,
		Action: mouse.ActionUp,
	})
}

// Wheel simulates a mouse wheel event at (x, y).
func (e *Environment) Wheel(x, y, dx, dy int) {
	e.ProcessRawEvent(&backend.RawMouseEvent{
		X:      x,
		Y:      y,
		Action: mouse.ActionWheel,
		DeltaX: dx,
		DeltaY: dy,
	})
}

// ScrollTo sets the scroll offset of an element.
func (e *Environment) ScrollTo(el dom.Element, x, y float32) {
	el.ScrollTo(x, y)
}

// ShowOverlay adds el to the top layer at the specified z-index.
func (e *Environment) ShowOverlay(el dom.Element, zIndex int) {
	internaldom.AddTopLayer(e.App.Document(), el, zIndex)
}

// HideOverlay removes el from the top layer.
func (e *Environment) HideOverlay(el dom.Element) {
	internaldom.RemoveTopLayer(e.App.Document(), el)
}

// Overlays returns an iterator over all active overlays.
func (e *Environment) Overlays() iter.Seq[dom.Element] {
	return internaldom.TopLayer(e.App.Document())
}

// QueryOverlay returns the first element matching the selector in any active overlay.
func (e *Environment) QueryOverlay(selector string) dom.Element {
	for overlay := range internaldom.TopLayer(e.App.Document()) {
		if found := overlay.QuerySelector(selector); found != nil {
			return found
		}
	}
	return nil
}

// MatchGolden compares the current framebuffer against a stored snapshot.
func (e *Environment) MatchGolden(t *testing.T, filename string) {
	t.Helper()

	actual, expected, goldenPath, actualPath, err := e.matchGolden(filename)
	if err != nil {
		t.Fatalf("MatchGolden failed: %v", err)
	}

	if expected == nil {
		// New golden file created or updated
		t.Logf("golden file %s created/updated", goldenPath)
		return
	}

	if string(actual) != string(expected) {
		t.Errorf("framebuffer does not match golden file %s", goldenPath)
		t.Errorf("actual output written to %s", actualPath)
		t.Errorf("Side-by-side diff (Expected vs Actual):%s", renderSideBySide(expected, actual))
	}

	if *print {
		fmt.Printf("--- Golden: %s ---\n%s\n", filename, e.DumpText())
	}
}

func (e *Environment) matchGolden(filename string) (actual, expected []byte, goldenPath, actualPath string, err error) {
	frame := e.Backend.LastFrame()
	if frame.Surface == nil {
		return nil, nil, "", "", fmt.Errorf("no frame has been painted")
	}

	fb := frame.Surface
	bounds := fb.Bounds()
	width := bounds.Size.Width
	height := bounds.Size.Height

	type goldenCell struct {
		Content string `json:"c"`
		FG      string `json:"fg,omitempty"`
		BG      string `json:"bg,omitempty"`
		Attrs   uint16 `json:"a,omitempty"`
	}

	type goldenFrame struct {
		Width  int            `json:"width"`
		Height int            `json:"height"`
		Cells  [][]goldenCell `json:"cells"`
	}

	gf := goldenFrame{
		Width:  width,
		Height: height,
		Cells:  make([][]goldenCell, height),
	}

	for y := range height {
		gf.Cells[y] = make([]goldenCell, width)
		for x := range width {
			cell := fb.CellAt(x+bounds.Origin.X, y+bounds.Origin.Y)
			gf.Cells[y][x] = goldenCell{
				Content: cell.Content,
				FG:      colorToHex(cell.Fg),
				BG:      colorToHex(cell.Bg),
				Attrs:   uint16(cell.Style),
			}
		}
	}

	actual, err = json.MarshalIndent(gf, "", "  ")
	if err != nil {
		return nil, nil, "", "", fmt.Errorf("failed to marshal actual frame: %w", err)
	}

	goldenPath = filepath.Join("testdata", filename+".golden")
	actualPath = filepath.Join("testdata", filename+".actual")

	_, statErr := os.Stat(goldenPath)
	if *update || os.IsNotExist(statErr) {
		err := os.MkdirAll(filepath.Dir(goldenPath), 0755)
		if err != nil {
			return nil, nil, "", "", fmt.Errorf("failed to create testdata dir: %w", err)
		}
		err = os.WriteFile(goldenPath, actual, 0644)
		if err != nil {
			return nil, nil, "", "", fmt.Errorf("failed to write golden file: %w", err)
		}
		return actual, nil, goldenPath, actualPath, nil
	}

	expected, err = os.ReadFile(goldenPath)
	if err != nil {
		return nil, nil, "", "", fmt.Errorf("failed to read golden file: %w", err)
	}
	expected = bytes.ReplaceAll(expected, []byte("\r\n"), []byte("\n"))

	if !bytes.Equal(actual, expected) {
		_ = os.WriteFile(actualPath, actual, 0644)
	}

	return actual, expected, goldenPath, actualPath, nil
}

func colorToHex(c color.Color) string {
	if c == nil {
		return ""
	}
	if style.IsTerminalDefault(c) {
		return "default"
	}
	r, g, b, a := c.RGBA()
	if a == 0 {
		return "transparent"
	}
	return fmt.Sprintf("#%02x%02x%02x", uint8(r>>8), uint8(g>>8), uint8(b>>8))
}

// DumpANSI translates the current FrameBuffer into a raw string of ANSI escape codes.
func (e *Environment) DumpANSI() string {
	frame := e.Backend.LastFrame()
	if frame.Surface == nil {
		return ""
	}

	fb := frame.Surface
	bounds := fb.Bounds()
	var sb strings.Builder

	for y := 0; y < bounds.Size.Height; y++ {
		for x := 0; x < bounds.Size.Width; x++ {
			cell := fb.CellAt(x+bounds.Origin.X, y+bounds.Origin.Y)
			// ANSI Escape codes
			if cell.Fg != nil && !style.IsTerminalDefault(cell.Fg) {
				r, g, b, _ := cell.Fg.RGBA()
				fmt.Fprintf(&sb, "\x1b[38;2;%d;%d;%dm", uint8(r>>8), uint8(g>>8), uint8(b>>8))
			}
			if cell.Bg != nil && !style.IsTerminalDefault(cell.Bg) {
				r, g, b, _ := cell.Bg.RGBA()
				fmt.Fprintf(&sb, "\x1b[48;2;%d;%d;%dm", uint8(r>>8), uint8(g>>8), uint8(b>>8))
			}
			if cell.Style&backend.CellBold != 0 {
				sb.WriteString("\x1b[1m")
			}
			if cell.Style&backend.CellItalic != 0 {
				sb.WriteString("\x1b[3m")
			}
			if cell.Style&backend.CellUnderline != 0 {
				sb.WriteString("\x1b[4m")
			}
			if cell.Style&backend.CellReverse != 0 {
				sb.WriteString("\x1b[7m")
			}
			if cell.Style&backend.CellStrikethrough != 0 {
				sb.WriteString("\x1b[9m")
			}

			content := cell.Content
			if content == "" {
				content = " "
			}
			sb.WriteString(content)
			sb.WriteString("\x1b[0m")
		}
		sb.WriteString("\n")
	}

	return sb.String()
}

// DumpHTML translates the current FrameBuffer into a standalone HTML file.
func (e *Environment) DumpHTML() string {
	frame := e.Backend.LastFrame()
	if frame.Surface == nil {
		return ""
	}

	fb := frame.Surface
	bounds := fb.Bounds()
	var sb strings.Builder

	sb.WriteString("<!DOCTYPE html>\n<html>\n<head>\n<style>\n")
	sb.WriteString("body { background: #000; color: #fff; font-family: monospace; white-space: pre; line-height: 1; }\n")
	sb.WriteString(".cell { display: inline-block; width: 1ch; }\n")
	sb.WriteString("</style>\n</head>\n<body>\n")

	for y := 0; y < bounds.Size.Height; y++ {
		for x := 0; x < bounds.Size.Width; x++ {
			cell := fb.CellAt(x+bounds.Origin.X, y+bounds.Origin.Y)
			cellStyle := ""
			if cell.Fg != nil && !style.IsTerminalDefault(cell.Fg) {
				cellStyle += fmt.Sprintf("color: %s; ", colorToHex(cell.Fg))
			}
			if cell.Bg != nil && !style.IsTerminalDefault(cell.Bg) {
				bgHex := colorToHex(cell.Bg)
				if bgHex != "transparent" {
					cellStyle += fmt.Sprintf("background-color: %s; ", bgHex)
				}
			}
			if cell.Style&backend.CellBold != 0 {
				cellStyle += "font-weight: bold; "
			}
			if cell.Style&backend.CellItalic != 0 {
				cellStyle += "font-style: italic; "
			}
			if cell.Style&backend.CellUnderline != 0 {
				cellStyle += "text-decoration: underline; "
			}
			// Inverse is hard in HTML without knowing original colors, but we can swap them if both are set
			if cell.Style&backend.CellReverse != 0 {
				// Simplified inverse
				cellStyle += "filter: invert(100%); "
			}
			if cell.Style&backend.CellStrikethrough != 0 {
				cellStyle += "text-decoration: line-through; "
			}

			content := cell.Content
			if content == "" {
				content = " "
			}
			// Escape HTML entities
			content = strings.ReplaceAll(content, "&", "&amp;")
			content = strings.ReplaceAll(content, "<", "&lt;")
			content = strings.ReplaceAll(content, ">", "&gt;")

			if cellStyle != "" {
				fmt.Fprintf(&sb, "<span style=\"%s\">%s</span>", strings.TrimSpace(cellStyle), content)
			} else {
				sb.WriteString(content)
			}
		}
		sb.WriteString("\n")
	}

	sb.WriteString("</body>\n</html>")
	return sb.String()
}

// DumpText translates the current FrameBuffer into a plain text representation.
func (e *Environment) DumpText() string {
	frame := e.Backend.LastFrame()
	if frame.Surface == nil {
		return ""
	}

	fb := frame.Surface
	bounds := fb.Bounds()
	var sb strings.Builder

	for y := 0; y < bounds.Size.Height; y++ {
		for x := 0; x < bounds.Size.Width; x++ {
			cell := fb.CellAt(x+bounds.Origin.X, y+bounds.Origin.Y)
			content := cell.Content
			if content == "" {
				content = " "
			}
			sb.WriteString(content)
		}
		sb.WriteString("\n")
	}

	return sb.String()
}

// Play simulates a sequence of keyboard actions.
// Actions enclosed in brackets (e.g., "<Down>", "<Enter>", "<Ctrl+a>", "<Shift+Left>")
// are simulated as special key presses with optional modifiers.
// All other actions are typed literally.
func (e *Environment) Play(actions ...string) {
	for _, action := range actions {
		testutil.PlayTerminal(action, e.SendKey)
	}
}

// DoubleClick simulates a double mouse click at (x, y).
func (e *Environment) DoubleClick(x, y int) {
	e.Click(x, y)
	e.Click(x, y)
}

// DragAndDrop simulates dragging from (startX, startY) to (endX, endY).
func (e *Environment) DragAndDrop(startX, startY, endX, endY int) {
	e.MouseDown(startX, startY, mouse.ButtonLeft)
	// Simulate intermediate move to make it realistic
	midX := (startX + endX) / 2
	midY := (startY + endY) / 2
	e.MouseMove(midX, midY)
	e.MouseMove(endX, endY)
	e.MouseUp(endX, endY, mouse.ButtonLeft)
}

func renderSideBySide(expectedJSON, actualJSON []byte) string {
	type goldenCell struct {
		Content string `json:"c"`
		FG      string `json:"fg,omitempty"`
		BG      string `json:"bg,omitempty"`
		Attrs   uint16 `json:"a,omitempty"`
	}
	type goldenFrame struct {
		Width  int            `json:"width"`
		Height int            `json:"height"`
		Cells  [][]goldenCell `json:"cells"`
	}

	var exp, act goldenFrame
	if err := json.Unmarshal(expectedJSON, &exp); err != nil {
		return fmt.Sprintf("\n[cannot parse expected JSON: %v]", err)
	}
	if err := json.Unmarshal(actualJSON, &act); err != nil {
		return fmt.Sprintf("\n[cannot parse actual JSON: %v]", err)
	}

	h := max(exp.Height, act.Height)
	wExp := exp.Width
	wAct := act.Width

	var sb strings.Builder
	sb.WriteString("\n")

	// Headers
	expHeader := "EXPECTED"
	actHeader := "ACTUAL"
	paddingExp := max(0, wExp-len(expHeader))
	paddingAct := max(0, wAct-len(actHeader))
	sb.WriteString(expHeader)
	sb.WriteString(strings.Repeat(" ", paddingExp))
	sb.WriteString("  ┃  ")
	sb.WriteString(actHeader)
	sb.WriteString(strings.Repeat(" ", paddingAct))
	sb.WriteString("\n")
	sb.WriteString(strings.Repeat("━", wExp))
	sb.WriteString("━━╋━━")
	sb.WriteString(strings.Repeat("━", wAct))
	sb.WriteString("\n")

	formatCell := func(cell goldenCell) string {
		var cellSb strings.Builder
		if cell.FG != "" && cell.FG != "default" && cell.FG != "transparent" {
			var r, g, b uint8
			if _, err := fmt.Sscanf(cell.FG, "#%02x%02x%02x", &r, &g, &b); err == nil {
				fmt.Fprintf(&cellSb, "\x1b[38;2;%d;%d;%dm", r, g, b)
			}
		}
		if cell.BG != "" && cell.BG != "default" && cell.BG != "transparent" {
			var r, g, b uint8
			if _, err := fmt.Sscanf(cell.BG, "#%02x%02x%02x", &r, &g, &b); err == nil {
				fmt.Fprintf(&cellSb, "\x1b[48;2;%d;%d;%dm", r, g, b)
			}
		}
		if cell.Attrs&uint16(backend.CellBold) != 0 {
			cellSb.WriteString("\x1b[1m")
		}
		if cell.Attrs&uint16(backend.CellItalic) != 0 {
			cellSb.WriteString("\x1b[3m")
		}
		if cell.Attrs&uint16(backend.CellUnderline) != 0 {
			cellSb.WriteString("\x1b[4m")
		}
		if cell.Attrs&uint16(backend.CellReverse) != 0 {
			cellSb.WriteString("\x1b[7m")
		}
		if cell.Attrs&uint16(backend.CellStrikethrough) != 0 {
			cellSb.WriteString("\x1b[9m")
		}
		content := cell.Content
		if content == "" {
			content = " "
		}
		cellSb.WriteString(content)
		cellSb.WriteString("\x1b[0m")
		return cellSb.String()
	}

	for y := range h {
		lineDiff := false
		if y < exp.Height && y < act.Height {
			for x := 0; x < min(wExp, wAct); x++ {
				cExp := exp.Cells[y][x]
				cAct := act.Cells[y][x]
				if cExp.Content != cAct.Content || cExp.FG != cAct.FG || cExp.BG != cAct.BG || cExp.Attrs != cAct.Attrs {
					lineDiff = true
					break
				}
			}
			if wExp != wAct {
				lineDiff = true
			}
		} else {
			lineDiff = true
		}

		// Expected line
		if y < exp.Height {
			for x := range wExp {
				cell := exp.Cells[y][x]
				sb.WriteString(formatCell(cell))
			}
		} else {
			sb.WriteString(strings.Repeat(" ", wExp))
		}

		// Divider
		if lineDiff {
			sb.WriteString("  ≠  ")
		} else {
			sb.WriteString("  ┃  ")
		}

		// Actual line
		if y < act.Height {
			for x := range wAct {
				cell := act.Cells[y][x]
				sb.WriteString(formatCell(cell))
			}
		} else {
			sb.WriteString(strings.Repeat(" ", wAct))
		}
		sb.WriteString("\n")
	}

	return sb.String()
}
