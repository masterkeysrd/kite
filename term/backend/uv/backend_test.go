package uv

import (
	"bytes"
	"fmt"
	"image/color"
	"io"
	"os"
	"os/exec"
	"reflect"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
	"weak"

	"github.com/charmbracelet/colorprofile"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/key"
	"github.com/masterkeysrd/kite/core/mouse"
	"github.com/masterkeysrd/kite/term/backend"
	"github.com/masterkeysrd/kite/term/style"
	"github.com/masterkeysrd/kite/term/termtest"
)

func TestTranslateRawInput(t *testing.T) {
	for _, tc := range []struct {
		in   uv.Event
		want backend.RawEvent
	}{
		{
			uv.MouseClickEvent{Button: uv.MouseLeft},
			&backend.RawMouseEvent{Button: mouse.ButtonLeft},
		},
		{
			uv.MouseReleaseEvent{Button: uv.MouseLeft},
			&backend.RawMouseEvent{Button: mouse.ButtonLeft, Action: mouse.ActionUp},
		},
		{
			uv.MouseMotionEvent{X: 4},
			&backend.RawMouseEvent{X: 4, Action: mouse.ActionMove},
		},
		{
			uv.MouseWheelEvent{Button: uv.MouseWheelUp},
			&backend.RawMouseEvent{Action: mouse.ActionWheel, DeltaY: -1},
		},
		{uv.FocusEvent{}, &backend.RawFocusEvent{Focused: true}},
		{&uv.FocusEvent{}, &backend.RawFocusEvent{Focused: true}},
		{uv.BlurEvent{}, &backend.RawFocusEvent{Focused: false}},
		{&uv.BlurEvent{}, &backend.RawFocusEvent{Focused: false}},
		{uv.PasteEvent{Content: "hello"}, &backend.RawPasteEvent{Text: "hello"}},
		{&uv.PasteEvent{Content: "hello"}, &backend.RawPasteEvent{Text: "hello"}},
	} {
		got := translateEvent(tc.in)
		if !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%T: got %+v, want %+v", tc.in, got, tc.want)
		}
		if m, ok := got.(*backend.RawMouseEvent); ok {
			backend.ReleaseRawMouseEvent(m)
		}
	}
}

func TestBackend(t *testing.T) {
	termtest.TestBackend(t, func(t *testing.T, cfg termtest.BackendConfig) backend.Backend {
		b, err := New(
			WithInput(strings.NewReader("")),
			WithOutput(io.Discard),
			WithSize(12, 6),
			WithEnviron([]string{"TERM=xterm-256color"}),
		)
		if err != nil {
			t.Fatal(err)
		}
		b.SetInline(cfg.Inline)
		return b
	})
}

func TestColorSchemeDetection(t *testing.T) {
	for value, want := range map[string]style.ColorScheme{
		"15;0":         style.ColorSchemeDark,
		"0;15":         style.ColorSchemeLight,
		"0;default;15": style.ColorSchemeLight,
		"":             style.ColorSchemeUnknown,
		"0;":           style.ColorSchemeUnknown,
		"broken;15":    style.ColorSchemeUnknown,
		"0;16":         style.ColorSchemeUnknown,
		"15":           style.ColorSchemeUnknown,
	} {
		caps := probeCapabilities([]string{"COLORFGBG=" + value}, colorprofile.Ascii)
		if caps.ColorScheme != want {
			t.Errorf("COLORFGBG=%q: got %s, want %s", value, caps.ColorScheme, want)
		}
	}
	for rgb, want := range map[color.Color]style.ColorScheme{
		color.Black: style.ColorSchemeDark,
		color.White: style.ColorSchemeLight,
	} {
		ev, ok := translateEvent(uv.BackgroundColorEvent{Color: rgb}).(*backend.RawColorSchemeEvent)
		if !ok || ev.Scheme != want {
			t.Errorf("background %v: got %+v, want %s", rgb, ev, want)
		}
	}
	b, err := New(WithOutput(io.Discard), WithEnviron([]string{"NO_COLOR=1", "TERM=xterm-256color", "COLORFGBG=0;15"}))
	if err != nil {
		t.Fatal(err)
	}
	if b.profile > colorprofile.Ascii || b.Caps().ColorScheme != style.ColorSchemeLight {
		t.Errorf("profile=%v scheme=%v", b.profile, b.Caps().ColorScheme)
	}
}

func TestPopulateUVCell(t *testing.T) {
	var uvCell uv.Cell

	// 1. Populate a cell with Reverse attribute
	c1 := backend.Cell{
		Content: "A",
		Style:   backend.CellReverse,
	}
	populateUVCell(&uvCell, c1)

	if uvCell.Style.Attrs&uv.AttrReverse == 0 {
		t.Errorf("Expected uv.AttrReverse to be set, but got Attrs=%d", uvCell.Style.Attrs)
	}

	// 2. Populate another cell without Reverse attribute.
	// Since uvCell is reused, if populateUVCell doesn't clear Attrs, AttrReverse will leak!
	c2 := backend.Cell{
		Content: "B",
		Style:   0,
	}
	populateUVCell(&uvCell, c2)

	if uvCell.Style.Attrs&uv.AttrReverse != 0 {
		t.Errorf("Style leaked: expected AttrReverse to be cleared, but got Attrs=%d", uvCell.Style.Attrs)
	}

	// 3. Populate a cell with Bold and Underline
	c3 := backend.Cell{
		Content: "C",
		Style:   backend.CellBold | backend.CellUnderline,
	}
	populateUVCell(&uvCell, c3)

	if uvCell.Style.Attrs&uv.AttrBold == 0 {
		t.Errorf("Expected uv.AttrBold to be set, but got Attrs=%d", uvCell.Style.Attrs)
	}
	if uvCell.Style.Underline != uv.UnderlineSingle {
		t.Errorf("Expected uv.UnderlineSingle to be set, but got Underline=%v", uvCell.Style.Underline)
	}

	// 4. Populate another plain cell and ensure Underline and Bold are reset
	c4 := backend.Cell{
		Content: "D",
		Style:   0,
	}
	populateUVCell(&uvCell, c4)

	if uvCell.Style.Attrs&uv.AttrBold != 0 {
		t.Errorf("Style leaked: expected AttrBold to be cleared, but got Attrs=%d", uvCell.Style.Attrs)
	}
	if uvCell.Style.Underline != uv.UnderlineNone {
		t.Errorf("Style leaked: expected Underline to be UnderlineNone, but got %v", uvCell.Style.Underline)
	}

	// 5. TerminalDefault Fg and Bg must map to nil (ANSI default SGR) rather than 0,0,0.
	c5 := backend.Cell{
		Content: "E",
		Fg:      style.TerminalDefault,
		Bg:      style.TerminalDefault,
	}
	populateUVCell(&uvCell, c5)
	if uvCell.Style.Fg != nil {
		t.Errorf("Expected TerminalDefault Fg to map to nil, got %#v", uvCell.Style.Fg)
	}
	if uvCell.Style.Bg != nil {
		t.Errorf("Expected TerminalDefault Bg to map to nil, got %#v", uvCell.Style.Bg)
	}
}

func TestTranslateProgramStatusSupportEvent(t *testing.T) {
	// Value event
	ev1 := uv.ProgramStatusSupportEvent{}
	raw1 := translateEvent(ev1)
	if _, ok := raw1.(*backend.RawProgramStatusSupportEvent); !ok {
		t.Fatalf("expected *backend.RawProgramStatusSupportEvent, got %T", raw1)
	}

	// Pointer event
	ev2 := &uv.ProgramStatusSupportEvent{}
	raw2 := translateEvent(ev2)
	if _, ok := raw2.(*backend.RawProgramStatusSupportEvent); !ok {
		t.Fatalf("expected *backend.RawProgramStatusSupportEvent, got %T", raw2)
	}
}

func TestBackend_SetProgramStatus(t *testing.T) {
	screen := uv.NewTerminalScreen(nil, nil)
	b := &Backend{
		screen: screen,
	}

	b.SetProgramStatus(&backend.ProgramStatus{
		State: backend.ProgramStateWorking,
		Title: "Task 1",
	})

	ps := screen.ProgramStatus()
	if ps == nil || ps.State != uv.ProgramStateWorking || ps.Title != "Task 1" {
		t.Fatalf("expected screen to have program status, got %#v", ps)
	}

	b.SetProgramStatus(nil)
	if screen.ProgramStatus() != nil {
		t.Fatalf("expected screen program status to be nil after clear, got %#v", screen.ProgramStatus())
	}
}

func TestBackend_InlineMode_And_InsertAbove(t *testing.T) {
	var buf bytes.Buffer
	screen := uv.NewTerminalScreen(&buf, nil)
	b := &Backend{
		screen: screen,
		width:  80,
		height: 24,
	}

	// 1. Test SetInline(true)
	b.SetInline(true)
	if !b.inline {
		t.Fatalf("expected b.inline to be true")
	}
	if screen.MouseMode() != uv.MouseModeNone {
		t.Errorf("expected MouseModeNone when inline, got %v", screen.MouseMode())
	}

	// 2. Test InsertAbove(buf) queues when not started
	insertBuf := backend.NewBuffer(10, 2)
	insertBuf.Set(0, 0, backend.Cell{Content: "H", Width: 1})
	insertBuf.Set(1, 0, backend.Cell{Content: "i", Width: 1})
	insertBuf.Set(0, 1, backend.Cell{Content: "!", Width: 1})

	b.InsertAbove(insertBuf)

	if buf.Len() != 0 {
		t.Errorf("expected no immediate terminal write before start, got %q", buf.String())
	}
	if len(b.pendingRequests) != 1 {
		t.Fatalf("expected 1 pending request, got %d", len(b.pendingRequests))
	}

	// 3. Test processInsertAbove directly
	b.processInsertAbove(b.pendingRequests[0].insertAbove)
	output := buf.String()
	if !strings.Contains(output, "Hi") || !strings.Contains(output, "!") {
		t.Errorf("expected inserted content to be written to screen, got %q", output)
	}
}

func TestBackendReleasesPendingRequests(t *testing.T) {
	for _, count := range []int{1, 3} {
		t.Run(fmt.Sprint(count), func(t *testing.T) {
			b := &Backend{
				screen:   uv.NewTerminalScreen(io.Discard, nil),
				renderCh: make(chan renderRequest, 1),
				width:    80,
				height:   24,
			}
			for range count {
				b.InsertAbove(backend.NewBuffer(10, 1))
			}
			if len(b.pendingRequests) != count {
				t.Fatal("pre-start requests not queued")
			}
			payloads := make([]weak.Pointer[backend.Buffer], count)
			for i := range payloads {
				payloads[i] = weak.Make(b.pendingRequests[i].insertAbove)
			}
			b.started.Store(true)
			b.renderWG.Add(1)
			go b.renderLoop()
			defer b.stopRenderLoop()
			barrier := make(chan struct{})
			b.renderCh <- renderRequest{barrier: barrier}
			<-barrier
			for range 5 {
				runtime.GC()
			}
			for i, ptr := range payloads {
				if ptr.Value() != nil {
					t.Errorf("payload %d retained after barrier", i)
				}
			}
		})
	}
}

func TestBackend_PendingInsertAbove_PreStart(t *testing.T) {
	var buf bytes.Buffer
	screen := uv.NewTerminalScreen(&buf, nil)
	b := &Backend{
		screen:   screen,
		renderCh: make(chan renderRequest, 256),
		width:    80,
		height:   24,
	}

	buf1 := backend.NewBuffer(10, 1)
	buf1.Set(0, 0, backend.Cell{Content: "1", Width: 1})
	buf2 := backend.NewBuffer(10, 1)
	buf2.Set(0, 0, backend.Cell{Content: "2", Width: 1})

	// Before Start, InsertAbove must queue without writing to terminal.
	b.InsertAbove(buf1)
	b.InsertAbove(buf2)

	if buf.Len() != 0 {
		t.Fatalf("expected nothing written to terminal before start, got %q", buf.String())
	}
	if len(b.pendingRequests) != 2 {
		t.Fatalf("expected 2 pending requests, got %d", len(b.pendingRequests))
	}

	// Now start renderLoop and verify pendingRequests is drained.
	b.started.Store(true)
	b.renderWG.Add(1)
	go b.renderLoop()

	b.stopRenderLoop()

	if len(b.pendingRequests) != 0 {
		t.Fatalf("expected pendingRequests to be drained, got %d", len(b.pendingRequests))
	}
	output := buf.String()
	if !strings.Contains(output, "1") || !strings.Contains(output, "2") {
		t.Errorf("expected pending buffers to be processed, got %q", output)
	}
}

func TestBackend_ProcessInsertAbove_TrimmingTrailingSpaces(t *testing.T) {
	var buf bytes.Buffer
	screen := uv.NewTerminalScreen(&buf, nil)
	b := &Backend{
		screen: screen,
		width:  40,
		height: 10,
	}

	insertBuf := backend.NewBuffer(40, 2)
	// Line 0: "Hello" followed by empty spaces
	for i, ch := range "Hello" {
		insertBuf.Set(i, 0, backend.Cell{Content: string(ch), Width: 1})
	}
	// Line 1: "World" followed by empty spaces
	for i, ch := range "World" {
		insertBuf.Set(i, 1, backend.Cell{Content: string(ch), Width: 1})
	}

	b.processInsertAbove(insertBuf)

	output := buf.String()
	if !strings.Contains(output, "Hello\x1b[K\r\n") {
		t.Errorf("expected trimmed line with Hello\\x1b[K\\r\\n, got %q", output)
	}
	if !strings.Contains(output, "World\x1b[K\r\n") {
		t.Errorf("expected trimmed line with World\\x1b[K\\r\\n, got %q", output)
	}
	if strings.Contains(output, "Hello      ") {
		t.Errorf("expected trailing spaces to be trimmed, but found trailing spaces in %q", output)
	}
}

func TestBackend_ProcessInsertAbove_PreservesStyledSpaces(t *testing.T) {
	var buf bytes.Buffer
	screen := uv.NewTerminalScreen(&buf, nil)
	b := &Backend{
		screen: screen,
		width:  10,
		height: 5,
	}

	insertBuf := backend.NewBuffer(10, 1)
	insertBuf.Set(0, 0, backend.Cell{Content: "A", Width: 1})
	// Trailing space with background styling
	insertBuf.Set(1, 0, backend.Cell{Content: " ", Width: 1, Bg: color.RGBA{R: 255, A: 255}})

	b.processInsertAbove(insertBuf)

	output := buf.String()
	if !strings.Contains(output, "A") {
		t.Errorf("expected output to contain 'A', got %q", output)
	}
	// Styled space ANSI escape sequence should be present
	if !strings.Contains(output, "48;2;255;0;0") && !strings.Contains(output, "48;5;") {
		t.Errorf("expected styled space ANSI escape sequence, got %q", output)
	}
}

func TestBackend_ProcessInsertAbove_LongBufferExceedingTerminalHeight(t *testing.T) {
	var buf bytes.Buffer
	screen := uv.NewTerminalScreen(&buf, nil)
	b := &Backend{
		screen: screen,
		width:  80,
		height: 10, // terminal height is small (10 lines)
	}

	totalLines := 60 // 60 lines exceeds terminal height 10
	insertBuf := backend.NewBuffer(80, totalLines)
	for y := range totalLines {
		lineText := fmt.Sprintf("Log line %d", y)
		for x, ch := range lineText {
			insertBuf.Set(x, y, backend.Cell{Content: string(ch), Width: 1})
		}
	}

	b.processInsertAbove(insertBuf)

	output := buf.String()
	for y := range totalLines {
		expected := fmt.Sprintf("Log line %d\x1b[K\r\n", y)
		if !strings.Contains(output, expected) {
			t.Errorf("expected output to contain %q, but missing", expected)
		}
	}
}

func TestBackend_InsertAbove_RestoresActiveInlineFrame(t *testing.T) {
	var out bytes.Buffer
	screen := uv.NewTerminalScreen(&out, nil)
	b := &Backend{
		screen:   screen,
		renderCh: make(chan renderRequest, 256),
		width:    80,
		height:   24,
		inline:   true,
	}
	b.bufferPool.New = func() any {
		return backend.NewBuffer(80, 24)
	}
	b.started.Store(true)
	b.renderWG.Add(1)
	go b.renderLoop()

	// 1. Render an initial active inline frame (height 2)
	frameBuf := backend.NewBuffer(80, 2)
	frameBuf.Set(0, 0, backend.Cell{Content: "C", Width: 1}) // Composer
	frameBuf.Set(0, 1, backend.Cell{Content: "S", Width: 1}) // Status
	b.renderCh <- renderRequest{buffer: frameBuf}

	// Give renderLoop time to process the frame
	time.Sleep(15 * time.Millisecond)

	// 2. Call InsertAbove with a static item
	staticBuf := backend.NewBuffer(80, 1)
	staticBuf.Set(0, 0, backend.Cell{Content: "M", Width: 1}) // Message
	b.InsertAbove(staticBuf)

	b.stopRenderLoop()

	output := out.String()
	// Static message "M" must be in output
	if !strings.Contains(output, "M") {
		t.Errorf("expected static message 'M' in output, got %q", output)
	}
	// Active inline frame "C" and "S" must still be rendered after static message
	lastM := strings.LastIndex(output, "M")
	lastC := strings.LastIndex(output, "C")
	lastS := strings.LastIndex(output, "S")
	if lastC < lastM || lastS < lastM {
		t.Errorf("expected active frame ('C', 'S') to be re-rendered below 'M', indices M=%d, C=%d, S=%d", lastM, lastC, lastS)
	}
}

func TestBackend_InsertAbove_ThroughRenderCh(t *testing.T) {
	var out bytes.Buffer
	screen := uv.NewTerminalScreen(&out, nil)
	b := &Backend{
		screen:   screen,
		renderCh: make(chan renderRequest, 4),
		width:    80,
		height:   24,
	}
	b.started.Store(true)
	b.renderWG.Add(1)
	go b.renderLoop()

	insertBuf := backend.NewBuffer(5, 1)
	insertBuf.Set(0, 0, backend.Cell{Content: "A", Width: 1})
	b.InsertAbove(insertBuf)

	// Close render loop gracefully and wait for renderLoop to finish processing
	b.stopRenderLoop()

	if !strings.Contains(out.String(), "A") {
		t.Errorf("expected 'A' in output from render loop, got %q", out.String())
	}
}

func TestBackend_Clear_ResetsInlineScreen(t *testing.T) {
	var out bytes.Buffer
	b := &Backend{
		screen: uv.NewTerminalScreen(&out, nil),
		width:  80,
		height: 24,
		inline: true,
	}
	frame := backend.NewBuffer(80, 2)
	frame.Set(0, 0, backend.Cell{Content: "C", Width: 1})
	b.renderFrame(renderRequest{
		buffer: frame,
		cursor: cursorRecord{Visible: true, X: 1, Y: 1},
	})
	out.Reset()

	b.processClear()

	if b.screen.Height() != 0 {
		t.Fatalf("expected empty screen, got height %d", b.screen.Height())
	}
	if !strings.HasSuffix(out.String(), "\x1b[2J\x1b[3J\x1b[H") {
		t.Errorf("expected clear and home sequences at end of output, got %q", out.String())
	}
	if b.lastInlineBuf != nil || b.lastInlineCursor != (cursorRecord{}) || b.lastPaintedCursor != (cursorRecord{}) {
		t.Error("expected cached frame and cursor state to be reset")
	}
	if b.width != 80 || b.height != 24 {
		t.Errorf("clear changed terminal dimensions to %dx%d", b.width, b.height)
	}
}

func TestBackend_Clear_OutputOrdering(t *testing.T) {
	for _, preStart := range []bool{false, true} {
		t.Run(fmt.Sprintf("preStart=%t", preStart), func(t *testing.T) {
			var out bytes.Buffer
			b := &Backend{
				screen:   uv.NewTerminalScreen(&out, nil),
				renderCh: make(chan renderRequest, 16),
				width:    80,
				height:   24,
				inline:   true,
			}
			oldFrame := backend.NewBuffer(80, 2)
			for x, ch := range "OLD" {
				oldFrame.Set(x, 0, backend.Cell{Content: string(ch), Width: 1})
			}
			b.renderFrame(renderRequest{buffer: oldFrame})
			out.Reset()

			if !preStart {
				b.started.Store(true)
			}
			message := func(text string) *backend.Buffer {
				buf := backend.NewBuffer(80, 1)
				for x, ch := range text {
					buf.Set(x, 0, backend.Cell{Content: string(ch), Width: 1})
				}
				return buf
			}
			b.InsertAbove(message("BEFORE"))
			b.Clear()
			b.InsertAbove(message("HEADER"))
			b.Clear()
			b.InsertAbove(message("NEW"))
			if out.Len() != 0 {
				t.Fatalf("output written outside render loop: %q", out.String())
			}
			b.started.Store(true)
			frame := backend.NewBuffer(80, 2)
			frame.Set(0, 0, backend.Cell{Content: "C", Width: 1})
			frame.Set(0, 1, backend.Cell{Content: "S", Width: 1})
			b.renderCh <- renderRequest{buffer: frame}
			b.renderWG.Add(1)
			go b.renderLoop()
			b.stopRenderLoop()

			output := out.String()
			clearSeq := "\x1b[2J\x1b[3J\x1b[H"
			before := strings.Index(output, "BEFORE")
			firstClear := strings.Index(output, clearSeq)
			header := strings.Index(output, "HEADER")
			lastClear := strings.LastIndex(output, clearSeq)
			newHeader := strings.Index(output, "NEW")
			if before < 0 || firstClear <= before || header <= firstClear || lastClear <= header || newHeader <= lastClear {
				t.Fatalf("incorrect clear/insert ordering: %q", output)
			}
			afterClear := output[lastClear+len(clearSeq):]
			if strings.Contains(afterClear, "OLD") {
				t.Errorf("restored stale inline frame after clear: %q", afterClear)
			}
			if strings.LastIndex(output, "C") <= newHeader || strings.LastIndex(output, "S") <= newHeader {
				t.Errorf("expected active frame after new header, got %q", output)
			}
			if b.screen.Height() != 2 || b.screen.CellAt(0, 0).Content != "C" || b.screen.CellAt(0, 1).Content != "S" {
				t.Error("expected active frame to be painted into reset screen")
			}
		})
	}
}

func TestBackend_Clear_DoesNotRestoreStaleFrame(t *testing.T) {
	var out bytes.Buffer
	b := &Backend{
		screen:   uv.NewTerminalScreen(&out, nil),
		renderCh: make(chan renderRequest, 4),
		width:    80,
		height:   24,
		inline:   true,
	}
	frame := backend.NewBuffer(80, 1)
	frame.Set(0, 0, backend.Cell{Content: "X", Width: 1})
	b.renderFrame(renderRequest{buffer: frame})
	out.Reset()
	b.started.Store(true)
	b.InsertAbove(frame)
	b.Clear()
	b.renderWG.Add(1)
	go b.renderLoop()
	b.stopRenderLoop()

	if !strings.HasSuffix(out.String(), "\x1b[2J\x1b[3J\x1b[H") || b.screen.Height() != 0 {
		t.Fatalf("expected clear to leave an empty screen without restoring cached frame, got %q", out.String())
	}
	b.Clear()
	if len(b.renderCh) != 0 {
		t.Error("clear queued output after render loop stopped")
	}
}

func TestTranslateTerminalShortcuts(t *testing.T) {
	tests := []struct {
		name  string
		input uv.Key
		want  key.Key
	}{
		{"end of text becomes Ctrl+C", uv.Key{Code: ansi.ETX}, key.Key{Code: 'c', Mod: key.ModCtrl}},
		{"end of transmission becomes Ctrl+D", uv.Key{Code: ansi.EOT}, key.Key{Code: 'd', Mod: key.ModCtrl}},
		{"paste control byte becomes Ctrl+V", uv.Key{Code: ansi.SYN}, key.Key{Code: 'v', Mod: key.ModCtrl}},
		{"cut control byte becomes Ctrl+X", uv.Key{Code: ansi.CAN}, key.Key{Code: 'x', Mod: key.ModCtrl}},
		{"horizontal tab stays Tab", uv.Key{Code: '\t'}, key.Key{Code: key.KeyTab}},
		{"explicit Ctrl+Tab stays Ctrl+Tab", uv.Key{Code: uv.KeyTab, Mod: uv.ModCtrl}, key.Key{Code: key.KeyTab, Mod: key.ModCtrl}},
		{"explicit Ctrl+I stays Ctrl+I", uv.Key{Code: 'i', Mod: uv.ModCtrl}, key.Key{Code: 'i', Mod: key.ModCtrl}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			for _, up := range []bool{false, true} {
				var input uv.Event = uv.KeyPressEvent(tc.input)
				if up {
					input = uv.KeyReleaseEvent(tc.input)
				}
				got, ok := translateEvent(input).(*backend.RawKeyEvent)
				if !ok || got.Up != up || got.Key != tc.want {
					t.Fatalf("translateEvent(%T) = %+v; want %+v, up=%t", input, got, tc.want, up)
				}
			}
		})
	}
}

func TestTranslateKeyEvent_PreservesBaseCode(t *testing.T) {
	press := translateEvent(uv.KeyPressEvent(uv.Key{
		Code:     'с',
		BaseCode: 'c',
		Mod:      uv.ModCtrl,
		IsRepeat: true,
	}))
	rk, ok := press.(*backend.RawKeyEvent)
	if !ok {
		t.Fatalf("expected *backend.RawKeyEvent, got %T", press)
	}
	if rk.Up {
		t.Fatal("expected Up=false for KeyPressEvent")
	}
	if rk.Code != 'с' || rk.BaseCode != 'c' || !rk.IsRepeat {
		t.Fatalf("unexpected key fields: %+v", rk.Key)
	}
	if !rk.MatchString("ctrl+c") {
		t.Fatal("expected translated Cyrillic key to match ctrl+c via BaseCode")
	}

	release := translateEvent(uv.KeyReleaseEvent(uv.Key{
		Code:     'с',
		BaseCode: 'c',
		Mod:      uv.ModCtrl,
	}))
	rkRel, ok := release.(*backend.RawKeyEvent)
	if !ok {
		t.Fatalf("expected *backend.RawKeyEvent, got %T", release)
	}
	if !rkRel.Up {
		t.Fatal("expected Up=true for KeyReleaseEvent")
	}
	if rkRel.Code != 'с' || rkRel.BaseCode != 'c' {
		t.Fatalf("unexpected release key fields: %+v", rkRel.Key)
	}
}

func TestBackend_ProgramResume_EnvTokenAndSequences(t *testing.T) {
	const testToken = "secret-osc7577-token"
	t.Setenv(ansi.ProgramResumeTokenEnv, testToken)

	var out bytes.Buffer
	b := &Backend{
		screen: uv.NewTerminalScreen(&out, nil),
	}
	b.configureCapabilitiesFromEnv(os.Environ(), os.Getenv, os.Unsetenv)

	if !b.caps.ProgramResume {
		t.Fatal("expected caps.ProgramResume to be true when token env var is set")
	}
	if got := os.Getenv(ansi.ProgramResumeTokenEnv); got != "" {
		t.Fatalf("expected %s to be unset for child subprocesses, got %q", ansi.ProgramResumeTokenEnv, got)
	}

	b.SetProgramResume(&backend.ProgramResume{
		Args: []string{"myapp", "--resume"},
		Dir:  "/tmp",
	})
	setOut := out.String()
	if !strings.Contains(setOut, "\x1b]7577;") || !strings.Contains(setOut, "argv=") {
		t.Fatalf("expected OSC 7577 set sequence, got %q", setOut)
	}
	if strings.Contains(setOut, testToken) {
		t.Fatal("resume token must never be written in OSC 7577 output")
	}

	out.Reset()
	b.SetProgramResume(nil)
	clearOut := out.String()
	if !strings.Contains(clearOut, "\x1b]7577;") || !strings.Contains(clearOut, "clear=1") {
		t.Fatalf("expected OSC 7577 clear sequence, got %q", clearOut)
	}

	// Without a token, SetProgramResume is a no-op.
	var noTokenOut bytes.Buffer
	bNoToken := &Backend{
		screen: uv.NewTerminalScreen(&noTokenOut, nil),
	}
	bNoToken.configureCapabilitiesFromEnv([]string{"TERM=xterm-256color"}, func(string) string { return "" }, os.Unsetenv)
	if bNoToken.caps.ProgramResume {
		t.Fatal("expected caps.ProgramResume to be false without token")
	}
	bNoToken.SetProgramResume(&backend.ProgramResume{Args: []string{"myapp"}})
	if noTokenOut.Len() != 0 {
		t.Fatalf("expected no output without token, got %q", noTokenOut.String())
	}
}

func TestBackend_OSC52Clipboard(t *testing.T) {
	var out bytes.Buffer
	b := &Backend{
		screen: uv.NewTerminalScreen(&out, nil),
	}
	cb := b.Clipboard()

	cb.Set("text/plain", []byte("hello"))
	if got, want := out.String(), ansi.SetSystemClipboard("hello"); got != want {
		t.Fatalf("Clipboard.Set output = %q; want %q", got, want)
	}

	out.Reset()
	cb.Set("image/png", []byte("ignored"))
	if out.Len() != 0 {
		t.Fatalf("expected non-text/plain Set to be ignored, got %q", out.String())
	}

	cb.Request("text/plain")
	if got, want := out.String(), ansi.RequestSystemClipboard; got != want {
		t.Fatalf("Clipboard.Request output = %q; want %q", got, want)
	}

	out.Reset()
	cb.Request("image/png")
	if out.Len() != 0 {
		t.Fatalf("expected non-text/plain Request to be ignored, got %q", out.String())
	}
}

func TestTranslateModeReportEvent_UsesReportMode(t *testing.T) {
	ev := uv.ModeReportEvent{Mode: ansi.ModeUnicodeCore, Value: ansi.ModeSet}
	want := ansi.ReportMode(ev.Mode, ev.Value)

	rawVal := translateEvent(ev)
	unkVal, ok := rawVal.(*backend.RawUnknownEvent)
	if !ok || unkVal.Payload != want {
		t.Fatalf("value ModeReportEvent payload = %#v; want %q", rawVal, want)
	}

	rawPtr := translateEvent(&ev)
	unkPtr, ok := rawPtr.(*backend.RawUnknownEvent)
	if !ok || unkPtr.Payload != want {
		t.Fatalf("pointer ModeReportEvent payload = %#v; want %q", rawPtr, want)
	}
}

func TestSuspendedInputChild(t *testing.T) {
	if os.Getenv("KITE_TEST_SUSPENDED_INPUT") == "" {
		return
	}
	var key [1]byte
	if _, err := io.ReadFull(os.Stdin, key[:]); err != nil || key[0] != 'x' {
		t.Fatalf("child input %q, %v", key, err)
	}
}

func TestSuspendResume(t *testing.T) {
	input, keys := io.Pipe()
	defer keys.Close()
	var output bytes.Buffer
	b, err := New(WithInput(input), WithOutput(&output), WithSize(12, 4))
	if err != nil {
		t.Fatal(err)
	}
	if b.Suspend() == nil {
		t.Fatal("suspended before Start")
	}
	b.SetMouseMode(backend.MouseSupportClick)
	if err = b.Start(); err != nil {
		t.Fatal(err)
	}
	defer b.Restore()
	frame := func() {
		s := b.BeginFrame()
		s.Set(0, 0, backend.Cell{Content: "Q", Width: 1})
		if err := b.EndFrame(); err != nil {
			t.Fatal(err)
		}
		barrier := make(chan struct{})
		b.renderCh <- renderRequest{barrier: barrier}
		<-barrier
	}
	frame()
	mark := output.Len()
	if err = b.Suspend(); err != nil {
		t.Fatal(err)
	}
	reset := output.String()[mark:]
	for _, seq := range []string{ansi.ShowCursor, ansi.ResetModeFocusEvent, ansi.ResetModeAltScreenSaveCursor, ansi.ResetModeBracketedPaste} {
		if !strings.Contains(reset, seq) {
			t.Fatalf("missing %q in reset %q", seq, reset)
		}
	}
	mark = output.Len()
	frame()
	b.Bell()
	if output.Len() != mark {
		t.Fatal("output during suspension")
	}
	in, _, _ := b.ExecIO()
	if _, err = keys.Write([]byte("x")); err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestSuspendedInputChild$")
	cmd.Env = append(os.Environ(), "KITE_TEST_SUSPENDED_INPUT=1", "GORACE=atexit_sleep_ms=0")
	cmd.Stdin = in
	if err := cmd.Run(); err != nil {
		t.Fatalf("child reading handed-off input: %v", err)
	}
	b.NotifyResize(13, 5)
	if err = b.Resume(); err != nil {
		t.Fatal(err)
	}
	restored := output.String()[mark:]
	for _, seq := range []string{ansi.HideCursor, ansi.SetModeFocusEvent, ansi.SetModeAltScreenSaveCursor, ansi.SetModeBracketedPaste} {
		if !strings.Contains(restored, seq) {
			t.Fatalf("missing %q in restored %q", seq, restored)
		}
	}
	mark = output.Len()
	frame()
	if !strings.Contains(output.String()[mark:], "Q") {
		t.Fatal("unchanged content not repainted")
	}
	if _, err = keys.Write([]byte("z")); err != nil {
		t.Fatal(err)
	}
	seenSize, seenKey := false, false
	deadline := time.After(2 * time.Second)
	for !seenSize || !seenKey {
		select {
		case ev := <-b.Events():
			switch v := ev.(type) {
			case *backend.RawResizeEvent:
				seenSize = v.Width == 13 && v.Height == 5
			case *backend.RawKeyEvent:
				seenKey = v.Code == 'z'
			}
		case <-deadline:
			t.Fatal("missing resumed input or resize")
		}
	}
	if err := b.Suspend(); err != nil {
		t.Fatal(err)
	}
	if err := b.Resume(); err != nil {
		t.Fatal(err)
	}
	b.Restore()
	if b.Resume() == nil {
		t.Fatal("resumed restored backend")
	}
}

func TestCustomSession(t *testing.T) {
	t.Setenv(ansi.ProgramResumeTokenEnv, "host-token")
	t.Setenv("TMUX", "")
	t.Setenv("NO_COLOR", "1")
	input, keys := io.Pipe()
	defer keys.Close()
	var output bytes.Buffer
	b, err := New(nil, WithInput(input), WithOutput(&output), WithSize(100, 30), WithEnviron([]string{
		"TERM=xterm-kitty", "COLORTERM=truecolor", "CLICOLOR_FORCE=1", "TMUX=session", ansi.ProgramResumeTokenEnv + "=session-token",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if got := b.Size(); got != (geom.CellSize{Width: 100, Height: 30}) {
		t.Fatal(got)
	}
	if b.screen.SynchronizedUpdates() || !b.Caps().KittyGraphics || !b.Caps().TrueColor || b.profile != colorprofile.TrueColor {
		t.Fatalf("unexpected session capabilities: %+v, profile %v", b.Caps(), b.profile)
	}
	if b.resumeToken != "session-token" || os.Getenv(ansi.ProgramResumeTokenEnv) != "host-token" {
		t.Fatal("resume token crossed session boundary")
	}
	var callback geom.CellSize
	b.SetResizeHandler(func(size geom.CellSize) { callback = size })
	b.NotifyResize(101, 31)
	if got := b.Size(); got != (geom.CellSize{Width: 101, Height: 31}) {
		t.Fatalf("pre-start NotifyResize size = %v, want 101x31", got)
	}
	if b.screen.Width() != 101 || b.screen.Height() != 31 {
		t.Fatalf("pre-start screen size = %dx%d, want 101x31", b.screen.Width(), b.screen.Height())
	}
	if err := b.Start(); err != nil {
		t.Fatal(err)
	}
	defer b.Restore()
	if _, err := keys.Write([]byte("k")); err != nil {
		t.Fatal(err)
	}
	waitFor := func(matches func(backend.RawEvent) bool) {
		t.Helper()
		deadline := time.After(2 * time.Second)
		for {
			select {
			case e, ok := <-b.Events():
				if !ok {
					t.Fatal("unexpected end of input")
				}
				if matches(e) {
					return
				}
			case <-deadline:
				t.Fatal("timed out waiting for event")
			}
		}
	}
	waitFor(func(e backend.RawEvent) bool { k, ok := e.(*backend.RawKeyEvent); return ok && k.Code == 'k' })
	b.NotifyResize(120, 40)
	b.NotifyResize(0, 10)
	b.NotifyResize(10, -1)
	want := geom.CellSize{Width: 120, Height: 40}
	waitFor(func(e backend.RawEvent) bool {
		r, ok := e.(*backend.RawResizeEvent)
		return ok && r.Width == 120 && r.Height == 40
	})
	if callback != want {
		t.Fatalf("callback = %v, want %v", callback, want)
	}
	// Engine-owned b.Size() must remain at previous layout dimensions until b.Resize is called.
	if got := b.Size(); got != (geom.CellSize{Width: 101, Height: 31}) {
		t.Fatalf("size before engine Resize = %v, want 101x31", got)
	}
	b.Resize(want)
	if got := b.Size(); got != want {
		t.Fatalf("size after engine Resize = %v, want %v", got, want)
	}
	ws, err := b.terminal.GetWinsize()
	if err != nil || ws.Col != 120 || ws.Row != 40 {
		t.Fatalf("winsize %v, error %v", ws, err)
	}
	frame := b.BeginFrame()
	frame.Set(0, 0, backend.Cell{Content: "Ω", Width: 1})
	if err := b.EndFrame(); err != nil {
		t.Fatal(err)
	}
	b.SetResizeHandler(nil)
	var wg sync.WaitGroup
	for i := range 8 {
		wg.Go(func() {
			for j := range 100 {
				b.NotifyResize(90+i, 30+j)
				b.SetResizeHandler(nil)
				_ = b.Size()
			}
		})
	}
	b.Restore()
	wg.Wait()
	b.NotifyResize(20, 20)
	if !strings.Contains(output.String(), "Ω") || !strings.Contains(output.String(), "\x1b[") {
		t.Fatalf("missing rendered frame in %q", output.String())
	}
	if _, err := keys.Write([]byte("x")); err == nil {
		t.Fatal("restore did not release reader")
	}
}

func TestCustomInputClose(t *testing.T) {
	input, writer := io.Pipe()
	defer writer.Close()
	b, err := New(WithInput(input), WithOutput(io.Discard), WithEnviron(nil))
	if err != nil {
		t.Fatal(err)
	}
	if b.Size() != (geom.CellSize{Width: 80, Height: 24}) || b.Caps().Title {
		t.Fatalf("unexpected fallback: %v, %+v", b.Size(), b.Caps())
	}
	if err := b.Start(); err != nil {
		t.Fatal(err)
	}
	defer b.Restore()
	input.Close()
	for range b.Events() {
	}
}

func TestCustomStreamDrainsKeysBeforeEOF(t *testing.T) {
	b, err := New(WithInput(strings.NewReader("kite")), WithOutput(io.Discard), WithEnviron(nil))
	if err != nil {
		t.Fatal(err)
	}
	if err := b.Start(); err != nil {
		t.Fatal(err)
	}
	defer b.Restore()
	var keys strings.Builder
	for ev := range b.Events() {
		if k, ok := ev.(*backend.RawKeyEvent); ok {
			keys.WriteRune(rune(k.Code))
		}
	}
	if keys.String() != "kite" {
		t.Fatalf("keys before EOF = %q", keys.String())
	}
}

func TestInlineNotifyResize_DiscardsStaleWideFrame(t *testing.T) {
	input, writer := io.Pipe()
	defer writer.Close()
	var out bytes.Buffer

	b, err := New(
		WithInput(input),
		WithOutput(&out),
		WithEnviron([]string{"TERM=xterm-256color"}),
		WithSize(20, 8),
	)
	if err != nil {
		t.Fatal(err)
	}
	b.SetInline(true)
	if err := b.Start(); err != nil {
		t.Fatal(err)
	}
	defer b.Restore()

	// Physical SSH window shrinks before the engine processes RawResizeEvent.
	b.NotifyResize(10, 6)

	// Engine still paints a stale 20-column frame using its old viewport size.
	stale := b.BeginFrame()
	for x, ch := range "STALE-WIDE-FRAME-TXT" {
		stale.Set(x, 0, backend.Cell{Content: string(ch), Width: 1})
	}
	if err := b.EndFrame(); err != nil {
		t.Fatal(err)
	}

	// Wait for renderLoop to drain by shutting down after the engine catches up with a fresh 10-col frame.
	b.Resize(geom.CellSize{Width: 10, Height: 6})
	fresh := b.BeginFrame()
	for x, ch := range "FRESH-10C!" {
		fresh.Set(x, 0, backend.Cell{Content: string(ch), Width: 1})
	}
	if err := b.EndFrame(); err != nil {
		t.Fatal(err)
	}
	b.Restore()

	got := out.String()
	if strings.Contains(got, "STALE-WIDE-FRAME-TXT") {
		t.Fatalf("stale 20-col inline frame should have been discarded after NotifyResize shrink, got output %q", got)
	}
	if !strings.Contains(got, "FRESH-10C!") {
		t.Fatalf("expected resized 10-col inline frame to render, got output %q", got)
	}
}

func TestCustomConsole_InitialSizeVsNotifyResizeOverride(t *testing.T) {
	c := newCustomConsole(consoleOptions{
		input:   strings.NewReader(""),
		output:  io.Discard,
		environ: []string{},
		size:    geom.CellSize{Width: 96, Height: 28},
	})

	if c.inTTY != nil || c.outTTY != nil || c.tty != nil {
		t.Fatalf("expected non-TTY handles for custom streams, got inTTY=%v outTTY=%v tty=%v", c.inTTY, c.outTTY, c.tty)
	}
	if w, h, err := c.GetSize(); err != nil || w != 96 || h != 28 {
		t.Fatalf("initial GetSize() = (%d, %d, %v), want (96, 28, nil)", w, h, err)
	}

	override := geom.CellSize{Width: 132, Height: 42}
	c.overrideSize.Store(&override)
	if w, h, err := c.GetSize(); err != nil || w != 132 || h != 42 {
		t.Fatalf("overridden GetSize() = (%d, %d, %v), want (132, 42, nil)", w, h, err)
	}
	if ws, err := c.GetWinsize(); err != nil || ws.Col != 132 || ws.Row != 42 {
		t.Fatalf("overridden GetWinsize() = (%+v, %v), want (132x42, nil)", ws, err)
	}
}

func TestInlineSuspendResume_NoGhostFrame(t *testing.T) {
	input, writer := io.Pipe()
	defer writer.Close()
	var out bytes.Buffer

	b, err := New(
		WithInput(input),
		WithOutput(&out),
		WithEnviron([]string{"TERM=xterm-256color"}),
		WithSize(30, 8),
	)
	if err != nil {
		t.Fatal(err)
	}
	b.SetInline(true)
	if err := b.Start(); err != nil {
		t.Fatal(err)
	}
	defer b.Restore()

	// Paint an initial 2-line inline frame.
	f1 := b.BeginInlineFrame(geom.CellSize{Width: 30, Height: 2})
	for x, ch := range "OLD-INLINE-ROW-1" {
		f1.Set(x, 0, backend.Cell{Content: string(ch), Width: 1})
	}
	for x, ch := range "OLD-INLINE-ROW-2" {
		f1.Set(x, 1, backend.Cell{Content: string(ch), Width: 1})
	}
	if err := b.EndFrame(); err != nil {
		t.Fatal(err)
	}
	// Ensure f1 has actually been painted by renderLoop before suspending.
	painted := make(chan struct{})
	b.renderCh <- renderRequest{barrier: painted}
	<-painted
	if h := b.screen.Height(); h != 2 {
		t.Fatalf("inline screen height before Suspend = %d, want 2", h)
	}

	if err := b.Suspend(); err != nil {
		t.Fatalf("Suspend() error = %v", err)
	}
	if h := b.screen.Height(); h != 0 {
		t.Fatalf("inline screen height after Suspend = %d, want 0", h)
	}

	// Capture everything written during Resume() alone — it must NOT replay the old inline frame.
	out.Reset()
	if err := b.Resume(); err != nil {
		t.Fatalf("Resume() error = %v", err)
	}
	resumeOut := out.String()
	if strings.Contains(resumeOut, "OLD-INLINE-ROW-1") || strings.Contains(resumeOut, "OLD-INLINE-ROW-2") {
		t.Fatalf("Resume() painted stale inline ghost frame: %q", resumeOut)
	}

	// Paint one fresh post-exec frame and verify it appears exactly once.
	f2 := b.BeginFrame()
	for x, ch := range "FRESH-AFTER-EXEC" {
		f2.Set(x, 0, backend.Cell{Content: string(ch), Width: 1})
	}
	if err := b.EndFrame(); err != nil {
		t.Fatal(err)
	}
	b.Restore()

	if count := strings.Count(out.String(), "FRESH-AFTER-EXEC"); count != 1 {
		t.Fatalf("expected FRESH-AFTER-EXEC to be painted once after resume, got %d in %q", count, out.String())
	}
}

func TestRestoreWhileSuspended_RestoresTitleAndClearsResume(t *testing.T) {
	input, writer := io.Pipe()
	defer writer.Close()
	var out bytes.Buffer

	b, err := New(
		WithInput(input),
		WithOutput(&out),
		WithEnviron([]string{"TERM=xterm-256color", ansi.ProgramResumeTokenEnv + "=tok123"}),
		WithSize(40, 10),
	)
	if err != nil {
		t.Fatal(err)
	}
	if err := b.Start(); err != nil {
		t.Fatal(err)
	}
	if err := b.Suspend(); err != nil {
		t.Fatalf("Suspend() error = %v", err)
	}

	out.Reset()
	b.SetProgramResume(nil)
	b.Restore()

	got := out.String()
	if !strings.Contains(got, "\x1b]7577;") || !strings.Contains(got, "clear=1") {
		t.Fatalf("expected OSC 7577 clear sequence while suspended, got %q", got)
	}
	if !strings.Contains(got, ansi.WindowOp(23, 0)) {
		t.Fatalf("expected window title stack pop on Restore while suspended, got %q", got)
	}
	if !strings.Contains(got, ansi.ResetModeFocusEvent) {
		t.Fatalf("expected focus mode reset on Restore while suspended, got %q", got)
	}
}
