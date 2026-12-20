package clipboard_test

import (
	"context"
	"slices"
	"testing"

	coreclip "github.com/masterkeysrd/kite/core/clipboard"
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/internal/clipboard"
)

// deferredLoop queues background work and loop tasks until run is called, so
// tests control when a delivery happens.
type deferredLoop struct {
	queue []func()
}

func (l *deferredLoop) RunBackground(fn func(context.Context)) bool {
	l.queue = append(l.queue, func() { fn(context.Background()) })

	return true
}

func (l *deferredLoop) Spawn(fn func(context.Context)) bool { return l.RunBackground(fn) }
func (l *deferredLoop) IsStopped() bool                     { return false }
func (l *deferredLoop) QueueMicrotask(fn func())            { l.queue = append(l.queue, fn) }
func (l *deferredLoop) QueueMacrotask(fn func())            { l.queue = append(l.queue, fn) }

// run executes queued work, including work it queues, until none is left.
func (l *deferredLoop) run() {
	for len(l.queue) > 0 {
		next := l.queue[0]
		l.queue = l.queue[1:]

		next()
	}
}

// changeRecorder collects the clipboardchange events a host dispatches.
type changeRecorder struct {
	events []*event.ClipboardChangeEvent
}

func (r *changeRecorder) dispatch(ev dom.Event) {
	if change, ok := ev.(*event.ClipboardChangeEvent); ok {
		r.events = append(r.events, change)
	}
}

// changeHost builds a host on loop whose events land in the recorder.
func changeHost(
	provider coreclip.Provider,
	hub *clipboard.Hub,
	loop *deferredLoop,
) (*clipboard.Host, *changeRecorder) {
	recorder := new(changeRecorder)
	host := clipboard.NewHost(clipboard.HostConfig{
		Provider: provider,
		Loop:     loop,
		Hub:      hub,
		Dispatch: recorder.dispatch,
	})

	return host, recorder
}

func TestChangeIDFor(t *testing.T) {
	t.Parallel()

	first := clipboard.Partition{1}
	second := clipboard.Partition{2}

	for _, tc := range []struct {
		name      string
		countA    uint64
		partA     clipboard.Partition
		countB    uint64
		partB     clipboard.Partition
		wantEqual bool
	}{
		{name: "same inputs", countA: 7, partA: first, countB: 7, partB: first, wantEqual: true},
		{name: "other count", countA: 7, partA: first, countB: 8, partB: first},
		{name: "other partition", countA: 7, partA: first, countB: 7, partB: second},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			a := clipboard.ChangeIDFor(tc.countA, tc.partA)
			b := clipboard.ChangeIDFor(tc.countB, tc.partB)

			if (a == b) != tc.wantEqual {
				t.Errorf("ChangeIDFor equal = %v, want %v", a == b, tc.wantEqual)
			}
			if a == [16]byte{} {
				t.Error("ChangeIDFor returned the zero ID")
			}
		})
	}
}

func TestNewPartitionIsRandom(t *testing.T) {
	t.Parallel()

	first, second := clipboard.NewPartition(), clipboard.NewPartition()
	if first == second {
		t.Error("two partitions are equal")
	}

	firstHub, secondHub := clipboard.NewHub(), clipboard.NewHub()
	if firstHub.Partition() == secondHub.Partition() {
		t.Error("two hubs share a partition")
	}
}

func TestMandatoryTypes(t *testing.T) {
	t.Parallel()

	rep := func(mime string, custom bool) coreclip.Representation {
		return coreclip.Representation{MIME: mime, IsCustom: custom}
	}

	for _, tc := range []struct {
		name  string
		items []coreclip.ProviderItem
		want  []string
	}{
		{name: "empty", want: []string{}},
		{
			name: "all mandatory in fixed order",
			items: []coreclip.ProviderItem{
				{Types: []coreclip.Representation{
					rep("image/png", false),
					rep("text/html", false),
					rep("text/plain", false),
				}},
			},
			want: []string{"text/plain", "text/html", "image/png"},
		},
		{
			name: "optional and custom formats are hidden",
			items: []coreclip.ProviderItem{
				{Types: []coreclip.Representation{
					rep("image/svg+xml", false),
					rep("text/uri-list", false),
					rep("text/plain", true),
					rep("application/json", true),
				}},
			},
			want: []string{},
		},
		{
			name: "union across items",
			items: []coreclip.ProviderItem{
				{Types: []coreclip.Representation{rep("text/html", false)}},
				{Types: []coreclip.Representation{rep("image/png", false)}},
			},
			want: []string{"text/html", "image/png"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got := clipboard.MandatoryTypes(tc.items)
			if got == nil || !slices.Equal(got, tc.want) {
				t.Errorf("MandatoryTypes() = %#v, want %#v", got, tc.want)
			}
		})
	}
}

func TestFocusedHostReceivesChange(t *testing.T) {
	t.Parallel()

	memory := new(coreclip.Memory)
	hub := clipboard.NewHub()
	loop := new(deferredLoop)
	host, recorder := changeHost(memory, hub, loop)

	host.SyncFocus(true)

	host.WriteText("hello")
	loop.run()

	if len(recorder.events) != 1 {
		t.Fatalf("events = %d, want 1", len(recorder.events))
	}

	got := recorder.events[0]
	if !slices.Equal(got.Types(), []string{"text/plain"}) {
		t.Errorf("Types() = %v, want [text/plain]", got.Types())
	}

	want := clipboard.ChangeIDFor(memory.ChangeCount(), hub.Partition())
	if got.ChangeIDBytes() != want {
		t.Errorf("ChangeIDBytes() = %x, want %x", got.ChangeIDBytes(), want)
	}
}

func TestUnfocusedHostDefersChangeUntilFocus(t *testing.T) {
	t.Parallel()

	memory := new(coreclip.Memory)
	hub := clipboard.NewHub()
	loop := new(deferredLoop)
	writer, writerEvents := changeHost(memory, hub, loop)
	sibling, siblingEvents := changeHost(memory, hub, loop)

	writer.SyncFocus(true)

	writer.WriteText("one")
	writer.WriteText("two")
	loop.run()

	if len(siblingEvents.events) != 0 {
		t.Fatalf("unfocused host got %d events, want 0", len(siblingEvents.events))
	}

	sibling.SyncFocus(true)
	loop.run()

	if len(siblingEvents.events) != 1 {
		t.Fatalf("sibling events after focus = %d, want 1", len(siblingEvents.events))
	}

	last := writerEvents.events[len(writerEvents.events)-1]
	if siblingEvents.events[0].ChangeIDBytes() != last.ChangeIDBytes() {
		t.Error("hosts of one hub saw different change IDs")
	}

	sibling.SyncFocus(true)
	loop.run()

	if len(siblingEvents.events) != 1 {
		t.Errorf("refocus without a change fired; events = %d", len(siblingEvents.events))
	}
}

func TestFocusReportsExternalChange(t *testing.T) {
	t.Parallel()

	memory := new(coreclip.Memory)
	loop := new(deferredLoop)
	host, recorder := changeHost(memory, nil, loop)

	host.SyncFocus(true)
	loop.run()

	if len(recorder.events) != 0 {
		t.Fatalf("focus without a change fired %d events", len(recorder.events))
	}

	memory.Seed(map[string][]byte{"text/plain": []byte("outside")})
	host.SyncFocus(true)
	loop.run()

	if len(recorder.events) != 1 {
		t.Fatalf("events after external change = %d, want 1", len(recorder.events))
	}
}

func TestRapidChangesCoalesce(t *testing.T) {
	t.Parallel()

	memory := new(coreclip.Memory)
	loop := new(deferredLoop)
	hub := clipboard.NewHub()
	host, recorder := changeHost(memory, hub, loop)

	host.SyncFocus(true)

	for range 3 {
		memory.Seed(map[string][]byte{"text/plain": []byte("burst")})
		host.NotifyChange()
	}

	loop.run()

	if len(recorder.events) != 1 {
		t.Fatalf("events = %d, want one coalesced event", len(recorder.events))
	}

	want := clipboard.ChangeIDFor(memory.ChangeCount(), hub.Partition())
	if recorder.events[0].ChangeIDBytes() != want {
		t.Error("coalesced event does not carry the latest change ID")
	}
}

func TestClosedHostStopsReceivingChanges(t *testing.T) {
	t.Parallel()

	memory := new(coreclip.Memory)
	hub := clipboard.NewHub()
	loop := new(deferredLoop)
	host, recorder := changeHost(memory, hub, loop)

	host.SyncFocus(true)
	host.Close()

	memory.Seed(map[string][]byte{"text/plain": []byte("later")})
	hub.Notify()
	loop.run()

	if len(recorder.events) != 0 {
		t.Errorf("closed host got %d events", len(recorder.events))
	}
}
