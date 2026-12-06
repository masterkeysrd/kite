package traildt_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/masterkeysrd/kite/devtools/inspector"
	"github.com/masterkeysrd/kite/internal/inspectortest"
	"github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/term"
	"github.com/masterkeysrd/kite/term/backend/mock"
	"github.com/masterkeysrd/kite/term/style"
	"github.com/masterkeysrd/kite/trail"
	"github.com/masterkeysrd/kite/trail/traildt"
)

func postAction(t *testing.T, mux http.Handler, action string, params any) (*httptest.ResponseRecorder, map[string]any) {
	t.Helper()
	bodyBytes, err := json.Marshal(map[string]any{
		"action": action,
		"params": params,
	})
	if err != nil {
		t.Fatalf("failed to marshal action body: %v", err)
	}
	resp := inspectortest.Request(mux, http.MethodPost, "/extensions/trail/action", bytes.NewReader(bodyBytes))

	var decoded map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&decoded); err != nil {
		t.Fatalf("failed to decode action response: %v", err)
	}
	return resp, decoded
}

func findTrailSnapshot(t *testing.T, payload *inspector.InspectorPayload) traildt.Snapshot {
	t.Helper()
	for _, ext := range payload.Extensions {
		if ext.ID == "trail" {
			snap, ok := ext.Payload.(traildt.Snapshot)
			if !ok {
				t.Fatalf("expected traildt.Snapshot, got %T", ext.Payload)
			}
			return snap
		}
	}
	t.Fatal("expected 'trail' extension in InspectorPayload")
	return traildt.Snapshot{}
}

func TestTrailDT_CapturePayloadActionsAndScript(t *testing.T) {
	var addItem func(string)

	App := kitex.FC("TrailDTApp", func(_ kitex.NoProps) kitex.Node {
		items, setItems := kitex.UseState([]string(nil))
		addItem = func(s string) {
			prev := items()
			next := make([]string, len(prev)+1)
			copy(next, prev)
			next[len(prev)] = s
			setItems(next)
		}

		staticLogs := trail.Static(items(), func(item string, _ int) kitex.Node {
			return term.Box.Style(style.S().FlexDirection(style.FlexRow),
				term.Span(term.SpanProps{}, kitex.Text("✔ ")),
				term.Span(term.SpanProps{}, kitex.Text(item)),
			)
		})

		live := term.Box(term.BoxProps{ID: "live-root"},
			term.Box.Style(style.S().Height(style.Cells(1)), kitex.Text("Row 1")),
			term.Box.Style(style.S().Height(style.Cells(1)), kitex.Text("Row 2")),
			term.Box.Style(style.S().Height(style.Cells(1)), kitex.Text("Row 3")),
		)
		return kitex.Fragment(staticLogs, live)
	})

	b := mock.New(84, 24)
	inst, err := trail.New(App(), trail.WithBackend(b), trail.WithInterceptLog(true))
	if err != nil {
		t.Fatalf("trail.New failed: %v", err)
	}

	insp := inspector.New(inst.Engine())
	traildt.Register(insp, inst)
	// Calling Register a second time must be a safe no-op.
	traildt.Register(insp, inst)

	ext := insp.GetExtension("trail")
	if ext == nil {
		t.Fatal("expected 'trail' extension to be registered")
	}
	if ext.Title() != "Trail" {
		t.Errorf("expected Title 'Trail', got %q", ext.Title())
	}
	if len(ext.UIScript()) == 0 {
		t.Fatal("expected non-empty UIScript()")
	}

	inst.Frame()

	// Emit across Static, Println, and LogWriter.
	addItem("build passed")
	inst.Frame()

	inst.Println("diagnostic line 1\ndiagnostic line 2")
	_, _ = inst.LogWriter().Write([]byte("std log line\n"))

	payload := insp.TakeSnapshot()
	snap := findTrailSnapshot(t, payload)

	if snap.ViewportWidth != 84 {
		t.Errorf("expected ViewportWidth=84, got %d", snap.ViewportWidth)
	}
	if snap.LiveHeight != 3 {
		t.Errorf("expected LiveHeight=3, got %d", snap.LiveHeight)
	}
	if !snap.InterceptLog {
		t.Errorf("expected InterceptLog=true")
	}
	if snap.ContainerKey == "" {
		t.Errorf("expected non-empty ContainerKey from term.Engine")
	}
	if snap.ContainerDomID == "" {
		t.Errorf("expected non-empty ContainerDomID from term.Engine")
	}
	if snap.TotalFlushes != 3 || snap.TotalLines != 4 {
		t.Errorf("expected TotalFlushes=3 TotalLines=4, got flushes=%d lines=%d", snap.TotalFlushes, snap.TotalLines)
	}
	if len(snap.Entries) != 3 {
		t.Fatalf("expected 3 captured entries, got %d (%+v)", len(snap.Entries), snap.Entries)
	}
	if snap.Entries[0].Source != "static" || snap.Entries[0].LineCount != 1 || snap.Entries[0].Lines[0] != "✔ build passed" {
		t.Errorf("unexpected entry[0]: %+v", snap.Entries[0])
	}
	if snap.Entries[1].Source != "println" || snap.Entries[1].LineCount != 2 || snap.Entries[1].Lines[0] != "diagnostic line 1" || snap.Entries[1].Lines[1] != "diagnostic line 2" {
		t.Errorf("unexpected entry[1]: %+v", snap.Entries[1])
	}
	if snap.Entries[2].Source != "log" || snap.Entries[2].LineCount != 1 || snap.Entries[2].Lines[0] != "std log line" {
		t.Errorf("unexpected entry[2]: %+v", snap.Entries[2])
	}

	// Verify JSON serialization shape matches plugin.js expectations.
	rawJSON, err := json.Marshal(snap)
	if err != nil {
		t.Fatalf("json.Marshal(snap) failed: %v", err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(rawJSON, &decoded); err != nil {
		t.Fatalf("json.Unmarshal failed: %v", err)
	}
	for _, field := range []string{"running", "exiting", "interceptLog", "liveHeight", "viewportWidth", "totalFlushes", "totalLines", "containerKey", "entries"} {
		if _, ok := decoded[field]; !ok {
			t.Errorf("expected JSON field %q in snapshot: %s", field, string(rawJSON))
		}
	}

	// Verify HTTP routes for plugin.js and actions.
	mux := inspectortest.Routes(insp)

	jsResp := inspectortest.Request(mux, http.MethodGet, "/extensions/trail/plugin.js", nil)
	if jsResp.Code != http.StatusOK {
		t.Fatalf("expected status 200 for plugin.js, got %d", jsResp.Code)
	}
	script := jsResp.Body.String()
	for _, needle := range []string{"registerPlugin", "id: 'trail'", "Sidebar", "Details"} {
		if !strings.Contains(script, needle) {
			t.Errorf("expected plugin.js to contain %q", needle)
		}
	}

	// Action: emit
	emitResp, emitBody := postAction(t, mux, "emit", map[string]string{"text": "from devtools"})
	if emitResp.Code != http.StatusOK || emitBody["ok"] != true {
		t.Fatalf("expected emit action to succeed, status=%d body=%+v", emitResp.Code, emitBody)
	}
	snap = findTrailSnapshot(t, insp.TakeSnapshot())
	if len(snap.Entries) != 4 || snap.Entries[3].Source != "println" || snap.Entries[3].Lines[0] != "from devtools" {
		t.Fatalf("expected emitted entry in snapshot, got %+v", snap.Entries)
	}

	// Action: emit with empty text returns 400
	badEmitResp, badEmitBody := postAction(t, mux, "emit", map[string]string{"text": "   "})
	if badEmitResp.Code != http.StatusBadRequest || badEmitBody["ok"] != false {
		t.Errorf("expected 400 for empty emit text, got status=%d body=%+v", badEmitResp.Code, badEmitBody)
	}

	// Action: clear (clears DevTools buffer without touching terminal scrollback or session totals)
	clearResp, clearBody := postAction(t, mux, "clear", nil)
	if clearResp.Code != http.StatusOK || clearBody["ok"] != true {
		t.Fatalf("expected clear action to succeed, status=%d body=%+v", clearResp.Code, clearBody)
	}
	snap = findTrailSnapshot(t, insp.TakeSnapshot())
	if len(snap.Entries) != 0 {
		t.Errorf("expected 0 entries after clear, got %d", len(snap.Entries))
	}
	if snap.TotalFlushes != 4 {
		t.Errorf("expected session TotalFlushes=4 preserved after clear, got %d", snap.TotalFlushes)
	}

	// Action: unknown returns 400
	unkResp, unkBody := postAction(t, mux, "nope", nil)
	if unkResp.Code != http.StatusBadRequest || unkBody["ok"] != false {
		t.Errorf("expected 400 for unknown action, got status=%d body=%+v", unkResp.Code, unkBody)
	}
}

func TestTrailDT_RingBufferBoundedAndUnsubscribesOnStop(t *testing.T) {
	App := kitex.FC("RingApp", func(_ kitex.NoProps) kitex.Node {
		return term.Box(term.BoxProps{}, kitex.Text("live"))
	})

	b := mock.New(80, 24)
	inst, err := trail.New(App(), trail.WithBackend(b))
	if err != nil {
		t.Fatalf("trail.New failed: %v", err)
	}

	insp := inspector.New(inst.Engine())
	traildt.Register(insp, inst)
	inst.Frame()

	const total = 250
	for i := 1; i <= total; i++ {
		inst.Println(fmt.Sprintf("line-%03d", i))
	}

	snap := findTrailSnapshot(t, insp.TakeSnapshot())
	if snap.TotalFlushes != total {
		t.Fatalf("expected TotalFlushes=%d, got %d", total, snap.TotalFlushes)
	}
	if len(snap.Entries) != 200 {
		t.Fatalf("expected bounded buffer of 200 entries, got %d", len(snap.Entries))
	}
	if snap.Entries[0].Seq != 51 || snap.Entries[0].Lines[0] != "line-051" {
		t.Errorf("expected oldest retained entry #51, got %+v", snap.Entries[0])
	}
	if snap.Entries[199].Seq != 250 || snap.Entries[199].Lines[0] != "line-250" {
		t.Errorf("expected newest retained entry #250, got %+v", snap.Entries[199])
	}

	// Stop the engine; OnStop should cleanly unsubscribe the observer.
	inst.Engine().Stop()
	inst.Println("after-stop")

	snapAfterStop := findTrailSnapshot(t, insp.TakeSnapshot())
	if len(snapAfterStop.Entries) != 200 {
		t.Fatalf("expected 200 entries after stop, got %d", len(snapAfterStop.Entries))
	}
	if snapAfterStop.Entries[199].Seq != 250 {
		t.Errorf("expected no new entries captured after engine stop, got last seq %d", snapAfterStop.Entries[199].Seq)
	}
}
