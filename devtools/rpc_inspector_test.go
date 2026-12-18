package devtools_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/masterkeysrd/kite/devtools"
	"github.com/masterkeysrd/kite/devtools/inspector"
	"github.com/masterkeysrd/kite/devtools/kdp"
	"github.com/masterkeysrd/kite/term"
	"github.com/masterkeysrd/kite/term/backend/headless"
)

type loopWitness struct {
	countingExtension
	active  atomic.Bool
	outside atomic.Bool
	encoded atomic.Bool
}

var (
	_ inspector.Extension = (*loopWitness)(nil)
	_ json.Marshaler      = (*loopWitness)(nil)
)

func (w *loopWitness) GetPayload(inspector.Target) any {
	if !w.active.Load() {
		w.outside.Store(true)
	}

	return w
}

func (w *loopWitness) MarshalJSON() ([]byte, error) {
	if !w.active.Load() {
		w.outside.Store(true)
	}
	w.encoded.Store(true)

	return []byte(`"on loop"`), nil
}

func TestInspectorDeadlineReplayAndDisable(t *testing.T) {
	eng := term.New(headless.New(80, 24))
	defer eng.Stop()
	witness := new(loopWitness)
	insp := inspector.New(eng)
	insp.RegisterExtension(witness)
	srv := devtools.NewDevToolsServer(eng, insp)
	mux := http.NewServeMux()
	srv.SetupRoutes(mux)
	ts := httptest.NewServer(mux)
	defer ts.Close()

	f, client := dashboard(t, eng, ts.URL)
	start := time.Now()
	if _, err := client.InspectorEnable(f.ctx, kdp.InspectorEnableParams{}); err != nil {
		t.Fatal(err)
	}
	select {
	case p := <-client.Snapshots():
		early := time.Since(start) < time.Second
		if p.Status != "not responding" || early || witness.encoded.Load() {
			t.Fatalf("unexpected stalled state: %+v", p)
		}
	case <-f.ctx.Done():
		t.Fatal("missing stall notification")
	}

	flush := f.flush
	f.flush = func() {
		witness.active.Store(true)
		flush()
		witness.active.Store(false)
	}
	p := nextSnapshot(f, client)
	if p.Status != "" || !p.HasHighlight || !witness.encoded.Load() || witness.outside.Load() {
		t.Fatalf("inspection or encoding did not recover on loop: %+v", p)
	}

	_, peer := dashboard(t, eng, ts.URL)
	if _, err := peer.InspectorEnable(f.ctx, kdp.InspectorEnableParams{}); err != nil {
		t.Fatal(err)
	}
	select {
	case replay := <-peer.Snapshots():
		if !replay.HasHighlight || string(replay.Extensions) != string(p.Extensions) {
			t.Fatalf("bad replay: %+v", replay)
		}
	case <-f.ctx.Done():
		t.Fatal("no replay while loop idle")
	}

	invoke(f, peer.InspectorDisable, kdp.InspectorDisableParams{}, 0)
	invoke(f, client.OverlaySetPicker, kdp.OverlaySetPickerParams{Active: true}, 0)
	if !insp.PickerActive() || eng.EffectiveMouseMode() != term.MouseModeTrack {
		t.Fatal("picker did not start")
	}
	invoke(f, client.InspectorDisable, kdp.InspectorDisableParams{}, 0)
	f.flush()
	if srv.HasClients() || insp.PickerActive() || eng.EffectiveMouseMode() != term.MouseModeDrag {
		t.Fatal("last disable did not restore mouse mode")
	}
}
