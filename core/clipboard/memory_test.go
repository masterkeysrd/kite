package clipboard

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"

	"github.com/masterkeysrd/kite/core/scheduler"
)

type mockScheduler struct {
	scheduler.Scheduler
	microtasks []func()
}

var _ scheduler.Scheduler = (*mockScheduler)(nil)

func (*mockScheduler) IsStopped() bool { return false }

func (s *mockScheduler) QueueMicrotask(fn func()) {
	s.microtasks = append(s.microtasks, fn)
}

func TestMemoryFormats(t *testing.T) {
	ctx := t.Context()
	for _, tc := range []struct {
		name string
		mode FormatMode
		text bool
		want []string
	}{
		{name: "all", text: true, want: []string{"image/png", "text/html", plain}},
		{name: "prefer text", mode: SingleFormat, text: true, want: []string{plain}},
		{name: "lexical", mode: SingleFormat, want: []string{"image/png"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := NewMemory(tc.mode)
			m.Seed(Item{"old": nil})
			item := Item{"text/html": {1}, "image/png": {2}}
			if tc.text {
				item[plain] = []byte("text")
			}
			kept, err := m.Write(ctx, item).Await(ctx)
			if err != nil || !slices.Equal(kept, tc.want) {
				t.Fatalf("write = %v, %v; want %v", kept, err, tc.want)
			}
			kept[0] = "changed"
			formats, err := m.ListFormats(ctx).Await(ctx)
			if err != nil || !slices.Equal(formats, tc.want) {
				t.Fatalf("formats = %v, %v; want %v", formats, err, tc.want)
			}
			formats[0] = "changed"
			if _, err := m.Write(ctx, nil).Await(ctx); !errors.Is(err, ErrEmptyItem) {
				t.Fatalf("empty write = %v", err)
			}
			if !slices.Equal(m.Item().Formats(), tc.want) {
				t.Fatal("empty write or returned slice changed item")
			}
			if _, err := m.WriteText(ctx, "").Await(ctx); err != nil {
				t.Fatal(err)
			}
			if got := m.Item(); len(got) != 1 || got[plain] == nil || len(got[plain]) != 0 {
				t.Fatalf("empty text = %v", got)
			}
		})
	}
}

func TestMemorySnapshots(t *testing.T) {
	ctx := t.Context()
	for _, seed := range []bool{true, false} {
		var m Memory
		item := Item{"data": {1}}
		if seed {
			m.Fail(OpWrite, "", errors.New("blocked"))
			m.Seed(item)
			if len(m.Calls()) != 0 {
				t.Fatal("seed was logged")
			}
		} else if _, err := m.Write(ctx, item).Await(ctx); err != nil {
			t.Fatal(err)
		}
		item["data"][0]++
		delete(item, "data")
		data, err := m.Read(ctx, "data").Await(ctx)
		if err != nil || !slices.Equal(data, []byte{1}) {
			t.Fatalf("read = %v, %v", data, err)
		}
		data[0]++
		copy := m.Item()
		if !slices.Equal(copy["data"], []byte{1}) {
			t.Fatal("read aliases storage")
		}
		copy["data"][0]++
		delete(copy, "data")
		if !slices.Equal(m.Item()["data"], []byte{1}) {
			t.Fatal("item aliases storage")
		}
		if got, err := m.Read(ctx, plain).Await(ctx); got != nil || err != nil {
			t.Fatalf("missing data = %v, %v", got, err)
		}
		if got, err := m.ReadText(ctx).Await(ctx); got != "" || err != nil {
			t.Fatalf("missing text = %q, %v", got, err)
		}
	}
}

func TestMemoryFailures(t *testing.T) {
	ctx := t.Context()
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	var m Memory
	m.Seed(Item{plain: []byte("original")})
	failure := errors.New("failure")
	want := []Call{
		{Op: OpWrite}, {Op: OpWriteText}, {Op: OpListFormats},
		{Op: OpReadText, MIME: plain}, {Op: OpRead, MIME: "data"},
	}
	for _, call := range want {
		m.Fail(call.Op, "", failure)
	}
	for _, c := range []context.Context{cancelled, ctx} {
		_, write := m.Write(c, Item{"new": nil}).Await(ctx)
		_, text := m.WriteText(c, "new").Await(ctx)
		_, list := m.ListFormats(c).Await(ctx)
		_, paste := m.ReadText(c).Await(ctx)
		_, read := m.Read(c, "data").Await(ctx)
		expected := failure
		if c.Err() != nil {
			expected = c.Err()
		}
		for i, err := range []error{write, text, list, paste, read} {
			if !errors.Is(err, expected) {
				t.Errorf("%v = %v, want %v", want[i], err, expected)
			}
		}
	}
	calls := m.Calls()
	if !slices.Equal(calls, want) || string(m.Item()[plain]) != "original" {
		t.Fatalf("calls = %v, item = %v", calls, m.Item())
	}
	calls[0] = Call{}
	if !slices.Equal(m.Calls(), want) {
		t.Fatal("log aliases storage")
	}
	for _, call := range want {
		m.Fail(call.Op, "", nil)
	}
	m.Fail(OpRead, "data", failure)
	if _, err := m.Read(ctx, "data").Await(ctx); !errors.Is(err, failure) {
		t.Fatal("missing MIME failure")
	}
	if got, err := m.Read(ctx, plain).Await(ctx); err != nil || string(got) != "original" {
		t.Fatalf("unrelated read = %q, %v", got, err)
	}
	m.Fail(OpRead, "data", nil)
	if _, err := m.Read(ctx, "data").Await(ctx); err != nil {
		t.Fatal(err)
	}
}

func TestMemoryLoop(t *testing.T) {
	var m Memory
	loop := &mockScheduler{}
	ctx := scheduler.WithScheduler(t.Context(), loop)
	m.WriteText(ctx, "hello")
	var got string
	m.ReadText(ctx).Then(func(text string) { got = text }, nil)
	if got != "" || len(loop.microtasks) != 1 {
		t.Fatal("continuation did not wait for the loop")
	}
	loop.microtasks[0]()
	if got != "hello" {
		t.Fatalf("text = %q", got)
	}
}

func TestMemoryConcurrent(t *testing.T) {
	var m Memory
	var wg sync.WaitGroup
	ctx := t.Context()
	const workers = 32
	for range workers {
		wg.Go(func() {
			m.Seed(Item{plain: {1}})
			m.Fail(OpRead, plain, nil)
			m.WriteText(ctx, "hello")
			m.Read(ctx, plain)
			m.ListFormats(ctx)
			m.Item()
			m.Calls()
		})
	}
	wg.Wait()
	if len(m.Calls()) != workers*3 {
		t.Fatal("lost concurrent calls")
	}
}
