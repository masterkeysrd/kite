// Regression tests for textControlBase clipboard mechanics — covers TSK-051 and the
// W3C-CLIP-05 post-dispatch copy, cut and paste actions.
package regressions

import (
	"testing"
	"time"

	"github.com/masterkeysrd/kite/core/clipboard"
	"github.com/masterkeysrd/kite/core/dom/domtest"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/key"
	"github.com/masterkeysrd/kite/term/element"
	"github.com/masterkeysrd/kite/term/termtest"
)

const clipboardTimeout = 2 * time.Second

// clipboardPlain returns the text/plain payload of the first stored item.
func clipboardPlain(board *clipboard.Memory) string {
	items := board.RawItems()
	if len(items) == 0 {
		return ""
	}

	return string(items[0]["text/plain"])
}

// newInputEnv mounts a focused input on a terminal with a memory clipboard.
func newInputEnv(t *testing.T, value string) (*termtest.Environment, *element.InputElement) {
	t.Helper()

	env := termtest.New(t, termtest.Config{Width: 40, Height: 5})
	inp := element.Input(value)
	env.Mount(inp)
	inp.Focus()
	env.Flush()

	return env, inp
}

func press(env *termtest.Environment, letter string) {
	env.Press(letter, key.ModCtrl)
}

func waitForClipboard(t *testing.T, board *clipboard.Memory, want string) {
	t.Helper()

	domtest.Eventually(t, func() bool { return clipboardPlain(board) == want }, clipboardTimeout)
}

func TestTextControl_Copy(t *testing.T) {
	env, inp := newInputEnv(t, "hello world")
	inp.SetSelectionRange(0, 5)

	var seen *event.ClipboardEvent
	env.Document().AddEventListener(event.EventCopy, func(e event.Event) {
		seen = e.(*event.ClipboardEvent)
		if got := seen.ClipboardData().Types(); len(got) != 0 {
			t.Errorf("clipboardData types = %v, want empty on copy", got)
		}
	})

	press(env, "c")

	waitForClipboard(t, env.MemoryClipboard(), "hello")
	if seen == nil || seen.DefaultPrevented() {
		t.Fatalf("copy = %v, want an unprevented event", seen)
	}
	if got := inp.Value(); got != "hello world" {
		t.Errorf("Value after Copy = %q, want it unchanged", got)
	}
}

func TestTextControl_Cut(t *testing.T) {
	env, inp := newInputEnv(t, "hello world")
	inp.SetSelectionRange(0, 6)

	inputs := 0
	inp.OnEvent(event.EventInput, func(e event.Event) {
		inputs++
		if got := e.(*event.InputEvent).Value; got != "world" {
			t.Errorf("InputEvent value = %q, want %q", got, "world")
		}
	})

	press(env, "x")

	waitForClipboard(t, env.MemoryClipboard(), "hello ")
	if got := inp.Value(); got != "world" {
		t.Errorf("Value after Cut = %q, want %q", got, "world")
	}
	if inputs != 1 {
		t.Errorf("input events = %d, want 1", inputs)
	}
}

func TestTextControl_CutPreventedByAncestorKeepsText(t *testing.T) {
	env, inp := newInputEnv(t, "hello world")
	inp.SetSelectionRange(0, 6)

	edits := 0
	for _, typ := range []event.EventType{event.EventBeforeInput, event.EventInput} {
		inp.OnEvent(typ, func(event.Event) { edits++ })
	}
	env.Document().AddEventListener(event.EventCut, func(e event.Event) {
		e.(*event.ClipboardEvent).ClipboardData().SetData("text/plain", "custom")
		e.PreventDefault()
	})

	press(env, "x")

	waitForClipboard(t, env.MemoryClipboard(), "custom")
	if got := inp.Value(); got != "hello world" {
		t.Errorf("Value after prevented Cut = %q, want it unchanged", got)
	}
	if edits != 0 {
		t.Errorf("a prevented cut edited the control %d times", edits)
	}
}

func TestTextControl_PreventedCopyClearing(t *testing.T) {
	for _, tc := range []struct {
		name  string
		clear bool
		want  string
	}{
		{name: "prevent alone keeps the clipboard", want: "keep"},
		{name: "clear data empties the clipboard", clear: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			env, inp := newInputEnv(t, "hello world")
			inp.SetSelectionRange(0, 5)
			board := env.MemoryClipboard()
			board.SeedText("keep")

			env.Document().AddEventListener(event.EventCopy, func(e event.Event) {
				if tc.clear {
					e.(*event.ClipboardEvent).ClipboardData().ClearData("")
				}
				e.PreventDefault()
			})
			calls := len(board.Calls())

			press(env, "c")

			if tc.clear {
				emptied := func() bool { return len(board.RawItems()) == 0 }
				domtest.Eventually(t, emptied, clipboardTimeout)

				return
			}
			env.Flush()
			if got := clipboardPlain(board); got != tc.want || len(board.Calls()) != calls {
				t.Errorf("clipboard = %q, calls %d -> %d", got, calls, len(board.Calls()))
			}
		})
	}
}

func TestTextControl_ListenerSelectionEditIsCopied(t *testing.T) {
	for _, tc := range []struct {
		action string
		want   string
	}{
		{action: "c", want: "hello world"},
		{action: "x", want: "hello "},
	} {
		t.Run(tc.action, func(t *testing.T) {
			env, inp := newInputEnv(t, "hello world")
			inp.SetSelectionRange(0, 5)
			typ := event.EventCopy
			if tc.action == "x" {
				typ = event.EventCut
			}
			env.Document().AddEventListener(typ, func(event.Event) { inp.SetSelectionRange(6, 11) })

			press(env, tc.action)

			waitForClipboard(t, env.MemoryClipboard(), "world")
			domtest.Eventually(t, func() bool { return inp.Value() == tc.want }, clipboardTimeout)
		})
	}
}

func TestTextControl_Paste(t *testing.T) {
	env, inp := newInputEnv(t, "hello ")
	inp.Buffer().MoveToEnd()
	inp.SyncBuffer()
	env.MemoryClipboard().SeedText("world")

	inputs := 0
	inp.OnEvent(event.EventInput, func(e event.Event) {
		inputs++
		if got := e.(*event.InputEvent).Value; got != "hello world" {
			t.Errorf("InputEvent value = %q, want %q", got, "hello world")
		}
	})
	var seen *event.ClipboardEvent
	env.Document().AddEventListener(event.EventPaste, func(e event.Event) {
		seen = e.(*event.ClipboardEvent)
	})

	press(env, "v")

	domtest.Eventually(t, func() bool {
		env.Flush()

		return inp.Value() == "hello world"
	}, clipboardTimeout)
	if inputs != 1 {
		t.Errorf("input events = %d, want 1", inputs)
	}
	if seen == nil || seen.DefaultPrevented() {
		t.Error("the control must leave the paste event unprevented")
	}
	if got := seen.ClipboardData().GetData("text/plain"); got != "" {
		t.Errorf("clipboardData after dispatch = %q, want empty", got)
	}
}

func TestTextControl_PasteLeavesClipboardDataUntouched(t *testing.T) {
	env, inp := newInputEnv(t, "")
	env.MemoryClipboard().SeedText("a\r\nb\nc")

	var during string
	env.Document().AddEventListener(event.EventPaste, func(e event.Event) {
		during = e.(*event.ClipboardEvent).ClipboardData().GetData("text/plain")
	})

	press(env, "v")

	domtest.Eventually(t, func() bool {
		env.Flush()

		return inp.Value() == "abc"
	}, clipboardTimeout)
	if during != "a\r\nb\nc" {
		t.Errorf("clipboardData during paste = %q, want the original text", during)
	}
}

func TestPaste_FiresOnNonEditableTargetWithEmptyClipboard(t *testing.T) {
	env := termtest.New(t, termtest.Config{Width: 40, Height: 5})

	var seen *event.ClipboardEvent
	env.Document().AddEventListener(event.EventPaste, func(e event.Event) {
		seen = e.(*event.ClipboardEvent)
		data := seen.ClipboardData()
		data.SetData("text/plain", "ignored")
		if len(data.Types()) != 0 || data.GetData("text/plain") != "" {
			t.Errorf("empty clipboard exposed types %v", data.Types())
		}
		if e.Target() != env.Document().Body() {
			t.Errorf("target = %v, want the body", e.Target())
		}
	})

	press(env, "v")

	domtest.Eventually(t, func() bool { env.Flush(); return seen != nil }, clipboardTimeout)
	if seen.ClipboardData().Types() != nil {
		t.Error("types stay visible after dispatch")
	}
}

func TestPaste_ClipboardChangeDuringDispatchProtectsData(t *testing.T) {
	env := termtest.New(t, termtest.Config{Width: 40, Height: 5})
	board := env.MemoryClipboard()
	board.SeedText("before")

	var seen *event.ClipboardEvent
	var after string
	env.Document().AddEventListener(event.EventPaste, func(e event.Event) {
		seen = e.(*event.ClipboardEvent)
		board.SeedText("after")
		after = seen.ClipboardData().GetData("text/plain")
		if len(seen.ClipboardData().Types()) == 0 {
			t.Error("types must stay visible in protected mode")
		}
	})

	press(env, "v")

	domtest.Eventually(t, func() bool { env.Flush(); return seen != nil }, clipboardTimeout)
	if after != "" {
		t.Errorf("GetData after a clipboard change = %q, want empty", after)
	}
}

func TestSyntheticClipboardEventsAreInert(t *testing.T) {
	env, inp := newInputEnv(t, "hello world")
	inp.SetSelectionRange(0, 5)
	board := env.MemoryClipboard()
	board.SeedText("old")

	for _, typ := range []event.EventType{event.EventCopy, event.EventCut, event.EventPaste} {
		init := event.ClipboardEventInit{Bubbles: true, Cancelable: true}
		ev := event.NewClipboardEvent(typ, init)
		ev.ClipboardData().SetData("text/plain", "synthetic")
		inp.DispatchEvent(ev)
	}
	env.Flush()

	if got := inp.Value(); got != "hello world" {
		t.Errorf("Value = %q, want it unchanged", got)
	}
	if calls := board.Calls(); len(calls) != 0 {
		t.Errorf("synthetic events touched the clipboard: %v", calls)
	}
	if got := clipboardPlain(board); got != "old" {
		t.Errorf("clipboard = %q, want old", got)
	}
}

func TestKeydownPreventDefaultSuppressesClipboardShortcuts(t *testing.T) {
	env, inp := newInputEnv(t, "hello world")
	inp.SetSelectionRange(0, 5)
	board := env.MemoryClipboard()
	board.SeedText("old")

	env.Document().AddEventListener(event.EventKeyDown, func(e event.Event) { e.PreventDefault() })
	fired := 0
	for _, typ := range []event.EventType{event.EventCopy, event.EventCut, event.EventPaste} {
		env.Document().AddEventListener(typ, func(event.Event) { fired++ })
	}

	for _, letter := range []string{"c", "x", "v"} {
		press(env, letter)
	}
	env.Flush()

	if fired != 0 {
		t.Errorf("clipboard events fired %d times after a prevented keydown", fired)
	}
	if got := inp.Value(); got != "hello world" || len(board.Calls()) != 0 {
		t.Errorf("Value = %q with %d clipboard calls, want no effect", got, len(board.Calls()))
	}
}

func TestTextArea_Cut(t *testing.T) {
	env := termtest.New(t, termtest.Config{Width: 40, Height: 6})
	txa := element.TextArea("line 1\nline 2")
	env.Mount(txa)
	txa.Focus()
	txa.SetSelectionRange(0, 7)
	env.Flush()

	press(env, "x")

	waitForClipboard(t, env.MemoryClipboard(), "line 1\n")
	if got := txa.Value(); got != "line 2" {
		t.Errorf("Value after Cut = %q, want %q", got, "line 2")
	}
}
