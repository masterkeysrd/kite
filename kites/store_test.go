package kites

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/kitex/kitextest"
)

func TestStoreBasic(t *testing.T) {
	type State struct {
		Value int
		Name  string
	}

	initial := State{Value: 1, Name: "initial"}
	store := Create(initial)

	if store.Get() != initial {
		t.Errorf("expected initial state %v, got %v", initial, store.Get())
	}

	var callCount int32
	var lastNew, lastOld State

	unsubscribe := store.Subscribe(func(newVal, oldVal State) {
		atomic.AddInt32(&callCount, 1)
		lastNew = newVal
		lastOld = oldVal
	})

	// Update state
	store.Set(func(s State) State {
		s.Value = 2
		return s
	})

	if store.Get().Value != 2 {
		t.Errorf("expected updated value to be 2, got %d", store.Get().Value)
	}

	if atomic.LoadInt32(&callCount) != 1 {
		t.Errorf("expected subscriber to be called 1 time, got %d", callCount)
	}

	if lastNew.Value != 2 || lastOld.Value != 1 {
		t.Errorf("expected lastNew.Value=2 and lastOld.Value=1, got new=%d, old=%d", lastNew.Value, lastOld.Value)
	}

	// Unsubscribe
	unsubscribe()

	// Update again
	store.Set(func(s State) State {
		s.Value = 3
		return s
	})

	if store.Get().Value != 3 {
		t.Errorf("expected updated value to be 3, got %d", store.Get().Value)
	}

	if atomic.LoadInt32(&callCount) != 1 {
		t.Errorf("expected callCount to remain 1 after unsubscribe, got %d", callCount)
	}
}

func TestStoreConcurrency(t *testing.T) {
	store := Create(0)

	var wg sync.WaitGroup
	numGoroutines := 20
	iterations := 100

	// Readers
	for range numGoroutines {
		wg.Go(func() {
			for range iterations {
				_ = store.Get()
				time.Sleep(time.Microsecond)
			}
		})
	}

	// Writers
	for range numGoroutines {
		wg.Go(func() {
			for range iterations {
				store.Set(func(val int) int {
					return val + 1
				})
				time.Sleep(time.Microsecond)
			}
		})
	}

	// Subscribers subscribing and unsubscribing concurrently
	for range 5 {
		wg.Go(func() {
			for range 10 {
				unsub := store.Subscribe(func(newVal, oldVal int) {})
				time.Sleep(time.Millisecond)
				unsub()
			}
		})
	}

	wg.Wait()

	expectedVal := numGoroutines * iterations
	if store.Get() != expectedVal {
		t.Errorf("expected final value to be %d, got %d", expectedVal, store.Get())
	}
}

func TestStoreNoDeadlock(t *testing.T) {
	store := Create(10)

	// A subscriber that modifies state or reads state inside notification
	store.Subscribe(func(newVal, oldVal int) {
		// Attempting to Get() or Set() inside callback.
		// If s.mu is held when notifying, this would deadlock.
		_ = store.Get()

		if newVal == 10 {
			store.Set(func(v int) int {
				return v + 5
			})
		}
	})

	done := make(chan bool)
	go func() {
		store.Set(func(v int) int {
			return v // trigger notification
		})
		done <- true
	}()

	select {
	case <-done:
		// success
	case <-time.After(2 * time.Second):
		t.Fatal("deadlock detected when calling Get/Set from inside subscriber notification")
	}
}

func TestStoreCopyOnWriteIsolation(t *testing.T) {
	type Message struct {
		Role    string
		Content string
		Tags    []string
	}
	type SessionState struct {
		Status   string
		Messages []Message
		Meta     map[string]string
	}

	store := Create(SessionState{
		Status: "ready",
		Messages: []Message{
			{Role: "assistant", Content: "Hello", Tags: []string{"greeting"}},
		},
		Meta: map[string]string{"model": "kite-1"},
	})

	snapBefore := store.Get()

	var subOld, subNew SessionState
	unsub := store.Subscribe(func(newVal, oldVal SessionState) {
		subNew = newVal
		subOld = oldVal
	})
	defer unsub()

	// Mutate slice element in-place, append to slice, and mutate map inside Update.
	store.Update(func(s *SessionState) {
		s.Messages[0].Content += " world"
		s.Messages[0].Tags[0] = "updated"
		s.Messages = append(s.Messages, Message{Role: "user", Content: "Hi"})
		s.Meta["model"] = "kite-2"
	})

	// Previous snapshot held by a reader (e.g., the UI drawing thread) must remain untouched.
	if snapBefore.Messages[0].Content != "Hello" {
		t.Fatalf("expected previous snapshot Content to remain 'Hello', got %q", snapBefore.Messages[0].Content)
	}
	if snapBefore.Messages[0].Tags[0] != "greeting" {
		t.Fatalf("expected previous snapshot Tag to remain 'greeting', got %q", snapBefore.Messages[0].Tags[0])
	}
	if snapBefore.Meta["model"] != "kite-1" {
		t.Fatalf("expected previous snapshot Meta['model'] to remain 'kite-1', got %q", snapBefore.Meta["model"])
	}

	// Subscriber must receive genuine oldVal and newVal snapshots.
	if subOld.Messages[0].Content != "Hello" {
		t.Fatalf("expected subscriber oldVal Content 'Hello', got %q", subOld.Messages[0].Content)
	}
	if subNew.Messages[0].Content != "Hello world" || len(subNew.Messages) != 2 {
		t.Fatalf("unexpected subscriber newVal: %+v", subNew)
	}

	// Direct SetState replacement.
	store.SetState(SessionState{Status: "done"})
	if store.Get().Status != "done" || len(store.Get().Messages) != 0 {
		t.Fatalf("expected SetState to replace state, got %+v", store.Get())
	}
}

func TestStoreSetStateIsolation(t *testing.T) {
	type State struct {
		Items []string
		Meta  map[string]int
	}

	store := Create(State{})

	passed := State{
		Items: []string{"a", "b"},
		Meta:  map[string]int{"x": 1},
	}
	store.SetState(passed)

	// Mutate caller's slice and map after SetState.
	passed.Items[0] = "mutated"
	passed.Meta["x"] = 999
	passed.Meta["y"] = 2

	got := store.Get()
	if got.Items[0] != "a" {
		t.Fatalf("expected store Items[0] to remain 'a', got %q", got.Items[0])
	}
	if got.Meta["x"] != 1 {
		t.Fatalf("expected store Meta['x'] to remain 1, got %d", got.Meta["x"])
	}
	if _, ok := got.Meta["y"]; ok {
		t.Fatalf("expected store Meta not to contain 'y'")
	}
}

func TestStoreInitialAndReset(t *testing.T) {
	type State struct {
		Count int
		Tags  []string
		Flags map[string]bool
	}

	input := State{
		Count: 5,
		Tags:  []string{"alpha"},
		Flags: map[string]bool{"ready": true},
	}
	store := Create(input)

	// Mutating caller's original input must not corrupt Initial() or Reset().
	input.Tags[0] = "corrupted"
	input.Flags["ready"] = false

	initSnap := store.Initial()
	if initSnap.Count != 5 || initSnap.Tags[0] != "alpha" || !initSnap.Flags["ready"] {
		t.Fatalf("unexpected Initial() snapshot: %+v", initSnap)
	}

	// Mutating returned Initial() snapshot must not corrupt future resets.
	initSnap.Tags[0] = "tampered"
	initSnap.Flags["ready"] = false

	// Mutate store state.
	store.Update(func(s *State) {
		s.Count = 42
		s.Tags = append(s.Tags, "beta")
		s.Flags["ready"] = false
	})

	var notified atomic.Int32
	var gotNew, gotOld State
	unsub := store.Subscribe(func(newVal, oldVal State) {
		notified.Add(1)
		gotNew = newVal
		gotOld = oldVal
	})
	defer unsub()

	store.Reset()

	if notified.Load() != 1 {
		t.Fatalf("expected 1 subscriber notification on Reset, got %d", notified.Load())
	}
	if gotOld.Count != 42 || len(gotOld.Tags) != 2 {
		t.Fatalf("unexpected oldVal on Reset: %+v", gotOld)
	}
	if gotNew.Count != 5 || len(gotNew.Tags) != 1 || gotNew.Tags[0] != "alpha" || !gotNew.Flags["ready"] {
		t.Fatalf("unexpected newVal on Reset: %+v", gotNew)
	}

	after := store.Get()
	if after.Count != 5 || len(after.Tags) != 1 || after.Tags[0] != "alpha" || !after.Flags["ready"] {
		t.Fatalf("unexpected Get() after Reset: %+v", after)
	}

	// Verify Initial() still yields a clean snapshot after Reset.
	again := store.Initial()
	if again.Tags[0] != "alpha" || !again.Flags["ready"] {
		t.Fatalf("expected Initial() to remain isolated, got %+v", again)
	}
}

func TestSubscribeSelector(t *testing.T) {
	type State struct {
		A int
		B string
	}

	store := Create(State{A: 1, B: "init"})

	var calls int
	var lastNew, lastOld int
	unsub := SubscribeSelector(store, func(s State) int { return s.A }, func(newVal, oldVal int) {
		calls++
		lastNew = newVal
		lastOld = oldVal
	})
	defer unsub()

	// Changing unrelated field B must not fire listener.
	store.Update(func(s *State) { s.B = "changed" })
	if calls != 0 {
		t.Fatalf("expected 0 calls when unrelated field changed, got %d", calls)
	}

	// Changing A must fire listener.
	store.Update(func(s *State) { s.A = 2 })
	if calls != 1 || lastNew != 2 || lastOld != 1 {
		t.Fatalf("expected 1 call (1 -> 2), got calls=%d old=%d new=%d", calls, lastOld, lastNew)
	}

	// Setting A to same value while changing B must not fire.
	store.Update(func(s *State) {
		s.A = 2
		s.B = "again"
	})
	if calls != 1 {
		t.Fatalf("expected calls to remain 1, got %d", calls)
	}

	unsub()
	store.Update(func(s *State) { s.A = 3 })
	if calls != 1 {
		t.Fatalf("expected calls to remain 1 after unsub, got %d", calls)
	}
}

func TestSubscribeSelectorWith(t *testing.T) {
	type State struct {
		Items []string
		Note  string
	}

	store := Create(State{Items: []string{"a"}})

	var calls int
	var lastLen int
	unsub := SubscribeSelectorWith(
		store,
		func(s State) []string { return s.Items },
		func(a, b []string) bool { return len(a) == len(b) },
		func(newVal, _ []string) {
			calls++
			lastLen = len(newVal)
		},
	)
	defer unsub()

	// Mutating element without changing slice length bails out under custom equality.
	store.Update(func(s *State) { s.Items[0] = "b" })
	if calls != 0 {
		t.Fatalf("expected 0 calls when slice length unchanged, got %d", calls)
	}

	// Appending changes slice length and triggers listener.
	store.Update(func(s *State) { s.Items = append(s.Items, "c") })
	if calls != 1 || lastLen != 2 {
		t.Fatalf("expected 1 call with len=2, got calls=%d lastLen=%d", calls, lastLen)
	}
}

func TestWaitFor(t *testing.T) {
	type State struct {
		Ready bool
		Step  int
	}

	t.Run("immediate match", func(t *testing.T) {
		store := Create(State{Ready: true, Step: 1})
		got, err := WaitFor(t.Context(), store, func(s State) bool { return s.Ready })
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !got.Ready || got.Step != 1 {
			t.Fatalf("unexpected state: %+v", got)
		}
	})

	t.Run("async goroutine match", func(t *testing.T) {
		store := Create(State{Ready: false, Step: 0})
		go func() {
			time.Sleep(10 * time.Millisecond)
			store.Update(func(s *State) { s.Step = 1 })
			time.Sleep(10 * time.Millisecond)
			store.Update(func(s *State) {
				s.Step = 2
				s.Ready = true
			})
		}()

		ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
		defer cancel()

		got, err := WaitFor(ctx, store, func(s State) bool { return s.Ready && s.Step == 2 })
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !got.Ready || got.Step != 2 {
			t.Fatalf("unexpected state: %+v", got)
		}
	})

	t.Run("context timeout", func(t *testing.T) {
		store := Create(State{Ready: false})
		ctx, cancel := context.WithTimeout(t.Context(), 20*time.Millisecond)
		defer cancel()

		_, err := WaitFor(ctx, store, func(s State) bool { return s.Ready })
		if err == nil {
			t.Fatal("expected timeout error, got nil")
		}
	})

	t.Run("context already canceled", func(t *testing.T) {
		store := Create(State{Ready: true})
		ctx, cancel := context.WithCancel(t.Context())
		cancel()

		_, err := WaitFor(ctx, store, func(s State) bool { return s.Ready })
		if err != context.Canceled {
			t.Fatalf("expected context.Canceled, got %v", err)
		}
	})
}

func TestSubscribeSelector_ConcurrentMultiWritersSync(t *testing.T) {
	type State struct {
		Value int
		Other int
	}

	store := Create(State{Value: 0})

	var mu sync.Mutex
	var lastSeen int
	unsub := SubscribeSelector(
		store,
		func(s State) int { return s.Value },
		func(newVal, _ int) {
			mu.Lock()
			lastSeen = newVal
			mu.Unlock()
		},
	)
	defer unsub()

	var wg sync.WaitGroup
	for w := range 16 {
		wg.Go(func() {
			for i := range 50 {
				v := (w*50 + i) % 5
				store.Update(func(s *State) {
					s.Value = v
				})
			}
		})
	}
	wg.Wait()

	finalVal := store.Get().Value
	mu.Lock()
	seenAfterBurst := lastSeen
	mu.Unlock()
	if seenAfterBurst != finalVal {
		t.Fatalf("expected lastSeen=%d to match store finalVal=%d", seenAfterBurst, finalVal)
	}

	// Verify a subsequent transition to a distinct value and back is never dropped.
	nextTarget := finalVal + 100
	store.Update(func(s *State) { s.Value = nextTarget })
	mu.Lock()
	if lastSeen != nextTarget {
		mu.Unlock()
		t.Fatalf("expected transition to %d to fire, got lastSeen=%d", nextTarget, lastSeen)
	}
	mu.Unlock()

	store.Update(func(s *State) { s.Value = finalVal })
	mu.Lock()
	if lastSeen != finalVal {
		mu.Unlock()
		t.Fatalf("expected transition back to %d to fire, got lastSeen=%d", finalVal, lastSeen)
	}
	mu.Unlock()
}

func TestSubscribeSelector_InterfaceWithUncomparableDynamicValue(t *testing.T) {
	type Envelope struct {
		Payload any
	}
	type State struct {
		Raw any
		Env Envelope
	}

	store := Create(State{
		Raw: []string{"a"},
		Env: Envelope{Payload: []string{"x"}},
	})

	var rawCalls, envCalls int
	unsubRaw := SubscribeSelector(
		store,
		func(s State) any { return s.Raw },
		func(_, _ any) { rawCalls++ },
	)
	defer unsubRaw()

	unsubEnv := SubscribeSelector(
		store,
		func(s State) Envelope { return s.Env },
		func(_, _ Envelope) { envCalls++ },
	)
	defer unsubEnv()

	// Updating with identical dynamic slice values must not panic and must bail out via DeepEqual.
	store.SetState(State{
		Raw: []string{"a"},
		Env: Envelope{Payload: []string{"x"}},
	})
	if rawCalls != 0 || envCalls != 0 {
		t.Fatalf("expected 0 calls for equal dynamic slice payloads, got raw=%d env=%d", rawCalls, envCalls)
	}

	// Updating with different dynamic slice values must fire without panicking.
	store.SetState(State{
		Raw: []string{"a", "b"},
		Env: Envelope{Payload: []string{"x", "y"}},
	})
	if rawCalls != 1 || envCalls != 1 {
		t.Fatalf("expected 1 call each for changed dynamic slice payloads, got raw=%d env=%d", rawCalls, envCalls)
	}
}

type testBearState struct {
	Bears int
	Honey int
}

func (s *testBearState) IncreasePopulation() { s.Bears++ }
func (s *testBearState) RemoveAllBears()     { s.Bears = 0 }
func (s *testBearState) UpdateBears(n int)   { s.Bears = n }
func (s *testBearState) UpdateHoney(n int)   { s.Honey = n }

func namedBearUpdater(s testBearState) testBearState {
	s.Bears += 100
	return s
}

func updateBearsViaHelper(s *Store[testBearState], n int) {
	s.Update(func(st *testBearState) {
		st.Bears = n
	})
}

func TestStoreHigherOrderActionsAndActionNames(t *testing.T) {
	store := Create(testBearState{Bears: 2, Honey: 5})

	var actions []string
	var subCalls int
	unsubSub := store.Subscribe(func(_, _ testBearState) {
		subCalls++
	})
	defer unsubSub()

	unsubAct := store.SubscribeAction(func(action string, _, _ testBearState) {
		actions = append(actions, action)
	})
	defer unsubAct()

	// 1. Nil / empty Update is a no-op.
	store.Update()
	store.Update(nil)
	if subCalls != 0 || len(actions) != 0 {
		t.Fatalf("expected empty Update to be a no-op, got subCalls=%d actions=%v", subCalls, actions)
	}

	// 2. Method expression via store.Action.
	inc := store.Action((*testBearState).IncreasePopulation)
	inc()
	if got := store.Get().Bears; got != 3 {
		t.Fatalf("expected Bears=3 after IncreasePopulation, got %d", got)
	}

	// 3. Curried Bind with two distinct methods of identical signature func(*testBearState, int).
	setBears10 := store.Action(Bind((*testBearState).UpdateBears, 10))
	setHoney20 := store.Action(Bind((*testBearState).UpdateHoney, 20))
	setBears10()
	setHoney20()
	if got := store.Get(); got.Bears != 10 || got.Honey != 20 {
		t.Fatalf("expected Bears=10 Honey=20, got %+v", got)
	}

	// 4. kites.Action(store, method) returning func(A).
	updateBears := Action(store, (*testBearState).UpdateBears)
	updateBears(7)
	if got := store.Get().Bears; got != 7 {
		t.Fatalf("expected Bears=7, got %d", got)
	}

	// 5. Variadic Update notifies subscribers once and joins action names.
	beforeCalls := subCalls
	store.Update((*testBearState).RemoveAllBears, (*testBearState).IncreasePopulation)
	if subCalls != beforeCalls+1 {
		t.Fatalf("expected variadic Update to notify once, delta=%d", subCalls-beforeCalls)
	}
	if got := store.Get().Bears; got != 1 {
		t.Fatalf("expected Bears=1 after RemoveAllBears + IncreasePopulation, got %d", got)
	}

	// 6. Named helper enclosing an anonymous closure, inline anonymous Update, Set, SetState, Reset.
	updateBearsViaHelper(store, 42)
	store.Update(func(s *testBearState) { s.Honey = 99 })
	store.Set(namedBearUpdater)
	store.Set(func(s testBearState) testBearState {
		s.Honey = 101
		return s
	})
	store.SetState(testBearState{Bears: 8, Honey: 8})
	store.Reset()

	want := []string{
		"IncreasePopulation",
		"UpdateBears",
		"UpdateHoney",
		"UpdateBears",
		"RemoveAllBears + IncreasePopulation",
		"updateBearsViaHelper",
		"Update",
		"namedBearUpdater",
		"Set",
		"SetState",
		"Reset",
	}
	if len(actions) != len(want) {
		t.Fatalf("expected %d actions %v, got %d actions %v", len(want), want, len(actions), actions)
	}
	for i := range want {
		if actions[i] != want[i] {
			t.Errorf("action[%d] = %q, want %q", i, actions[i], want[i])
		}
	}
}

type BenchState struct {
	ValueA int
	ValueB string
}

func BenchmarkStoreGet(b *testing.B) {
	store := Create(BenchState{ValueA: 42, ValueB: "hello"})

	for b.Loop() {
		_ = store.Get()
	}
}

func BenchmarkStoreSet(b *testing.B) {
	store := Create(BenchState{ValueA: 42, ValueB: "hello"})

	for i := 0; b.Loop(); i++ {
		store.Set(func(s BenchState) BenchState {
			s.ValueA = i
			return s
		})
	}
}

func BenchmarkStoreNotify(b *testing.B) {
	for _, numSubs := range []int{1, 10, 100} {
		b.Run(fmt.Sprintf("%d_subscribers", numSubs), func(b *testing.B) {
			store := Create(BenchState{ValueA: 42, ValueB: "hello"})
			var dummy int
			for range numSubs {
				store.Subscribe(func(newVal, oldVal BenchState) {
					dummy = newVal.ValueA
				})
			}
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				store.Set(func(s BenchState) BenchState {
					s.ValueA = i
					return s
				})
			}
			_ = dummy
		})
	}
}

func BenchmarkUseHook(b *testing.B) {
	hostRoot := kitextest.NewImmediateRoot()
	defer hostRoot.Unmount()

	store := Create(BenchState{ValueA: 1, ValueB: "hello"})

	comp := kitex.FC("Comp", func(_ kitex.NoProps) kitex.Node {
		val := Use(store, func(s BenchState) int {
			return s.ValueA
		})
		return kitextest.Group(kitextest.Props{Value: fmt.Sprintf("%d", val)})
	})

	hostRoot.Render(comp())

	b.Run("Bailout", func(b *testing.B) {
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			// Updating ValueB, ValueA is unchanged. Hook should bailout and not re-render component.
			store.Set(func(s BenchState) BenchState {
				s.ValueB = fmt.Sprintf("changed_%d", i)
				return s
			})
		}
	})

	b.Run("ReRender", func(b *testing.B) {
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			// Updating ValueA. Hook should NOT bailout and component should re-render.
			store.Set(func(s BenchState) BenchState {
				s.ValueA = i
				return s
			})
		}
	})
}
