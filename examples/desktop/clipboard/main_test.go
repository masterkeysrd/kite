package main

import (
	"errors"
	"slices"
	"testing"

	"github.com/masterkeysrd/kite/core/promise"
	"github.com/masterkeysrd/kite/desktop/desktoptest"
)

type fakeClipboard struct {
	calls   []string
	written string
	err     error
}

var _ clipboardService = (*fakeClipboard)(nil)

func (f *fakeClipboard) WriteText(text string) *promise.Promise[struct{}] {
	f.calls = append(f.calls, "copy")
	f.written = text
	return clipboardResult(struct{}{}, f.err)
}

func (f *fakeClipboard) ReadText() *promise.Promise[string] {
	f.calls = append(f.calls, "paste")
	return clipboardResult("From another app\nSecond line", f.err)
}

func (f *fakeClipboard) ListFormats() *promise.Promise[[]string] {
	f.calls = append(f.calls, "list")
	return clipboardResult([]string{"text/plain", "text/html"}, f.err)
}

func clipboardResult[T any](value T, err error) *promise.Promise[T] {
	if err != nil {
		return promise.RejectedPromise[T](err)
	}
	return promise.Resolved(value)
}

func click(t *testing.T, env *desktoptest.Environment, id string) {
	t.Helper()
	el := env.GetNodeByID(id)
	desktoptest.Expect(t, el).ToHaveID(id)
	r, ok := el.GetBoundingClientRect()
	if !ok || r.Size.Width <= 0 || r.Size.Height <= 0 {
		t.Fatalf("%s has no clickable bounds: %+v", id, r)
	}
	env.Click(r.Origin.X+r.Size.Width/2, r.Origin.Y+r.Size.Height/2)
}

func TestClipboardActions(t *testing.T) {
	fake := &fakeClipboard{}
	env := desktoptest.New(t, windowWidth, windowHeight)
	env.Render(App.Props(AppProps{Clipboard: fake}))
	status := func(want string) {
		t.Helper()
		desktoptest.Expect(t, env.GetNodeByID("status")).ToHaveTextContent(want)
	}

	status(ready)
	if len(fake.calls) != 0 {
		t.Fatalf("clipboard accessed at startup: %v", fake.calls)
	}
	click(t, env, "draft")
	env.Play("<End>", " Edited.")
	if len(fake.calls) != 0 {
		t.Fatalf("editing accessed the clipboard: %v", fake.calls)
	}

	click(t, env, "copy")
	status("Copied text to the clipboard.")
	if want := initialDraft + " Edited."; fake.written != want {
		t.Errorf("copied %q, want %q", fake.written, want)
	}

	click(t, env, "paste")
	status("Read text from the clipboard.")
	pasted := desktoptest.Expect(t, env.GetNodeByID("pasted"))
	pasted.ToHaveTextContent("From another app\nSecond line")
	draft := desktoptest.Expect(t, env.GetNodeByID("draft"))
	draft.ToHaveValue(initialDraft + " Edited.")

	click(t, env, "list")
	status("Updated the clipboard format list.")
	formats := desktoptest.Expect(t, env.GetNodeByID("formats"))
	formats.ToHaveTextContent("text/plain\ntext/html")
	if want := []string{"copy", "paste", "list"}; !slices.Equal(fake.calls, want) {
		t.Errorf("clipboard calls = %v, want %v", fake.calls, want)
	}
}

func TestClipboardActionFailures(t *testing.T) {
	for _, tc := range []struct{ id, action string }{
		{"copy", "Copy"},
		{"paste", "Paste"},
		{"list", "List formats"},
	} {
		t.Run(tc.id, func(t *testing.T) {
			fake := &fakeClipboard{err: errors.New("access denied")}
			env := desktoptest.New(t, windowWidth, windowHeight)
			env.Render(App.Props(AppProps{Clipboard: fake}))
			click(t, env, tc.id)

			status := desktoptest.Expect(t, env.GetNodeByID("status"))
			status.ToHaveTextContent(tc.action + " failed: access denied")
			pasted := desktoptest.Expect(t, env.GetNodeByID("pasted"))
			pasted.ToHaveTextContent(noText)
			formats := desktoptest.Expect(t, env.GetNodeByID("formats"))
			formats.ToHaveTextContent(noFormats)
			desktoptest.Expect(t, env.GetNodeByID(tc.id)).ToBeDisabled(false)
			if !slices.Equal(fake.calls, []string{tc.id}) {
				t.Errorf("clipboard calls = %v, want [%s]", fake.calls, tc.id)
			}
		})
	}
}
