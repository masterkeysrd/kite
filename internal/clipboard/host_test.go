package clipboard_test

import (
	"context"
	"errors"
	"slices"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/masterkeysrd/kite/core/blob"
	coreclip "github.com/masterkeysrd/kite/core/clipboard"
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/promise"
	"github.com/masterkeysrd/kite/internal/clipboard"
)

// fakeLoop is a scheduler that runs everything inline, or on goroutines when
// async is set.
type fakeLoop struct {
	async bool
	wg    sync.WaitGroup
}

func (l *fakeLoop) RunBackground(fn func(context.Context)) bool {
	if !l.async {
		fn(context.Background())

		return true
	}

	l.wg.Go(func() {
		fn(context.Background())
	})

	return true
}

func (l *fakeLoop) Spawn(fn func(context.Context)) bool { return l.RunBackground(fn) }
func (l *fakeLoop) IsStopped() bool                     { return false }
func (l *fakeLoop) QueueMicrotask(fn func())            { fn() }
func (l *fakeLoop) QueueMacrotask(fn func())            { fn() }

// gatedProvider holds payload reads until the gate opens and counts them.
type gatedProvider struct {
	*coreclip.Memory
	gate  chan struct{}
	reads atomic.Int32
}

func (g *gatedProvider) ReadRepresentation(
	ctx context.Context,
	itemIndex int,
	mime string,
	isCustom bool,
) ([]byte, error) {
	g.reads.Add(1)
	<-g.gate

	return g.Memory.ReadRepresentation(ctx, itemIndex, mime, isCustom)
}

func newHost(provider coreclip.Provider) *clipboard.Host {
	return clipboard.NewHost(clipboard.HostConfig{Provider: provider, Loop: new(fakeLoop)})
}

func await[T any](t *testing.T, p *promise.Promise[T]) (T, error) {
	t.Helper()

	return p.Await(context.Background())
}

func countCalls(calls []coreclip.Call, op coreclip.Operation) int {
	n := 0
	for _, call := range calls {
		if call.Op == op {
			n++
		}
	}

	return n
}

func TestHostReadIsLazy(t *testing.T) {
	memory := coreclip.NewMemory(coreclip.AllFormats)
	memory.Seed(
		map[string][]byte{"text/plain": []byte("hello"), "image/png": {1, 2, 3}},
		map[string][]byte{"text/html": []byte("<b>x</b>"), "web text/x-a": []byte("a")},
	)
	host := newHost(memory)

	items, err := await(t, host.Read())
	if err != nil {
		t.Fatalf("Read() error = %v", err)
	}

	if len(items) != 2 {
		t.Fatalf("Read() returned %d items, want 2", len(items))
	}

	want0 := []string{"image/png", "text/plain"}
	if got := items[0].Types(); !slices.Equal(got, want0) {
		t.Errorf("items[0].Types() = %v, want %v", got, want0)
	}

	want1 := []string{"text/html", "web text/x-a"}
	if got := items[1].Types(); !slices.Equal(got, want1) {
		t.Errorf("items[1].Types() = %v, want %v", got, want1)
	}

	if n := countCalls(memory.Calls(), coreclip.OpReadRepresentation); n != 0 {
		t.Fatalf("Read() fetched %d payloads, want 0", n)
	}

	got, err := await(t, items[1].GetType("web text/x-a"))
	if err != nil {
		t.Fatalf("GetType() error = %v", err)
	}

	data, _ := got.Bytes()
	if string(data) != "a" || got.Type() != "text/x-a" {
		t.Errorf("GetType() = %q %q, want %q %q", got.Type(), data, "text/x-a", "a")
	}

	want := coreclip.Call{Op: coreclip.OpReadRepresentation, MIME: "web text/x-a"}
	if n := countCalls(memory.Calls(), coreclip.OpReadRepresentation); n != 1 {
		t.Errorf("GetType() fetched %d payloads (%v), want 1 like %v", n, memory.Calls(), want)
	}
}

func TestHostReadUnsanitized(t *testing.T) {
	tests := []struct {
		name        string
		unsanitized []string
		want        error
	}{
		{name: "none"},
		{name: "html", unsanitized: []string{"text/html"}},
		{name: "html uppercase", unsanitized: []string{"TEXT/HTML"}},
		{name: "png", unsanitized: []string{"image/png"}, want: dom.NotAllowedError},
		{name: "plain", unsanitized: []string{"text/plain"}, want: dom.NotAllowedError},
		{name: "custom html", unsanitized: []string{"web text/html"}, want: dom.NotAllowedError},
		{name: "invalid", unsanitized: []string{"nonsense"}, want: dom.NotAllowedError},
		{
			name:        "mixed",
			unsanitized: []string{"text/html", "image/png"},
			want:        dom.NotAllowedError,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			memory := coreclip.NewMemory(coreclip.AllFormats)
			memory.SeedText("x")
			host := newHost(memory)

			_, err := await(t, host.ReadWith(coreclip.ReadOptions{Unsanitized: tc.unsanitized}))
			if !errors.Is(err, tc.want) {
				t.Errorf("Read() error = %v, want %v", err, tc.want)
			}

			if tc.want != nil && len(memory.Calls()) != 0 {
				t.Errorf("rejected Read() touched the provider: %v", memory.Calls())
			}
		})
	}
}

func TestHostReadEmptyClipboard(t *testing.T) {
	host := newHost(coreclip.NewMemory(coreclip.AllFormats))

	items, err := await(t, host.Read())
	if err != nil || len(items) != 0 {
		t.Errorf("Read() = %v, %v; want no items", items, err)
	}
}

func TestHostReadPropagatesProviderError(t *testing.T) {
	failure := errors.New("denied")
	memory := coreclip.NewMemory(coreclip.AllFormats)
	memory.Fail(coreclip.OpSnapshot, "", failure)
	host := newHost(memory)

	if _, err := await(t, host.Read()); !errors.Is(err, failure) {
		t.Errorf("Read() error = %v, want %v", err, failure)
	}
}

func TestItemGetTypeSharesConcurrentReads(t *testing.T) {
	memory := coreclip.NewMemory(coreclip.AllFormats)
	memory.Seed(map[string][]byte{"image/png": {9, 9}, "text/plain": []byte("t")})
	provider := &gatedProvider{Memory: memory, gate: make(chan struct{})}
	loop := &fakeLoop{async: true}
	host := clipboard.NewHost(clipboard.HostConfig{Provider: provider, Loop: loop})

	items, err := await(t, host.Read())
	if err != nil {
		t.Fatalf("Read() error = %v", err)
	}

	first := items[0].GetType("image/png")
	second := items[0].GetType("image/png")
	if first != second {
		t.Error("concurrent GetType() calls returned different promises")
	}

	close(provider.gate)

	for _, p := range []*promise.Promise[*blob.Blob]{first, second} {
		got, err := await(t, p)
		if err != nil {
			t.Fatalf("GetType() error = %v", err)
		}

		if data, _ := got.Bytes(); !slices.Equal(data, []byte{9, 9}) {
			t.Errorf("GetType() = %v, want [9 9]", data)
		}
	}

	third, _ := await(t, items[0].GetType("image/png"))
	loop.wg.Wait()

	if third == nil || provider.reads.Load() != 1 {
		t.Errorf("provider reads = %d, want 1", provider.reads.Load())
	}
}

func TestItemGetTypeRejectsStaleItem(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*coreclip.Memory)
	}{
		{name: "seed", mutate: func(m *coreclip.Memory) { m.SeedText("new") }},
		{
			name: "write",
			mutate: func(m *coreclip.Memory) {
				_ = m.Write(context.Background(), []coreclip.WriteItem{})
			},
		},
		{name: "clear", mutate: func(m *coreclip.Memory) { _ = m.Clear(context.Background()) }},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			memory := coreclip.NewMemory(coreclip.AllFormats)
			memory.Seed(map[string][]byte{"text/plain": []byte("old"), "image/png": {1}})
			host := newHost(memory)

			items, err := await(t, host.Read())
			if err != nil {
				t.Fatalf("Read() error = %v", err)
			}

			cached, err := await(t, items[0].GetType("text/plain"))
			if err != nil {
				t.Fatalf("GetType() before the change error = %v", err)
			}

			if text, _ := cached.Text(); text != "old" {
				t.Fatalf("GetType() before the change = %q, want old", text)
			}

			tc.mutate(memory)

			for _, mime := range []string{"text/plain", "image/png"} {
				_, err := await(t, items[0].GetType(mime))
				if !errors.Is(err, dom.InvalidStateError) {
					t.Errorf("GetType(%q) error = %v, want InvalidStateError", mime, err)
				}
			}
		})
	}
}

func TestItemGetTypeRejectsChangeDuringRead(t *testing.T) {
	memory := coreclip.NewMemory(coreclip.AllFormats)
	memory.Seed(map[string][]byte{"text/plain": []byte("old")})
	provider := &gatedProvider{Memory: memory, gate: make(chan struct{})}
	loop := &fakeLoop{async: true}
	host := clipboard.NewHost(clipboard.HostConfig{Provider: provider, Loop: loop})

	items, err := await(t, host.Read())
	if err != nil {
		t.Fatalf("Read() error = %v", err)
	}

	pending := items[0].GetType("text/plain")
	memory.SeedText("new")
	close(provider.gate)

	if _, err := await(t, pending); !errors.Is(err, dom.InvalidStateError) {
		t.Errorf("GetType() error = %v, want InvalidStateError", err)
	}

	loop.wg.Wait()
}

func TestItemGetTypeMissingAndInvalid(t *testing.T) {
	memory := coreclip.NewMemory(coreclip.AllFormats)
	memory.SeedText("x")
	host := newHost(memory)

	items, _ := await(t, host.Read())

	tests := []struct {
		mime string
		want error
	}{
		{mime: "image/png", want: dom.NotFoundError},
		{mime: "web text/plain", want: dom.NotFoundError},
		{mime: "bad", want: dom.TypeError},
	}
	for _, tc := range tests {
		_, err := await(t, items[0].GetType(tc.mime))
		if !errors.Is(err, tc.want) {
			t.Errorf("GetType(%q) error = %v, want %v", tc.mime, err, tc.want)
		}
	}

	if n := countCalls(memory.Calls(), coreclip.OpReadRepresentation); n != 0 {
		t.Errorf("rejected GetType() fetched %d payloads", n)
	}
}

func TestItemGetTypeRetriesAfterProviderFailure(t *testing.T) {
	failure := errors.New("transient")
	memory := coreclip.NewMemory(coreclip.AllFormats)
	memory.SeedText("x")
	host := newHost(memory)

	items, _ := await(t, host.Read())

	memory.Fail(coreclip.OpReadRepresentation, "text/plain", failure)

	if _, err := await(t, items[0].GetType("text/plain")); !errors.Is(err, failure) {
		t.Fatalf("GetType() error = %v, want %v", err, failure)
	}

	memory.Fail(coreclip.OpReadRepresentation, "text/plain", nil)

	got, err := await(t, items[0].GetType("text/plain"))
	if err != nil {
		t.Fatalf("GetType() retry error = %v", err)
	}

	if text, _ := got.Text(); text != "x" {
		t.Errorf("GetType() retry = %q, want x", text)
	}
}

func TestHostReadText(t *testing.T) {
	tests := []struct {
		name  string
		seed  []map[string][]byte
		want  string
		wantE error
	}{
		{
			name: "plain",
			seed: []map[string][]byte{{"text/plain": []byte("hello")}},
			want: "hello",
		},
		{
			name: "empty plain",
			seed: []map[string][]byte{{"text/plain": nil}},
		},
		{
			name: "first item with plain",
			seed: []map[string][]byte{
				{"image/png": {1}},
				{"text/plain": []byte("second")},
			},
			want: "second",
		},
		{
			name:  "absent",
			seed:  []map[string][]byte{{"text/html": []byte("<b>x</b>")}},
			wantE: dom.NotFoundError,
		},
		{
			name:  "custom plain is not plain",
			seed:  []map[string][]byte{{"web text/plain": []byte("x")}},
			wantE: dom.NotFoundError,
		},
		{name: "empty clipboard", wantE: dom.NotFoundError},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			memory := coreclip.NewMemory(coreclip.AllFormats)
			memory.Seed(tc.seed...)
			host := newHost(memory)

			got, err := await(t, host.ReadText())
			if !errors.Is(err, tc.wantE) || got != tc.want {
				t.Errorf("ReadText() = %q, %v; want %q, %v", got, err, tc.want, tc.wantE)
			}
		})
	}
}

func TestHostWriteText(t *testing.T) {
	memory := coreclip.NewMemory(coreclip.AllFormats)
	host := newHost(memory)

	if _, err := await(t, host.WriteText("héllo")); err != nil {
		t.Fatalf("WriteText() error = %v", err)
	}

	want := []map[string][]byte{{"text/plain": []byte("héllo")}}
	if got := memory.RawItems(); len(got) != 1 || string(got[0]["text/plain"]) != "héllo" {
		t.Errorf("RawItems() = %v, want %v", got, want)
	}

	if _, err := await(t, host.WriteText("")); err != nil {
		t.Fatalf("WriteText(\"\") error = %v", err)
	}

	if got := memory.RawItems(); len(got) != 1 || len(got[0]["text/plain"]) != 0 {
		t.Errorf("RawItems() = %v after writing empty text", got)
	}
}

func TestHostWriteRoundTrip(t *testing.T) {
	memory := coreclip.NewMemory(coreclip.AllFormats)
	host := newHost(memory)

	item, err := coreclip.NewItemWithOptions(map[string]coreclip.ItemData{
		"text/plain":    coreclip.StringData("t"),
		"text/html":     coreclip.PromiseStringData(promise.Resolved("<b>t</b>")),
		"image/png":     coreclip.BlobData(blob.FromBytes([]byte{7}, "image/png")),
		"web text/x-me": coreclip.StringData("mine"),
	}, coreclip.ItemOptions{PresentationStyle: coreclip.PresentationAttachment})
	if err != nil {
		t.Fatalf("NewItem() error = %v", err)
	}

	if _, err := await(t, host.Write(item)); err != nil {
		t.Fatalf("Write() error = %v", err)
	}

	raw := memory.RawItems()
	if len(raw) != 1 {
		t.Fatalf("RawItems() = %v, want one item", raw)
	}

	wants := map[string]string{
		"text/plain":    "t",
		"text/html":     "<b>t</b>",
		"image/png":     "\x07",
		"web text/x-me": "mine",
	}
	for mime, want := range wants {
		if got := string(raw[0][mime]); got != want {
			t.Errorf("stored %q = %q, want %q", mime, got, want)
		}
	}

	_, infos, _ := memory.Snapshot(context.Background())
	if infos[0].PresentationStyle != coreclip.PresentationAttachment {
		t.Errorf("stored style = %q, want attachment", infos[0].PresentationStyle)
	}

	read, err := await(t, host.Read())
	if err != nil || len(read) != 1 {
		t.Fatalf("Read() = %v, %v", read, err)
	}

	if read[0].PresentationStyle() != coreclip.PresentationAttachment {
		t.Errorf("Read() style = %q, want attachment", read[0].PresentationStyle())
	}
}

func TestHostWriteRejects(t *testing.T) {
	failure := errors.New("producer failed")
	rejected, resolve := promise.Deferred[string](context.Background())
	resolve("", failure)

	build := func(items map[string]coreclip.ItemData) coreclip.Item {
		item, err := coreclip.NewItem(items)
		if err != nil {
			t.Fatalf("NewItem() error = %v", err)
		}

		return item
	}

	tests := []struct {
		name  string
		items []coreclip.Item
	}{
		{
			name: "unsupported type",
			items: []coreclip.Item{
				build(map[string]coreclip.ItemData{"text/css": coreclip.StringData("a{}")}),
			},
		},
		{
			name: "one unsupported among valid items",
			items: []coreclip.Item{
				build(map[string]coreclip.ItemData{"text/plain": coreclip.StringData("ok")}),
				build(map[string]coreclip.ItemData{"image/gif": coreclip.StringData("x")}),
			},
		},
		{
			name: "rejected data promise",
			items: []coreclip.Item{
				build(map[string]coreclip.ItemData{
					"text/plain": coreclip.PromiseStringData(rejected),
				}),
			},
		},
		{name: "nil item", items: []coreclip.Item{nil}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			memory := coreclip.NewMemory(coreclip.AllFormats)
			memory.SeedText("keep")
			host := newHost(memory)
			before := memory.ChangeCount()

			_, err := await(t, host.Write(tc.items...))
			if !errors.Is(err, dom.NotAllowedError) {
				t.Fatalf("Write() error = %v, want NotAllowedError", err)
			}

			kept := string(memory.RawItems()[0]["text/plain"])
			if memory.ChangeCount() != before || kept != "keep" {
				t.Error("rejected Write() modified the clipboard")
			}
		})
	}
}

func TestHostWriteEmptyClears(t *testing.T) {
	memory := coreclip.NewMemory(coreclip.AllFormats)
	memory.SeedText("old")
	host := newHost(memory)

	if _, err := await(t, host.Write()); err != nil {
		t.Fatalf("Write() error = %v", err)
	}

	if got := memory.RawItems(); len(got) != 0 {
		t.Errorf("RawItems() = %v, want none", got)
	}

	if n := countCalls(memory.Calls(), coreclip.OpClear); n != 1 {
		t.Errorf("Write() cleared %d times, want 1", n)
	}
}

func TestHostWriteRejectsStaleReadItem(t *testing.T) {
	memory := coreclip.NewMemory(coreclip.AllFormats)
	memory.SeedText("old")
	host := newHost(memory)

	items, _ := await(t, host.Read())
	memory.SeedText("new")

	if _, err := await(t, host.Write(items...)); !errors.Is(err, dom.NotAllowedError) {
		t.Errorf("Write() error = %v, want NotAllowedError", err)
	}

	if got := string(memory.RawItems()[0]["text/plain"]); got != "new" {
		t.Errorf("clipboard = %q, want it untouched", got)
	}
}

func TestHostWithoutProvider(t *testing.T) {
	host := clipboard.NewHost(clipboard.HostConfig{})

	if _, err := await(t, host.ReadText()); !errors.Is(err, dom.NotSupportedError) {
		t.Errorf("ReadText() error = %v, want NotSupportedError", err)
	}

	if _, err := await(t, host.WriteText("x")); !errors.Is(err, dom.NotSupportedError) {
		t.Errorf("WriteText() error = %v, want NotSupportedError", err)
	}
}

func TestHostDefaultTargetIsSafe(t *testing.T) {
	host := clipboard.NewHost(clipboard.HostConfig{})

	sub := host.AddEventListener("clipboardchange", func(dom.Event) {})
	if sub == nil {
		t.Fatal("AddEventListener() returned nil")
	}

	sub.Cancel()

	if !host.DispatchEvent(nil) {
		t.Error("DispatchEvent() = false on a target without listeners")
	}
}

func TestHostUsesConfiguredTarget(t *testing.T) {
	target := &recordingTarget{}
	host := clipboard.NewHost(clipboard.HostConfig{Target: target})

	host.AddEventListener("clipboardchange", func(dom.Event) {})

	if target.added != 1 {
		t.Errorf("target registrations = %d, want 1", target.added)
	}
}

func TestHostCanceledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	memory := coreclip.NewMemory(coreclip.AllFormats)
	host := clipboard.NewHost(clipboard.HostConfig{Provider: memory, Context: ctx})

	if _, err := await(t, host.ReadText()); !errors.Is(err, context.Canceled) {
		t.Errorf("ReadText() error = %v, want context.Canceled", err)
	}

	if len(memory.Calls()) != 0 {
		t.Errorf("canceled host touched the provider: %v", memory.Calls())
	}
}

// recordingTarget counts listener registrations.
type recordingTarget struct{ added int }

func (r *recordingTarget) AddEventListener(
	dom.EventType,
	dom.Listener,
	...dom.ListenerOption,
) dom.Subscription {
	r.added++

	return nopSubscription{}
}

func (r *recordingTarget) DispatchEvent(dom.Event) bool { return true }

type nopSubscription struct{}

func (nopSubscription) Cancel() {}

func TestHostReadWithUnsanitizedHTML(t *testing.T) {
	memory := coreclip.NewMemory(coreclip.AllFormats)
	memory.SeedText("hello")
	host := newHost(memory)

	opts := coreclip.ReadOptions{Unsanitized: []string{"text/html"}}

	configured, err := await(t, host.ReadWith(opts))
	if err != nil {
		t.Fatalf("ReadWith() error = %v", err)
	}

	plain, err := await(t, host.Read())
	if err != nil {
		t.Fatalf("Read() error = %v", err)
	}

	if len(configured) != len(plain) || len(plain) != 1 {
		t.Errorf(
			"ReadWith() = %d items, Read() = %d items, want 1 each",
			len(configured), len(plain),
		)
	}

	bad := coreclip.ReadOptions{Unsanitized: []string{"image/png"}}
	if _, err := await(t, host.ReadWith(bad)); !errors.Is(err, dom.NotAllowedError) {
		t.Errorf("ReadWith(image/png) error = %v, want NotAllowedError", err)
	}
}

func TestHostWriteVariadic(t *testing.T) {
	memory := coreclip.NewMemory(coreclip.AllFormats)
	host := newHost(memory)

	build := func(text string) coreclip.Item {
		item, err := coreclip.NewItem(map[string]coreclip.ItemData{
			"text/plain": coreclip.StringData(text),
		})
		if err != nil {
			t.Fatalf("NewItem() error = %v", err)
		}

		return item
	}

	if _, err := await(t, host.Write(build("one"))); err != nil {
		t.Fatalf("Write(one) error = %v", err)
	}

	if got := memory.RawItems(); len(got) != 1 || string(got[0]["text/plain"]) != "one" {
		t.Errorf("RawItems() = %v, want one item", got)
	}

	if _, err := await(t, host.Write(build("a"), build("b"))); err != nil {
		t.Fatalf("Write(a, b) error = %v", err)
	}

	if got := memory.RawItems(); len(got) != 2 {
		t.Errorf("RawItems() = %v, want two items", got)
	}
}

const dirtyHTML = `<b onclick="x()">a</b><script>evil()</script>`

func TestHostWriteSanitizesHTML(t *testing.T) {
	memory := coreclip.NewMemory(coreclip.AllFormats)
	host := newHost(memory)

	item, err := coreclip.NewItem(map[string]coreclip.ItemData{
		"text/html":     coreclip.StringData(dirtyHTML),
		"web text/html": coreclip.StringData(dirtyHTML),
		"image/png":     coreclip.BlobData(blob.FromBytes([]byte("<script>"), "image/png")),
	})
	if err != nil {
		t.Fatalf("NewItem() error = %v", err)
	}

	if _, err := await(t, host.Write(item)); err != nil {
		t.Fatalf("Write() error = %v", err)
	}

	raw := memory.RawItems()
	if len(raw) != 1 {
		t.Fatalf("RawItems() = %v, want one item", raw)
	}

	wants := map[string]string{
		"text/html":     "<b>a</b>",
		"web text/html": dirtyHTML,
		"image/png":     "<script>",
	}
	for mime, want := range wants {
		if got := string(raw[0][mime]); got != want {
			t.Errorf("stored %q = %q, want %q", mime, got, want)
		}
	}
}

func TestHostReadSanitizesHTML(t *testing.T) {
	tests := []struct {
		name string
		opts coreclip.ReadOptions
		mime string
		want string
	}{
		{name: "default html", mime: "text/html", want: "<b>a</b>"},
		{
			name: "unsanitized html",
			opts: coreclip.ReadOptions{Unsanitized: []string{"text/html"}},
			mime: "text/html",
			want: dirtyHTML,
		},
		{name: "custom html", mime: "web text/html", want: dirtyHTML},
		{name: "png", mime: "image/png", want: "<script>"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			memory := coreclip.NewMemory(coreclip.AllFormats)
			memory.Seed(
				map[string][]byte{"image/png": []byte("<script>")},
				map[string][]byte{
					"text/html":     []byte(dirtyHTML),
					"web text/html": []byte(dirtyHTML),
				},
			)

			items, err := await(t, newHost(memory).ReadWith(tc.opts))
			if err != nil {
				t.Fatalf("ReadWith() error = %v", err)
			}

			var got string

			for _, item := range items {
				if !item.HasType(tc.mime) {
					continue
				}

				b, err := await(t, item.GetType(tc.mime))
				if err != nil {
					t.Fatalf("GetType(%q) error = %v", tc.mime, err)
				}

				data, _ := b.Bytes()
				got = string(data)
			}

			if got != tc.want {
				t.Errorf("GetType(%q) = %q, want %q", tc.mime, got, tc.want)
			}
		})
	}
}

func BenchmarkHostClipboardReadLazy(b *testing.B) {
	memory := coreclip.NewMemory(coreclip.AllFormats)
	memory.Seed(
		map[string][]byte{"text/plain": []byte("hello"), "image/png": {1, 2, 3}},
		map[string][]byte{"text/html": []byte("<b>x</b>"), "web text/x-a": []byte("a")},
	)
	host := newHost(memory)

	ctx := context.Background()

	items, err := host.Read().Await(ctx)
	if err != nil || len(items) != 2 {
		b.Fatalf("Read() = %d items, %v", len(items), err)
	}

	if n := countCalls(memory.Calls(), coreclip.OpReadRepresentation); n != 0 {
		b.Fatalf("Read() fetched %d payloads, want 0", n)
	}

	b.ReportAllocs()

	for b.Loop() {
		if _, err := host.Read().Await(ctx); err != nil {
			b.Fatalf("Read() error = %v", err)
		}

		memory.ResetCalls()
	}
}
