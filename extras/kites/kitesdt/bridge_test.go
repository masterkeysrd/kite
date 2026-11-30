package kitesdt_test

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/masterkeysrd/kite/backend/mock"
	"github.com/masterkeysrd/kite/devtools"
	"github.com/masterkeysrd/kite/devtools/inspector"
	"github.com/masterkeysrd/kite/engine"
	"github.com/masterkeysrd/kite/extras/kites"
	"github.com/masterkeysrd/kite/extras/kites/kitesdt"
)

type CounterState struct {
	Count    int
	Label    string
	Tags     []string
	OnChange func()
	Signals  chan int
}

func (s *CounterState) Increment(label string) {
	s.Count++
	s.Label = label
	s.Tags = append(s.Tags, label)
}

type BearState struct {
	Bears int
	Honey int
}

func (s *BearState) IncreasePopulation() { s.Bears++ }
func (s *BearState) UpdateBears(n int)   { s.Bears = n }

func TestKitesDT_SnapshotPluginAndActions(t *testing.T) {
	kitesdt.ResetRegistry()
	defer kitesdt.ResetRegistry()

	b := mock.New(80, 24)
	eng := engine.New(b, engine.Options{})
	defer eng.Stop()

	initial := CounterState{
		Count:    0,
		Label:    "init",
		Tags:     []string{"seed"},
		OnChange: func() {},
		Signals:  make(chan int),
	}
	store := kites.Create(initial)
	defer close(initial.Signals)

	// Attach an extra subscriber to verify SubscriberCount tracking.
	extraUnsub := store.Subscribe(func(_, _ CounterState) {})
	defer extraUnsub()

	kitesdt.Track("counter", store)

	// Record 3 state transitions using higher-order actions.
	increment := kites.Action(store, (*CounterState).Increment)
	increment("step-1")
	increment("step-2")
	store.Update(kites.Bind((*CounterState).Increment, "step-3"))

	insp := inspector.New(eng)
	kitesdt.Register(insp)

	ext := insp.GetExtension("kites")
	if ext == nil {
		t.Fatal("expected 'kites' extension to be registered")
	}
	if ext.Title() != "Stores" {
		t.Errorf("expected extension Title 'Stores', got %q", ext.Title())
	}
	if len(ext.UIScript()) == 0 {
		t.Fatal("expected kites extension UIScript() to be non-empty")
	}

	payload := insp.TakeSnapshot()
	if len(payload.Extensions) != 1 {
		t.Fatalf("expected 1 extension snapshot, got %d", len(payload.Extensions))
	}

	extSnap := payload.Extensions[0]
	if extSnap.ID != "kites" || extSnap.Title != "Stores" {
		t.Fatalf("unexpected extension snapshot header: %+v", extSnap)
	}

	stores, ok := extSnap.Payload.([]kites.StoreSnapshot)
	if !ok {
		t.Fatalf("expected []kites.StoreSnapshot, got %T", extSnap.Payload)
	}
	if len(stores) != 1 {
		t.Fatalf("expected 1 tracked store snapshot, got %d", len(stores))
	}

	snap := stores[0]
	if snap.ID == "" {
		t.Fatal("expected non-empty store ID")
	}
	if snap.Name != "counter" {
		t.Errorf("expected store Name 'counter', got %q", snap.Name)
	}
	if !strings.Contains(snap.TypeName, "CounterState") {
		t.Errorf("expected TypeName containing 'CounterState', got %q", snap.TypeName)
	}
	if snap.Subscribers != store.SubscriberCount() || snap.Subscribers < 2 {
		t.Errorf("expected Subscribers=%d (>=2), got %d", store.SubscriberCount(), snap.Subscribers)
	}

	stateMap, ok := snap.State.(map[string]any)
	if !ok {
		t.Fatalf("expected cleaned state map, got %T", snap.State)
	}
	if stateMap["Count"] != 3 || stateMap["Label"] != "step-3" {
		t.Errorf("unexpected current state map: %+v", stateMap)
	}
	if stateMap["OnChange"] != "ƒ () {}" {
		t.Errorf("expected non-nil func formatted as 'ƒ () {}', got %#v", stateMap["OnChange"])
	}
	if _, hasChan := stateMap["Signals"]; hasChan {
		t.Errorf("expected chan field 'Signals' to be stripped, got %#v", stateMap["Signals"])
	}

	initMap, ok := snap.Initial.(map[string]any)
	if !ok {
		t.Fatalf("expected cleaned initial state map, got %T", snap.Initial)
	}
	if initMap["Count"] != 0 || initMap["Label"] != "init" {
		t.Errorf("unexpected initial state map: %+v", initMap)
	}

	if len(snap.History) != 3 {
		t.Fatalf("expected 3 mutation history entries, got %d", len(snap.History))
	}
	for i, h := range snap.History {
		wantSeq := uint64(i + 1)
		if h.Seq != wantSeq {
			t.Errorf("history[%d].Seq = %d, want %d", i, h.Seq, wantSeq)
		}
		if h.Timestamp == "" {
			t.Errorf("history[%d].Timestamp should not be empty", i)
		}
		if h.Action != "Increment" {
			t.Errorf("history[%d].Action = %q, want %q", i, h.Action, "Increment")
		}
		hm, ok := h.State.(map[string]any)
		if !ok || hm["Count"] != i+1 {
			t.Errorf("history[%d].State = %#v, want Count=%d", i, h.State, i+1)
		}
		pm, ok := h.PrevState.(map[string]any)
		if !ok || pm["Count"] != i {
			t.Errorf("history[%d].PrevState = %#v, want Count=%d", i, h.PrevState, i)
		}
	}

	// Ensure full InspectorPayload marshals cleanly to JSON (even with func/chan in state).
	if _, err := json.Marshal(payload); err != nil {
		t.Fatalf("json.Marshal(payload) failed: %v", err)
	}

	// Start DevTools HTTP server for plugin.js and action endpoint tests.
	srv := devtools.NewDevToolsServer(eng, insp)
	mux := http.NewServeMux()
	srv.SetupRoutes(mux)
	ts := httptest.NewServer(mux)
	defer ts.Close()

	// 1. Verify GET /extensions/kites/plugin.js returns 200 OK.
	resp, err := http.Get(ts.URL + "/extensions/kites/plugin.js")
	if err != nil {
		t.Fatalf("GET /extensions/kites/plugin.js failed: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected status 200, got %d", resp.StatusCode)
	}
	if ct := resp.Header.Get("Content-Type"); ct != "application/javascript; charset=utf-8" {
		t.Errorf("expected Content-Type 'application/javascript; charset=utf-8', got %q", ct)
	}
	bodyBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("failed reading plugin.js response body: %v", err)
	}
	body := string(bodyBytes)
	for _, want := range []string{
		"registerPlugin",
		"Sidebar",
		"Details",
		"clear_history",
		"revert",
		"reset",
		"@@INIT",
		"Diff",
		"State",
		"Raw",
		"Time-Travel Here",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("expected plugin.js to contain %q", want)
		}
	}

	// 2. Verify POST /extensions/kites/action "revert" time-travels to snapshot #1.
	revertBody := fmt.Sprintf(`{"action":"revert","params":{"storeId":%q,"seq":1}}`, snap.ID)
	revertResp, err := http.Post(ts.URL+"/extensions/kites/action", "application/json", strings.NewReader(revertBody))
	if err != nil {
		t.Fatalf("POST revert failed: %v", err)
	}
	revertResp.Body.Close()
	if revertResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 OK for revert, got %d", revertResp.StatusCode)
	}

	reverted := store.Get()
	if reverted.Count != 1 || reverted.Label != "step-1" || len(reverted.Tags) != 2 || reverted.Tags[1] != "step-1" {
		t.Fatalf("expected store reverted to step-1 snapshot, got %+v", reverted)
	}
	if reverted.OnChange == nil {
		t.Error("expected strongly-typed OnChange func to be preserved on revert")
	}

	// 3. Verify POST /extensions/kites/action "reset" restores initial state.
	resetBody := fmt.Sprintf(`{"action":"reset","params":{"storeId":%q}}`, snap.ID)
	resetResp, err := http.Post(ts.URL+"/extensions/kites/action", "application/json", strings.NewReader(resetBody))
	if err != nil {
		t.Fatalf("POST reset failed: %v", err)
	}
	resetResp.Body.Close()
	if resetResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 OK for reset, got %d", resetResp.StatusCode)
	}

	resetState := store.Get()
	if resetState.Count != 0 || resetState.Label != "init" || len(resetState.Tags) != 1 || resetState.Tags[0] != "seed" {
		t.Fatalf("expected store reset to initial state, got %+v", resetState)
	}

	// 4. Verify POST /extensions/kites/action "clear_history" clears recorded history.
	clearBody := fmt.Sprintf(`{"action":"clear_history","params":{"storeId":%q}}`, snap.ID)
	clearResp, err := http.Post(ts.URL+"/extensions/kites/action", "application/json", strings.NewReader(clearBody))
	if err != nil {
		t.Fatalf("POST clear_history failed: %v", err)
	}
	clearResp.Body.Close()
	if clearResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 OK for clear_history, got %d", clearResp.StatusCode)
	}

	afterClear := insp.TakeSnapshot().Extensions[0].Payload.([]kites.StoreSnapshot)[0]
	if len(afterClear.History) != 0 {
		t.Errorf("expected history cleared (0 entries), got %d", len(afterClear.History))
	}

	// 5. Verify invalid action / seq / storeId return 400 Bad Request.
	for _, tc := range []struct {
		name string
		body string
	}{
		{"unknown action", fmt.Sprintf(`{"action":"bogus","params":{"storeId":%q}}`, snap.ID)},
		{"missing storeId", `{"action":"reset","params":{}}`},
		{"unknown storeId", `{"action":"reset","params":{"storeId":"store-999"}}`},
		{"unknown seq", fmt.Sprintf(`{"action":"revert","params":{"storeId":%q,"seq":9999}}`, snap.ID)},
	} {
		errResp, err := http.Post(ts.URL+"/extensions/kites/action", "application/json", strings.NewReader(tc.body))
		if err != nil {
			t.Fatalf("%s POST failed: %v", tc.name, err)
		}
		errResp.Body.Close()
		if errResp.StatusCode != http.StatusBadRequest {
			t.Errorf("%s: expected 400 Bad Request, got %d", tc.name, errResp.StatusCode)
		}
	}
}

func TestKitesDT_ActionNamesAndPrevState(t *testing.T) {
	kitesdt.ResetRegistry()
	defer kitesdt.ResetRegistry()

	store := kites.Create(BearState{Bears: 1, Honey: 5})
	kitesdt.Track("bears", store)

	store.Update((*BearState).IncreasePopulation)
	store.Update(kites.Bind((*BearState).UpdateBears, 10))
	store.Reset()

	b := mock.New(40, 10)
	eng := engine.New(b, engine.Options{})
	defer eng.Stop()

	insp := inspector.New(eng)
	kitesdt.Register(insp)

	snaps := insp.TakeSnapshot().Extensions[0].Payload.([]kites.StoreSnapshot)
	if len(snaps) != 1 {
		t.Fatalf("expected 1 store snapshot, got %d", len(snaps))
	}

	hist := snaps[0].History
	wantActions := []string{"IncreasePopulation", "UpdateBears", "Reset"}
	if len(hist) != len(wantActions) {
		t.Fatalf("expected %d history entries, got %d", len(wantActions), len(hist))
	}
	for i, want := range wantActions {
		if hist[i].Action != want {
			t.Errorf("history[%d].Action = %q, want %q", i, hist[i].Action, want)
		}
	}

	if prev := hist[1].PrevState.(map[string]any); prev["Bears"] != 2 {
		t.Errorf("expected history[1].PrevState.Bears=2, got %+v", prev)
	}
	if cur := hist[1].State.(map[string]any); cur["Bears"] != 10 {
		t.Errorf("expected history[1].State.Bears=10, got %+v", cur)
	}
}

func TestKitesDT_BoundedHistoryAndUntrack(t *testing.T) {
	kitesdt.ResetRegistry()
	defer kitesdt.ResetRegistry()

	s := kites.Create(0)
	kitesdt.Track("nums", s)
	// Re-tracking the same underlying store updates its name without duplicating.
	kitesdt.Track("numbers", s)

	for i := 1; i <= 65; i++ {
		s.SetState(i)
	}

	b := mock.New(40, 10)
	eng := engine.New(b, engine.Options{})
	defer eng.Stop()

	insp := inspector.New(eng)
	kitesdt.Register(insp)

	payload := insp.TakeSnapshot()
	snaps := payload.Extensions[0].Payload.([]kites.StoreSnapshot)
	if len(snaps) != 1 {
		t.Fatalf("expected 1 deduplicated store, got %d", len(snaps))
	}
	if snaps[0].Name != "numbers" {
		t.Errorf("expected updated name 'numbers', got %q", snaps[0].Name)
	}
	if len(snaps[0].History) != 50 {
		t.Fatalf("expected bounded history of 50 entries, got %d", len(snaps[0].History))
	}
	if snaps[0].History[0].Seq != 16 || snaps[0].History[49].Seq != 65 {
		t.Errorf("unexpected history bounds: first=%d, last=%d", snaps[0].History[0].Seq, snaps[0].History[49].Seq)
	}

	// Untrack removes the store and detaches its subscriber.
	subsBefore := s.SubscriberCount()
	kitesdt.Untrack(s)
	if s.SubscriberCount() != subsBefore-1 {
		t.Errorf("expected SubscriberCount to decrease by 1 after Untrack, before=%d after=%d", subsBefore, s.SubscriberCount())
	}

	afterUntrack := insp.TakeSnapshot().Extensions[0].Payload.([]kites.StoreSnapshot)
	if len(afterUntrack) != 0 {
		t.Errorf("expected 0 tracked stores after Untrack, got %d", len(afterUntrack))
	}
}

func TestKitesDT_ConcurrentUpdatesAndSnapshots(t *testing.T) {
	kitesdt.ResetRegistry()
	defer kitesdt.ResetRegistry()

	s := kites.Create(map[string]int{"n": 0})
	kitesdt.Track("concurrent", s)

	b := mock.New(40, 10)
	eng := engine.New(b, engine.Options{})
	defer eng.Stop()

	insp := inspector.New(eng)
	kitesdt.Register(insp)

	var wg sync.WaitGroup
	for g := range 4 {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			for i := range 25 {
				s.Update(func(m *map[string]int) {
					(*m)["n"]++
					(*m)[fmt.Sprintf("g%d", id)] = i
				})
				_ = insp.TakeSnapshot()
			}
		}(g)
	}
	wg.Wait()

	if got := s.Get()["n"]; got != 100 {
		t.Errorf("expected final n=100, got %d", got)
	}
}
