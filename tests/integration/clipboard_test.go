package integration_test

import (
	"bytes"
	"errors"
	"maps"
	"slices"
	"testing"

	"github.com/masterkeysrd/kite/core/clipboard"
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/key"
	gfxbackend "github.com/masterkeysrd/kite/gfx/backend"
	gfxelement "github.com/masterkeysrd/kite/gfx/element"
	gfxruntime "github.com/masterkeysrd/kite/internal/gfx/runtime"
	"github.com/masterkeysrd/kite/internal/gpu/gputest"
	termruntime "github.com/masterkeysrd/kite/internal/term/runtime"
	termbackend "github.com/masterkeysrd/kite/term/backend"
	"github.com/masterkeysrd/kite/term/backend/headless"
	termelement "github.com/masterkeysrd/kite/term/element"
)

type clipboardCounts struct {
	lists, writes, textWrites int
	reads                     map[string]int
}

func countCalls(board *clipboard.Memory) clipboardCounts {
	counts := clipboardCounts{reads: make(map[string]int)}
	for _, call := range board.Calls() {
		switch call.Op {
		case clipboard.OpReadText, clipboard.OpRead:
			counts.reads[call.MIME]++
		case clipboard.OpListFormats:
			counts.lists++
		case clipboard.OpWrite:
			counts.writes++
		case clipboard.OpWriteText:
			counts.textWrites++
		}
	}

	return counts
}

func pasteBoard(item clipboard.Item, fail string) *clipboard.Memory {
	board := new(clipboard.Memory)
	board.Seed(item)
	if fail == "list" {
		board.Fail(clipboard.OpListFormats, "", errors.ErrUnsupported)
	} else if fail != "" {
		board.Fail(clipboard.OpRead, fail, errors.ErrUnsupported)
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
	board clipboard.Clipboard,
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
			flush:      app.Frame,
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
		flush:      func() { win.StepFrame() },
	}
}

type copyCase struct {
	name      string
	selection bool
	control   bool
	disabled  bool
	prevent   bool
	data      clipboard.Item
	want      clipboard.Item
}

func TestHostCopyCut(t *testing.T) {
	plain := clipboard.Item{"text/plain": []byte("Clipboard")}
	local := clipboard.Item{"text/plain": []byte("Local Selection")}
	rich := clipboard.Item{"text/plain": []byte("x"), "text/html": []byte("<b>x</b>")}
	for _, port := range []string{"gfx", "term"} {
		for _, action := range []event.EventType{event.EventCopy, event.EventCut} {
			for _, tc := range []copyCase{
				{name: "document", selection: true, want: plain},
				{name: "editable", control: true, selection: true, want: local},
				{name: "custom", selection: true, prevent: true, data: local, want: local},
				{name: "formats", selection: true, prevent: true, data: rich, want: rich},
				{name: "ignored", selection: true, data: rich, want: plain},
				{name: "cancel", selection: true, prevent: true},
				{name: "empty"},
				{name: "disabled", selection: true, disabled: true},
			} {
				t.Run(port+"/"+string(action)+"/"+tc.name, func(t *testing.T) {
					checkCopy(t, port, action, tc)
				})
			}
		}
	}
}

func checkCopy(t *testing.T, port string, action event.EventType, tc copyCase) {
	board := new(clipboard.Memory)
	h := newClipboardHost(t, port, board, "Local Selection!")
	if tc.selection {
		text := h.doc.CreateTextNode("Hello Clipboard")
		h.doc.Body().AppendChild(text)
		r := h.doc.CreateRange()
		r.SetStart(text, 6)
		r.SetEnd(text, 15)
		h.doc.Selection().AddRange(r)
	}
	if tc.control {
		h.selectText(0, 15)
	}
	if tc.disabled {
		h.disable()
	}

	var seen *event.ClipboardEvent
	h.doc.AddEventListener(action, func(ev event.Event) {
		counts := countCalls(board)
		if counts.writes+counts.textWrites != 0 {
			t.Error("write before dispatch finished")
		}
		seen, _ = ev.(*event.ClipboardEvent)
		if seen == nil {
			t.Fatalf("unexpected %T", ev)
		}
		maps.Copy(seen.Item, tc.data)
		if tc.prevent {
			seen.PreventDefault()
		}
	})
	code := 'c'
	if action == event.EventCut {
		code = 'x'
	}
	h.press(key.Key{Code: code, Mod: key.ModCtrl})
	h.flush()

	wantWrites := 0
	if len(tc.want) > 0 {
		wantWrites = 1
		if seen == nil || !maps.EqualFunc(seen.Item, tc.want, bytes.Equal) {
			t.Errorf("event = %v, want %q", seen, tc.want)
		}
	}
	counts := countCalls(board)
	if counts.writes != wantWrites || counts.textWrites != 0 {
		t.Errorf(
			"Write=%d WriteText=%d; want %d and 0",
			counts.writes,
			counts.textWrites,
			wantWrites,
		)
	}
	if item := board.Item(); !maps.EqualFunc(item, tc.want, bytes.Equal) {
		t.Errorf("clipboard = %q, want %q", item, tc.want)
	}
	wantValue := "Local Selection!"
	if tc.control && action == event.EventCut {
		wantValue = "!"
	}
	if h.value() != wantValue {
		t.Errorf("editable = %q, want %q", h.value(), wantValue)
	}
}

type pasteCase struct {
	name, fail, raw, text string
	item                  clipboard.Item
	formats               []string
	disabled, prevent     bool
	reads                 int
}

func TestHostPaste(t *testing.T) {
	both := clipboard.Item{"text/plain": []byte("system"), "image/png": []byte("PNG")}
	image := clipboard.Item{"image/png": []byte("PNG")}
	all := []string{"image/png", "text/plain"}
	for _, port := range []string{"gfx", "term"} {
		for _, tc := range []pasteCase{
			{name: "insert", item: both, formats: all, text: "system", reads: 1},
			{name: "prevent", item: both, formats: all, text: "system", reads: 1, prevent: true},
			{name: "raw", item: both, formats: all, raw: "raw", text: "raw"},
			{name: "union", item: image, formats: all, raw: "raw", text: "raw"},
			{name: "image only", item: image, formats: []string{"image/png"}},
			{name: "disabled", item: both, disabled: true},
			{name: "empty"},
			{name: "list error", item: both, fail: "list"},
			{name: "text error", item: both, formats: all, fail: "text/plain", reads: 1},
			{
				name:    "raw list error",
				item:    both,
				formats: []string{"text/plain"},
				fail:    "list",
				raw:     "raw",
				text:    "raw",
			},
		} {
			t.Run(port+"/"+tc.name, func(t *testing.T) { checkPaste(t, port, tc) })
		}
	}
}

func checkPaste(t *testing.T, port string, tc pasteCase) {
	board := pasteBoard(tc.item, tc.fail)
	h := newClipboardHost(t, port, board, "")
	lists := 1
	if tc.disabled {
		h.disable()
		lists = 0
	}
	want := clipboard.Item{}
	if tc.text != "" {
		want[event.MimeTextPlain] = []byte(tc.text)
	}

	captures, bubbles := 0, 0
	h.doc.AddEventListener(event.EventPaste, func(ev event.Event) {
		captures++
		ce, ok := ev.(*event.ClipboardEvent)
		if !ok || !maps.EqualFunc(ce.Item, want, bytes.Equal) || ev.Target() != h.field {
			t.Fatalf("first listener got %v, want %q on field", ev, want)
		}
		if !slices.Equal(ce.Formats(), tc.formats) || ce.Text() != tc.text {
			t.Errorf("formats=%v text=%q", ce.Formats(), ce.Text())
		}
	}, event.Capture())
	h.doc.AddEventListener(event.EventPaste, func(ev event.Event) {
		bubbles++
		if tc.prevent {
			ev.PreventDefault()
		}
	})
	if tc.raw != "" {
		h.raw(tc.raw)
	} else {
		h.press(key.Key{Code: 'v', Mod: key.ModCtrl})
	}
	h.flush()

	wantCount := min(1, len(tc.formats))
	if captures != wantCount || bubbles != wantCount {
		t.Errorf("capture=%d bubble=%d want %d each", captures, bubbles, wantCount)
	}
	reads := make(map[string]int)
	if tc.reads > 0 {
		reads[event.MimeTextPlain] = tc.reads
	}
	counts := countCalls(board)
	if counts.lists != lists || !maps.Equal(counts.reads, reads) {
		t.Errorf("lists=%d reads=%v; want %d and %v", counts.lists, counts.reads, lists, reads)
	}
	value := tc.text
	if tc.prevent {
		value = ""
	}
	if h.value() != value {
		t.Errorf("value=%q want %q", h.value(), value)
	}
}

type imageCase struct {
	name, fail, raw, inserted string
}

func TestHostPasteRead(t *testing.T) {
	for _, port := range []string{"gfx", "term"} {
		for _, tc := range []imageCase{
			{name: "image"},
			{name: "raw image", raw: "raw"},
			{name: "text failed", fail: "text/plain"},
			{name: "image failed", fail: "image/png", inserted: "system"},
		} {
			t.Run(port+"/"+tc.name, func(t *testing.T) { checkImagePaste(t, port, tc) })
		}
	}
}

func checkImagePaste(t *testing.T, port string, tc imageCase) {
	item := clipboard.Item{"text/plain": []byte("system"), "image/png": []byte("PNG")}
	board := pasteBoard(item, tc.fail)
	h := newClipboardHost(t, port, board, "")
	var image []byte
	var failure error
	bubbled := false
	h.field.AddEventListener(event.EventPaste, func(ev event.Event) {
		ce := ev.(*event.ClipboardEvent)
		counts := countCalls(board)
		if !slices.Contains(ce.Formats(), "image/png") || counts.reads["image/png"] != 0 {
			t.Fatal("expected an offered, unread image")
		}
		if tc.fail != "image/png" {
			ce.PreventDefault()
		}
		ce.Read("image/png").Then(func(data []byte) {
			if !bubbled || h.doc.ActiveElement() != h.field {
				t.Error("read did not run on the host loop after propagation")
			}
			image = data
		}, func(err error) { failure = err })
	})
	h.doc.AddEventListener(event.EventPaste, func(event.Event) { bubbled = true })
	reads := map[string]int{"image/png": 1}
	if tc.raw != "" {
		h.raw(tc.raw)
	} else {
		reads["text/plain"] = 1
		h.press(key.Key{Code: 'v', Mod: key.ModCtrl})
	}
	h.flush()

	if !bubbled || h.value() != tc.inserted {
		t.Errorf("bubble=%v value=%q want %q", bubbled, h.value(), tc.inserted)
	}
	counts := countCalls(board)
	if counts.lists != 1 || !maps.Equal(counts.reads, reads) {
		t.Errorf("list=%d reads=%v want %v", counts.lists, counts.reads, reads)
	}
	if tc.fail == "image/png" {
		if !errors.Is(failure, errors.ErrUnsupported) || image != nil {
			t.Errorf("expected only image rejection, got %q %v", image, failure)
		}
	} else if string(image) != "PNG" || failure != nil {
		t.Errorf("image=%q failure=%v", image, failure)
	}
}

func TestHostReadAfterPaste(t *testing.T) {
	for _, port := range []string{"gfx", "term"} {
		t.Run(port, func(t *testing.T) {
			board := pasteBoard(clipboard.Item{"image/png": []byte("old")}, "")
			h := newClipboardHost(t, port, board, "")
			var paste *event.ClipboardEvent
			h.field.AddEventListener(event.EventPaste, func(ev event.Event) {
				paste, _ = ev.(*event.ClipboardEvent)
			})
			h.raw("raw")
			h.flush()
			if paste == nil {
				t.Fatal("missing paste")
			}

			board.Seed(clipboard.Item{"image/png": []byte("new")})
			var text, image string
			paste.Read("text/plain").Then(func(b []byte) { text = string(b) }, nil)
			paste.Read("image/png").Then(func(b []byte) { image = string(b) }, nil)
			if text != "" || image != "" {
				t.Fatal("callback ran outside the host loop")
			}
			h.flush()
			reads := map[string]int{"image/png": 1}
			counts := countCalls(board)
			if text != "raw" || image != "new" || !maps.Equal(counts.reads, reads) {
				t.Fatalf("text=%q image=%q reads=%v", text, image, counts.reads)
			}
		})
	}
}
