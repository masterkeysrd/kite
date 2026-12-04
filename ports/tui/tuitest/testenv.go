package tuitest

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

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/key"
	"github.com/masterkeysrd/kite/internal/render"
	"github.com/masterkeysrd/kite/ports/tui/backend"
	"github.com/masterkeysrd/kite/ports/tui/backend/mock"
	"github.com/masterkeysrd/kite/ports/tui/engine"
	"github.com/masterkeysrd/kite/ports/tui/style"
)

var (
	update = flag.Bool("update", false, "update golden files")
	print  = flag.Bool("print", false, "print current frame to ANSI to stdout on MatchGolden")
)

// Environment provides ergonomic tools for testing Kite components headless.
type Environment struct {
	Engine        *engine.Engine
	Backend       *mock.Backend
	cleanups      []func()
	pressedButton event.MouseButton
}

func (e *Environment) SetColorScheme(scheme style.ColorScheme) {
	e.Engine.SetColorScheme(scheme)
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

	d := event.NewDispatcher()
	d.Dispatch(ev, path)
}

// Option configures an Environment created with New.
type Option func(*envOptions)

type envOptions struct {
	engine  *engine.Engine
	backend *mock.Backend
	caps    *backend.Caps
}

// WithEngine specifies a custom pre-configured engine.
func WithEngine(eng *engine.Engine) Option {
	return func(o *envOptions) {
		o.engine = eng
	}
}

// WithBackend specifies a custom mock backend.
func WithBackend(b *mock.Backend) Option {
	return func(o *envOptions) {
		o.backend = b
	}
}

// WithCaps specifies simulated terminal capabilities for the mock backend.
func WithCaps(caps backend.Caps) Option {
	return func(o *envOptions) {
		o.caps = &caps
	}
}

// New creates a new test environment bound to testing.TB.
// It initializes a mock backend and engine of the given dimensions,
// and automatically registers teardown via t.Cleanup when t is non-nil.
func New(t testing.TB, width, height int, opts ...Option) *Environment {
	var o envOptions
	for _, opt := range opts {
		opt(&o)
	}

	b := o.backend
	if b == nil && o.engine == nil {
		if o.caps != nil {
			b = mock.NewWithCaps(width, height, *o.caps)
		} else {
			b = mock.New(width, height)
		}
	}

	eng := o.engine
	if eng == nil {
		eng = engine.New(b, engine.Options{
			MacroTaskDuration: engine.UnlimitedMacroTaskDuration,
		})
	}

	env := &Environment{
		Engine:  eng,
		Backend: b,
	}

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

// Teardown gracefully stops the engine and runs all registered cleanups.
func (e *Environment) Teardown() {
	for _, v := range slices.Backward(e.cleanups) {
		v()
	}
	e.cleanups = nil
	e.Engine.Stop()
}

// Close is an alias for Teardown.
func (e *Environment) Close() {
	e.Teardown()
}

// Document returns the logical document root.
func (e *Environment) Document() dom.Document {
	return e.Engine.Document()
}

// Mount appends n as the body of the document.
func (e *Environment) Mount(n dom.Node) {
	if el, ok := n.(dom.Element); ok {
		e.Engine.Mount(el)
	}
}

func (e *Environment) Resize(width, height int) {
	e.Engine.ProcessRawEvent(&backend.RawResizeEvent{
		Width:  width,
		Height: height,
	})
}

const maxFlushPasses = 16

// Flush blocks until the engine completes a frame and drains any follow-up
// pending tasks (such as passive effects queued during reconciliation),
// bounded by maxFlushPasses to prevent infinite loops.
func (e *Environment) Flush() {
	e.Engine.Frame()
	for range maxFlushPasses - 1 {
		select {
		case <-e.Engine.Done():
			return
		default:
		}
		if !e.Engine.HasPendingTasks() {
			break
		}
		e.Engine.Frame()
	}
}

// RenderFrame is an alias for Flush.
func (e *Environment) RenderFrame() {
	e.Flush()
}

// RenderObject returns the render object for the given logical node.
func (e *Environment) RenderObject(n dom.Node) render.Object {
	return e.Engine.RenderObject(n)
}

// GetNodeByID returns the element with the given ID from the logical DOM.
func (e *Environment) GetNodeByID(id string) dom.Element {
	el := e.Engine.Document().GetElementByID(id)
	if el != nil {
		return el
	}
	return e.QuerySelector("#" + id)
}

// ByID looks up the element with the given ID in env and returns it typed as T.
// It calls tb.Fatalf with a diagnostic message if env is nil, no node matches id,
// or the matched node does not satisfy T.
func ByID[T dom.Node](tb testing.TB, env *Environment, id string) T {
	tb.Helper()
	var zero T
	if env == nil {
		tb.Fatalf("tuitest.ByID(%q): env is nil", id)
		return zero
	}
	el := env.GetNodeByID(id)
	if el == nil {
		tb.Fatalf("tuitest.ByID(%q): no element found with id %q", id, id)
		return zero
	}
	typed, ok := el.(T)
	if !ok {
		tb.Fatalf("tuitest.ByID(%q): element has type %T, expected %T", id, el, zero)
		return zero
	}
	return typed
}

// QuerySelector returns the first element matching the selector.
// Supports simple tag name ("div"), ID ("#id"), and class (".class") matching.
func (e *Environment) QuerySelector(selector string) dom.Element {
	return e.Engine.Document().QuerySelector(selector)
}

// SendKey simulates a key event.
func (e *Environment) SendKey(k key.Key) {
	e.Engine.ProcessRawEvent(&backend.RawKeyEvent{
		Key: k,
	})
}

// KeyPress simulates a key press by string name (e.g. "left", "a") with optional modifiers.
func (e *Environment) KeyPress(keyOrChar string, mods ...key.Mod) {
	var k key.Key
	if len(keyOrChar) == 1 {
		k = key.Key{
			Code: rune(keyOrChar[0]),
			Text: keyOrChar,
		}
	} else {
		// Map common key names
		switch strings.ToLower(keyOrChar) {
		case "left":
			k.Code = key.KeyLeft
		case "right":
			k.Code = key.KeyRight
		case "up":
			k.Code = key.KeyUp
		case "down":
			k.Code = key.KeyDown
		case "home":
			k.Code = key.KeyHome
		case "end":
			k.Code = key.KeyEnd
		case "backspace":
			k.Code = key.KeyBackspace
		case "delete":
			k.Code = key.KeyDelete
		case "enter":
			k.Code = key.KeyEnter
		case "esc", "escape":
			k.Code = key.KeyEscape
		case "tab":
			k.Code = key.KeyTab
		case "space":
			k.Code = key.KeySpace
		default:
			// Fallback to literal if it's longer than 1 but not matched
			if len(keyOrChar) > 0 {
				k.Code = rune(keyOrChar[0])
				k.Text = keyOrChar
			}
		}
	}

	for _, m := range mods {
		k.Mod |= m
	}

	e.SendKey(k)
}

// HasFocus reports whether the given logical node currently has focus.
func (e *Environment) HasFocus(n dom.Node) bool {
	return e.Engine.FocusManager().Current() == n
}

// CurrentFocus returns the logical node that currently holds focus, or nil
// if no node is focused.
func (e *Environment) CurrentFocus() dom.Node {
	if e == nil || e.Engine == nil {
		return nil
	}
	return e.Engine.FocusManager().Current()
}

// Type simulates typing the given text.
func (e *Environment) Type(text string) {
	for _, r := range text {
		e.SendKey(key.Key{
			Code: r,
			Text: string(r),
		})
	}
}

// Click simulates a mouse click at (x, y).
func (e *Environment) Click(x, y int) {
	e.MouseDown(x, y, event.ButtonLeft)
	e.MouseUp(x, y, event.ButtonLeft)
}

// MouseDown simulates a mouse button press at (x, y).
func (e *Environment) MouseDown(x, y int, button event.MouseButton) {
	e.pressedButton = button
	e.Engine.ProcessRawEvent(&backend.RawMouseEvent{
		X:      x,
		Y:      y,
		Button: button,
	})
}

// MouseMove simulates a mouse move to (x, y).
func (e *Environment) MouseMove(x, y int) {
	e.Engine.ProcessRawEvent(&backend.RawMouseEvent{
		X:      x,
		Y:      y,
		Button: e.pressedButton,
		Move:   true,
	})
}

// MouseUp simulates a mouse button release at (x, y).
func (e *Environment) MouseUp(x, y int, button event.MouseButton) {
	if e.pressedButton == button {
		e.pressedButton = event.ButtonNone
	}
	e.Engine.ProcessRawEvent(&backend.RawMouseEvent{
		X:      x,
		Y:      y,
		Button: button,
		Up:     true,
	})
}

// Wheel simulates a mouse wheel event at (x, y).
func (e *Environment) Wheel(x, y, dx, dy int) {
	e.Engine.ProcessRawEvent(&backend.RawMouseEvent{
		X:      x,
		Y:      y,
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
	e.Engine.Document().ShowOverlay(el, zIndex)
}

// HideOverlay removes el from the top layer.
func (e *Environment) HideOverlay(el dom.Element) {
	e.Engine.Document().HideOverlay(el)
}

// Overlays returns an iterator over all active overlays.
func (e *Environment) Overlays() iter.Seq[dom.Element] {
	return e.Engine.Document().Overlays()
}

// QueryOverlay returns the first element matching the selector in any active overlay.
func (e *Environment) QueryOverlay(selector string) dom.Element {
	for overlay := range e.Engine.Document().Overlays() {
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
// are simulated as special keypresses with optional modifiers.
// All other actions are typed literally.
func (e *Environment) Play(actions ...string) {
	for _, action := range actions {
		if strings.HasPrefix(action, "<") && strings.HasSuffix(action, ">") {
			keyStr := action[1 : len(action)-1]
			parts := strings.Split(keyStr, "+")
			var mods []key.Mod
			keyName := parts[len(parts)-1]
			for _, modStr := range parts[:len(parts)-1] {
				switch strings.ToLower(strings.TrimSpace(modStr)) {
				case "ctrl", "control":
					mods = append(mods, key.ModCtrl)
				case "alt", "option":
					mods = append(mods, key.ModAlt)
				case "shift":
					mods = append(mods, key.ModShift)
				case "meta", "super", "cmd", "command":
					mods = append(mods, key.ModMeta)
				}
			}
			e.KeyPress(keyName, mods...)
		} else {
			e.Type(action)
		}
	}
}

// DoubleClick simulates a double mouse click at (x, y).
func (e *Environment) DoubleClick(x, y int) {
	e.Click(x, y)
	e.Click(x, y)
}

// DragAndDrop simulates dragging from (startX, startY) to (endX, endY).
func (e *Environment) DragAndDrop(startX, startY, endX, endY int) {
	e.MouseDown(startX, startY, event.ButtonLeft)
	// Simulate intermediate move to make it realistic
	midX := (startX + endX) / 2
	midY := (startY + endY) / 2
	e.MouseMove(midX, midY)
	e.MouseMove(endX, endY)
	e.MouseUp(endX, endY, event.ButtonLeft)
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
