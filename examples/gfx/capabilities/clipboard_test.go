package main

import (
	"context"
	"errors"
	"runtime"
	"slices"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/masterkeysrd/kite/core/clipboard"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/dom/domtest"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/promise"
	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/gfxtest"
	internaldom "github.com/masterkeysrd/kite/internal/dom"

	"github.com/masterkeysrd/kite/gfx/ui/uitest"
)

type fakeClipboard struct {
	calls   []string
	written string
	mimes   map[string][]byte
	err     error
}

var _ gfx.Clipboard = (*fakeClipboard)(nil)

func (f *fakeClipboard) WriteText(_ context.Context, text string) *promise.Void {
	f.calls = append(f.calls, "copy")
	f.written = text
	return clipboardResult(promise.None{}, f.err)
}

func (f *fakeClipboard) ReadText(_ context.Context) *promise.Promise[string] {
	f.calls = append(f.calls, "paste")
	return clipboardResult("From another app\nSecond line", f.err)
}

func (f *fakeClipboard) ListFormats(_ context.Context) *promise.Promise[[]string] {
	f.calls = append(f.calls, "list")
	if f.mimes != nil {
		return clipboardResult(clipboard.Item(f.mimes).Formats(), f.err)
	}

	return clipboardResult([]string{"text/plain", "text/html"}, f.err)
}

func (f *fakeClipboard) Write(_ context.Context, item clipboard.Item) *promise.Promise[[]string] {
	formats := item.Formats()
	f.calls = append(f.calls, "write:"+strings.Join(formats, ","))
	if f.err == nil {
		f.mimes = item.Clone()
	}

	return clipboardResult(formats, f.err)
}

func (f *fakeClipboard) Read(_ context.Context, mime string) *promise.Promise[[]byte] {
	f.calls = append(f.calls, "read:"+mime)
	var data []byte
	if f.mimes != nil {
		data = slices.Clone(f.mimes[mime])
	}
	return clipboardResult(data, f.err)
}

func clipboardResult[T any](value T, err error) *promise.Promise[T] {
	if err != nil {
		return promise.RejectedPromise[T](err)
	}
	return promise.Resolved(value)
}

type rectNode interface{ GetBoundingClientRect() (gfx.Rect, bool) }

func TestClipboardActions(t *testing.T) {
	synctest.Test(t, exerciseClipboardActions)
}

func exerciseClipboardActions(t *testing.T) {
	fake := &fakeClipboard{}
	env := gfxtest.New(t, gfxtest.Config{
		Headless: gfxtest.WindowConfig{
			Width:     mainWindowWidth,
			Height:    mainWindowHeight,
			Clipboard: fake,
		},
	})
	uitest.Mount(t, env, App.Props(AppProps{Store: newCapabilitiesStore()}))

	if env.GetNodeByID("overview-clipboard") == nil {
		t.Fatal("expected the clipboard overview card in the All tab")
	}
	env.User().Click(env.Screen().GetByID("nav-clipboard"))
	domtest.Expect(t, env.GetNodeByID("clip-provider-pill")).ToHaveExactTextContent("OS Clipboard")

	status := func(want string) {
		t.Helper()
		domtest.Expect(t, env.GetNodeByID("clip-status")).ToHaveExactTextContent(want)
	}

	status(clipboardReady)
	if len(fake.calls) != 0 {
		t.Fatalf("clipboard accessed at startup: %v", fake.calls)
	}
	env.User().Click(env.Screen().GetByID("clip-draft"))
	env.Play("<End>", " Edited.")
	if len(fake.calls) != 0 {
		t.Fatalf("editing accessed the clipboard: %v", fake.calls)
	}

	env.User().Click(env.Screen().GetByID("clip-copy"))
	synctest.Wait()
	env.Flush()
	status("Copied text to the clipboard.")
	if want := initialClipboardDraft + " Edited."; fake.written != want {
		t.Errorf("copied %q, want %q", fake.written, want)
	}
	domtest.Expect(t, env.Screen().GetByRole(dom.RoleLog, "Event log")).
		ToHaveTextContent("Clipboard: copied text")

	env.User().Click(env.Screen().GetByID("clip-paste"))
	synctest.Wait()
	env.Flush()
	status("Read text from the clipboard.")
	domtest.Expect(t, env.GetNodeByID("clip-pasted")).
		ToHaveExactTextContent("From another app\nSecond line")
	domtest.Expect(t, env.GetNodeByID("clip-draft")).ToHaveValue(initialClipboardDraft + " Edited.")

	env.User().Click(env.Screen().GetByID("clip-list"))
	synctest.Wait()
	env.Flush()
	status("Updated the clipboard format list.")
	domtest.Expect(t, env.GetNodeByID("clip-formats")).
		ToHaveExactTextContent("text/plain\ntext/html")
	if want := []string{"copy", "paste", "list"}; !slices.Equal(fake.calls, want) {
		t.Errorf("clipboard calls = %v, want %v", fake.calls, want)
	}
}

func TestClipboardActionFailures(t *testing.T) {
	for _, tc := range []struct{ id, call, action string }{
		{"clip-copy", "copy", "Copy"},
		{"clip-paste", "paste", "Paste"},
		{"clip-list", "list", "List formats"},
		{"clip-write-mime", "write:text/html,text/plain", "Write MIME"},
		{"clip-read-mime", "read:text/html", "Read MIME"},
	} {
		run := func(t *testing.T) {
			fake := &fakeClipboard{err: errors.New("access denied")}
			env := gfxtest.New(t, gfxtest.Config{
				Headless: gfxtest.WindowConfig{
					Width:     mainWindowWidth,
					Height:    mainWindowHeight,
					Clipboard: fake,
				},
			})
			uitest.Mount(t, env, App.Props(AppProps{Store: newCapabilitiesStore()}))
			env.User().Click(env.Screen().GetByID("nav-clipboard"))
			env.User().Click(env.Screen().GetByID(tc.id))
			synctest.Wait()
			env.Flush()

			domtest.Expect(t, env.GetNodeByID("clip-status")).
				ToHaveExactTextContent(tc.action + " failed: access denied")
			domtest.Expect(t, env.GetNodeByID("clip-pasted")).
				ToHaveExactTextContent(clipboardNoText)
			domtest.Expect(t, env.GetNodeByID("clip-formats")).
				ToHaveExactTextContent(clipboardNoFormats)
			domtest.Expect(t, env.GetNodeByID("clip-mime-output")).
				ToHaveExactTextContent(clipboardNoMIMEData)
			domtest.Expect(t, env.GetNodeByID(tc.id)).ToBeDisabled(false)
			if !slices.Equal(fake.calls, []string{tc.call}) {
				t.Errorf("clipboard calls = %v, want [%s]", fake.calls, tc.call)
			}
			domtest.Expect(t, env.Screen().GetByRole(dom.RoleLog, "Event log")).
				ToHaveTextContent(tc.action + " failed: access denied")
		}
		t.Run(tc.id, func(t *testing.T) { synctest.Test(t, run) })
	}
}

func TestClipboardMIMEAndPasteInspection(t *testing.T) {
	synctest.Test(t, exerciseClipboardMIMEAndPasteInspection)
}

func exerciseClipboardMIMEAndPasteInspection(t *testing.T) {
	fake := &fakeClipboard{
		mimes: map[string][]byte{
			"image/png": {0x89, 0x50, 0x4e, 0x47},
		},
	}
	env := gfxtest.New(t, gfxtest.Config{
		Headless: gfxtest.WindowConfig{
			Width:     mainWindowWidth,
			Height:    mainWindowHeight,
			Clipboard: fake,
		},
	})
	uitest.Mount(t, env, App.Props(AppProps{Store: newCapabilitiesStore()}))
	env.User().Click(env.Screen().GetByID("nav-clipboard"))

	// Select JSON preset -> updates fields without touching clipboard.
	env.User().Click(env.Screen().GetByID("clip-preset-json"))
	domtest.Expect(t, env.GetNodeByID("clip-mime")).ToHaveValue("application/json")
	if len(fake.calls) != 0 {
		t.Fatalf("preset selection accessed clipboard: %v", fake.calls)
	}

	env.User().Click(env.Screen().GetByID("clip-write-mime"))
	synctest.Wait()
	env.Flush()
	domtest.Expect(t, env.GetNodeByID("clip-status")).
		ToHaveExactTextContent("Wrote application/json to the clipboard.")
	if got := string(fake.mimes["application/json"]); got != `{"framework":"kite","port":"gfx"}` {
		t.Fatalf("written MIME payload = %q", got)
	}

	env.User().Click(env.Screen().GetByID("clip-read-mime"))
	synctest.Wait()
	env.Flush()
	domtest.Expect(t, env.GetNodeByID("clip-status")).
		ToHaveExactTextContent("Read application/json from the clipboard.")
	domtest.Expect(t, env.Screen().GetByID("clip-mime-output")).
		ToHaveTextContent(`{"framework":"kite","port":"gfx"}`)

	if _, ok := fake.mimes["image/png"]; ok {
		t.Fatal("write retained the last item's image")
	}
	fake.mimes = clipboard.Item{"image/png": {0x89, 0x50, 0x4e, 0x47}}

	// Binary MIME read formats byte count and hex preview.
	env.User().Click(env.Screen().GetByID("clip-preset-png"))
	env.User().Click(env.Screen().GetByID("clip-read-mime"))
	synctest.Wait()
	env.Flush()
	domtest.Expect(t, env.Screen().GetByID("clip-mime-output")).
		ToHaveTextContent("image/png (4 binary bytes): 89504e47")

	// Interactive paste shortcut into paste inspector input.
	fake.mimes = clipboard.Item{
		"text/plain": []byte("From another app\nSecond line"),
		"text/html":  []byte("<b>From another app</b>"),
	}
	env.User().Click(env.Screen().GetByID("clip-paste-target"))
	pasteKey := "<Ctrl+v>"
	if runtime.GOOS == "darwin" {
		pasteKey = "<Cmd+v>"
	}
	env.Play(pasteKey)
	env.Flush()
	domtest.Expect(t, env.Screen().GetByID("clip-paste-event")).ToHaveTextContent("text/plain")
	domtest.Expect(t, env.Screen().GetByID("clip-paste-event")).ToHaveTextContent("text/html")
	domtest.Expect(t, env.Screen().GetByID("clip-paste-event")).
		ToHaveTextContent("From another app")
	domtest.Expect(t, env.Screen().GetByRole(dom.RoleLog, "Event log")).
		ToHaveTextContent("Clipboard: paste event")

	fake.mimes = clipboard.Item{"image/png": {0x89, 0x50, 0x4e, 0x47}}
	env.Play(pasteKey)
	env.Flush()
	domtest.Expect(t, env.Screen().GetByID("clip-paste-event")).
		ToHaveTextContent("image/png (4 binary bytes): 89504e47")

	// Multi-MIME ClipboardEvent inspection.
	pasteEv := event.NewClipboardEvent(event.EventPaste, event.ClipboardPaste)
	pasteEv.Item["text/html"] = []byte("<b>Rich</b>")
	pasteEv.SetText("Rich")
	internaldom.NewDispatcher().Dispatch(pasteEv, []event.EventTarget{
		env.Window.Document(),
		env.GetNodeByID("clip-paste-target"),
	})
	env.Flush()
	domtest.Expect(t, env.Screen().GetByID("clip-paste-event")).
		ToHaveTextContent("text/html (11 B)")
	domtest.Expect(t, env.Screen().GetByID("clip-paste-event")).
		ToHaveTextContent("text/plain (4 B)")
}

func TestClipboardUnavailableHost(t *testing.T) {
	synctest.Test(t, exerciseClipboardUnavailableHost)
}

func exerciseClipboardUnavailableHost(t *testing.T) {
	env := gfxtest.New(t, gfxtest.Config{
		Headless: gfxtest.WindowConfig{Width: mainWindowWidth, Height: mainWindowHeight},
	})
	uitest.Mount(t, env, App.Props(AppProps{Store: newCapabilitiesStore()}))
	env.User().Click(env.Screen().GetByID("nav-clipboard"))

	domtest.Expect(t, env.GetNodeByID("clip-provider-pill")).ToHaveExactTextContent("Unavailable")
	env.User().Click(env.Screen().GetByID("clip-copy"))
	synctest.Wait()
	env.Flush()
	domtest.Expect(t, env.GetNodeByID("clip-status")).
		ToHaveExactTextContent("Clipboard provider unavailable on this host.")
	domtest.Expect(t, env.Screen().GetByRole(dom.RoleLog, "Event log")).
		ToHaveTextContent("Clipboard provider unavailable on this host.")
}

func TestClipboardLongPasteDoesNotExpandCard(t *testing.T) {
	env := gfxtest.New(t, gfxtest.Config{
		Headless: gfxtest.WindowConfig{Width: mainWindowWidth, Height: mainWindowHeight},
	})
	uitest.Mount(t, env, App.Props(AppProps{Store: newCapabilitiesStore()}))
	env.User().Click(env.Screen().GetByID("nav-clipboard"))

	cardBefore, ok := env.GetNodeByID("card-clipboard").(rectNode)
	if !ok {
		t.Fatal("card-clipboard missing GetBoundingClientRect")
	}
	beforeRect, ok := cardBefore.GetBoundingClientRect()
	if !ok {
		t.Fatal("missing initial bounds for card-clipboard")
	}
	mimeBefore, _ := env.GetNodeByID("card-clipboard-mime").(rectNode).GetBoundingClientRect()

	// Type a very long string into clip-draft inside the tab's 2-column grid.
	env.User().Click(env.Screen().GetByID("clip-draft"))
	env.Play("<End>", " repeating long pasted text to verify the card never expands "+
		"past its 1fr grid track repeating long pasted text again and again.")
	env.Flush()

	afterRect, _ := cardBefore.GetBoundingClientRect()
	mimeAfter, _ := env.GetNodeByID("card-clipboard-mime").(rectNode).GetBoundingClientRect()

	if afterRect.Size.Width != beforeRect.Size.Width {
		t.Fatalf(
			"card-clipboard width grew from %.1f to %.1f after long text entry",
			beforeRect.Size.Width,
			afterRect.Size.Width,
		)
	}
	if mimeAfter.Size.Width != mimeBefore.Size.Width ||
		mimeAfter.Origin.X != mimeBefore.Origin.X {
		t.Fatalf("card-clipboard-mime shifted/resized from %+v to %+v", mimeBefore, mimeAfter)
	}
}
