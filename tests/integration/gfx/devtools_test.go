package gfx_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"runtime"
	"slices"
	"testing"
	"time"

	"github.com/masterkeysrd/kite/devtools"
	"github.com/masterkeysrd/kite/devtools/inspector"
	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/gfxtest"
	"github.com/masterkeysrd/kite/gfx/offscreen"
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/gfx/ui"
	"github.com/masterkeysrd/kite/gfx/ui/uitest"
	"github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/kitex/kitexdt"
)

func findSnapshotNode(node *inspector.NodeSnapshot, id string) *inspector.NodeSnapshot {
	if node == nil {
		return nil
	}
	if node.ID == id {
		return node
	}
	for _, child := range node.Children {
		if found := findSnapshotNode(child, id); found != nil {
			return found
		}
	}
	return nil
}

func TestInstallWindow(t *testing.T) {
	for _, state := range []string{"setup", "destroyed"} {
		t.Run(state, func(t *testing.T) {
			app := gfxtest.NewApp(t, gfx.AppConfig{}, gfxtest.NewFakePlatform())
			win := app.CreateWindow(gfx.WindowConfig{})
			defer win.Destroy()
			if state == "destroyed" {
				win.Destroy()
			}
			insp, err := devtools.InstallWindow(win, devtools.Options{DisableServer: true})
			if state == "destroyed" {
				if err != gfx.ErrDestroyed || insp != nil {
					t.Errorf("destroyed window: inspector=%v, error=%v", insp, err)
				}
			} else if err != nil || insp == nil {
				t.Errorf("setup: inspector=%v, error=%v", insp, err)
			}
		})
	}
}

func TestGFXDevToolsSnapshotXRayAndProfiler(t *testing.T) {
	env := gfxtest.New(t, gfxtest.Config{
		Offscreen: offscreen.Config{Width: 400, Height: 240},
	})
	insp, err := devtools.InstallWindow(env.Window, devtools.Options{
		DisableServer: true,
	})
	if err != nil {
		t.Fatalf("devtools.Install: %v", err)
	}
	kitexdt.Register(insp)

	app := kitex.FC("DevToolsApp", func(kitex.NoProps) kitex.Node {
		count, _ := kitex.UseState(3)
		return ui.Box(ui.BoxProps{
			ID: "card",
			Style: style.S().
				Width(style.Px(220)).
				Margin(10).
				Padding(12).
				Background(style.Hex("#ffffff")),
		},
			ui.Text(ui.TextProps{ID: "label"}, kitex.Textf("Count: %d", count())),
			ui.Progress(ui.ProgressProps{ID: "loader", Indeterminate: true}),
		)
	})
	uitest.Mount(t, env, app())
	env.Flush()

	// 1. Snapshot includes DOM, fragments, readable Computed/Raw/Default cascade,
	//    animated Progress UA child (no JSON error on Animation.Ease), and kitexdt.
	snap := insp.TakeSnapshot()
	if snap.DOM == nil || snap.Fragments == nil {
		t.Fatalf("snapshot missing DOM or Fragments: %+v", snap)
	}
	card := findSnapshotNode(snap.DOM, "card")
	if card == nil {
		t.Fatal("card node missing from DevTools snapshot")
	}
	if card.Computed["Width"] != "220px" || card.Computed["Background"] != "#ffffff" {
		t.Errorf("card Computed = %v, want Width=220px Background=#ffffff", card.Computed)
	}
	if len(card.Raw) == 0 || !bytes.Contains(card.Raw, []byte(`"Width":"220px"`)) {
		t.Errorf("card Raw JSON = %s, want Width=220px", card.Raw)
	}
	if len(card.Default) == 0 {
		t.Errorf("card Default JSON should be populated")
	}

	loader := findSnapshotNode(snap.DOM, "loader")
	if loader == nil || len(loader.Children) == 0 {
		t.Fatalf("loader node or UA shadow children missing: %+v", loader)
	}
	for _, ua := range loader.Children {
		if ua.Computed == nil {
			t.Errorf("UA child %q had nil Computed (json.Marshal failed?)", ua.Name)
		}
	}

	hasKitex := false
	for _, ext := range snap.Extensions {
		if ext.ID == "kitex" {
			hasKitex = true
		}
	}
	if !hasKitex {
		t.Errorf("expected kitex DevTools extension in snapshot, got %+v", snap.Extensions)
	}

	// 2. Ctrl+D toggles GFX X-Ray overlay on and off, repainting immediately.
	normalQuads := len(env.LastScene().Rects)
	env.Play("<Ctrl+d>")
	if !env.Window.DebugXRay() {
		t.Fatal("Ctrl+D did not enable DebugXRay")
	}
	xrayQuads := len(env.LastScene().Rects)
	if xrayQuads <= normalQuads {
		t.Fatalf("X-Ray enabled produced %d quads, want more than normal %d", xrayQuads, normalQuads)
	}
	if !insp.TakeSnapshot().DebugXRay {
		t.Fatal("snapshot DebugXRay should report true when enabled")
	}

	env.Play("<Ctrl+d>")
	if env.Window.DebugXRay() {
		t.Fatal("second Ctrl+D did not disable DebugXRay")
	}
	if got := len(env.LastScene().Rects); got != normalQuads {
		t.Fatalf("X-Ray disabled produced %d quads, want %d", got, normalQuads)
	}

	// 3. Performance profiler records frames and exports valid Chrome Trace JSON.
	env.Window.StartProfiling()
	env.Window.RequestFrame()
	env.Flush()
	var buf bytes.Buffer
	if err := env.Window.WriteProfile(&buf); err != nil {
		t.Fatalf("WriteProfile: %v", err)
	}
	var events []map[string]any
	if err := json.Unmarshal(buf.Bytes(), &events); err != nil || len(events) == 0 {
		t.Fatalf("expected non-empty Chrome Trace JSON array, got err=%v body=%s", err, buf.String())
	}
}

func TestGFXDevToolsGridHighlightAndPicker(t *testing.T) {
	env := gfxtest.New(t, gfxtest.Config{
		Offscreen: offscreen.Config{Width: 400, Height: 240},
	})
	insp, err := devtools.InstallWindow(env.Window, devtools.Options{
		DisableServer: true,
	})
	if err != nil {
		t.Fatalf("devtools.Install: %v", err)
	}

	pressed := 0
	app := kitex.FC("PickerApp", func(kitex.NoProps) kitex.Node {
		return ui.Box(ui.BoxProps{
			ID:    "root-view",
			Style: style.S().Padding(16),
		},
			ui.Button(ui.ButtonProps{
				ID:    "pick-target",
				Style: style.S().Width(style.Px(120)).Height(style.Px(32)).Background(style.Hex("#116f73")),
				OnPress: func() {
					pressed++
				},
			}, kitex.Text("Inspect me")),
		)
	})
	uitest.Mount(t, env, app())
	env.Flush()

	baseQuads := len(env.LastScene().Rects)

	// 1. Ctrl+G cycles the alignment grid overlay: 0 -> 8 -> 16 -> 0.
	env.Play("<Ctrl+g>")
	if got := env.Window.DebugGrid(); got != 8 {
		t.Fatalf("DebugGrid after first Ctrl+G = %v, want 8", got)
	}
	grid8Quads := len(env.LastScene().Rects)
	if grid8Quads <= baseQuads {
		t.Fatalf("8px grid produced %d quads, want more than base %d", grid8Quads, baseQuads)
	}
	if snap := insp.TakeSnapshot(); !snap.HasOverlay || !snap.HasHighlight || !snap.HasGrid || snap.DebugGrid != 8 {
		t.Fatalf("snapshot overlay/highlight/grid = (%v, %v, %v, %v), want (true, true, true, 8)",
			snap.HasOverlay, snap.HasHighlight, snap.HasGrid, snap.DebugGrid)
	}

	env.Play("<Ctrl+g>")
	if got := env.Window.DebugGrid(); got != 16 {
		t.Fatalf("DebugGrid after second Ctrl+G = %v, want 16", got)
	}
	grid16Quads := len(env.LastScene().Rects)
	if grid16Quads <= baseQuads || grid16Quads >= grid8Quads {
		t.Fatalf("16px grid quads = %d, want between base %d and 8px %d", grid16Quads, baseQuads, grid8Quads)
	}

	env.Play("<Ctrl+g>")
	if got := env.Window.DebugGrid(); got != 0 {
		t.Fatalf("DebugGrid after third Ctrl+G = %v, want 0", got)
	}
	if got := len(env.LastScene().Rects); got != baseQuads {
		t.Fatalf("grid off produced %d quads, want %d", got, baseQuads)
	}

	// 2. Highlighting a single node draws its box-model overlay + 4 edge guides.
	btn := env.GetNodeByID("pick-target")
	if btn == nil {
		t.Fatal("pick-target button missing")
	}
	env.Window.SetHighlightedNode(btn)
	env.Flush()
	hlQuads := len(env.LastScene().Rects)
	if hlQuads < baseQuads+6 {
		t.Fatalf("highlight produced %d quads, want at least %d (4 guides + content + border)", hlQuads, baseQuads+6)
	}
	snap := insp.TakeSnapshot()
	if snap.HighlightedKey == "" || env.Window.NodeByKey(snap.HighlightedKey) != btn {
		t.Fatalf("HighlightedKey=%q did not resolve back to pick-target", snap.HighlightedKey)
	}
	env.Window.SetHighlightedNode(nil)
	env.Flush()
	if got := len(env.LastScene().Rects); got != baseQuads {
		t.Fatalf("highlight cleared produced %d quads, want %d", got, baseQuads)
	}

	// 3. Click-to-inspect picker: Ctrl+Shift+C activates, hover highlights,
	//    click selects node without firing Button.OnPress, and Escape cancels.
	env.Play("<Ctrl+Shift+c>")
	if !insp.PickerActive() {
		t.Fatal("Ctrl+Shift+C did not activate picker mode")
	}

	btnRect, ok := btn.GetBoundingClientRect()
	if !ok {
		t.Fatal("pick-target missing layout rect")
	}
	cx := btnRect.Origin.X + btnRect.Size.Width/2
	cy := btnRect.Origin.Y + btnRect.Size.Height/2

	env.MoveTo(cx, cy)
	if env.Window.HighlightedNode() != btn {
		t.Fatalf("hover during picker highlighted %v, want pick-target", env.Window.HighlightedNode())
	}

	env.Click(cx, cy)
	if pressed != 0 {
		t.Fatalf("picker click triggered Button.OnPress %d times, want 0", pressed)
	}
	if insp.PickerActive() {
		t.Fatal("single-shot picker should deactivate after selecting an element")
	}
	if env.Window.HighlightedNode() != nil {
		t.Fatal("single-shot picker should clear highlight after selecting an element")
	}
	pickedSnap := insp.TakeSnapshot()
	if pickedSnap.SelectionSeq == 0 || env.Window.NodeByKey(pickedSnap.SelectedKey) != btn {
		t.Fatalf("picked snapshot seq=%d key=%q did not resolve to pick-target", pickedSnap.SelectionSeq, pickedSnap.SelectedKey)
	}

	// Subsequent normal click immediately invokes Button.OnPress.
	env.Click(cx, cy)
	if pressed != 1 {
		t.Fatalf("normal click after picker pressed=%d, want 1", pressed)
	}

	// Escape cancels an active picker session and clears highlight.
	env.Play("<Ctrl+Shift+c>")
	env.MoveTo(cx, cy)
	if env.Window.HighlightedNode() != btn {
		t.Fatal("expected highlight before Escape")
	}
	env.Play("<Esc>")
	if insp.PickerActive() {
		t.Fatal("Escape did not cancel picker mode")
	}
	if env.Window.HighlightedNode() != nil {
		t.Fatal("Escape did not clear highlighted node")
	}
}

func TestGFXDevToolsPseudoForcingAndDisconnectCleanup(t *testing.T) {
	env := gfxtest.New(t, gfxtest.Config{
		Offscreen: offscreen.Config{Width: 400, Height: 240},
	})
	insp := inspector.New(env.Window)
	srv := devtools.NewDevToolsServer(env.Window, insp)
	mux := http.NewServeMux()
	srv.SetupRoutes(mux)
	ts := httptest.NewServer(mux)
	defer ts.Close()

	hover := style.S().Background(style.Hex("#222222"))
	focusVisible := style.S().Background(style.Hex("#333333"))
	active := style.S().Background(style.Hex("#444444"))
	disabled := style.S().Background(style.Hex("#555555"))

	app := kitex.FC("PseudoApp", func(kitex.NoProps) kitex.Node {
		return ui.Box(ui.BoxProps{ID: "wrap"},
			ui.Button(ui.ButtonProps{
				ID: "target-btn",
				Style: style.S().
					Width(style.Px(120)).
					Height(style.Px(32)).
					Background(style.Hex("#111111")).
					Hover(&hover).
					FocusVisible(&focusVisible).
					Active(&active).
					Disabled(&disabled),
			}, kitex.Text("Press")),
		)
	})
	uitest.Mount(t, env, app())
	env.Flush()

	snap := insp.TakeSnapshot()
	if !snap.HasPseudo {
		t.Fatal("expected HasPseudo=true on GFX window snapshot")
	}
	btnSnap := findSnapshotNode(snap.DOM, "target-btn")
	if btnSnap == nil || btnSnap.Key == "" {
		t.Fatalf("expected #target-btn with Key, got %+v", btnSnap)
	}
	if btnSnap.Computed["Background"] != "#111111" {
		t.Fatalf("base Background = %q, want #111111", btnSnap.Computed["Background"])
	}
	if !bytes.Contains(btnSnap.Raw, []byte(`"Pseudo"`)) {
		t.Fatalf("expected Raw JSON to include Pseudo rules, got %s", btnSnap.Raw)
	}

	// Connect an SSE client so disconnect cleanup can be verified afterward.
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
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
		body, _ := json.Marshal(map[string]any{"key": btnSnap.Key, "state": state, "enabled": enabled})
		var r *http.Response
		done := make(chan error, 1)
		go func() {
			resp, err := http.Post(ts.URL+"/debug/pseudo", "application/json", bytes.NewReader(body))
			r = resp
			done <- err
		}()
		for len(done) == 0 {
			env.Flush()
			runtime.Gosched()
		}
		err := <-done
		if err != nil {
			t.Fatalf("POST /debug/pseudo (%s=%v): %v", state, enabled, err)
		}
		r.Body.Close()
		if r.StatusCode != http.StatusOK {
			t.Fatalf("POST /debug/pseudo (%s=%v) status = %d, want 200", state, enabled, r.StatusCode)
		}
		env.Flush()
	}

	cases := []struct {
		state string
		want  string
	}{
		{"hover", "#222222"},
		{"focus-visible", "#333333"},
		{"active", "#444444"},
		{"disabled", "#555555"},
	}
	for _, tc := range cases {
		postPseudo(tc.state, true)
		cur := findSnapshotNode(insp.TakeSnapshot().DOM, "target-btn")
		if cur.Computed["Background"] != tc.want {
			t.Fatalf("forced %q Background = %q, want %q", tc.state, cur.Computed["Background"], tc.want)
		}
		if !slices.Contains(cur.States, tc.state) || !slices.Contains(cur.ForcedStates, tc.state) {
			t.Fatalf("forced %q missing from States=%v ForcedStates=%v", tc.state, cur.States, cur.ForcedStates)
		}
		postPseudo(tc.state, false)
	}

	// Force :hover and disconnect the last SSE client -> must clear automatically.
	postPseudo("hover", true)
	cancel()
	streamResp.Body.Close()

	deadline = time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		env.Flush()
		cur := findSnapshotNode(insp.TakeSnapshot().DOM, "target-btn")
		if len(cur.ForcedStates) == 0 && cur.Computed["Background"] == "#111111" {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	cur := findSnapshotNode(insp.TakeSnapshot().DOM, "target-btn")
	t.Fatalf("forced pseudo-states remained after last SSE client disconnect: states=%v forced=%v bg=%q",
		cur.States, cur.ForcedStates, cur.Computed["Background"])
}
