package devtools_test

import (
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
	"github.com/masterkeysrd/kite/devtools/kdp"
	"github.com/masterkeysrd/kite/devtools/protocol"
	"github.com/masterkeysrd/kite/term"
	"github.com/masterkeysrd/kite/term/backend"
	"github.com/masterkeysrd/kite/term/backend/headless"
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
		eng := term.New(headless.New(40, 10))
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

		f, client := dashboard(t, eng, "http://"+addr)
		eng.SetDebugXRay(true)
		eng.Frame()
		invoke(f, client.InspectorEnable, kdp.InspectorEnableParams{}, 0)
		if snap := nextSnapshot(f, client); !snap.DebugXRay {
			t.Fatalf("expected debugXRay=true in snapshot: %+v", snap)
		}

		eng.Stop()
		select {
		case _, open := <-client.Snapshots():
			if open {
				t.Fatal("snapshot stream remained open after Stop")
			}
		case <-f.ctx.Done():
			t.Fatal("stream did not close after Stop")
		}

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

func dashboard(t *testing.T, eng *term.Engine, base string) (fixture, *kdp.Client) {
	t.Helper()

	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	t.Cleanup(cancel)
	client, err := kdp.Dial(ctx, "ws"+strings.TrimPrefix(base, "http")+"/kdp")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(client.Close)

	flush := func() {
		if eng.HasPendingTasks() {
			eng.Frame()
		}
	}

	return fixture{t: t, ctx: ctx, flush: flush}, client
}

func nextSnapshot(f fixture, client *kdp.Client) kdp.InspectorSnapshot {
	f.t.Helper()

	deadline := time.After(2 * time.Second)
	for {
		select {
		case snapshot, ok := <-client.Snapshots():
			if !ok {
				f.t.Fatal("inspector closed")
			}

			return snapshot
		case <-deadline:
			f.t.Fatal("missing Inspector.snapshot")
		default:
			f.flush()
			runtime.Gosched()
		}
	}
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
	eng := term.New(headless.New(80, 24))
	defer eng.Stop()
	eng.Document().AppendChild(element.NewInput(eng.Document(), "snapshot"))
	eng.Frame()
	insp := inspector.New(eng)
	for b.Loop() {
		insp.TakeSnapshot()
	}
}

func BenchmarkBroadcastIdle(b *testing.B) {
	eng := term.New(headless.New(80, 24))
	defer eng.Stop()
	srv := devtools.NewDevToolsServer(eng, inspector.New(eng))
	for b.Loop() {
		srv.Broadcast()
	}
}

func TestBlockedInspector(t *testing.T) {
	for _, msg := range []string{
		xrayRequest,
		`{"id":1,"method":"Tracing.start"}`,
		`{"id":1,"method":"Extensions.action","params":{"id":"x"}}`,
	} {
		t.Run(msg, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) { blockedInspector(t, msg) })
		})
	}
}

const xrayRequest = `{"id":1,"method":"Overlay.setXRay","params":{"enabled":true}}`

func blockedInspector(t *testing.T, msg string) {
	eng := term.New(headless.New(10, 5))
	defer eng.Stop()
	mux := routes(eng)
	start := time.Now()
	reply := devtools.Command(t, mux, "/", msg)
	synctest.Wait()
	if !eng.HasPendingTasks() {
		t.Error("inspection was not posted")
	}

	index := httptest.NewRecorder()
	mux.ServeHTTP(index, httptest.NewRequest(http.MethodGet, "/", nil))
	if index.Code != http.StatusOK || index.Body.Len() == 0 {
		t.Error("dashboard unavailable")
	}

	other := term.New(headless.New(10, 5))
	defer other.Stop()
	peer := devtools.Command(t, routes(other), "/", xrayRequest)
	synctest.Wait()
	other.Frame()
	synctest.Wait()
	if len(peer) != 1 || <-peer != nil || !other.DebugXRay() {
		t.Error("second inspector did not apply its request")
	}

	var failure *kdp.Error
	err := <-reply
	if !errors.As(err, &failure) || failure.Code != protocol.NotResponding ||
		failure.Message != "not responding" || time.Since(start) != time.Second {
		t.Errorf("inspection: %v after %v", err, time.Since(start))
	}

	eng.Frame()
	if eng.DebugXRay() {
		t.Error("expired request changed overlay")
	}
}

func TestDevToolsServer_Profiling(t *testing.T) {
	// Initialize Engine with a mock backend.
	b := headless.New(80, 24)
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

	f, client := dashboard(t, eng, ts.URL)
	started := invoke(f, client.TracingStart, kdp.TracingStartParams{}, 0)
	if started.Status != "started" {
		t.Fatalf("unexpected tracing status: %q", started.Status)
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

	stopped := invoke(f, client.TracingStop, kdp.TracingStopParams{}, 0)
	var events []map[string]any
	if err := json.Unmarshal(stopped.Trace, &events); err != nil {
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
	b := headless.New(80, 24)
	eng := term.New(b)
	defer eng.Stop()

	insp := inspector.New(eng)
	ext := &countingExtension{}
	insp.RegisterExtension(ext)

	srv := devtools.NewDevToolsServer(eng, insp)

	if srv.HasClients() {
		t.Fatal("expected HasClients to be false initially")
	}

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

	mux := http.NewServeMux()
	srv.SetupRoutes(mux)
	ts := httptest.NewServer(mux)
	defer ts.Close()

	f, client := dashboard(t, eng, ts.URL)
	if srv.HasClients() {
		t.Fatal("unsubscribed socket counted as an inspector")
	}
	invoke(f, client.InspectorEnable, kdp.InspectorEnableParams{}, 0)
	if !srv.HasClients() {
		t.Fatal("missing inspector subscription")
	}

	var panels []inspector.ExtensionSnapshot
	if err := json.Unmarshal(nextSnapshot(f, client).Extensions, &panels); err != nil {
		t.Fatal(err)
	}
	if len(panels) != 1 || panels[0].ID != "custom" || panels[0].Title != ext.Title() {
		t.Fatalf("expected custom extension panel, got %+v", panels)
	}

	client.Close()
	deadline := time.Now().Add(time.Second)
	for srv.HasClients() && time.Now().Before(deadline) {
		runtime.Gosched()
	}
	if srv.HasClients() {
		t.Fatal("expected HasClients to become false after client disconnect")
	}
}

func TestInspector_IncludesUAShadowSubtree(t *testing.T) {
	b := headless.New(80, 24)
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
	b := headless.New(80, 24)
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

	f, client := dashboard(t, eng, ts.URL)
	p := kdp.ExtensionsActionParams{
		ID:     "mini-plugin",
		Action: "reset",
		Params: json.RawMessage(`{"value":42}`),
	}
	result := invoke(f, client.ExtensionsAction, p, 0)
	data, ok := result.Result.(map[string]any)
	if !result.OK || !ok || data["value"] != float64(42) {
		t.Errorf("unexpected action response: %+v", result)
	}
	if got := miniExt.value.Load(); got != 42 {
		t.Errorf("expected extension value to be mutated to 42, got %d", got)
	}

	p.ID = "custom"
	invoke(f, client.ExtensionsAction, p, protocol.UnsupportedPort)
	p.ID = "unknown"
	invoke(f, client.ExtensionsAction, p, protocol.InvalidParams)

	respUnknownScript, err := getOnLoop(eng, ts.URL+"/extensions/unknown/plugin.js")
	if err != nil {
		t.Fatalf("GET unknown plugin.js failed: %v", err)
	}
	respUnknownScript.Body.Close()
	if respUnknownScript.StatusCode != http.StatusNotFound {
		t.Errorf("expected 404 for unknown plugin.js, got %d", respUnknownScript.StatusCode)
	}
}

func TestDevToolsServer_DebugOverlayEndpoints(t *testing.T) {
	b := headless.New(80, 24)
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

	f, client := dashboard(t, eng, ts.URL)
	invoke(f, client.OverlaySetXRay, kdp.OverlaySetXRayParams{Enabled: true}, 0)
	invoke(f, client.OverlaySetPicker, kdp.OverlaySetPickerParams{Active: true}, 0)
	invoke(f, client.OverlayHighlight, kdp.OverlayHighlightParams{Key: "n1"}, 0)
	if !eng.DebugXRay() || !insp.PickerActive() {
		t.Fatal("overlay commands did not take effect")
	}

	invoke(f, client.OverlaySetGrid, kdp.OverlaySetGridParams{Step: 8}, protocol.UnsupportedPort)
}

func TestDevToolsServer_ResetsOverlaysOnLastClientDisconnect(t *testing.T) {
	b := headless.New(80, 24)
	eng := term.New(b)
	defer eng.Stop()

	insp := inspector.New(eng)
	srv := devtools.NewDevToolsServer(eng, insp)
	mux := http.NewServeMux()
	srv.SetupRoutes(mux)
	ts := httptest.NewServer(mux)
	defer ts.Close()

	f, client := dashboard(t, eng, ts.URL)
	_, peer := dashboard(t, eng, ts.URL)
	invoke(f, client.InspectorEnable, kdp.InspectorEnableParams{}, 0)
	invoke(f, peer.InspectorEnable, kdp.InspectorEnableParams{}, 0)
	invoke(f, client.OverlaySetXRay, kdp.OverlaySetXRayParams{Enabled: true}, 0)
	invoke(f, client.OverlaySetPicker, kdp.OverlaySetPickerParams{Active: true}, 0)
	invoke(f, peer.InspectorDisable, kdp.InspectorDisableParams{}, 0)
	eng.Frame()
	if !srv.HasClients() || !eng.DebugXRay() || !insp.PickerActive() {
		t.Fatal("non-final disable reset overlays")
	}

	client.Close()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		f.flush()
		if !srv.HasClients() && !eng.DebugXRay() && !insp.PickerActive() {
			return
		}
		runtime.Gosched()
	}
	t.Fatal("overlays remained active after last Inspector disconnect")
}

func TestDevToolsServer_BroadcastKeepsNewestSnapshot(t *testing.T) {
	b := headless.New(80, 24)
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

	f, client := dashboard(t, eng, ts.URL)
	invoke(f, client.InspectorEnable, kdp.InspectorEnableParams{}, 0)
	if !srv.HasClients() {
		t.Fatal("Inspector client never registered")
	}

	const burst = 128
	insp.SetPickerActive(true)
	for range burst {
		insp.SelectNode(box)
		srv.Broadcast()
		eng.Frame()
	}

	insp.SelectNode(box)
	insp.SetPickerActive(false)
	srv.Broadcast()
	eng.Frame()

	deadline := time.After(2 * time.Second)
	for {
		select {
		case p, ok := <-client.Snapshots():
			if !ok {
				t.Fatal("snapshot burst disconnected client")
			}
			if p.SelectionSeq == burst+1 && !p.PickerActive && eng.NodeByKey(p.SelectedKey) == box {
				return
			}
		case <-deadline:
			t.Fatal("latest pick snapshot dropped")
		}
	}
}

func TestDevToolsServer_PseudoForcing_Term(t *testing.T) {
	b := headless.New(80, 24)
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
	f, client := dashboard(t, eng, ts.URL)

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

	for _, key := range []string{"", "missing"} {
		p := kdp.OverlayForcePseudoParams{Key: key, State: "hover", Enabled: true}
		invoke(f, client.OverlayForcePseudo, p, protocol.InvalidParams)
	}

	invoke(f, client.InspectorEnable, kdp.InspectorEnableParams{}, 0)
	if !srv.HasClients() {
		t.Fatal("Inspector client not registered")
	}

	button := func() *inspector.NodeSnapshot {
		t.Helper()
		cur := findByID(insp.TakeSnapshot().DOM, "btn")
		if cur == nil {
			t.Fatal("missing #btn in snapshot")
		}
		return cur
	}
	for _, st := range []string{"hover", "focus-visible", "active", "disabled"} {
		p := kdp.OverlayForcePseudoParams{Key: btnSnap.Key, State: st, Enabled: true}
		invoke(f, client.OverlayForcePseudo, p, 0)
		cur := button()
		if !slices.Contains(cur.States, st) || !slices.Contains(cur.ForcedStates, st) {
			t.Fatalf("state %q missing from States=%v ForcedStates=%v", st, cur.States, cur.ForcedStates)
		}
		if cur.Computed["background"] == baseBg {
			t.Fatalf("state %q did not update Computed background (still %q)", st, baseBg)
		}
		p.Enabled = false
		invoke(f, client.OverlayForcePseudo, p, 0)
		cleared := button()
		if slices.Contains(cleared.ForcedStates, st) {
			t.Fatalf("state %q remained in ForcedStates=%v after disable", st, cleared.ForcedStates)
		}
	}

	p := kdp.OverlayForcePseudoParams{Key: btnSnap.Key, State: "hover", Enabled: true}
	invoke(f, client.OverlayForcePseudo, p, 0)
	client.Close()
	deadline := time.Now().Add(2 * time.Second)
	for srv.HasClients() || len(button().ForcedStates) != 0 {
		if time.Now().After(deadline) {
			t.Fatal("last Inspector disconnect did not clear forced states")
		}
		f.flush()
		runtime.Gosched()
	}
	cur := button()
	if len(cur.ForcedStates) != 0 || cur.Computed["background"] != baseBg {
		t.Fatalf("forced pseudo-states remained after disconnect: states=%v forced=%v bg=%q want=%q",
			cur.States, cur.ForcedStates, cur.Computed["background"], baseBg)
	}
}

type mouseModeBackend struct {
	*headless.Backend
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
	mb := &mouseModeBackend{Backend: headless.New(60, 12)}
	eng := term.New(mb, term.WithOptions(term.Options{
		MacroTaskDuration: term.UnlimitedMacroTaskDuration,
	}))
	env := termtest.Bind(t, eng, mb.Backend)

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

	f, client := dashboard(t, eng, baseURL)
	invoke(f, client.InspectorEnable, kdp.InspectorEnableParams{}, 0)
	invoke(f, client.OverlaySetPicker, kdp.OverlaySetPickerParams{Active: true}, 0)
	env.Flush()
	if !insp.PickerActive() || eng.EffectiveMouseMode() != term.MouseModeTrack {
		t.Fatal("Overlay.setPicker did not activate picker and tracking")
	}

	invoke(f, client.OverlayHighlight, kdp.OverlayHighlightParams{Key: pickedSnap.SelectedKey}, 0)
	env.Flush()
	if eng.HighlightedNode() != btn {
		t.Fatalf("Overlay.highlight did not highlight pick-btn: got %v", eng.HighlightedNode())
	}
	eng.SetDebugXRay(true)
	client.Close()

	clean := func() bool {
		return !insp.PickerActive() && eng.HighlightedNode() == nil &&
			!eng.DebugXRay() && eng.EffectiveMouseMode() == term.MouseModeDrag
	}
	deadline := time.Now().Add(2 * time.Second)
	for !clean() && time.Now().Before(deadline) {
		env.Flush()
		runtime.Gosched()
	}
	if !clean() {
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
