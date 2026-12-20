package engine

import (
	"context"
	"testing"

	"github.com/masterkeysrd/kite/core/clipboard"
	"github.com/masterkeysrd/kite/core/datatransfer"
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
)

// clipboardFixture is a document whose text node holds a selection.
type clipboardFixture struct {
	doc   *internaldom.Document
	board *clipboard.Memory
	text  dom.TextNode
}

func newClipboardFixture(t testing.TB, selection bool) clipboardFixture {
	t.Helper()

	doc := internaldom.NewDocument()
	text := doc.CreateTextNode("Hello Clipboard")
	doc.Body().AppendChild(text)

	if selection {
		if err := doc.Selection().SetBaseAndExtent(text, 6, text, 15); err != nil {
			t.Fatal(err)
		}
	}

	return clipboardFixture{doc: doc, board: new(clipboard.Memory), text: text}
}

// run fires one action with no loop, so every step completes in place.
func (f clipboardFixture) run(action event.EventType) {
	RunClipboardAction(ClipboardAction{
		Document: f.doc,
		Provider: f.board,
		Type:     action,
	})
}

func (f clipboardFixture) plain() string {
	items := f.board.RawItems()
	if len(items) == 0 {
		return ""
	}

	return string(items[0]["text/plain"])
}

func TestClipboardCopyDefault(t *testing.T) {
	for _, tc := range []struct {
		action event.EventType
		want   string
	}{
		{action: event.EventCopy, want: "Clipboard"},
		{action: event.EventCut},
	} {
		t.Run(string(tc.action), func(t *testing.T) {
			f := newClipboardFixture(t, true)
			seen := f.observe(t, tc.action)

			f.run(tc.action)

			if *seen == nil {
				t.Fatal("event did not fire")
			}
			if (*seen).DefaultPrevented() {
				t.Error("DefaultPrevented() = true without an author listener")
			}
			if got := f.plain(); got != tc.want {
				t.Errorf("clipboard = %q, want %q", got, tc.want)
			}

			data := (*seen).ClipboardData()
			data.SetData("text/plain", "late")
			if got := data.GetData("text/plain"); got != "" {
				t.Errorf("data after dispatch = %q, want empty", got)
			}
			if f.text.Data() != "Hello Clipboard" {
				t.Errorf("document text changed to %q", f.text.Data())
			}
		})
	}
}

// observe records the host event of type action and checks its flags.
func (f clipboardFixture) observe(
	t *testing.T,
	action event.EventType,
) **event.ClipboardEvent {
	t.Helper()

	seen := new(*event.ClipboardEvent)
	f.doc.AddEventListener(action, func(e event.Event) {
		*seen, _ = e.(*event.ClipboardEvent)
		if len((*seen).ClipboardData().Types()) != 0 {
			t.Errorf("types = %v, want empty", (*seen).ClipboardData().Types())
		}
		if !e.IsTrusted() || !e.Bubbles() || !e.Cancelable() || !e.Composed() {
			t.Error("host event must be trusted, bubbling, cancelable and composed")
		}
		if e.Target() != f.doc.Body() {
			t.Errorf("target = %v, want the body", e.Target())
		}
	})

	return seen
}

func TestClipboardPreventedWrites(t *testing.T) {
	seed := map[string][]byte{"text/plain": []byte("old")}

	for _, tc := range []struct {
		name  string
		write func(*datatransfer.DataTransfer)
		want  string
	}{
		{name: "prevent alone leaves the clipboard", want: "old"},
		{
			name:  "set data replaces the clipboard",
			write: func(d *datatransfer.DataTransfer) { d.SetData("text/plain", "custom") },
			want:  "custom",
		},
		{
			name:  "clear all empties the clipboard",
			write: func(d *datatransfer.DataTransfer) { d.ClearData("") },
			want:  "",
		},
		{
			name:  "clearing one type keeps the clipboard",
			write: func(d *datatransfer.DataTransfer) { d.ClearData("text/html") },
			want:  "old",
		},
	} {
		for _, action := range []event.EventType{event.EventCopy, event.EventCut} {
			t.Run(tc.name+"/"+string(action), func(t *testing.T) {
				f := newClipboardFixture(t, true)
				f.board.Seed(seed)
				f.doc.AddEventListener(action, func(e event.Event) {
					if tc.write != nil {
						tc.write(e.(*event.ClipboardEvent).ClipboardData())
					}
					e.PreventDefault()
				})

				f.run(action)

				if got := f.plain(); got != tc.want {
					t.Errorf("clipboard = %q, want %q", got, tc.want)
				}
			})
		}
	}
}

func TestClipboardListenerSelectionEditIsCopied(t *testing.T) {
	f := newClipboardFixture(t, true)
	f.doc.AddEventListener(event.EventCopy, func(event.Event) {
		if err := f.doc.Selection().SetBaseAndExtent(f.text, 0, f.text, 5); err != nil {
			t.Error(err)
		}
	})

	f.run(event.EventCopy)

	if got := f.plain(); got != "Hello" {
		t.Errorf("clipboard = %q, want the selection after listeners ran", got)
	}
}

func TestClipboardCopyWithoutSelectionKeepsClipboard(t *testing.T) {
	f := newClipboardFixture(t, false)
	f.board.SeedText("old")

	f.run(event.EventCopy)

	if got := f.plain(); got != "old" {
		t.Errorf("clipboard = %q, want it unchanged", got)
	}
}

func TestClipboardActionWithoutProvider(t *testing.T) {
	for _, action := range []event.EventType{event.EventCopy, event.EventCut, event.EventPaste} {
		t.Run(string(action), func(t *testing.T) {
			f := newClipboardFixture(t, true)
			fired := 0
			f.doc.AddEventListener(action, func(event.Event) { fired++ })

			RunClipboardAction(ClipboardAction{Document: f.doc, Type: action})

			if fired != 1 {
				t.Errorf("deliveries = %d, want 1", fired)
			}
		})
	}
}

func TestClipboardPasteFiresReadOnly(t *testing.T) {
	for _, tc := range []struct {
		name   string
		seed   map[string][]byte
		raw    string
		hasRaw bool
		want   string
		types  []string
	}{
		{name: "empty clipboard"},
		{
			name:  "system clipboard",
			seed:  map[string][]byte{"text/plain": []byte("hi"), "text/html": []byte("<b>hi</b>")},
			want:  "hi",
			types: []string{"text/plain", "text/html"},
		},
		{
			name:   "raw text",
			raw:    "pasted",
			hasRaw: true,
			want:   "pasted",
			types:  []string{"text/plain"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newClipboardFixture(t, false)
			if tc.seed != nil {
				f.board.Seed(tc.seed)
			}

			var seen *event.ClipboardEvent
			f.doc.AddEventListener(event.EventPaste, func(e event.Event) {
				seen = e.(*event.ClipboardEvent)
				data := seen.ClipboardData()
				if got := data.GetData("text/plain"); got != tc.want {
					t.Errorf("GetData() = %q, want %q", got, tc.want)
				}
				if len(data.Types()) != len(tc.types) {
					t.Errorf("Types() = %v, want %v", data.Types(), tc.types)
				}

				data.SetData("text/plain", "changed")
				if got := data.GetData("text/plain"); got != tc.want {
					t.Errorf("SetData changed the read-only data to %q", got)
				}
			})

			RunClipboardAction(ClipboardAction{
				Document:   f.doc,
				Provider:   f.board,
				Type:       event.EventPaste,
				RawText:    tc.raw,
				HasRawText: tc.hasRaw,
			})

			if seen == nil {
				t.Fatal("paste did not fire")
			}
			if got := seen.ClipboardData().GetData("text/plain"); got != "" {
				t.Errorf("data after dispatch = %q, want empty", got)
			}
			if got := seen.ClipboardData().Types(); got != nil {
				t.Errorf("types after dispatch = %v, want none", got)
			}
		})
	}
}

func TestClipboardPasteProtectedWhenClipboardChanges(t *testing.T) {
	f := newClipboardFixture(t, false)
	f.board.SeedText("before")

	var during string
	f.doc.AddEventListener(event.EventPaste, func(e event.Event) {
		data := e.(*event.ClipboardEvent).ClipboardData()
		if got := data.GetData("text/plain"); got != "before" {
			t.Errorf("GetData() before the change = %q, want %q", got, "before")
		}

		f.board.SeedText("after")

		during = data.GetData("text/plain")
		if len(data.Types()) == 0 {
			t.Error("types must stay visible in protected mode")
		}
	})

	f.run(event.EventPaste)

	if during != "" {
		t.Errorf("GetData() after the change = %q, want empty", during)
	}
}

func TestClipboardCopyWritesHTML(t *testing.T) {
	bold := func(dom.Node) CopyStyle { return CopyStyle{Bold: true} }

	for _, tc := range []struct {
		name     string
		styleOf  func(dom.Node) CopyStyle
		wantHTML string
	}{
		{
			name:     "styled selection",
			styleOf:  bold,
			wantHTML: `<span style="font-weight:700">Clipboard</span>`,
		},
		{name: "no style callback"},
		{
			name:    "plain text",
			styleOf: func(dom.Node) CopyStyle { return CopyStyle{} },
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newClipboardFixture(t, true)

			RunClipboardAction(ClipboardAction{
				Document: f.doc,
				Provider: f.board,
				Type:     event.EventCopy,
				StyleOf:  tc.styleOf,
			})

			items := f.board.RawItems()
			if len(items) != 1 {
				t.Fatalf("items = %d, want one", len(items))
			}
			if got := string(items[0]["text/plain"]); got != "Clipboard" {
				t.Errorf("text/plain = %q, want %q", got, "Clipboard")
			}

			gotHTML, hasHTML := items[0]["text/html"]
			if hasHTML != (tc.wantHTML != "") || string(gotHTML) != tc.wantHTML {
				t.Errorf("text/html = %q (present %v), want %q", gotHTML, hasHTML, tc.wantHTML)
			}
		})
	}
}

// htmlRejectingProvider refuses text/html like the terminal's OSC 52 proxy.
type htmlRejectingProvider struct {
	*clipboard.Memory
	writes [][]string
}

func (p *htmlRejectingProvider) Write(ctx context.Context, items []clipboard.WriteItem) error {
	var mimes []string

	for _, item := range items {
		for _, rep := range item.Representations {
			mimes = append(mimes, rep.MIME)
		}
	}

	p.writes = append(p.writes, mimes)

	for _, mime := range mimes {
		if mime != "text/plain" {
			return dom.NotAllowedError
		}
	}

	return p.Memory.Write(ctx, items)
}

func TestClipboardCopyFallsBackToPlainWhenHTMLRejected(t *testing.T) {
	bold := func(dom.Node) CopyStyle { return CopyStyle{Bold: true} }
	f := newClipboardFixture(t, true)
	provider := &htmlRejectingProvider{Memory: f.board}

	changed := 0

	RunClipboardAction(ClipboardAction{
		Document: f.doc,
		Provider: provider,
		Type:     event.EventCopy,
		StyleOf:  bold,
		Changed:  func() { changed++ },
	})

	if got := f.plain(); got != "Clipboard" {
		t.Errorf("text/plain = %q, want %q", got, "Clipboard")
	}
	if len(provider.writes) != 2 || len(provider.writes[1]) != 1 {
		t.Errorf("writes = %v, want a rich write then a plain-only write", provider.writes)
	}
	if changed != 1 {
		t.Errorf("Changed calls = %d, want 1", changed)
	}
}

func TestClipboardQueueKeepsOrder(t *testing.T) {
	var queue ClipboardQueue
	var got []int

	for i := range 3 {
		queue.submit(nil, func(context.Context) { got = append(got, i) })
	}

	if len(got) != 3 || got[0] != 0 || got[1] != 1 || got[2] != 2 {
		t.Errorf("order = %v, want [0 1 2]", got)
	}
}

func BenchmarkClipboardEventCopyDispatch(b *testing.B) {
	f := newClipboardFixture(b, true)

	f.doc.AddEventListener(event.EventCopy, func(e event.Event) {
		if ce, ok := e.(*event.ClipboardEvent); ok {
			ce.ClipboardData().SetData("text/plain", "bench")
		}
	})

	b.ReportAllocs()

	for b.Loop() {
		f.run(event.EventCopy)
	}
}
