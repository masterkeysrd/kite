package clipboard_test

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"

	"github.com/masterkeysrd/kite/core/clipboard"
	"github.com/masterkeysrd/kite/core/dom"
)

// writeItem builds an unstyled write item.
func writeItem(reps []clipboard.WriteRepresentation) clipboard.WriteItem {
	return clipboard.WriteItem{Representations: reps}
}

func rep(mime string, custom bool, data string) clipboard.WriteRepresentation {
	return clipboard.WriteRepresentation{MIME: mime, IsCustom: custom, Data: []byte(data)}
}

func TestMemoryWriteModes(t *testing.T) {
	multi := []clipboard.WriteItem{
		writeItem([]clipboard.WriteRepresentation{
			rep("text/html", false, "<b>x</b>"),
			rep("text/plain", false, "x"),
		}),
		writeItem([]clipboard.WriteRepresentation{rep("image/png", false, "png")}),
	}
	noPlain := []clipboard.WriteItem{
		writeItem([]clipboard.WriteRepresentation{
			rep("text/html", false, "h"),
			rep("image/png", false, "p"),
		}),
	}

	tests := []struct {
		name  string
		mode  clipboard.FormatMode
		items []clipboard.WriteItem
		want  []map[string][]byte
	}{
		{
			name:  "all formats keeps every item",
			mode:  clipboard.AllFormats,
			items: multi,
			want: []map[string][]byte{
				{"text/html": []byte("<b>x</b>"), "text/plain": []byte("x")},
				{"image/png": []byte("png")},
			},
		},
		{
			name:  "single format prefers plain text",
			mode:  clipboard.SingleFormat,
			items: multi,
			want:  []map[string][]byte{{"text/plain": []byte("x")}},
		},
		{
			name:  "single format falls back to first type",
			mode:  clipboard.SingleFormat,
			items: noPlain,
			want:  []map[string][]byte{{"image/png": []byte("p")}},
		},
		{name: "single format with nothing", mode: clipboard.SingleFormat},
		{
			name: "custom formats stay apart",
			mode: clipboard.AllFormats,
			items: []clipboard.WriteItem{
				writeItem([]clipboard.WriteRepresentation{
					rep("text/html", false, "a"),
					rep("text/html", true, "b"),
				}),
			},
			want: []map[string][]byte{
				{"text/html": []byte("a"), "web text/html": []byte("b")},
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			memory := clipboard.NewMemory(tc.mode)
			if err := memory.Write(context.Background(), tc.items); err != nil {
				t.Fatalf("Write() error = %v", err)
			}

			got := memory.RawItems()
			if len(got) != len(tc.want) {
				t.Fatalf("RawItems() = %v, want %v", got, tc.want)
			}

			for i := range got {
				if !equalRaw(got[i], tc.want[i]) {
					t.Errorf("RawItems()[%d] = %v, want %v", i, got[i], tc.want[i])
				}
			}
		})
	}
}

func equalRaw(a, b map[string][]byte) bool {
	if len(a) != len(b) {
		return false
	}

	for k, v := range a {
		if w, ok := b[k]; !ok || !slices.Equal(v, w) {
			return false
		}
	}

	return true
}

func TestMemoryChangeCount(t *testing.T) {
	ctx := context.Background()
	memory := new(clipboard.Memory)

	steps := []struct {
		name string
		do   func()
		bump bool
	}{
		{name: "write", do: func() { _ = memory.Write(ctx, nil) }, bump: true},
		{name: "clear", do: func() { _ = memory.Clear(ctx) }, bump: true},
		{
			name: "seed",
			do:   func() { memory.Seed(map[string][]byte{"text/plain": nil}) },
			bump: true,
		},
		{name: "seed text", do: func() { memory.SeedText("x") }, bump: true},
		{name: "snapshot", do: func() { _, _, _ = memory.Snapshot(ctx) }},
		{
			name: "read",
			do:   func() { _, _ = memory.ReadRepresentation(ctx, 0, "text/plain", false) },
		},
	}

	for _, step := range steps {
		before := memory.ChangeCount()
		step.do()

		changed := memory.ChangeCount() > before
		if changed != step.bump {
			after := memory.ChangeCount()
			t.Errorf("%s: count %d -> %d, bump = %v", step.name, before, after, step.bump)
		}
	}
}

func TestMemorySnapshotMatchesCount(t *testing.T) {
	memory := new(clipboard.Memory)
	memory.Seed(map[string][]byte{"text/plain": []byte("a"), "web text/x-a": []byte("b")})

	count, items, err := memory.Snapshot(context.Background())
	if err != nil {
		t.Fatalf("Snapshot() error = %v", err)
	}

	want := []clipboard.Representation{
		{MIME: "text/plain"},
		{MIME: "text/x-a", IsCustom: true},
	}
	if count != memory.ChangeCount() || len(items) != 1 || !slices.Equal(items[0].Types, want) {
		t.Errorf("Snapshot() = %d, %v; want %d, %v", count, items, memory.ChangeCount(), want)
	}
}

func TestMemoryReadRepresentation(t *testing.T) {
	memory := new(clipboard.Memory)
	memory.Seed(map[string][]byte{"text/html": []byte("a"), "web text/html": []byte("b")})

	tests := []struct {
		name   string
		index  int
		mime   string
		custom bool
		want   string
		wantE  error
	}{
		{name: "well known", mime: "text/html", want: "a"},
		{name: "custom", mime: "text/html", custom: true, want: "b"},
		{name: "missing type", mime: "text/plain", wantE: dom.NotFoundError},
		{name: "missing item", index: 3, mime: "text/html", wantE: dom.NotFoundError},
		{name: "negative item", index: -1, mime: "text/html", wantE: dom.NotFoundError},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			got, err := memory.ReadRepresentation(ctx, tc.index, tc.mime, tc.custom)
			if !errors.Is(err, tc.wantE) || string(got) != tc.want {
				t.Errorf("ReadRepresentation() = %q, %v; want %q, %v", got, err, tc.want, tc.wantE)
			}
		})
	}
}

func TestMemoryReadRepresentationReturnsACopy(t *testing.T) {
	memory := new(clipboard.Memory)
	memory.SeedText("abc")

	got, _ := memory.ReadRepresentation(context.Background(), 0, "text/plain", false)
	got[0] = 'z'

	again, _ := memory.ReadRepresentation(context.Background(), 0, "text/plain", false)
	if string(again) != "abc" {
		t.Errorf("stored data = %q after mutating a result", again)
	}
}

func TestMemoryWriteSnapshotsInput(t *testing.T) {
	memory := new(clipboard.Memory)
	data := []byte("abc")

	err := memory.Write(context.Background(), []clipboard.WriteItem{
		{Representations: []clipboard.WriteRepresentation{{MIME: "text/plain", Data: data}}},
	})
	if err != nil {
		t.Fatalf("Write() error = %v", err)
	}

	data[0] = 'z'

	if got := string(memory.RawItems()[0]["text/plain"]); got != "abc" {
		t.Errorf("stored data = %q after mutating the input", got)
	}
}

func TestMemoryFailures(t *testing.T) {
	ctx := context.Background()
	general := errors.New("general")
	specific := errors.New("specific")

	memory := new(clipboard.Memory)
	memory.Seed(map[string][]byte{"text/plain": []byte("a"), "image/png": {1}})
	memory.Fail(clipboard.OpReadRepresentation, "", general)
	memory.Fail(clipboard.OpReadRepresentation, "image/png", specific)
	memory.Fail(clipboard.OpWrite, "ignored", general)

	if _, err := memory.ReadRepresentation(ctx, 0, "text/plain", false); !errors.Is(err, general) {
		t.Errorf("general read failure = %v", err)
	}

	if _, err := memory.ReadRepresentation(ctx, 0, "image/png", false); !errors.Is(err, specific) {
		t.Errorf("specific read failure = %v", err)
	}

	before := memory.ChangeCount()
	if err := memory.Write(ctx, nil); !errors.Is(err, general) {
		t.Errorf("write failure = %v", err)
	}

	if memory.ChangeCount() != before {
		t.Error("failed Write() advanced the change count")
	}

	memory.Fail(clipboard.OpReadRepresentation, "image/png", nil)
	memory.Fail(clipboard.OpReadRepresentation, "", nil)
	memory.Fail(clipboard.OpWrite, "", nil)

	if _, err := memory.ReadRepresentation(ctx, 0, "image/png", false); err != nil {
		t.Errorf("cleared read failure = %v", err)
	}

	if err := memory.Write(ctx, nil); err != nil {
		t.Errorf("cleared write failure = %v", err)
	}
}

func TestMemoryCallLog(t *testing.T) {
	ctx := context.Background()
	memory := new(clipboard.Memory)
	memory.SeedText("a")

	_, _, _ = memory.Snapshot(ctx)
	_, _ = memory.ReadRepresentation(ctx, 0, "text/plain", false)
	_, _ = memory.ReadRepresentation(ctx, 0, "text/plain", true)
	_ = memory.Write(ctx, nil)
	_ = memory.Clear(ctx)

	want := []clipboard.Call{
		{Op: clipboard.OpSnapshot},
		{Op: clipboard.OpReadRepresentation, MIME: "text/plain"},
		{Op: clipboard.OpReadRepresentation, MIME: "web text/plain"},
		{Op: clipboard.OpWrite},
		{Op: clipboard.OpClear},
	}
	if got := memory.Calls(); !slices.Equal(got, want) {
		t.Errorf("Calls() = %v, want %v", got, want)
	}

	memory.ResetCalls()

	if got := memory.Calls(); len(got) != 0 {
		t.Errorf("Calls() = %v after ResetCalls()", got)
	}
}

func TestMemoryCanceledContextIsNotLogged(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	memory := new(clipboard.Memory)
	memory.SeedText("a")

	before := memory.ChangeCount()

	if _, _, err := memory.Snapshot(ctx); !errors.Is(err, context.Canceled) {
		t.Errorf("Snapshot() error = %v", err)
	}

	if err := memory.Write(ctx, nil); !errors.Is(err, context.Canceled) {
		t.Errorf("Write() error = %v", err)
	}

	if len(memory.Calls()) != 0 || memory.ChangeCount() != before {
		t.Errorf("canceled calls were logged or applied: %v", memory.Calls())
	}
}

func TestMemoryConcurrent(t *testing.T) {
	ctx := context.Background()
	memory := new(clipboard.Memory)

	var wg sync.WaitGroup

	for range 16 {
		wg.Go(func() {
			memory.SeedText("a")

			_ = memory.Write(ctx, []clipboard.WriteItem{
				writeItem([]clipboard.WriteRepresentation{rep("text/plain", false, "b")}),
			})
			_, _, _ = memory.Snapshot(ctx)
			_, _ = memory.ReadRepresentation(ctx, 0, "text/plain", false)
			_ = memory.RawItems()
			_ = memory.Calls()
		})
	}

	wg.Wait()

	if got := memory.ChangeCount(); got != 32 {
		t.Errorf("ChangeCount() = %d, want 32", got)
	}
}
