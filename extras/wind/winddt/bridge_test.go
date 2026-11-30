package winddt_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"unsafe"

	"github.com/masterkeysrd/kite/backend/mock"
	"github.com/masterkeysrd/kite/devtools"
	"github.com/masterkeysrd/kite/devtools/inspector"
	"github.com/masterkeysrd/kite/element"
	"github.com/masterkeysrd/kite/engine"
	"github.com/masterkeysrd/kite/extras/kitex"
	"github.com/masterkeysrd/kite/extras/wind"
	"github.com/masterkeysrd/kite/extras/wind/winddt"
	"github.com/masterkeysrd/kite/promise"
)

type capture[T any] struct {
	mu    sync.Mutex
	value T
}

func (c *capture[T]) set(v T) {
	c.mu.Lock()
	c.value = v
	c.mu.Unlock()
}

func (c *capture[T]) get() T {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.value
}

func waitFor(t *testing.T, cond func() bool) bool {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return true
		}
		time.Sleep(2 * time.Millisecond)
	}
	return cond()
}

type userPayload struct {
	Name   string
	FetchN int
	OnTap  func()
	Stream chan int
	Ptr    unsafe.Pointer
}

func postAction(t *testing.T, baseURL string, action string, params any) (*http.Response, map[string]any) {
	t.Helper()
	bodyBytes, err := json.Marshal(map[string]any{
		"action": action,
		"params": params,
	})
	if err != nil {
		t.Fatalf("failed to marshal action body: %v", err)
	}
	resp, err := http.Post(baseURL+"/extensions/wind/action", "application/json", bytes.NewReader(bodyBytes))
	if err != nil {
		t.Fatalf("POST /extensions/wind/action failed: %v", err)
	}
	defer resp.Body.Close()

	var decoded map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&decoded); err != nil {
		t.Fatalf("failed to decode action response: %v", err)
	}
	return resp, decoded
}

func findWindSnapshot(t *testing.T, payload *inspector.InspectorPayload) []wind.QuerySnapshot {
	t.Helper()
	for _, ext := range payload.Extensions {
		if ext.ID == "wind" {
			snaps, ok := ext.Payload.([]wind.QuerySnapshot)
			if !ok {
				t.Fatalf("expected []wind.QuerySnapshot, got %T", ext.Payload)
			}
			return snaps
		}
	}
	t.Fatal("expected 'wind' extension in InspectorPayload")
	return nil
}

func TestWindDT_MiniPluginAndActions(t *testing.T) {
	winddt.ResetRegistry()
	defer winddt.ResetRegistry()

	b := mock.New(80, 24)
	eng := engine.New(b, engine.Options{NumWorkers: 2})
	defer eng.Stop()

	client := wind.NewClient()
	defer client.Close()

	var fetchCount atomic.Int64
	var dummyVal int
	fetcher := func(ctx context.Context, key string) *promise.Promise[userPayload] {
		return promise.Wrap(func(ctx context.Context) (userPayload, error) {
			n := int(fetchCount.Add(1))
			return userPayload{
				Name:   "Alice",
				FetchN: n,
				OnTap:  func() {},
				Stream: make(chan int),
				Ptr:    unsafe.Pointer(&dummyVal),
			}, nil
		})(ctx)
	}

	var latest capture[wind.Result[userPayload]]
	App := kitex.FC("UsersApp", func(_ kitex.NoProps) kitex.Node {
		res := wind.Use("users", fetcher)
		latest.set(res)
		return kitex.Box(kitex.BoxProps{ID: "users-box"}, kitex.Text(fmt.Sprintf("%s-%d", res.Data.Name, res.Data.FetchN)))
	})

	container := element.Box()
	eng.Document().AppendChild(container)
	kitex.Render(wind.Provider(wind.ProviderProps{Client: client}, App()), container)
	defer kitex.Render(nil, container)

	if !waitFor(t, func() bool {
		eng.Frame()
		r := latest.get()
		return !r.IsLoading && !r.IsFetching && r.Data.FetchN == 1
	}) {
		t.Fatalf("timed out waiting for initial query to resolve, got %+v", latest.get())
	}

	insp := inspector.New(eng)
	winddt.Register(insp, client)

	ext := insp.GetExtension("wind")
	if ext == nil {
		t.Fatal("expected 'wind' extension to be registered")
	}
	if len(ext.UIScript()) == 0 {
		t.Fatal("expected wind extension UIScript() to be non-empty")
	}

	payload := insp.TakeSnapshot()
	var windExtSnap *inspector.ExtensionSnapshot
	for i := range payload.Extensions {
		if payload.Extensions[i].ID == "wind" {
			windExtSnap = &payload.Extensions[i]
			break
		}
	}
	if windExtSnap == nil {
		t.Fatal("expected 'wind' extension in TakeSnapshot()")
	}
	if windExtSnap.Title != "Queries" {
		t.Errorf("expected extension Title 'Queries', got %q", windExtSnap.Title)
	}

	snaps := findWindSnapshot(t, payload)
	if len(snaps) != 1 {
		t.Fatalf("expected 1 query snapshot, got %d", len(snaps))
	}
	q := snaps[0]
	if q.Key != "users" || q.ID != "users" {
		t.Errorf("expected Key='users' and ID='users', got Key=%q ID=%q", q.Key, q.ID)
	}
	if q.Status != "success" {
		t.Errorf("expected Status='success', got %q", q.Status)
	}
	if q.IsFetching {
		t.Errorf("expected IsFetching=false, got true")
	}
	if !q.HasData {
		t.Errorf("expected HasData=true")
	}
	if q.Subscribers != 1 {
		t.Errorf("expected Subscribers=1, got %d", q.Subscribers)
	}
	if q.Version == 0 {
		t.Errorf("expected Version > 0, got %d", q.Version)
	}
	if q.UpdatedAt == "" {
		t.Errorf("expected non-empty UpdatedAt")
	}

	dataMap, ok := q.Data.(map[string]any)
	if !ok {
		t.Fatalf("expected cleaned Data to be map[string]any, got %T", q.Data)
	}
	if dataMap["Name"] != "Alice" || dataMap["FetchN"] != 1 {
		t.Errorf("unexpected cleaned Data fields: %+v", dataMap)
	}
	if _, hasFn := dataMap["OnTap"]; hasFn {
		t.Errorf("expected func field OnTap to be stripped from snapshot Data")
	}
	if _, hasCh := dataMap["Stream"]; hasCh {
		t.Errorf("expected chan field Stream to be stripped from snapshot Data")
	}
	if _, hasPtr := dataMap["Ptr"]; hasPtr {
		t.Errorf("expected unsafe.Pointer field Ptr to be stripped from snapshot Data")
	}

	srv := devtools.NewDevToolsServer(eng, insp)
	mux := http.NewServeMux()
	srv.SetupRoutes(mux)
	ts := httptest.NewServer(mux)
	defer ts.Close()

	// 1. Verify GET /extensions/wind/plugin.js serves plugin.js with 200 OK.
	resp, err := http.Get(ts.URL + "/extensions/wind/plugin.js")
	if err != nil {
		t.Fatalf("GET /extensions/wind/plugin.js failed: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected status 200, got %d", resp.StatusCode)
	}
	if ct := resp.Header.Get("Content-Type"); ct != "application/javascript; charset=utf-8" {
		t.Errorf("expected Content-Type 'application/javascript; charset=utf-8', got %q", ct)
	}
	scriptBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("failed reading plugin.js response body: %v", err)
	}
	script := string(scriptBytes)
	for _, needle := range []string{"registerPlugin", "id: 'wind'", "Sidebar", "Details"} {
		if !strings.Contains(script, needle) {
			t.Errorf("expected plugin.js to contain %q", needle)
		}
	}

	// 2. Verify POST /extensions/wind/action with "invalidate" triggers a refetch and updates data.
	actResp, actBody := postAction(t, ts.URL, "invalidate", map[string]string{"key": "users"})
	if actResp.StatusCode != http.StatusOK || actBody["ok"] != true {
		t.Fatalf("expected invalidate action to succeed, status=%d body=%+v", actResp.StatusCode, actBody)
	}

	if !waitFor(t, func() bool {
		eng.Frame()
		r := latest.get()
		return !r.IsFetching && r.Data.FetchN == 2
	}) {
		t.Fatalf("timed out waiting for invalidate refetch to complete, got %+v", latest.get())
	}

	snaps = findWindSnapshot(t, insp.TakeSnapshot())
	if dataMap, _ := snaps[0].Data.(map[string]any); dataMap["FetchN"] != 2 {
		t.Errorf("expected snapshot Data FetchN=2 after invalidate, got %+v", snaps[0].Data)
	}

	// 3. Verify POST /extensions/wind/action with "refetch" triggers another refetch.
	actResp, actBody = postAction(t, ts.URL, "refetch", map[string]string{"key": "users"})
	if actResp.StatusCode != http.StatusOK || actBody["ok"] != true {
		t.Fatalf("expected refetch action to succeed, status=%d body=%+v", actResp.StatusCode, actBody)
	}

	if !waitFor(t, func() bool {
		eng.Frame()
		r := latest.get()
		return !r.IsFetching && r.Data.FetchN == 3
	}) {
		t.Fatalf("timed out waiting for refetch action to complete, got %+v", latest.get())
	}

	// 4. Unmount component (entry remains cached until GcTime) and remove via action.
	kitex.Render(nil, container)
	eng.Frame()

	snaps = findWindSnapshot(t, insp.TakeSnapshot())
	if len(snaps) != 1 || snaps[0].Subscribers != 0 {
		t.Fatalf("expected 1 cached entry with 0 subscribers after unmount, got %+v", snaps)
	}

	actResp, actBody = postAction(t, ts.URL, "remove", map[string]string{"key": "users"})
	if actResp.StatusCode != http.StatusOK || actBody["ok"] != true {
		t.Fatalf("expected remove action to succeed, status=%d body=%+v", actResp.StatusCode, actBody)
	}

	eng.Frame()
	snaps = findWindSnapshot(t, insp.TakeSnapshot())
	if len(snaps) != 0 {
		t.Fatalf("expected 0 cached entries after remove, got %+v", snaps)
	}
}

func TestWindDT_CancelSortingErrorAndValidation(t *testing.T) {
	winddt.ResetRegistry()
	defer winddt.ResetRegistry()

	b := mock.New(80, 24)
	eng := engine.New(b, engine.Options{NumWorkers: 2})
	defer eng.Stop()

	client := wind.NewClient()
	defer client.Close()

	insp := inspector.New(eng)
	winddt.Register(insp, client)

	srv := devtools.NewDevToolsServer(eng, insp)
	mux := http.NewServeMux()
	srv.SetupRoutes(mux)
	ts := httptest.NewServer(mux)
	defer ts.Close()

	// Seed deterministic sorting test entries and an error entry.
	wind.SetQueryData(client, "zeta", map[string]any{"n": 2})
	wind.SetQueryData(client, "alpha", map[string]any{"n": 1})

	errFetcher := func(ctx context.Context, key string) *promise.Promise[string] {
		return promise.Wrap(func(ctx context.Context) (string, error) {
			return "", errors.New("boom")
		})(ctx)
	}

	started := make(chan struct{})
	cancelled := make(chan struct{})
	slowFetcher := func(ctx context.Context, key string) *promise.Promise[string] {
		return promise.Wrap(func(ctx context.Context) (string, error) {
			close(started)
			<-ctx.Done()
			close(cancelled)
			return "", ctx.Err()
		})(ctx)
	}

	var errRes capture[wind.Result[string]]
	Comp := kitex.FC("Comp", func(_ kitex.NoProps) kitex.Node {
		r1 := wind.Use("beta-err", errFetcher)
		r2 := wind.Use("mid-slow", slowFetcher)
		errRes.set(r1)
		return kitex.Box(kitex.BoxProps{}, kitex.Text(r2.Data))
	})

	container := element.Box()
	eng.Document().AppendChild(container)
	kitex.Render(wind.Provider(wind.ProviderProps{Client: client}, Comp()), container)
	defer kitex.Render(nil, container)

	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("expected slow query to start")
	}

	if !waitFor(t, func() bool {
		eng.Frame()
		return errRes.get().IsError
	}) {
		t.Fatalf("expected error query to fail, got %+v", errRes.get())
	}

	snaps := findWindSnapshot(t, insp.TakeSnapshot())
	if len(snaps) != 4 {
		t.Fatalf("expected 4 snapshots, got %d (%+v)", len(snaps), snaps)
	}
	gotKeys := []string{snaps[0].Key, snaps[1].Key, snaps[2].Key, snaps[3].Key}
	wantKeys := []string{"alpha", "beta-err", "mid-slow", "zeta"}
	for i := range wantKeys {
		if gotKeys[i] != wantKeys[i] {
			t.Fatalf("expected sorted keys %v, got %v", wantKeys, gotKeys)
		}
	}

	if snaps[1].Status != "error" || snaps[1].Error != "boom" {
		t.Errorf("expected beta-err snapshot to have Status='error' and Error='boom', got %+v", snaps[1])
	}
	if !snaps[2].IsFetching {
		t.Errorf("expected mid-slow snapshot to have IsFetching=true")
	}

	// Cancel in-flight query via HTTP action.
	actResp, actBody := postAction(t, ts.URL, "cancel", map[string]string{"id": "mid-slow"})
	if actResp.StatusCode != http.StatusOK || actBody["ok"] != true {
		t.Fatalf("expected cancel action to succeed, status=%d body=%+v", actResp.StatusCode, actBody)
	}

	select {
	case <-cancelled:
	case <-time.After(2 * time.Second):
		t.Fatal("expected cancel action to cancel in-flight query context")
	}

	snaps = findWindSnapshot(t, insp.TakeSnapshot())
	if snaps[2].IsFetching {
		t.Errorf("expected mid-slow IsFetching=false after cancel")
	}

	// Invalid / missing actions return 400 Bad Request.
	badResp, badBody := postAction(t, ts.URL, "unknown", map[string]string{"key": "alpha"})
	if badResp.StatusCode != http.StatusBadRequest || badBody["ok"] != false {
		t.Errorf("expected 400 for unknown action, got status=%d body=%+v", badResp.StatusCode, badBody)
	}

	missingResp, missingBody := postAction(t, ts.URL, "invalidate", map[string]string{"key": "does-not-exist"})
	if missingResp.StatusCode != http.StatusBadRequest || missingBody["ok"] != false {
		t.Errorf("expected 400 for missing key, got status=%d body=%+v", missingResp.StatusCode, missingBody)
	}
}
