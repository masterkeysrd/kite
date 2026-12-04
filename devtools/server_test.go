package devtools_test

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/masterkeysrd/kite/ports/tui"
	"github.com/masterkeysrd/kite/ports/tui/backend/mock"
	"github.com/masterkeysrd/kite/devtools"
	"github.com/masterkeysrd/kite/devtools/inspector"
	"github.com/masterkeysrd/kite/ports/tui/element"
)

func TestDevToolsInstallServerLifecycle(t *testing.T) {
	occupied, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer occupied.Close()

	requested := occupied.Addr().String()

	for cycle := range 2 {
		eng := tui.New(mock.New(40, 10))
		t.Cleanup(eng.Stop)

		insp, err := devtools.Install(eng, devtools.Options{
			ServerAddr: requested,
		})
		if err != nil {
			t.Fatal(err)
		}

		addr := insp.ServerAddr()
		host, port, err := net.SplitHostPort(addr)
		if err != nil {
			t.Fatalf("cycle %d: invalid bound address %q: %v", cycle, addr, err)
		}
		if host != "127.0.0.1" || port == "0" {
			t.Fatalf("cycle %d: expected concrete loopback address, got %q", cycle, addr)
		}
		if cycle == 0 && addr == requested {
			t.Fatalf("cycle %d: expected fallback from occupied port %s, got %s", cycle, requested, addr)
		}
		if cycle == 1 && addr != requested {
			t.Fatalf("cycle %d: expected released port %s to be reused, got %s", cycle, requested, addr)
		}

		client := http.Client{Timeout: 3 * time.Second}
		resp, err := client.Get("http://" + addr + "/stream")
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			resp.Body.Close()
		})

		if got := resp.Header.Get("Content-Type"); got != "text/event-stream" {
			t.Fatalf("expected text/event-stream, got %q", got)
		}

		eng.SetDebugXRay(true)
		eng.Frame()

		reader := bufio.NewReader(resp.Body)
		line, err := reader.ReadString('\n')
		if err != nil {
			t.Fatal(err)
		}

		var snapshot inspector.InspectorPayload
		payload := strings.TrimPrefix(line, "data: ")
		if err := json.Unmarshal([]byte(payload), &snapshot); err != nil {
			t.Fatalf("failed to decode SSE snapshot %q: %v", line, err)
		}
		if !snapshot.DebugXRay {
			t.Fatalf("expected debugXRay=true in snapshot: %s", line)
		}

		eng.Stop()

		if _, err := io.Copy(io.Discard, reader); err != nil {
			t.Fatalf("stream did not end cleanly after Stop: %v", err)
		}
		resp.Body.Close()

		probe, err := net.Listen("tcp4", addr)
		if err != nil {
			t.Fatalf("port %s was not released on Stop: %v", addr, err)
		}
		probe.Close()

		requested = addr
	}
}

func TestDevToolsServer_Profiling(t *testing.T) {
	// Initialize Engine with a mock backend.
	b := mock.New(80, 24)
	eng := tui.New(b)
	defer eng.Stop()

	// Initialize Inspector and DevToolsServer.
	insp := inspector.New(eng)
	srv := devtools.NewDevToolsServer(eng, insp)

	// Set up HTTP ServeMux.
	mux := http.NewServeMux()
	srv.SetupRoutes(mux)

	// Start httptest server.
	ts := httptest.NewServer(mux)
	defer ts.Close()

	// 1. Start profiling.
	respStart, err := http.Post(ts.URL+"/debug/trace/start", "application/json", nil)
	if err != nil {
		t.Fatalf("failed to POST /debug/trace/start: %v", err)
	}
	defer respStart.Body.Close()

	if respStart.StatusCode != http.StatusOK {
		t.Errorf("expected status 200, got %d", respStart.StatusCode)
	}

	body, _ := io.ReadAll(respStart.Body)
	var startStatus map[string]string
	if err := json.Unmarshal(body, &startStatus); err != nil {
		t.Fatalf("failed to parse start response: %v", err)
	}
	if startStatus["status"] != "started" {
		t.Errorf("expected status 'started', got %s", startStatus["status"])
	}

	// 2. Submit a background task and run some frames.
	doneChan := make(chan struct{})
	eng.Scheduler().RunBackground(func(ctx context.Context) {
		time.Sleep(10 * time.Millisecond)
		close(doneChan)
	})

	// Run multiple frames to ensure we capture Sync, Tasks, Style, Layout, Paint.
	eng.Frame()

	// Wait for the background job to finish.
	select {
	case <-doneChan:
	case <-time.After(500 * time.Millisecond):
		t.Error("timeout waiting for background job to run")
	}

	// Process job complete results on main thread.
	eng.Frame()

	// 3. Stop profiling and get trace events.
	respStop, err := http.Post(ts.URL+"/debug/trace/stop", "application/json", nil)
	if err != nil {
		t.Fatalf("failed to POST /debug/trace/stop: %v", err)
	}
	defer respStop.Body.Close()

	if respStop.StatusCode != http.StatusOK {
		t.Errorf("expected status 200, got %d", respStop.StatusCode)
	}

	var events []map[string]any
	if err := json.NewDecoder(respStop.Body).Decode(&events); err != nil {
		t.Fatalf("failed to decode stop response trace: %v", err)
	}

	// Verify we got some trace events.
	if len(events) == 0 {
		t.Errorf("expected non-empty trace events array")
	}

	// Assertions on the trace events format.
	hasFrame := false
	hasSync := false
	hasJobSubmit := false
	hasJobRun := false

	for _, ev := range events {
		name, _ := ev["name"].(string)
		ph, _ := ev["ph"].(string)
		tsVal, ok := ev["ts"].(float64)
		tid, okTid := ev["tid"].(float64)

		if name == "" || ph == "" || !ok || !okTid {
			t.Errorf("invalid trace event format: %v", ev)
		}

		_ = tsVal

		if name == "Frame" {
			hasFrame = true
		}
		if name == "Phase:Sync" {
			hasSync = true
		}
		if strings.HasPrefix(name, "JobSubmit:") {
			hasJobSubmit = true
			if tid != 1 {
				t.Errorf("expected JobSubmit to be on Tid 1, got %f", tid)
			}
		}
		if strings.HasPrefix(name, "JobRun:") {
			hasJobRun = true
			if tid <= 1 {
				t.Errorf("expected JobRun to be on worker Tid > 1, got %f", tid)
			}
		}
	}

	if !hasFrame {
		t.Errorf("expected trace to capture 'Frame' event")
	}
	if !hasSync {
		t.Errorf("expected trace to capture 'Phase:Sync' event")
	}
	if !hasJobSubmit {
		t.Errorf("expected trace to capture 'JobSubmit' event")
	}
	if !hasJobRun {
		t.Errorf("expected trace to capture 'JobRun' event")
	}
}

type countingExtension struct {
	calls atomic.Int32
}

var _ inspector.Extension = (*countingExtension)(nil)

func (e *countingExtension) Name() string     { return "custom" }
func (e *countingExtension) Title() string    { return "Custom Panel" }
func (e *countingExtension) UIScript() []byte { return nil }

func (e *countingExtension) GetPayload(eng inspector.Target) any {
	e.calls.Add(1)
	return map[string]any{"count": 1}
}

func TestDevToolsServer_IdleBroadcastNoOpAndCustomExtension(t *testing.T) {
	b := mock.New(80, 24)
	eng := tui.New(b)
	defer eng.Stop()

	insp := inspector.New(eng)
	ext := &countingExtension{}
	insp.RegisterExtension(ext)

	srv := devtools.NewDevToolsServer(eng, insp)

	if srv.HasClients() {
		t.Fatal("expected HasClients to be false initially")
	}

	// Broadcast with no SSE clients must be a no-op and avoid TakeSnapshot.
	srv.Broadcast()
	if got := ext.calls.Load(); got != 0 {
		t.Fatalf("expected 0 GetPayload calls when no clients connected, got %d", got)
	}

	// Direct snapshot must invoke the extension and include its ExtensionSnapshot.
	payload := insp.TakeSnapshot()
	if got := ext.calls.Load(); got != 1 {
		t.Fatalf("expected 1 GetPayload call after TakeSnapshot, got %d", got)
	}
	if len(payload.Extensions) != 1 {
		t.Fatalf("expected 1 extension snapshot, got %d", len(payload.Extensions))
	}
	extSnap := payload.Extensions[0]
	if extSnap.ID != "custom" || extSnap.Title != "Custom Panel" {
		t.Fatalf("unexpected extension metadata: %+v", extSnap)
	}
	extData, ok := extSnap.Payload.(map[string]any)
	if !ok || extData["count"] != 1 {
		t.Fatalf("unexpected extension payload: %#v", extSnap.Payload)
	}

	// Connect an SSE client and verify stream delivery + HasClients lifecycle.
	mux := http.NewServeMux()
	srv.SetupRoutes(mux)
	ts := httptest.NewServer(mux)
	defer ts.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, ts.URL+"/stream", nil)
	if err != nil {
		t.Fatalf("failed to create request: %v", err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("failed to connect to /stream: %v", err)
	}
	defer resp.Body.Close()

	// Wait briefly for client registration, then drive a frame so macrotask Broadcast runs.
	deadline := time.Now().Add(1 * time.Second)
	for !srv.HasClients() && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if !srv.HasClients() {
		t.Fatal("expected HasClients to become true while SSE client is connected")
	}

	eng.Frame()

	lineCh := make(chan string, 1)
	errCh := make(chan error, 1)
	go func() {
		scanner := bufio.NewScanner(resp.Body)
		for scanner.Scan() {
			line := scanner.Text()
			if after, ok0 := strings.CutPrefix(line, "data: "); ok0 {
				lineCh <- after
				return
			}
		}
		if err := scanner.Err(); err != nil {
			errCh <- err
		}
	}()

	select {
	case err := <-errCh:
		t.Fatalf("SSE scanner error: %v", err)
	case rawJSON := <-lineCh:
		var streamed inspector.InspectorPayload
		if err := json.Unmarshal([]byte(rawJSON), &streamed); err != nil {
			t.Fatalf("failed to decode streamed payload: %v", err)
		}
		if len(streamed.Extensions) != 1 || streamed.Extensions[0].ID != "custom" {
			t.Fatalf("expected custom extension panel in streamed payload, got %+v", streamed.Extensions)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for SSE payload")
	}

	cancel()
	resp.Body.Close()

	deadline = time.Now().Add(1 * time.Second)
	for srv.HasClients() && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if srv.HasClients() {
		t.Fatal("expected HasClients to become false after client disconnect")
	}
}

func TestInspector_IncludesUAShadowSubtree(t *testing.T) {
	b := mock.New(80, 24)
	eng := tui.New(b)
	defer eng.Stop()

	input := element.NewInput(eng.Document(), "alice")
	input.SetID("name-input")
	eng.Document().AppendChild(input)
	eng.Frame()

	insp := inspector.New(eng)
	payload := insp.TakeSnapshot()

	var findByID func(*inspector.NodeSnapshot, string) *inspector.NodeSnapshot
	findByID = func(n *inspector.NodeSnapshot, id string) *inspector.NodeSnapshot {
		if n == nil {
			return nil
		}
		if n.ID == id {
			return n
		}
		for _, c := range n.Children {
			if found := findByID(c, id); found != nil {
				return found
			}
		}
		return nil
	}

	inputSnap := findByID(payload.DOM, "name-input")
	if inputSnap == nil {
		t.Fatal("expected to find #name-input in DOM snapshot")
	}
	if width := inputSnap.Computed["width"]; width != "20px" {
		t.Errorf("computed width = %q, want 20px", width)
	}
	if inputSnap.IsUA {
		t.Error("expected host <input> not to have IsUA=true")
	}
	if len(inputSnap.Children) == 0 {
		t.Fatal("expected <input> UA shadow subtree children to be included in DOM snapshot")
	}

	var hasUANode bool
	var checkUA func(*inspector.NodeSnapshot)
	checkUA = func(n *inspector.NodeSnapshot) {
		if n.IsUA {
			hasUANode = true
		}
		for _, c := range n.Children {
			checkUA(c)
		}
	}
	for _, c := range inputSnap.Children {
		checkUA(c)
	}
	if !hasUANode {
		t.Error("expected at least one descendant of <input> to have IsUA=true")
	}
	if inputSnap.Fragment == nil {
		t.Error("expected <input> snapshot to include its layout Fragment")
	}

	rawJSON, err := json.Marshal(inputSnap)
	if err != nil {
		t.Fatalf("failed to marshal inputSnap: %v", err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(rawJSON, &decoded); err != nil {
		t.Fatalf("failed to unmarshal inputSnap JSON: %v", err)
	}
	defaultMap, _ := decoded["default"].(map[string]any)
	if len(defaultMap) == 0 || defaultMap["Width"] != "20px" {
		t.Errorf("expected input default style to serialize Width='20px', got %v", defaultMap)
	}
	intrinsicMap, _ := decoded["intrinsic"].(map[string]any)
	if len(intrinsicMap) == 0 || intrinsicMap["OverflowX"] == nil {
		t.Errorf("expected input intrinsic style to serialize OverflowX, got %v", intrinsicMap)
	}
}

type miniPluginMockExtension struct {
	value  atomic.Int64
	script []byte
}

var (
	_ inspector.Extension       = (*miniPluginMockExtension)(nil)
	_ inspector.ActionExtension = (*miniPluginMockExtension)(nil)
)

func (e *miniPluginMockExtension) Name() string     { return "mini-plugin" }
func (e *miniPluginMockExtension) Title() string    { return "Mini Plugin" }
func (e *miniPluginMockExtension) UIScript() []byte { return e.script }

func (e *miniPluginMockExtension) GetPayload(eng inspector.Target) any {
	return map[string]any{"value": e.value.Load()}
}

func (e *miniPluginMockExtension) HandleAction(eng inspector.Target, action string, params json.RawMessage) (any, error) {
	switch action {
	case "reset":
		var p struct {
			Value int64 `json:"value"`
		}
		if len(params) > 0 {
			if err := json.Unmarshal(params, &p); err != nil {
				return nil, err
			}
		}
		e.value.Store(p.Value)
		return map[string]any{"value": p.Value}, nil
	default:
		return nil, errors.New("unknown action")
	}
}

func TestDevToolsServer_MiniPluginUIAndActions(t *testing.T) {
	b := mock.New(80, 24)
	eng := tui.New(b)
	defer eng.Stop()

	insp := inspector.New(eng)
	script := []byte(`window.KiteDevTools.registerPlugin({ id: "mini-plugin", render(el, ctx) { el.textContent = String(ctx.data.value); } });`)
	miniExt := &miniPluginMockExtension{script: script}
	plainExt := &countingExtension{}
	insp.RegisterExtension(miniExt)
	insp.RegisterExtension(plainExt)

	srv := devtools.NewDevToolsServer(eng, insp)
	mux := http.NewServeMux()
	srv.SetupRoutes(mux)
	ts := httptest.NewServer(mux)
	defer ts.Close()

	// 1. TakeSnapshot sets extension ID, Title, and Payload.
	payload := insp.TakeSnapshot()
	if len(payload.Extensions) != 2 {
		t.Fatalf("expected 2 extension snapshots, got %d", len(payload.Extensions))
	}
	extSnap := payload.Extensions[0]
	if extSnap.ID != "mini-plugin" {
		t.Errorf("expected extSnap.ID 'mini-plugin', got %q", extSnap.ID)
	}
	if extSnap.Title != "Mini Plugin" {
		t.Errorf("expected extSnap.Title 'Mini Plugin', got %q", extSnap.Title)
	}
	dataMap, ok := extSnap.Payload.(map[string]any)
	if !ok || dataMap["value"] != int64(0) {
		t.Errorf("expected extSnap.Payload['value'] == 0, got %#v", extSnap.Payload)
	}

	// 2. GET /extensions/{id}/plugin.js returns script with JS content type.
	respScript, err := http.Get(ts.URL + "/extensions/mini-plugin/plugin.js")
	if err != nil {
		t.Fatalf("GET plugin.js failed: %v", err)
	}
	defer respScript.Body.Close()
	if respScript.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 for plugin.js, got %d", respScript.StatusCode)
	}
	if ct := respScript.Header.Get("Content-Type"); ct != "application/javascript; charset=utf-8" {
		t.Errorf("unexpected Content-Type: %q", ct)
	}
	if acao := respScript.Header.Get("Access-Control-Allow-Origin"); acao != "*" {
		t.Errorf("expected Access-Control-Allow-Origin '*', got %q", acao)
	}
	gotScript, _ := io.ReadAll(respScript.Body)
	if string(gotScript) != string(script) {
		t.Errorf("script mismatch: got %q, want %q", gotScript, script)
	}

	// Extension with empty UIScript() returns 404.
	respPlainScript, err := http.Get(ts.URL + "/extensions/custom/plugin.js")
	if err != nil {
		t.Fatalf("GET empty-script plugin.js failed: %v", err)
	}
	respPlainScript.Body.Close()
	if respPlainScript.StatusCode != http.StatusNotFound {
		t.Errorf("expected 404 for extension with empty UIScript, got %d", respPlainScript.StatusCode)
	}

	// 3. OPTIONS preflight on /extensions/{id}/action returns CORS headers.
	optReq, err := http.NewRequest(http.MethodOptions, ts.URL+"/extensions/mini-plugin/action", nil)
	if err != nil {
		t.Fatalf("new OPTIONS request failed: %v", err)
	}
	optResp, err := http.DefaultClient.Do(optReq)
	if err != nil {
		t.Fatalf("OPTIONS request failed: %v", err)
	}
	optResp.Body.Close()
	if got := optResp.Header.Get("Access-Control-Allow-Origin"); got != "*" {
		t.Errorf("expected Access-Control-Allow-Origin '*', got %q", got)
	}
	if got := optResp.Header.Get("Access-Control-Allow-Methods"); got != "POST, OPTIONS" {
		t.Errorf("expected Access-Control-Allow-Methods 'POST, OPTIONS', got %q", got)
	}
	if got := optResp.Header.Get("Access-Control-Allow-Headers"); got != "Content-Type" {
		t.Errorf("expected Access-Control-Allow-Headers 'Content-Type', got %q", got)
	}

	// 4. POST /extensions/{id}/action mutates state and returns result.
	respAction, err := http.Post(
		ts.URL+"/extensions/mini-plugin/action",
		"application/json",
		strings.NewReader(`{"action":"reset","params":{"value":42}}`),
	)
	if err != nil {
		t.Fatalf("POST action failed: %v", err)
	}
	defer respAction.Body.Close()
	if respAction.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 for action, got %d", respAction.StatusCode)
	}
	var actionResult struct {
		OK     bool           `json:"ok"`
		Result map[string]any `json:"result"`
	}
	if err := json.NewDecoder(respAction.Body).Decode(&actionResult); err != nil {
		t.Fatalf("failed to decode action response: %v", err)
	}
	if !actionResult.OK || actionResult.Result["value"] != float64(42) {
		t.Errorf("unexpected action response: %+v", actionResult)
	}
	if got := miniExt.value.Load(); got != 42 {
		t.Errorf("expected extension value to be mutated to 42, got %d", got)
	}

	// Non-ActionExtension returns 400.
	respNoAction, err := http.Post(
		ts.URL+"/extensions/custom/action",
		"application/json",
		strings.NewReader(`{"action":"reset"}`),
	)
	if err != nil {
		t.Fatalf("POST non-action failed: %v", err)
	}
	respNoAction.Body.Close()
	if respNoAction.StatusCode != http.StatusBadRequest {
		t.Errorf("expected 400 for non-ActionExtension, got %d", respNoAction.StatusCode)
	}

	// 5. Unknown extension returns 404 for both plugin.js and action.
	respUnknownScript, err := http.Get(ts.URL + "/extensions/unknown/plugin.js")
	if err != nil {
		t.Fatalf("GET unknown plugin.js failed: %v", err)
	}
	respUnknownScript.Body.Close()
	if respUnknownScript.StatusCode != http.StatusNotFound {
		t.Errorf("expected 404 for unknown plugin.js, got %d", respUnknownScript.StatusCode)
	}

	respUnknownAction, err := http.Post(
		ts.URL+"/extensions/unknown/action",
		"application/json",
		strings.NewReader(`{"action":"reset","params":{"value":42}}`),
	)
	if err != nil {
		t.Fatalf("POST unknown action failed: %v", err)
	}
	respUnknownAction.Body.Close()
	if respUnknownAction.StatusCode != http.StatusNotFound {
		t.Errorf("expected 404 for unknown action, got %d", respUnknownAction.StatusCode)
	}
}
