package winddt_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"iter"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
	"unsafe"

	"github.com/masterkeysrd/kite/devtools/inspector"
	"github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/kitex/kitextest"
	"github.com/masterkeysrd/kite/x/internal/inspectortest"
	"github.com/masterkeysrd/kite/x/wind"
	"github.com/masterkeysrd/kite/x/wind/winddt"
)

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

func postAction(t *testing.T, mux http.Handler, action string, params any) (*httptest.ResponseRecorder, map[string]any) {
	t.Helper()
	bodyBytes, err := json.Marshal(map[string]any{
		"action": action,
		"params": params,
	})
	if err != nil {
		t.Fatalf("failed to marshal action body: %v", err)
	}
	resp := inspectortest.Request(mux, http.MethodPost, "/extensions/wind/action", bytes.NewReader(bodyBytes))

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

	client := wind.NewClient()
	t.Cleanup(client.Close)

	var fetchCount atomic.Int64
	var dummyVal int
	fetcher := func(ctx context.Context, key string) (userPayload, error) {
		n := int(fetchCount.Add(1))
		return userPayload{
			Name:   "Alice",
			FetchN: n,
			OnTap:  func() {},
			Stream: make(chan int),
			Ptr:    unsafe.Pointer(&dummyVal),
		}, nil
	}

	var latest wind.Result[userPayload]
	App := kitex.FC("UsersApp", func(_ kitex.NoProps) kitex.Node {
		res := wind.Use("users", fetcher)
		latest = res
		return kitex.Empty()
	})

	h := kitextest.Render(t, wind.Provider(wind.ProviderProps{Client: client}, App()))

	if !waitFor(t, func() bool {
		h.Flush()
		r := latest
		return !r.IsLoading && !r.IsFetching && r.Data.FetchN == 1
	}) {
		t.Fatalf("timed out waiting for initial query to resolve, got %+v", latest)
	}

	insp := inspector.New(inspectortest.Target{})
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

	mux := inspectortest.Routes(insp)

	resp := inspectortest.Request(mux, http.MethodGet, "/extensions/wind/plugin.js", nil)

	if resp.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", resp.Code)
	}
	if ct := resp.Header().Get("Content-Type"); ct != "application/javascript; charset=utf-8" {
		t.Errorf("expected Content-Type 'application/javascript; charset=utf-8', got %q", ct)
	}
	script := resp.Body.String()
	for _, needle := range []string{"registerPlugin", "id: 'wind'", "Sidebar", "Details"} {
		if !strings.Contains(script, needle) {
			t.Errorf("expected plugin.js to contain %q", needle)
		}
	}

	actResp, actBody := postAction(t, mux, "invalidate", map[string]string{"key": "users"})
	if actResp.Code != http.StatusOK || actBody["ok"] != true {
		t.Fatalf("expected invalidate action to succeed, status=%d body=%+v", actResp.Code, actBody)
	}

	if !waitFor(t, func() bool {
		h.Flush()
		r := latest
		return !r.IsFetching && r.Data.FetchN == 2
	}) {
		t.Fatalf("timed out waiting for invalidate refetch to complete, got %+v", latest)
	}

	snaps = findWindSnapshot(t, insp.TakeSnapshot())
	if dataMap, _ := snaps[0].Data.(map[string]any); dataMap["FetchN"] != 2 {
		t.Errorf("expected snapshot Data FetchN=2 after invalidate, got %+v", snaps[0].Data)
	}

	actResp, actBody = postAction(t, mux, "refetch", map[string]string{"key": "users"})
	if actResp.Code != http.StatusOK || actBody["ok"] != true {
		t.Fatalf("expected refetch action to succeed, status=%d body=%+v", actResp.Code, actBody)
	}

	if !waitFor(t, func() bool {
		h.Flush()
		r := latest
		return !r.IsFetching && r.Data.FetchN == 3
	}) {
		t.Fatalf("timed out waiting for refetch action to complete, got %+v", latest)
	}

	// 4. Unmount component (entry remains cached until GcTime) and remove via action.
	h.Root.Unmount()
	h.Flush()

	snaps = findWindSnapshot(t, insp.TakeSnapshot())
	if len(snaps) != 1 || snaps[0].Subscribers != 0 {
		t.Fatalf("expected 1 cached entry with 0 subscribers after unmount, got %+v", snaps)
	}

	actResp, actBody = postAction(t, mux, "remove", map[string]string{"key": "users"})
	if actResp.Code != http.StatusOK || actBody["ok"] != true {
		t.Fatalf("expected remove action to succeed, status=%d body=%+v", actResp.Code, actBody)
	}

	h.Flush()
	snaps = findWindSnapshot(t, insp.TakeSnapshot())
	if len(snaps) != 0 {
		t.Fatalf("expected 0 cached entries after remove, got %+v", snaps)
	}
}

func TestWindDT_CancelSortingErrorAndValidation(t *testing.T) {
	winddt.ResetRegistry()
	defer winddt.ResetRegistry()

	client := wind.NewClient()
	t.Cleanup(client.Close)

	insp := inspector.New(inspectortest.Target{})
	winddt.Register(insp, client)

	mux := inspectortest.Routes(insp)

	// Seed deterministic sorting test entries and an error entry.
	wind.SetQueryData(client, "zeta", map[string]any{"n": 2})
	wind.SetQueryData(client, "alpha", map[string]any{"n": 1})

	errFetcher := func(ctx context.Context, key string) (string, error) {
		return "", errors.New("boom")
	}

	started := make(chan struct{})
	cancelled := make(chan struct{})
	slowFetcher := func(ctx context.Context, key string) (string, error) {
		close(started)
		<-ctx.Done()
		close(cancelled)
		return "", ctx.Err()
	}

	var errRes wind.Result[string]
	Comp := kitex.FC("Comp", func(_ kitex.NoProps) kitex.Node {
		r1 := wind.Use("beta-err", errFetcher)
		wind.Use("mid-slow", slowFetcher)
		errRes = r1
		return kitex.Empty()
	})

	h := kitextest.Render(t, wind.Provider(wind.ProviderProps{Client: client}, Comp()))

	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("expected slow query to start")
	}

	if !waitFor(t, func() bool {
		h.Flush()
		return errRes.IsError
	}) {
		t.Fatalf("expected error query to fail, got %+v", errRes)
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
	actResp, actBody := postAction(t, mux, "cancel", map[string]string{"id": "mid-slow"})
	if actResp.Code != http.StatusOK || actBody["ok"] != true {
		t.Fatalf("expected cancel action to succeed, status=%d body=%+v", actResp.Code, actBody)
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
	badResp, badBody := postAction(t, mux, "unknown", map[string]string{"key": "alpha"})
	if badResp.Code != http.StatusBadRequest || badBody["ok"] != false {
		t.Errorf("expected 400 for unknown action, got status=%d body=%+v", badResp.Code, badBody)
	}

	missingResp, missingBody := postAction(t, mux, "invalidate", map[string]string{"key": "does-not-exist"})
	if missingResp.Code != http.StatusBadRequest || missingBody["ok"] != false {
		t.Errorf("expected 400 for missing key, got status=%d body=%+v", missingResp.Code, missingBody)
	}
}

func TestWindDTStreamSnapshot(t *testing.T) {
	winddt.ResetRegistry()
	t.Cleanup(winddt.ResetRegistry)
	client := wind.NewClient()
	t.Cleanup(client.Close)
	insp := inspector.New(inspectortest.Target{})
	winddt.Register(insp, client)
	source := func(ctx context.Context, _ string) iter.Seq2[string, error] {
		return func(yield func(string, error) bool) {
			if yield("connected", nil) {
				<-ctx.Done()
			}
		}
	}
	var stream wind.StreamResult[string]
	view := kitex.FC("LiveStream", func(kitex.NoProps) kitex.Node {
		stream = wind.UseStream("events", wind.Stream[string, string]{Source: source})
		return kitex.Empty()
	})
	h := kitextest.Render(t, wind.Provider(wind.ProviderProps{Client: client}, view()))
	if !waitFor(t, func() bool { h.Flush(); return stream.Status == "open" && stream.Data == "connected" }) {
		t.Fatalf("expected open stream, got %+v", stream)
	}
	snapshots := findWindSnapshot(t, insp.TakeSnapshot())
	if len(snapshots) != 1 {
		t.Fatalf("expected one stream snapshot, got %+v", snapshots)
	}
	snap := snapshots[0]
	if snap.Key != "events" || !snap.HasData || snap.Data != "connected" || snap.Subscribers != 1 {
		t.Fatalf("unexpected live stream snapshot: %+v", snap)
	}
}
