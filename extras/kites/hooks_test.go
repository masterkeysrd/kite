package kites

import (
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/extras/kitex"
	"github.com/masterkeysrd/kite/testenv"
)

type TestState struct {
	CountA int
	CountB int
}

func TestUseHookIntegration(t *testing.T) {
	doc := dom.NewDocument()
	container := kitex.Div(kitex.BoxProps{}).Instantiate(doc)[0].(dom.Element)
	defer kitex.Render(nil, container) // Clean up on exit

	store := Create(TestState{CountA: 10, CountB: 20})

	var renderCountA int32
	var renderCountB int32

	compA := kitex.FC("CompA", func(_ kitex.NoProps) kitex.Node {
		atomic.AddInt32(&renderCountA, 1)
		val := Use(store, func(s TestState) int {
			return s.CountA
		})
		// ID must be a string. We can use a simple formatted string to represent value.
		return kitex.Box(kitex.BoxProps{ID: string(rune(val))})
	})

	compB := kitex.FC("CompB", func(_ kitex.NoProps) kitex.Node {
		atomic.AddInt32(&renderCountB, 1)
		val := Use(store, func(s TestState) int {
			return s.CountB
		})
		return kitex.Box(kitex.BoxProps{ID: string(rune(val))})
	})

	parent := kitex.FC("Parent", func(_ kitex.NoProps) kitex.Node {
		return kitex.Box(kitex.BoxProps{}, compA(), compB())
	})

	// 1. Initial Render
	kitex.Render(parent(), container)

	if atomic.LoadInt32(&renderCountA) != 1 {
		t.Errorf("expected CompA to render 1 time initially, got %d", renderCountA)
	}
	if atomic.LoadInt32(&renderCountB) != 1 {
		t.Errorf("expected CompB to render 1 time initially, got %d", renderCountB)
	}

	// 2. Update CountA: only CompA should re-render
	store.Set(func(s TestState) TestState {
		s.CountA = 11
		return s
	})

	if atomic.LoadInt32(&renderCountA) != 2 {
		t.Errorf("expected CompA to re-render after updating CountA, got %d", renderCountA)
	}
	if atomic.LoadInt32(&renderCountB) != 1 {
		t.Errorf("expected CompB not to re-render, got %d", renderCountB)
	}

	// 3. Update CountB: only CompB should re-render
	store.Set(func(s TestState) TestState {
		s.CountB = 25
		return s
	})

	if atomic.LoadInt32(&renderCountA) != 2 {
		t.Errorf("expected CompA not to re-render, got %d", renderCountA)
	}
	if atomic.LoadInt32(&renderCountB) != 2 {
		t.Errorf("expected CompB to re-render after updating CountB, got %d", renderCountB)
	}

	// 4. Update unrelated (or update with same values): neither should re-render
	store.Set(func(s TestState) TestState {
		return s
	})

	if atomic.LoadInt32(&renderCountA) != 2 {
		t.Errorf("expected CompA not to re-render when state is unchanged, got %d", renderCountA)
	}
	if atomic.LoadInt32(&renderCountB) != 2 {
		t.Errorf("expected CompB not to re-render when state is unchanged, got %d", renderCountB)
	}
}

func TestUseHook_SliceSelectionAndCustomEquality(t *testing.T) {
	type Message struct {
		ID   string
		Text string
	}
	type ChatState struct {
		Status   string
		Messages []Message
	}

	doc := dom.NewDocument()
	container := kitex.Div(kitex.BoxProps{}).Instantiate(doc)[0].(dom.Element)
	defer kitex.Render(nil, container)

	store := Create(ChatState{
		Status:   "idle",
		Messages: []Message{{ID: "1", Text: "Hello"}},
	})

	var transcriptRenders int32
	var countOnlyRenders int32
	var lastRenderedText string

	transcript := kitex.FC("Transcript", func(_ kitex.NoProps) kitex.Node {
		atomic.AddInt32(&transcriptRenders, 1)
		msgs := Use(store, func(s ChatState) []Message {
			return s.Messages
		})
		lastRenderedText = msgs[len(msgs)-1].Text
		return kitex.Box(kitex.BoxProps{}, kitex.Text(lastRenderedText))
	})

	countBadge := kitex.FC("CountBadge", func(_ kitex.NoProps) kitex.Node {
		atomic.AddInt32(&countOnlyRenders, 1)
		msgs := UseWith(store, func(s ChatState) []Message {
			return s.Messages
		}, func(a, b []Message) bool {
			return len(a) == len(b)
		})
		return kitex.Box(kitex.BoxProps{}, kitex.Text(fmt.Sprintf("%d", len(msgs))))
	})

	app := kitex.FC("App", func(_ kitex.NoProps) kitex.Node {
		return kitex.Box(kitex.BoxProps{}, transcript(), countBadge())
	})

	kitex.Render(app(), container)

	if atomic.LoadInt32(&transcriptRenders) != 1 || atomic.LoadInt32(&countOnlyRenders) != 1 {
		t.Fatalf("expected 1 initial render each, got transcript=%d count=%d", transcriptRenders, countOnlyRenders)
	}

	// Stream a token by mutating the last message in-place inside Update:
	// Transcript should re-render (content changed), CountBadge should bail out (len unchanged).
	store.Update(func(s *ChatState) {
		s.Messages[len(s.Messages)-1].Text += " world"
	})

	if atomic.LoadInt32(&transcriptRenders) != 2 {
		t.Fatalf("expected Transcript to re-render on in-place slice mutation, got %d", transcriptRenders)
	}
	if lastRenderedText != "Hello world" {
		t.Fatalf("expected lastRenderedText='Hello world', got %q", lastRenderedText)
	}
	if atomic.LoadInt32(&countOnlyRenders) != 1 {
		t.Fatalf("expected CountBadge to bail out when length is unchanged, got %d", countOnlyRenders)
	}

	// Append a new message: both Transcript and CountBadge should re-render.
	store.Update(func(s *ChatState) {
		s.Messages = append(s.Messages, Message{ID: "2", Text: "Done"})
	})

	if atomic.LoadInt32(&transcriptRenders) != 3 || atomic.LoadInt32(&countOnlyRenders) != 2 {
		t.Fatalf("expected transcript=3 and count=2 renders, got transcript=%d count=%d", transcriptRenders, countOnlyRenders)
	}
}

func TestUseHook_ConcurrentStreamingAndRendering(t *testing.T) {
	type Message struct {
		ID      string
		Content string
	}
	type AppState struct {
		AuthStatus string
		Messages   []Message
		Tokens     int
	}

	env := testenv.New(t, 80, 24)
	store := Create(AppState{
		AuthStatus: "checking",
		Messages:   []Message{{ID: "m1", Content: ""}},
	})

	var latestAuth string
	var latestTokens int
	var latestMsgCount int

	app := kitex.FC("ConcurrentApp", func(_ kitex.NoProps) kitex.Node {
		state := store.Use()
		msgs := Use(store, func(s AppState) []Message {
			return s.Messages
		})
		latestAuth = state.AuthStatus
		latestTokens = state.Tokens
		latestMsgCount = len(msgs)

		children := make([]kitex.Node, 0, len(msgs)+1)
		children = append(children, kitex.Text(fmt.Sprintf("auth:%s tokens:%d", state.AuthStatus, state.Tokens)))
		for _, m := range msgs {
			children = append(children, kitex.Box(kitex.BoxProps{Key: m.ID}, kitex.Text(m.Content)))
		}
		return kitex.Box(kitex.BoxProps{}, children...)
	})

	root := kitex.Div(kitex.BoxProps{}).Instantiate(env.Document())[0].(dom.Element)
	env.Mount(root)
	kitex.Render(app(), root)
	env.Engine.Frame()

	const numWriters = 8
	const updatesPerWriter = 25
	done := make(chan struct{})
	var wg sync.WaitGroup

	// Simulate background OAuth check + server event writers + token stream mutating store concurrently.
	for w := range numWriters {
		wg.Go(func() {
			for i := range updatesPerWriter {
				store.Update(func(s *AppState) {
					s.Tokens++
					if w == 0 && i == updatesPerWriter-1 {
						s.AuthStatus = "authenticated"
					}
					last := len(s.Messages) - 1
					s.Messages[last].Content += "x"
					if i%10 == 0 && len(s.Messages) < 10 {
						s.Messages = append(s.Messages, Message{
							ID:      fmt.Sprintf("m-%d-%d", w, i),
							Content: "tok",
						})
					}
				})
			}
		})
	}

	go func() {
		wg.Wait()
		close(done)
	}()

	// Drive frames on the drawing thread while background goroutines mutate the store.
	for {
		select {
		case <-done:
			env.Engine.Frame()
			env.Engine.Frame()
			goto finished
		default:
			env.Engine.Frame()
		}
	}

finished:
	expected := store.Get()
	if latestTokens != expected.Tokens {
		t.Fatalf("expected rendered tokens %d to match store %d", latestTokens, expected.Tokens)
	}
	if latestAuth != "authenticated" {
		t.Fatalf("expected rendered auth 'authenticated', got %q", latestAuth)
	}
	if latestMsgCount != len(expected.Messages) {
		t.Fatalf("expected rendered msg count %d, got %d", len(expected.Messages), latestMsgCount)
	}
}

type BearState struct {
	Bears int
	Honey int
}

func (s *BearState) IncreasePopulation() { s.Bears++ }
func (s *BearState) RemoveAllBears()     { s.Bears = 0 }
func (s *BearState) UpdateBears(n int)   { s.Bears = n }

func TestStateMethodActionsAndUse(t *testing.T) {
	doc := dom.NewDocument()
	container := kitex.Div(kitex.BoxProps{}).Instantiate(doc)[0].(dom.Element)
	defer kitex.Render(nil, container)

	bears := Create(BearState{Bears: 2, Honey: 10})

	var fullRenders atomic.Int32
	var sliceRenders atomic.Int32
	var lastFullBears int
	var lastSliceBears int

	fullComp := kitex.FC("FullBear", func(_ kitex.NoProps) kitex.Node {
		fullRenders.Add(1)
		state := bears.Use()
		lastFullBears = state.Bears
		return kitex.Box(kitex.BoxProps{}, kitex.Text(fmt.Sprintf("bears:%d honey:%d", state.Bears, state.Honey)))
	})

	sliceComp := kitex.FC("SliceBear", func(_ kitex.NoProps) kitex.Node {
		sliceRenders.Add(1)
		count := Use(bears, func(s BearState) int { return s.Bears })
		lastSliceBears = count
		return kitex.Box(kitex.BoxProps{}, kitex.Text(fmt.Sprintf("bears:%d", count)))
	})

	app := kitex.FC("BearApp", func(_ kitex.NoProps) kitex.Node {
		return kitex.Box(kitex.BoxProps{}, fullComp(), sliceComp())
	})

	kitex.Render(app(), container)

	if fullRenders.Load() != 1 || sliceRenders.Load() != 1 {
		t.Fatalf("expected 1 initial render each, got full=%d slice=%d", fullRenders.Load(), sliceRenders.Load())
	}
	if lastFullBears != 2 || lastSliceBears != 2 {
		t.Fatalf("expected initial bears=2, got full=%d slice=%d", lastFullBears, lastSliceBears)
	}

	inc := bears.Action((*BearState).IncreasePopulation)
	inc()
	if fullRenders.Load() != 2 || sliceRenders.Load() != 2 {
		t.Fatalf("expected both to re-render, got full=%d slice=%d", fullRenders.Load(), sliceRenders.Load())
	}
	if lastFullBears != 3 || lastSliceBears != 3 {
		t.Fatalf("expected bears=3, got full=%d slice=%d", lastFullBears, lastSliceBears)
	}

	// Updating Honey only re-renders fullComp (via bears.Use()), not sliceComp (selector on Bears).
	bears.Update(func(s *BearState) { s.Honey = 99 })
	if fullRenders.Load() != 3 || sliceRenders.Load() != 2 {
		t.Fatalf("expected full=3 slice=2, got full=%d slice=%d", fullRenders.Load(), sliceRenders.Load())
	}

	setBears10 := bears.Action(Bind((*BearState).UpdateBears, 10))
	setBears10()
	if lastFullBears != 10 || lastSliceBears != 10 {
		t.Fatalf("expected bears=10 after Bind UpdateBears, got full=%d slice=%d", lastFullBears, lastSliceBears)
	}

	updateBears := Action(bears, (*BearState).UpdateBears)
	updateBears(5)
	if lastFullBears != 5 || lastSliceBears != 5 {
		t.Fatalf("expected bears=5 after kites.Action UpdateBears, got full=%d slice=%d", lastFullBears, lastSliceBears)
	}

	bears.Update((*BearState).RemoveAllBears)
	if lastFullBears != 0 || lastSliceBears != 0 {
		t.Fatalf("expected bears=0 after RemoveAllBears, got full=%d slice=%d", lastFullBears, lastSliceBears)
	}
}

func TestStoreContext_ActionOnlyAndUseContext(t *testing.T) {
	bearCtx := NewContext(BearState{Bears: 1, Honey: 10})

	if bearCtx.Default().Get().Bears != 1 {
		t.Fatalf("expected default store bears=1, got %d", bearCtx.Default().Get().Bears)
	}

	doc := dom.NewDocument()
	container := kitex.Div(kitex.BoxProps{}).Instantiate(doc)[0].(dom.Element)
	defer kitex.Render(nil, container)

	scoped := Create(BearState{Bears: 5, Honey: 10})

	var displayRenders atomic.Int32
	var controlsRenders atomic.Int32
	var displayedBears int
	var capturedStore *Store[BearState]
	var incAction func()
	var setTenAction func()

	bearDisplay := kitex.FC("BearDisplay", func(_ kitex.NoProps) kitex.Node {
		displayRenders.Add(1)
		count := UseContext(bearCtx, func(s BearState) int { return s.Bears })
		displayedBears = count
		return kitex.Box(kitex.BoxProps{}, kitex.Text(fmt.Sprintf("%d", count)))
	})

	bearControls := kitex.FC("BearControls", func(_ kitex.NoProps) kitex.Node {
		controlsRenders.Add(1)
		// Store() and Action() must NOT subscribe to state mutations.
		capturedStore = bearCtx.Store()
		incAction = bearCtx.Action((*BearState).IncreasePopulation)
		setTenAction = bearCtx.Action(Bind((*BearState).UpdateBears, 10))
		return kitex.Box(kitex.BoxProps{}, kitex.Text("controls"))
	})

	root := bearCtx.Provider(scoped, bearDisplay(), bearControls())
	kitex.Render(root, container)

	if displayRenders.Load() != 1 || controlsRenders.Load() != 1 {
		t.Fatalf("expected 1 initial render each, got display=%d controls=%d", displayRenders.Load(), controlsRenders.Load())
	}
	if displayedBears != 5 || capturedStore != scoped {
		t.Fatalf("expected scoped store (bears=5), got bears=%d sameStore=%v", displayedBears, capturedStore == scoped)
	}

	incAction()

	if displayedBears != 6 || displayRenders.Load() != 2 {
		t.Fatalf("expected BearDisplay to re-render with bears=6, got renders=%d bears=%d", displayRenders.Load(), displayedBears)
	}
	if controlsRenders.Load() != 1 {
		t.Fatalf("expected action-only BearControls NOT to re-render, got %d renders", controlsRenders.Load())
	}

	setTenAction()
	if displayedBears != 10 || displayRenders.Load() != 3 {
		t.Fatalf("expected BearDisplay to re-render with bears=10, got renders=%d bears=%d", displayRenders.Load(), displayedBears)
	}
	if controlsRenders.Load() != 1 {
		t.Fatalf("expected action-only BearControls NOT to re-render, got %d renders", controlsRenders.Load())
	}
	if bearCtx.Default().Get().Bears != 1 {
		t.Fatalf("expected default store to remain untouched at 1, got %d", bearCtx.Default().Get().Bears)
	}
}

func TestStoreContext_ParallelIsolation(t *testing.T) {
	bearCtx := NewContext(BearState{Bears: 0, Honey: 10})

	type bearCounterProps struct {
		renderedCh chan int
	}

	bearCounter := kitex.FC("ParallelBearCounter", func(p bearCounterProps) kitex.Node {
		bears := UseContextWith(
			bearCtx,
			func(s BearState) int { return s.Bears },
			func(a, b int) bool { return a == b },
		)
		kitex.UseLayoutEffectEveryRender(func() {
			p.renderedCh <- bears
		})
		return kitex.Box(kitex.BoxProps{ID: fmt.Sprintf("bears=%d", bears)}, kitex.Text(fmt.Sprintf("bears=%d", bears)))
	})

	for i := range 6 {
		t.Run(fmt.Sprintf("worker_%d", i), func(t *testing.T) {
			t.Parallel()

			initial := (i + 1) * 10
			localStore := Create(BearState{Bears: initial, Honey: 10})
			renderedCh := make(chan int, 16)

			doc := dom.NewDocument()
			container := kitex.Div(kitex.BoxProps{}).Instantiate(doc)[0].(dom.Element)
			defer kitex.Render(nil, container)

			kitex.Render(bearCtx.Provider(localStore, bearCounter.Props(bearCounterProps{renderedCh: renderedCh})), container)

			localStore.Update((*BearState).IncreasePopulation)
			localStore.Update((*BearState).IncreasePopulation)

			expected := initial + 2
			deadline := time.After(2 * time.Second)
		waitLoop:
			for {
				select {
				case got := <-renderedCh:
					if got == expected {
						break waitLoop
					}
				case <-deadline:
					t.Fatalf("worker %d: timed out waiting for rendered bears=%d", i, expected)
				}
			}

			if got := localStore.Get().Bears; got != expected {
				t.Fatalf("worker %d: expected bears=%d, got %d", i, expected, got)
			}
			if got := bearCtx.Default().Get().Bears; got != 0 {
				t.Fatalf("worker %d: default store polluted, got %d", i, got)
			}
		})
	}
}
