package kitexdt_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/masterkeysrd/kite/devtools"
	"github.com/masterkeysrd/kite/devtools/inspector"
	"github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/kitex/kitexdt"
	"github.com/masterkeysrd/kite/kitex/kitextest"
)

func TestKitexDT_MiniPluginAndTypedHooks(t *testing.T) {
	type counterProps struct {
		Initial int
	}

	box := kitex.NewHostElement("box",
		func(kitex.Host) kitex.HostNode { return &kitextest.MemoryNode{NodeID: "counter-box"} },
		func(kitex.HostNode, *kitex.NoProps, *kitex.NoProps) {},
	)
	Counter := kitex.FC("Counter", func(p counterProps) kitex.Node {
		count, _ := kitex.UseState(p.Initial)
		kitex.UseRef[*kitextest.MemoryNode](nil)
		kitex.UseEffect(func() {}, count())

		return box(kitex.NoProps{}, kitex.Text("count"))
	})

	kitextest.Render(t, Counter.Props(counterProps{Initial: 42}))
	target := &inspectionTarget{}
	insp := inspector.New(target)
	kitexdt.Register(insp)

	ext := insp.GetExtension("kitex")
	if ext == nil {
		t.Fatal("expected 'kitex' extension to be registered")
	}
	if len(ext.UIScript()) == 0 {
		t.Fatal("expected kitex extension UIScript() to be non-empty")
	}

	payload := insp.TakeSnapshot()
	if len(payload.Extensions) != 1 {
		t.Fatalf("expected 1 extension snapshot, got %d", len(payload.Extensions))
	}

	extSnap := payload.Extensions[0]
	if extSnap.ID != "kitex" {
		t.Errorf("expected extension ID 'kitex', got %q", extSnap.ID)
	}
	if extSnap.Title != "Components" {
		t.Errorf("expected extension Title 'Components', got %q", extSnap.Title)
	}

	roots, ok := extSnap.Payload.([]*kitex.VDOMSnapshot)
	if !ok {
		t.Fatalf("expected extSnap.Payload to be []*kitex.VDOMSnapshot, got %T", extSnap.Payload)
	}
	if len(roots) != 1 {
		t.Fatalf("expected 1 root VDOMSnapshot, got %d", len(roots))
	}

	root := roots[0]
	if root.Name != "Counter" {
		t.Errorf("expected root Name 'Counter', got %q", root.Name)
	}

	propsMap, ok := root.Props.(map[string]any)
	if !ok || propsMap["Initial"] != 42 {
		t.Errorf("expected Props Initial=42, got %#v", root.Props)
	}

	if len(root.Hooks) != 3 {
		t.Fatalf("expected 3 hooks on Counter snapshot, got %d (%+v)", len(root.Hooks), root.Hooks)
	}
	if root.Hooks[0].Kind != "State" || root.Hooks[0].Index != 0 || root.Hooks[0].Value != 42 {
		t.Errorf("unexpected hook 0: %+v", root.Hooks[0])
	}
	if root.Hooks[1].Kind != "Ref" || root.Hooks[1].Index != 1 {
		t.Errorf("unexpected hook 1: %+v", root.Hooks[1])
	}
	effectDeps, ok := root.Hooks[2].Value.([]any)
	if root.Hooks[2].Kind != "Effect" || root.Hooks[2].Index != 2 || !ok || len(effectDeps) != 1 || effectDeps[0] != 42 {
		t.Errorf("unexpected hook 2: %+v", root.Hooks[2])
	}

	if root.DeclFile == "" || root.DeclLine == 0 {
		t.Errorf("expected non-empty DeclFile/DeclLine, got %q:%d", root.DeclFile, root.DeclLine)
	}

	if len(root.Children) != 1 || root.Children[0].Name != "box" || root.Children[0].DomID != "counter-box" {
		t.Errorf("expected child 'box' with ID counter-box, got %+v", root.Children)
	}

	// Verify GET /extensions/kitex/plugin.js serves plugin.js with 200 OK.
	srv := devtools.NewDevToolsServer(target, insp)
	mux := http.NewServeMux()
	srv.SetupRoutes(mux)
	recorder := httptest.NewRecorder()
	mux.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/extensions/kitex/plugin.js", nil))
	resp := recorder.Result()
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
	if !strings.Contains(body, "registerPlugin") {
		t.Errorf("expected plugin.js to contain 'registerPlugin'")
	}
	if !strings.Contains(body, "Sidebar") || !strings.Contains(body, "Details") {
		t.Errorf("expected plugin.js to define Sidebar and Details")
	}
}

type inspectionTarget struct{}

var _ inspector.Target = (*inspectionTarget)(nil)

func (*inspectionTarget) InspectionSnapshot() *inspector.InspectorPayload {
	return new(inspector.InspectorPayload)
}
func (*inspectionTarget) DebugXRay() bool              { return false }
func (*inspectionTarget) SetDebugXRay(bool)            {}
func (*inspectionTarget) OnStop(func())                {}
func (*inspectionTarget) OnFrameRendered(func())       {}
func (*inspectionTarget) PostMacro(f func())           { f() }
func (*inspectionTarget) RequestFrame()                {}
func (*inspectionTarget) StartProfiling()              {}
func (*inspectionTarget) WriteProfile(io.Writer) error { return nil }
