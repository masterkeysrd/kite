package integration_test

import (
	"bytes"
	"errors"
	"maps"
	"slices"
	"testing"
	"time"

	"github.com/masterkeysrd/kite/core/clipboard"
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/dom/domtest"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/key"
	gfxbackend "github.com/masterkeysrd/kite/gfx/backend"
	gfxelement "github.com/masterkeysrd/kite/gfx/element"
	gfxstyle "github.com/masterkeysrd/kite/gfx/style"
	gfxruntime "github.com/masterkeysrd/kite/internal/gfx/runtime"
	"github.com/masterkeysrd/kite/internal/gpu/gputest"
	termruntime "github.com/masterkeysrd/kite/internal/term/runtime"
	termbackend "github.com/masterkeysrd/kite/term/backend"
	"github.com/masterkeysrd/kite/term/backend/headless"
	termelement "github.com/masterkeysrd/kite/term/element"
	termstyle "github.com/masterkeysrd/kite/term/style"
)

const clipboardWait = 2 * time.Second

type clipboardCounts struct {
	lists, writes, clears int
	reads                 map[string]int
}

func countCalls(board *clipboard.Memory) clipboardCounts {
	counts := clipboardCounts{reads: make(map[string]int)}
	for _, call := range board.Calls() {
		switch call.Op {
		case clipboard.OpReadRepresentation:
			counts.reads[call.MIME]++
		case clipboard.OpSnapshot:
			counts.lists++
		case clipboard.OpWrite:
			counts.writes++
		case clipboard.OpClear:
			counts.clears++
		}
	}

	return counts
}

// firstItem returns the first stored item of board, or an empty one.
func firstItem(board *clipboard.Memory) map[string][]byte {
	items := board.RawItems()
	if len(items) == 0 {
		return map[string][]byte{}
	}

	return items[0]
}

// settleFrames steps the loop several times so that provider work done on a
// worker can settle on the loop.
func settleFrames(step func()) {
	const frames = 20

	for range frames {
		step()
		time.Sleep(time.Millisecond)
	}
}

func pasteBoard(item map[string][]byte, fail string) *clipboard.Memory {
	board := new(clipboard.Memory)
	if len(item) != 0 {
		board.Seed(item)
	}
	if fail == "list" {
		board.Fail(clipboard.OpSnapshot, "", errors.ErrUnsupported)
	} else if fail != "" {
		board.Fail(clipboard.OpReadRepresentation, fail, errors.ErrUnsupported)
	}

	return board
}

type clipboardHost struct {
	doc        dom.Document
	field      dom.Element
	value      func() any
	selectText func(int, int)
	disable    func()
	press      func(key.Key)
	raw        func(string)
	flush      func()
}

func newClipboardHost(
	t *testing.T,
	port string,
	board clipboard.Provider,
	text string,
) clipboardHost {
	if port == "term" {
		app := termruntime.New(headless.New(80, 24), termruntime.Options{Clipboard: board})
		t.Cleanup(app.Stop)
		field := termelement.Input(text)
		app.Mount(termelement.Box(field))
		field.Focus()

		return clipboardHost{
			doc: app.Document(), field: field, value: field.Value,
			selectText: field.SetSelectionRange,
			disable:    func() { field.SetDisabled(true) },
			press:      func(k key.Key) { app.ProcessRawEvent(&termbackend.RawKeyEvent{Key: k}) },
			raw:        func(s string) { app.ProcessRawEvent(&termbackend.RawPasteEvent{Text: s}) },
			flush:      func() { settleFrames(app.Frame) },
		}
	}

	win := gfxruntime.New(gfxruntime.Options{
		Width: 360, Height: 160, ScaleFactor: 1,
		Platform: gfxruntime.NewPlatformServices(board, gfxbackend.Traits{}, nil),
	})
	win.Bind(new(gputest.Recorder))
	t.Cleanup(win.Close)
	field := gfxelement.TextInput(text)
	win.Mount(gfxelement.Box(field))
	field.Focus()

	return clipboardHost{
		doc: win.Document(), field: field, value: field.Value,
		selectText: field.SetSelectionRange,
		disable:    func() { field.SetDisabled(true) },
		press:      func(k key.Key) { win.HandleBackendInput(&gfxbackend.RawKeyEvent{Key: k}) },
		raw:        func(s string) { win.HandleBackendInput(&gfxbackend.RawPasteEvent{Text: s}) },
		flush:      func() { settleFrames(func() { win.StepFrame() }) },
	}
}

// waitFor steps the host until cond holds.
func (h clipboardHost) waitFor(t *testing.T, cond func() bool) {
	t.Helper()

	domtest.Eventually(t, func() bool {
		h.flush()

		return cond()
	}, clipboardWait)
}

var clipboardEventTypes = []event.EventType{event.EventCopy, event.EventCut, event.EventPaste}

func ctrl(code rune) key.Key { return key.Key{Code: code, Mod: key.ModCtrl} }

type copyCase struct {
	name      string
	selection bool
	control   bool
	prevent   bool
	clear     bool
	gfxOnly   bool
	data      map[string][]byte
	want      map[string][]byte
	wantClear bool
}

func TestHostCopyCut(t *testing.T) {
	plain := map[string][]byte{"text/plain": []byte("Clipboard")}
	local := map[string][]byte{"text/plain": []byte("Local Selection")}
	rich := map[string][]byte{"text/plain": []byte("x"), "text/html": []byte("<b>x</b>")}

	for _, port := range []string{"gfx", "term"} {
		for _, action := range []event.EventType{event.EventCopy, event.EventCut} {
			copying := action == event.EventCopy
			documentWant := plain
			if !copying {
				documentWant = nil
			}

			for _, tc := range []copyCase{
				{name: "document", selection: true, gfxOnly: true, want: documentWant},
				{name: "editable", control: true, selection: true, want: local},
				{name: "custom", selection: true, prevent: true, data: local, want: local},
				{name: "formats", selection: true, prevent: true, data: rich, want: rich},
				{name: "ignored", selection: true, gfxOnly: true, data: rich, want: documentWant},
				{name: "cancel", selection: true, prevent: true},
				{name: "clear", selection: true, prevent: true, clear: true, wantClear: true},
				{name: "empty"},
			} {
				if tc.gfxOnly && port == "term" {
					continue
				}

				t.Run(port+"/"+string(action)+"/"+tc.name, func(t *testing.T) {
					checkCopy(t, port, action, tc)
				})
			}
		}
	}
}

func checkCopy(t *testing.T, port string, action event.EventType, tc copyCase) {
	board := new(clipboard.Memory)
	board.SeedText("previous")

	h := newClipboardHost(t, port, board, "Local Selection!")
	if tc.selection {
		text := h.doc.CreateTextNode("Hello Clipboard")
		h.doc.Body().AppendChild(text)
		if err := h.doc.Selection().SetBaseAndExtent(text, 6, text, 15); err != nil {
			t.Fatal(err)
		}
	}
	if tc.control {
		h.selectText(0, 15)
	} else {
		h.field.Blur()
	}

	var seen *event.ClipboardEvent
	board.ResetCalls()
	h.doc.AddEventListener(action, func(ev event.Event) {
		if counts := countCalls(board); counts.writes+counts.clears != 0 {
			t.Error("write before dispatch finished")
		}

		seen, _ = ev.(*event.ClipboardEvent)
		if seen == nil {
			t.Fatalf("unexpected %T", ev)
		}
		if got := seen.ClipboardData().Types(); len(got) != 0 {
			t.Errorf("clipboardData starts with %v, want empty", got)
		}
		for mime, payload := range tc.data {
			seen.ClipboardData().SetData(mime, string(payload))
		}
		if tc.clear {
			seen.ClipboardData().ClearData("")
		}
		if tc.prevent {
			seen.PreventDefault()
		}
	})

	code := 'c'
	if action == event.EventCut {
		code = 'x'
	}
	h.press(ctrl(code))

	if tc.want != nil || tc.wantClear {
		h.waitFor(t, func() bool {
			item := firstItem(board)
			if tc.wantClear {
				return len(board.RawItems()) == 0
			}

			return maps.EqualFunc(item, tc.want, bytes.Equal)
		})
	} else {
		h.flush()
		if counts := countCalls(board); counts.writes+counts.clears != 0 {
			t.Errorf("unexpected clipboard changes: %v", board.Calls())
		}
		if got := firstItem(board)["text/plain"]; string(got) != "previous" {
			t.Errorf("clipboard = %q, want it unchanged", got)
		}
	}

	if seen == nil {
		t.Fatal("clipboard event did not fire")
	}
	if seen.DefaultPrevented() != tc.prevent {
		t.Errorf("DefaultPrevented() = %v, want %v", seen.DefaultPrevented(), tc.prevent)
	}

	wantValue := "Local Selection!"
	if tc.control && action == event.EventCut && !tc.prevent {
		wantValue = "!"
	}
	if h.value() != wantValue {
		t.Errorf("editable = %q, want %q", h.value(), wantValue)
	}
}

type pasteCase struct {
	name, fail, raw, text string
	item                  map[string][]byte
	types                 []string
	files                 int
	prevent               bool
	lists                 int
}

func TestHostPaste(t *testing.T) {
	both := map[string][]byte{"text/plain": []byte("system"), "image/png": []byte("PNG")}
	image := map[string][]byte{"image/png": []byte("PNG")}
	html := map[string][]byte{"text/plain": []byte("t"), "text/html": []byte("<b>t</b>")}
	all := []string{"text/plain", "Files"}

	for _, port := range []string{"gfx", "term"} {
		for _, tc := range []pasteCase{
			{name: "insert", item: both, types: all, files: 1, text: "system", lists: 1},
			{
				name: "prevent", item: both, types: all, files: 1,
				text: "system", lists: 1, prevent: true,
			},
			{
				name: "html", item: html, text: "t", lists: 1,
				types: []string{"text/html", "text/plain"},
			},
			{name: "raw", item: both, raw: "raw", types: []string{"text/plain"}, text: "raw"},
			{name: "image only", item: image, types: []string{"Files"}, files: 1, lists: 1},
			{name: "empty", lists: 1},
			{name: "list error", item: both, fail: "list", lists: 1},
			{
				name: "text error", item: both, fail: "text/plain",
				types: []string{"Files"}, files: 1, lists: 1,
			},
			{name: "raw ignores a failing list", item: both, fail: "list", raw: "raw",
				types: []string{"text/plain"}, text: "raw"},
		} {
			t.Run(port+"/"+tc.name, func(t *testing.T) { checkPaste(t, port, tc) })
		}
	}
}

func checkPaste(t *testing.T, port string, tc pasteCase) {
	board := pasteBoard(tc.item, tc.fail)
	h := newClipboardHost(t, port, board, "")

	fired := 0
	var capture, bubble []string
	h.doc.AddEventListener(event.EventPaste, func(ev event.Event) {
		fired++
		ce := ev.(*event.ClipboardEvent)
		data := ce.ClipboardData()
		capture = data.Types()
		if got := data.GetData("text/plain"); got != tc.text {
			t.Errorf("GetData(text/plain) = %q, want %q", got, tc.text)
		}
		if len(data.Files()) != tc.files {
			t.Errorf("Files() = %d, want %d", len(data.Files()), tc.files)
		}
		if ev.Target() != h.field {
			t.Errorf("target = %v, want the field", ev.Target())
		}

		data.SetData("text/plain", "mutated")
		if got := data.GetData("text/plain"); got != tc.text {
			t.Errorf("SetData changed read-only data to %q", got)
		}
	}, event.Capture())
	h.doc.AddEventListener(event.EventPaste, func(ev event.Event) {
		bubble = ev.(*event.ClipboardEvent).ClipboardData().Types()
		if tc.prevent {
			ev.PreventDefault()
		}
	})

	if tc.raw != "" {
		h.raw(tc.raw)
	} else {
		h.press(ctrl('v'))
	}

	value := tc.text
	if tc.prevent {
		value = ""
	}
	h.waitFor(t, func() bool { return fired == 1 && h.value() == value })

	if !slices.Equal(capture, tc.types) || !slices.Equal(bubble, tc.types) {
		t.Errorf("types = %v / %v, want %v", capture, bubble, tc.types)
	}
	if counts := countCalls(board); counts.lists != tc.lists {
		t.Errorf("snapshots = %d, want %d", counts.lists, tc.lists)
	}
}

func TestHostPasteOnDisabledField(t *testing.T) {
	for _, port := range []string{"gfx", "term"} {
		t.Run(port, func(t *testing.T) {
			board := pasteBoard(map[string][]byte{"text/plain": []byte("system")}, "")
			h := newClipboardHost(t, port, board, "")
			h.disable()

			h.press(ctrl('v'))
			h.flush()

			if got := h.value(); got != "" {
				t.Errorf("a disabled field accepted %q", got)
			}
		})
	}
}

func TestHostCopyThenPasteKeepsOrder(t *testing.T) {
	for _, port := range []string{"gfx", "term"} {
		t.Run(port, func(t *testing.T) {
			board := new(clipboard.Memory)
			h := newClipboardHost(t, port, board, "abc")
			h.selectText(0, 3)

			h.press(ctrl('c'))
			h.selectText(3, 3)
			h.press(ctrl('v'))

			h.waitFor(t, func() bool { return h.value() == "abcabc" })
		})
	}
}

func TestHostKeydownPreventDefaultSuppressesShortcuts(t *testing.T) {
	for _, port := range []string{"gfx", "term"} {
		t.Run(port, func(t *testing.T) {
			board := pasteBoard(map[string][]byte{"text/plain": []byte("system")}, "")
			h := newClipboardHost(t, port, board, "abc")
			h.selectText(0, 3)
			board.ResetCalls()

			fired := 0
			h.doc.AddEventListener(event.EventKeyDown, func(ev event.Event) { ev.PreventDefault() })
			for _, typ := range clipboardEventTypes {
				h.doc.AddEventListener(typ, func(event.Event) { fired++ })
			}

			for _, code := range []rune{'c', 'x', 'v'} {
				h.press(ctrl(code))
			}
			h.flush()

			if calls := board.Calls(); fired != 0 || len(calls) != 0 || h.value() != "abc" {
				t.Errorf("fired=%d calls=%v value=%q; want no effect", fired, calls, h.value())
			}
		})
	}
}

func TestHostSyntheticClipboardEventsAreInert(t *testing.T) {
	for _, port := range []string{"gfx", "term"} {
		t.Run(port, func(t *testing.T) {
			board := pasteBoard(map[string][]byte{"text/plain": []byte("system")}, "")
			h := newClipboardHost(t, port, board, "abc")
			h.selectText(0, 3)
			board.ResetCalls()

			for _, typ := range clipboardEventTypes {
				ev := event.NewClipboardEvent(typ, event.ClipboardEventInit{
					Bubbles:    true,
					Cancelable: true,
				})
				ev.ClipboardData().SetData("text/plain", "synthetic")
				h.field.DispatchEvent(ev)
			}
			h.flush()

			if calls := board.Calls(); len(calls) != 0 || h.value() != "abc" {
				t.Errorf("calls=%v value=%q; want synthetic events to be inert", calls, h.value())
			}
		})
	}
}

// copyDocHost is a window whose only content is one span of selectable text.
type copyDocHost struct {
	doc   dom.Document
	text  dom.Node
	press func(key.Key)
	flush func()
}

const styledCopyText = "Bold italic"

func newCopyDocHost(
	t *testing.T,
	port string,
	board clipboard.Provider,
	styled bool,
) copyDocHost {
	t.Helper()

	if port == "term" {
		app := termruntime.New(headless.New(80, 24), termruntime.Options{Clipboard: board})
		t.Cleanup(app.Stop)

		span := termelement.Span(styledCopyText)
		if styled {
			span.Style(termstyle.S().Bold(true).Italic(true))
		}

		app.Mount(termelement.Box(span))
		settleFrames(app.Frame)

		return copyDocHost{
			doc:   app.Document(),
			text:  span.FirstChild(),
			press: func(k key.Key) { app.ProcessRawEvent(&termbackend.RawKeyEvent{Key: k}) },
			flush: func() { settleFrames(app.Frame) },
		}
	}

	win := gfxruntime.New(gfxruntime.Options{
		Width: 360, Height: 160, ScaleFactor: 1,
		Platform: gfxruntime.NewPlatformServices(board, gfxbackend.Traits{}, nil),
	})
	win.Bind(new(gputest.Recorder))
	t.Cleanup(win.Close)

	span := gfxelement.Span(styledCopyText)
	if styled {
		span.Style(gfxstyle.S().
			FontWeight(gfxstyle.FontWeightBold).
			FontStyle(gfxstyle.FontStyleItalic))
	}

	win.Mount(gfxelement.Box(span))
	settleFrames(func() { win.StepFrame() })

	return copyDocHost{
		doc:   win.Document(),
		text:  span.FirstChild(),
		press: func(k key.Key) { win.HandleBackendInput(&gfxbackend.RawKeyEvent{Key: k}) },
		flush: func() { settleFrames(func() { win.StepFrame() }) },
	}
}

func TestHostCopyDocumentSelectionHTML(t *testing.T) {
	for _, port := range []string{"gfx", "term"} {
		for _, styled := range []bool{true, false} {
			name := port + "/plain"
			if styled {
				name = port + "/styled"
			}

			t.Run(name, func(t *testing.T) {
				assertCopyDocumentSelectionHTML(t, port, styled)
			})
		}
	}
}

func TestHostCopyDocumentSelectionWithEmptyFocusedInput(t *testing.T) {
	for _, port := range []string{"gfx", "term"} {
		t.Run(port, func(t *testing.T) {
			board := clipboard.NewMemory(clipboard.AllFormats)
			h := newClipboardHost(t, port, board, "")

			span := h.doc.CreateElement("span")
			span.AppendChild(h.doc.CreateTextNode(styledCopyText))
			h.doc.Body().AppendChild(span)
			h.flush()

			text := span.FirstChild()
			length := len([]rune(styledCopyText))
			if err := h.doc.Selection().SetBaseAndExtent(text, 0, text, length); err != nil {
				t.Fatal(err)
			}
			if !h.doc.IsElementFocused(h.field) {
				t.Fatal("input lost focus before the copy")
			}

			h.press(ctrl('c'))
			h.waitFor(t, func() bool { return len(board.RawItems()) == 1 })

			if got := string(firstItem(board)["text/plain"]); got != styledCopyText {
				t.Errorf("text/plain = %q, want %q", got, styledCopyText)
			}
		})
	}
}

func assertCopyDocumentSelectionHTML(t *testing.T, port string, styled bool) {
	t.Helper()

	board := clipboard.NewMemory(clipboard.AllFormats)
	h := newCopyDocHost(t, port, board, styled)

	sel := h.doc.Selection()
	length := len([]rune(styledCopyText))
	if err := sel.SetBaseAndExtent(h.text, 0, h.text, length); err != nil {
		t.Fatal(err)
	}

	h.press(ctrl('c'))
	domtest.Eventually(t, func() bool {
		h.flush()

		return len(board.RawItems()) == 1
	}, clipboardWait)

	item := firstItem(board)
	if got := string(item["text/plain"]); got != styledCopyText {
		t.Errorf("text/plain = %q, want %q", got, styledCopyText)
	}

	markup, hasHTML := item["text/html"]
	if hasHTML != styled {
		t.Fatalf("text/html present = %v, want %v", hasHTML, styled)
	}
	if !styled {
		return
	}

	for _, want := range []string{
		"font-weight:700",
		"font-style:italic",
		styledCopyText,
	} {
		if !bytes.Contains(markup, []byte(want)) {
			t.Errorf("text/html = %q, want it to contain %q", markup, want)
		}
	}
}
