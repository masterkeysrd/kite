package engine

import (
	"slices"
	"testing"
	"testing/synctest"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
	"github.com/masterkeysrd/kite/internal/domtest"
)

// watcherFixture is a host and manager on the test goroutine.
type watcherFixture struct {
	host    *domtest.StandaloneHost
	manager *CloseWatcherManager
	log     []string
}

func newWatcherFixture() *watcherFixture {
	doc := internaldom.NewDocument()
	host := domtest.NewStandaloneHost(doc, nil, nil)
	internaldom.BindHost(doc, host)

	return &watcherFixture{
		host:    host,
		manager: NewCloseWatcherManager(host.AssertInTask),
	}
}

// watch creates a watcher that logs its events as name:type.
func (f *watcherFixture) watch(
	name string,
	opts dom.CloseWatcherOptions,
	preventCancel bool,
) dom.CloseWatcher {
	w := f.manager.New(f.host, opts)
	w.AddEventListener(event.EventCancel, func(ev dom.Event) {
		f.log = append(f.log, name+":cancel")
		if preventCancel {
			ev.PreventDefault()
		}
	})
	w.AddEventListener(event.EventClose, func(ev dom.Event) {
		f.log = append(f.log, name+":close")
		if ev.Cancelable() {
			f.log = append(f.log, name+":close-cancelable")
		}
	})

	return w
}

func (f *watcherFixture) want(t *testing.T, want ...string) {
	t.Helper()

	if !slices.Equal(f.log, want) {
		t.Errorf("events = %v, want %v", f.log, want)
	}
	f.log = nil
}

func TestCloseWatcherRequestClose(t *testing.T) {
	tests := []struct {
		name     string
		activate bool
		prevent  bool
		want     []string
		active   bool
	}{
		{
			name: "no activation closes without cancel",
			want: []string{"a:close"},
		},
		{
			name:     "activation fires cancel then close",
			activate: true,
			want:     []string{"a:cancel", "a:close"},
		},
		{
			name:     "prevented cancel keeps watcher open",
			activate: true,
			prevent:  true,
			want:     []string{"a:cancel"},
			active:   true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newWatcherFixture()
			w := f.watch("a", dom.CloseWatcherOptions{}, tt.prevent)
			if tt.activate {
				f.manager.NotifyUserActivation()
			}

			w.RequestClose()
			f.want(t, tt.want...)

			if got := f.manager.HasActive(); got != tt.active {
				t.Errorf("HasActive() = %v, want %v", got, tt.active)
			}
		})
	}
}

func TestCloseWatcherCloseSkipsCancel(t *testing.T) {
	f := newWatcherFixture()
	w := f.watch("a", dom.CloseWatcherOptions{}, true)
	f.manager.NotifyUserActivation()

	w.Close()
	f.want(t, "a:close")

	w.Close()
	w.RequestClose()
	f.want(t)

	if f.manager.HasActive() {
		t.Error("closed watcher is still active")
	}
}

func TestCloseWatcherDestroyFiresNothing(t *testing.T) {
	f := newWatcherFixture()
	w := f.watch("a", dom.CloseWatcherOptions{}, false)

	w.Destroy()
	w.RequestClose()
	w.Close()
	f.want(t)

	if f.manager.HasActive() {
		t.Error("destroyed watcher is still active")
	}
}

func TestCloseWatcherPreventedCancelConsumesActivation(t *testing.T) {
	f := newWatcherFixture()
	w := f.watch("a", dom.CloseWatcherOptions{}, true)

	f.manager.NotifyUserActivation()
	w.RequestClose()
	w.RequestClose()
	f.want(t, "a:cancel", "a:close")

	f2 := newWatcherFixture()
	w2 := f2.watch("b", dom.CloseWatcherOptions{}, true)
	f2.manager.NotifyUserActivation()
	w2.RequestClose()
	f2.manager.NotifyUserActivation()
	w2.RequestClose()
	f2.want(t, "b:cancel", "b:cancel")
}

func TestCloseWatcherGroupingWithoutActivation(t *testing.T) {
	f := newWatcherFixture()
	f.watch("a", dom.CloseWatcherOptions{}, true)
	f.watch("b", dom.CloseWatcherOptions{}, true)
	f.watch("c", dom.CloseWatcherOptions{}, true)

	if got := len(f.manager.groups); got != 1 {
		t.Fatalf("groups = %d, want 1", got)
	}

	if !f.manager.RequestCloseTop() {
		t.Fatal("RequestCloseTop() = false, want true")
	}
	f.want(t, "c:close", "b:close", "a:close")

	if f.manager.HasActive() || f.manager.RequestCloseTop() {
		t.Error("watchers remain after the group closed")
	}
}

func TestCloseWatcherGroupingWithActivation(t *testing.T) {
	f := newWatcherFixture()
	f.watch("a", dom.CloseWatcherOptions{}, false)
	f.manager.NotifyUserActivation()
	f.watch("b", dom.CloseWatcherOptions{}, true)
	f.watch("c", dom.CloseWatcherOptions{}, false)

	if got := len(f.manager.groups); got != 2 {
		t.Fatalf("groups = %d, want 2", got)
	}

	f.manager.NotifyUserActivation()
	f.manager.RequestCloseTop()
	f.want(t, "c:cancel", "c:close", "b:cancel")

	if got := len(f.manager.groups); got != 2 {
		t.Errorf("groups after veto = %d, want 2", got)
	}

	f.manager.NotifyUserActivation()
	f.manager.RequestCloseTop()
	f.want(t, "b:cancel")
}

func TestCloseWatcherTopGroupFirst(t *testing.T) {
	f := newWatcherFixture()
	f.watch("a", dom.CloseWatcherOptions{}, false)
	f.manager.NotifyUserActivation()
	f.watch("b", dom.CloseWatcherOptions{}, false)

	f.manager.RequestCloseTop()
	f.want(t, "b:close")
	f.manager.RequestCloseTop()
	f.want(t, "a:cancel", "a:close")

	if f.manager.RequestCloseTop() {
		t.Error("RequestCloseTop() = true with no watchers")
	}
}

func TestCloseWatcherAbortSignal(t *testing.T) {
	t.Run("already aborted", func(t *testing.T) {
		f := newWatcherFixture()
		signal := f.host.AbortedSignal()
		w := f.watch("a", dom.CloseWatcherOptions{Signal: signal}, false)

		w.RequestClose()
		w.Close()
		f.want(t)

		if f.manager.HasActive() {
			t.Error("pre-aborted watcher is active")
		}
	})

	t.Run("abort destroys", func(t *testing.T) {
		f := newWatcherFixture()
		ctrl := f.host.NewAbortController()
		w := f.watch("a", dom.CloseWatcherOptions{Signal: ctrl.Signal()}, false)
		if !f.manager.HasActive() {
			t.Fatal("watcher inactive before abort")
		}

		ctrl.Abort(nil)
		w.RequestClose()
		f.want(t)

		if f.manager.HasActive() {
			t.Error("aborted watcher is active")
		}
	})

	t.Run("close detaches abort listener", func(t *testing.T) {
		f := newWatcherFixture()
		ctrl := f.host.NewAbortController()
		w := f.watch("a", dom.CloseWatcherOptions{Signal: ctrl.Signal()}, false)

		w.Close()
		ctrl.Abort()
		f.want(t, "a:close")
	})
}

func TestCloseWatcherTaskScope(t *testing.T) {
	if !checkTasks {
		t.Skip("requires kitestrict")
	}

	synctest.Test(t, func(t *testing.T) {
		loop := &Loop[int]{
			Inbox:     NewInbox(func(int) InputKey { return InputKey{} }),
			Runner:    &delegatedPort{},
			Scheduler: &Scheduler{},
			Clock:     frameClock{},
			Driver:    testFrames{},
		}
		doc := internaldom.NewDocument()
		host := domtest.NewStandaloneHost(doc, nil, loop)
		internaldom.BindHost(doc, host)
		manager := NewCloseWatcherManager(loop.AssertInTask)
		w := manager.New(host, dom.CloseWatcherOptions{})
		loop.taskScope.leave()

		calls := map[string]func(){
			"New":             func() { manager.New(host, dom.CloseWatcherOptions{}) },
			"RequestClose":    w.RequestClose,
			"Close":           w.Close,
			"Destroy":         w.Destroy,
			"RequestCloseTop": func() { manager.RequestCloseTop() },
			"Activation":      manager.NotifyUserActivation,
		}
		for name, call := range calls {
			result := make(chan any, 1)
			go func() {
				defer func() { result <- recover() }()
				call()
			}()

			const want = "kite: DOM access while the document loop is idle"
			if got := <-result; got != want {
				t.Errorf("%s: panic = %v, want %q", name, got, want)
			}
		}
	})
}
