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
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/devtools"
	"github.com/masterkeysrd/kite/devtools/inspector"
	"github.com/masterkeysrd/kite/term"
	"github.com/masterkeysrd/kite/term/backend"
	"github.com/masterkeysrd/kite/term/backend/mock"
	"github.com/masterkeysrd/kite/term/element"
	"github.com/masterkeysrd/kite/term/style"
	"github.com/masterkeysrd/kite/term/termtest"
)

func TestDevToolsInstallServerLifecycle(t *testing.T) {
	occupied, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer occupied.Close()

	requested := occupied.Addr().String()

	for cycle := range 2 {
		eng := term.New(mock.New(40, 10))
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

func getOnLoop(eng *term.Engine, url string) (*http.Response, error) {
	return requestOnLoop(eng, func() (*http.Response, error) { return http.Get(url) })
}

func postOnLoop(eng *term.Engine, url, mime string, body io.Reader) (*http.Response, error) {
	return requestOnLoop(eng, func() (*http.Response, error) { return http.Post(url, mime, body) })
}

func requestOnLoop(eng *term.Engine, send func() (*http.Response, error)) (*http.Response, error) {
	done := make(chan struct{})
	var resp *http.Response
	var err error
	go func() {
		resp, err = send()
		close(done)
	}()
	for {
		select {
		case <-done:
			return resp, err
		default:
			if eng.HasPendingTasks() {
				eng.Frame()
			}
			runtime.Gosched()
		}
	}
}

func BenchmarkInspectorSnapshot(b *testing.B) {
	eng := term.New(mock.New(80, 24))
	defer eng.Stop()
	eng.Document().AppendChild(element.NewInput(eng.Document(), "snapshot"))
	eng.Frame()
	insp := inspector.New(eng)
	for b.Loop() {
		insp.TakeSnapshot()
	}
}

func BenchmarkBroadcastIdle(b *testing.B) {
	eng := term.New(mock.New(80, 24))
	defer eng.Stop()
	srv := devtools.NewDevToolsServer(eng, inspector.New(eng))
	for b.Loop() {
		srv.Broadcast()
	}
}

func TestBlockedInspector(t *testing.T) {
	for _, path := range []string{"/debug/xray", "/debug/trace/start", "/extensions/x/action"} {
		t.Run(path, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				eng := term.New(mock.New(10, 5))
				defer eng.Stop()
				mux := http.NewServeMux()
				devtools.NewDevToolsServer(eng, inspector.New(eng)).SetupRoutes(mux)
				reply := httptest.NewRecorder()
				done := make(chan struct{})
				go func() {
					defer close(done)
					body := strings.NewReader(`{"enabled":true}`)
					mux.ServeHTTP(reply, httptest.NewRequest(http.MethodPost, path, body))
				}()
				synctest.Wait()
				if !eng.HasPendingTasks() {
					t.Error("inspection was not posted")
				}
				index := httptest.NewRecorder()
				mux.ServeHTTP(index, httptest.NewRequest(http.MethodGet, "/", nil))
				if index.Code != http.StatusOK || index.Body.Len() == 0 {
					t.Error("dashboard unavailable")
				}
				other := term.New(mock.New(10, 5))
				defer other.Stop()
				peer := http.NewServeMux()
				devtools.NewDevToolsServer(other, inspector.New(other)).SetupRoutes(peer)
				ok := httptest.NewRecorder()
				go func() {
					body := strings.NewReader(`{"enabled":true}`)
					peer.ServeHTTP(ok, httptest.NewRequest(http.MethodPost, "/debug/xray", body))
				}()
				synctest.Wait()
				other.Frame()
				synctest.Wait()
				if ok.Code != http.StatusOK || !other.DebugXRay() {
					t.Error("second inspector did not apply its request")
				}
				<-done
				if reply.Code != http.StatusGatewayTimeout ||
					strings.TrimSpace(reply.Body.String()) != "not responding" {
					t.Errorf("inspection: %d %s", reply.Code, reply.Body)
				}
				eng.Frame()
				if eng.DebugXRay() {
					t.Error("expired request changed overlay")
				}
			})
		})
	}
}

func TestDevToolsServer_Profiling(t *testing.T) {
	// Initialize Engine with a mock backend.
	b := mock.New(80, 24)
	eng := term.New(b)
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
	respStart, err := postOnLoop(eng, ts.URL+"/debug/trace/start", "application/json", nil)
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
	eng.Document().AppendChild(element.NewInput(eng.Document(), "trace"))
	doneChan := make(chan struct{})
	eng.Scheduler().RunBackground(func(ctx context.Context) {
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
	respStop, err := postOnLoop(eng, ts.URL+"/debug/trace/stop", "application/json", nil)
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
	eng := term.New(b)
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
	eng := term.New(b)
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
	eng := term.New(b)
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
	respScript, err := getOnLoop(eng, ts.URL+"/extensions/mini-plugin/plugin.js")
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
	respPlainScript, err := getOnLoop(eng, ts.URL+"/extensions/custom/plugin.js")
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
	respAction, err := postOnLoop(eng,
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
	respNoAction, err := postOnLoop(eng,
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
	respUnknownScript, err := getOnLoop(eng, ts.URL+"/extensions/unknown/plugin.js")
	if err != nil {
		t.Fatalf("GET unknown plugin.js failed: %v", err)
	}
	respUnknownScript.Body.Close()
	if respUnknownScript.StatusCode != http.StatusNotFound {
		t.Errorf("expected 404 for unknown plugin.js, got %d", respUnknownScript.StatusCode)
	}

	respUnknownAction, err := postOnLoop(eng,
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

func TestDevToolsServer_DebugOverlayEndpoints(t *testing.T) {
	b := mock.New(80, 24)
	eng := term.New(b)
	defer eng.Stop()

	insp := inspector.New(eng)
	srv := devtools.NewDevToolsServer(eng, insp)
	mux := http.NewServeMux()
	srv.SetupRoutes(mux)
	ts := httptest.NewServer(mux)
	defer ts.Close()

	// term.Engine implements HighlightTarget (not GridTarget).
	snap := insp.TakeSnapshot()
	if !snap.HasHighlight || snap.HasGrid || snap.HasOverlay {
		t.Fatalf("term snapshot flags = (hasHighlight=%v, hasGrid=%v, hasOverlay=%v), want (true, false, false)",
			snap.HasHighlight, snap.HasGrid, snap.HasOverlay)
	}

	// Endpoints supported by term.Engine (Target + HighlightTarget) return 200.
	for _, tc := range []struct {
		path string
		body string
	}{
		{"/debug/xray", `{"enabled":true}`},
		{"/debug/picker", `{"active":true}`},
		{"/debug/highlight", `{"key":"n1"}`},
	} {
		r, err := postOnLoop(eng, ts.URL+tc.path, "application/json", strings.NewReader(tc.body))
		if err != nil {
			t.Fatalf("POST %s failed: %v", tc.path, err)
		}
		r.Body.Close()
		if r.StatusCode != http.StatusOK {
			t.Errorf("POST %s on term.Engine status = %d, want 200", tc.path, r.StatusCode)
		}
	}

	// Grid-only endpoint returns 400 cleanly on targets without GridTarget.
	r, err := postOnLoop(eng, ts.URL+"/debug/grid", "application/json",
		strings.NewReader(`{"step":8}`))
	if err != nil {
		t.Fatalf("POST /debug/grid failed: %v", err)
	}
	r.Body.Close()
	if r.StatusCode != http.StatusBadRequest {
		t.Errorf("POST /debug/grid on non-GridTarget status = %d, want 400", r.StatusCode)
	}
}

func TestDevToolsServer_ResetsOverlaysOnLastClientDisconnect(t *testing.T) {
	b := mock.New(80, 24)
	eng := term.New(b)
	defer eng.Stop()

	insp := inspector.New(eng)
	srv := devtools.NewDevToolsServer(eng, insp)
	mux := http.NewServeMux()
	srv.SetupRoutes(mux)
	ts := httptest.NewServer(mux)
	defer ts.Close()

	ctx, cancel := context.WithCancel(context.Background())
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, ts.URL+"/stream", nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}

	// Enable X-Ray and picker while a client is connected.
	eng.SetDebugXRay(true)
	insp.SetPickerActive(true)
	if !eng.DebugXRay() || !insp.PickerActive() {
		t.Fatal("expected debug features to be active while client connected")
	}

	// Disconnect the last SSE client; server must reset debug overlays.
	cancel()
	resp.Body.Close()

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		eng.Frame()
		if !eng.DebugXRay() && !insp.PickerActive() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("overlays remained active after last client disconnect: xray=%v picker=%v", eng.DebugXRay(), insp.PickerActive())
}

func TestDevToolsServer_BroadcastKeepsNewestSnapshot(t *testing.T) {
	b := mock.New(80, 24)
	eng := term.New(b)
	defer eng.Stop()

	box := element.NewBox(eng.Document())
	box.SetID("latest-pick")
	eng.Mount(box)
	eng.Frame()

	insp := inspector.New(eng)
	srv := devtools.NewDevToolsServer(eng, insp)
	mux := http.NewServeMux()
	srv.SetupRoutes(mux)
	ts := httptest.NewServer(mux)
	defer ts.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, ts.URL+"/stream", nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	// Wait for client registration before flooding snapshots without reading.
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) && !srv.HasClients() {
		time.Sleep(5 * time.Millisecond)
	}
	if !srv.HasClients() {
		t.Fatal("SSE client never registered")
	}

	// Simulate rapid hover frames filling the 2-slot buffer followed by a pick click.
	insp.SetPickerActive(true)
	srv.Broadcast()
	srv.Broadcast()
	srv.Broadcast()
	eng.Frame()

	insp.SelectNode(box)
	insp.SetPickerActive(false)
	srv.Broadcast()
	eng.Frame()

	scanner := bufio.NewScanner(resp.Body)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	var last inspector.InspectorPayload
	found := false
	readDone := make(chan struct{})
	go func() {
		defer close(readDone)
		for scanner.Scan() {
			line := scanner.Text()
			if !strings.HasPrefix(line, "data: ") {
				continue
			}
			var p inspector.InspectorPayload
			if err := json.Unmarshal([]byte(strings.TrimPrefix(line, "data: ")), &p); err == nil {
				last = p
				if p.SelectionSeq > 0 && !p.PickerActive {
					found = true
					return
				}
			}
		}
	}()

	select {
	case <-readDone:
	case <-time.After(2 * time.Second):
		cancel()
		<-readDone
	}
	if !found {
		t.Fatalf("latest pick snapshot was dropped; last received = {seq:%d picker:%v selected:%q}",
			last.SelectionSeq, last.PickerActive, last.SelectedKey)
	}
}

func TestDevToolsServer_PseudoForcing_Term(t *testing.T) {
	b := mock.New(80, 24)
	eng := term.New(b)
	defer eng.Stop()

	box := element.NewBox(eng.Document())
	box.SetID("btn")
	box.SetStyle(style.S().
		Background(style.Hex("#111111")).
		Hover(style.S().Background(style.Hex("#222222"))).
		FocusVisible(style.S().Background(style.Hex("#333333"))).
		Active(style.S().Background(style.Hex("#444444"))).
		Disabled(style.S().Background(style.Hex("#555555"))))
	eng.Document().AppendChild(box)
	eng.Frame()

	insp := inspector.New(eng)
	srv := devtools.NewDevToolsServer(eng, insp)
	mux := http.NewServeMux()
	srv.SetupRoutes(mux)
	ts := httptest.NewServer(mux)
	defer ts.Close()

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

	snap := insp.TakeSnapshot()
	if !snap.HasPseudo {
		t.Fatal("expected HasPseudo=true on term.Engine snapshot")
	}
	btnSnap := findByID(snap.DOM, "btn")
	if btnSnap == nil || btnSnap.Key == "" {
		t.Fatalf("expected #btn with non-empty Key, got %+v", btnSnap)
	}
	baseBg := btnSnap.Computed["background"]

	// Invalid / empty key returns 400.
	for _, body := range []string{`{"key":"","state":"hover","enabled":true}`, `{"key":"missing","state":"hover","enabled":true}`} {
		r, err := postOnLoop(eng, ts.URL+"/debug/pseudo", "application/json", strings.NewReader(body))
		if err != nil {
			t.Fatalf("POST /debug/pseudo: %v", err)
		}
		r.Body.Close()
		if r.StatusCode != http.StatusBadRequest {
			t.Fatalf("POST /debug/pseudo %s status = %d, want 400", body, r.StatusCode)
		}
	}

	// Connect an SSE client so disconnect cleanup can be tested afterward.
	ctx, cancel := context.WithCancel(context.Background())
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, ts.URL+"/stream", nil)
	if err != nil {
		t.Fatal(err)
	}
	streamResp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}

	deadline := time.Now().Add(time.Second)
	for !srv.HasClients() && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}

	postPseudo := func(state string, enabled bool) {
		t.Helper()
		payload, _ := json.Marshal(map[string]any{"key": btnSnap.Key, "state": state, "enabled": enabled})
		r, err := postOnLoop(eng, ts.URL+"/debug/pseudo", "application/json",
			strings.NewReader(string(payload)))
		if err != nil {
			t.Fatalf("POST /debug/pseudo (%s=%v): %v", state, enabled, err)
		}
		r.Body.Close()
		if r.StatusCode != http.StatusOK {
			t.Fatalf("POST /debug/pseudo (%s=%v) status = %d, want 200", state, enabled, r.StatusCode)
		}
		eng.Frame()
	}

	// Force hover, focus-visible, active, disabled in sequence and verify Computed, States, ForcedStates.
	for _, st := range []string{"hover", "focus-visible", "active", "disabled"} {
		postPseudo(st, true)
		cur := findByID(insp.TakeSnapshot().DOM, "btn")
		if !slices.Contains(cur.States, st) || !slices.Contains(cur.ForcedStates, st) {
			t.Fatalf("state %q missing from States=%v ForcedStates=%v", st, cur.States, cur.ForcedStates)
		}
		if cur.Computed["background"] == baseBg {
			t.Fatalf("state %q did not update Computed background (still %q)", st, baseBg)
		}
		postPseudo(st, false)
		cleared := findByID(insp.TakeSnapshot().DOM, "btn")
		if slices.Contains(cleared.ForcedStates, st) {
			t.Fatalf("state %q remained in ForcedStates=%v after disable", st, cleared.ForcedStates)
		}
	}

	// Force :hover and disconnect the last SSE client -> must clear automatically.
	postPseudo("hover", true)
	cancel()
	streamResp.Body.Close()

	deadline = time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		eng.Frame()
		cur := findByID(insp.TakeSnapshot().DOM, "btn")
		if len(cur.ForcedStates) == 0 && cur.Computed["background"] == baseBg {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	cur := findByID(insp.TakeSnapshot().DOM, "btn")
	t.Fatalf("forced pseudo-states remained after last SSE client disconnect: states=%v forced=%v bg=%q want=%q",
		cur.States, cur.ForcedStates, cur.Computed["background"], baseBg)
}

type mouseModeBackend struct {
	*mock.Backend
	mu    sync.Mutex
	modes []backend.MouseSupport
}

var _ backend.MouseModeSetter = (*mouseModeBackend)(nil)

func (b *mouseModeBackend) SetMouseMode(mode backend.MouseSupport) {
	b.mu.Lock()
	b.modes = append(b.modes, mode)
	b.mu.Unlock()
}

func (b *mouseModeBackend) recordedModes() []backend.MouseSupport {
	b.mu.Lock()
	defer b.mu.Unlock()
	out := make([]backend.MouseSupport, len(b.modes))
	copy(out, b.modes)
	return out
}

func TestDevToolsServer_TermPickerAndHighlight(t *testing.T) {
	mb := &mouseModeBackend{Backend: mock.New(60, 12)}
	eng := term.New(mb, term.WithOptions(term.Options{
		MacroTaskDuration: term.UnlimitedMacroTaskDuration,
	}))
	env := termtest.New(t, 60, 12, termtest.WithEngine(eng), termtest.WithBackend(mb.Backend))

	insp, err := devtools.Install(eng, devtools.Options{
		ServerAddr: "127.0.0.1:0",
	})
	if err != nil {
		t.Fatalf("devtools.Install: %v", err)
	}
	baseURL := "http://" + insp.ServerAddr()

	clicks := 0
	btn := element.NewButton(eng.Document(), "Inspect Me")
	btn.SetID("pick-btn")
	btn.SetStyle(style.S().
		Width(style.Cells(14)).
		Height(style.Cells(3)).
		Border(style.SingleBorder()).
		Background(style.Hex("#112233")))
	btn.AddEventListener(event.EventClick, func(e event.Event) {
		clicks++
	})

	other := element.NewBox(eng.Document())
	other.SetID("other-box")
	other.SetStyle(style.S().
		Width(style.Cells(10)).
		Height(style.Cells(2)).
		Background(style.Hex("#223344")))
	other.AppendChild(eng.Document().CreateTextNode("Other", nil))

	root := element.NewBox(eng.Document())
	root.SetStyle(style.S().
		Display(style.DisplayFlex).
		FlexDirection(style.FlexColumn).
		Padding(1))
	root.AppendChild(btn)
	root.AppendChild(other)
	env.Mount(root)
	env.Flush()

	btnRect, ok := btn.GetBoundingClientRect()
	if !ok {
		t.Fatal("pick-btn missing layout rect")
	}
	cx := int(btnRect.Origin.X + btnRect.Size.Width/2)
	cy := int(btnRect.Origin.Y + btnRect.Size.Height/2)

	otherRect, ok := other.GetBoundingClientRect()
	if !ok {
		t.Fatal("other-box missing layout rect")
	}
	ox := int(otherRect.Origin.X + 1)
	oy := int(otherRect.Origin.Y)

	baseBtnBg := env.Backend.LastFrame().Surface.CellAt(cx, cy).Bg
	baseOtherBg := env.Backend.LastFrame().Surface.CellAt(ox, oy).Bg

	// 1. Default mouse mode is Drag; Alt+P activates Pick mode and temporarily enables MouseModeTrack.
	if got := eng.EffectiveMouseMode(); got != term.MouseModeDrag {
		t.Fatalf("initial EffectiveMouseMode = %v, want MouseModeDrag", got)
	}
	env.Play("<Alt+p>")
	env.Flush()
	if !insp.PickerActive() {
		t.Fatal("Alt+P did not activate picker mode")
	}
	if got := eng.EffectiveMouseMode(); got != term.MouseModeTrack {
		t.Fatalf("picker EffectiveMouseMode = %v, want MouseModeTrack", got)
	}

	// 2. Hovering pick-btn sets HighlightedNode and tints only pick-btn cells.
	env.MouseMove(cx, cy)
	env.Flush()
	if eng.HighlightedNode() != btn {
		t.Fatalf("hover during picker highlighted %v, want pick-btn", eng.HighlightedNode())
	}
	snap := insp.TakeSnapshot()
	if !snap.HasHighlight || snap.HasGrid || snap.HasOverlay {
		t.Fatalf("snapshot capability flags = (%v, %v, %v), want (true, false, false)",
			snap.HasHighlight, snap.HasGrid, snap.HasOverlay)
	}
	if snap.HighlightedKey == "" || eng.NodeByKey(snap.HighlightedKey) != btn {
		t.Fatalf("HighlightedKey=%q did not resolve back to pick-btn", snap.HighlightedKey)
	}
	hlBtnBg := env.Backend.LastFrame().Surface.CellAt(cx, cy).Bg
	hlOtherBg := env.Backend.LastFrame().Surface.CellAt(ox, oy).Bg
	if hlBtnBg == baseBtnBg {
		t.Fatalf("expected highlighted pick-btn cell (%d,%d) background to change from %v", cx, cy, baseBtnBg)
	}
	if hlOtherBg != baseOtherBg {
		t.Fatalf("expected unhighlighted other-box cell (%d,%d) background to remain %v, got %v", ox, oy, baseOtherBg, hlOtherBg)
	}

	// 3. Clicking selects pick-btn, suppresses Button click, exits Pick mode, clears highlight, and restores mouse mode.
	env.Click(cx, cy)
	env.Flush()
	if clicks != 0 {
		t.Fatalf("picker click fired Button click %d times, want 0", clicks)
	}
	if insp.PickerActive() {
		t.Fatal("single-shot picker should exit after click")
	}
	if eng.HighlightedNode() != nil {
		t.Fatal("single-shot picker should clear highlight after click")
	}
	if got := eng.EffectiveMouseMode(); got != term.MouseModeDrag {
		t.Fatalf("EffectiveMouseMode after pick = %v, want MouseModeDrag", got)
	}
	pickedSnap := insp.TakeSnapshot()
	if pickedSnap.SelectionSeq == 0 || eng.NodeByKey(pickedSnap.SelectedKey) != btn {
		t.Fatalf("picked snapshot seq=%d key=%q did not resolve to pick-btn", pickedSnap.SelectionSeq, pickedSnap.SelectedKey)
	}
	if got := env.Backend.LastFrame().Surface.CellAt(cx, cy).Bg; got != baseBtnBg {
		t.Fatalf("cell (%d,%d) Bg after highlight cleared = %v, want %v", cx, cy, got, baseBtnBg)
	}

	// 4. Subsequent normal click fires the button normally.
	env.Click(cx, cy)
	env.Flush()
	if clicks != 1 {
		t.Fatalf("normal click after picker fired %d times, want 1", clicks)
	}

	// 5. Ctrl+Shift+C also activates Pick mode, and Escape cancels it and restores mouse mode.
	env.Play("<Ctrl+Shift+c>")
	env.Flush()
	if !insp.PickerActive() {
		t.Fatal("Ctrl+Shift+C did not activate picker mode")
	}
	env.MouseMove(cx, cy)
	env.Flush()
	if eng.HighlightedNode() != btn {
		t.Fatal("expected highlight before Escape")
	}
	env.Play("<Esc>")
	env.Flush()
	if insp.PickerActive() {
		t.Fatal("Escape did not cancel picker mode")
	}
	if eng.HighlightedNode() != nil {
		t.Fatal("Escape did not clear highlighted node")
	}
	if got := eng.EffectiveMouseMode(); got != term.MouseModeDrag {
		t.Fatalf("EffectiveMouseMode after Escape = %v, want MouseModeDrag", got)
	}

	// 6. HTTP /debug/picker + /debug/highlight + SSE disconnect cleanup.
	ctx, cancel := context.WithCancel(context.Background())
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, baseURL+"/stream", nil)
	if err != nil {
		t.Fatal(err)
	}
	streamResp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}

	post := func(path, body string) {
		t.Helper()
		r, err := postOnLoop(eng, baseURL+path, "application/json", strings.NewReader(body))
		if err != nil {
			t.Fatalf("POST %s: %v", path, err)
		}
		r.Body.Close()
		if r.StatusCode != http.StatusOK {
			t.Fatalf("POST %s status = %d, want 200", path, r.StatusCode)
		}
		env.Flush()
	}

	post("/debug/picker", `{"active":true}`)
	if !insp.PickerActive() || eng.EffectiveMouseMode() != term.MouseModeTrack {
		t.Fatalf("POST /debug/picker did not activate picker/tracking: active=%v mode=%v", insp.PickerActive(), eng.EffectiveMouseMode())
	}
	post("/debug/highlight", `{"key":"`+pickedSnap.SelectedKey+`"}`)
	if eng.HighlightedNode() != btn {
		t.Fatalf("POST /debug/highlight did not highlight pick-btn: got %v", eng.HighlightedNode())
	}
	eng.SetDebugXRay(true)

	// Disconnecting the last SSE client clears picker, highlight, X-Ray, and mouse tracking.
	cancel()
	streamResp.Body.Close()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		env.Flush()
		if !insp.PickerActive() && eng.HighlightedNode() == nil && !eng.DebugXRay() && eng.EffectiveMouseMode() == term.MouseModeDrag {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if insp.PickerActive() || eng.HighlightedNode() != nil || eng.DebugXRay() || eng.EffectiveMouseMode() != term.MouseModeDrag {
		t.Fatalf("disconnect cleanup incomplete: picker=%v hl=%v xray=%v mode=%v",
			insp.PickerActive(), eng.HighlightedNode(), eng.DebugXRay(), eng.EffectiveMouseMode())
	}

	// 7. Removing a highlighted node prunes HighlightedNode during InspectionSnapshot.
	eng.SetHighlightedNode(other)
	root.RemoveChild(other)
	env.Flush()
	_ = insp.TakeSnapshot()
	if eng.HighlightedNode() != nil {
		t.Fatalf("expected disconnected highlighted node to be pruned, got %v", eng.HighlightedNode())
	}

	// Verify backend received MouseSupportTrack on picker enable and restored MouseSupportDrag on exit.
	modes := mb.recordedModes()
	if !slices.Contains(modes, backend.MouseSupportTrack) {
		t.Fatalf("expected backend SetMouseMode to receive MouseSupportTrack, got %v", modes)
	}
	if last := modes[len(modes)-1]; last != backend.MouseSupportDrag {
		t.Fatalf("expected final backend mouse mode MouseSupportDrag, got %v (all=%v)", last, modes)
	}
}
