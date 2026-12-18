package devtools_test

import (
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/masterkeysrd/kite/devtools/devtoolstest"
	"github.com/masterkeysrd/kite/devtools/inspector"
	"github.com/masterkeysrd/kite/devtools/kdp"
	"github.com/masterkeysrd/kite/devtools/protocol"
	"github.com/masterkeysrd/kite/internal/kdpws"
)

type largeTrace struct {
	devtoolstest.Target
}

var _ inspector.Target = largeTrace{}

func (largeTrace) WriteProfile(w io.Writer) error {
	_, err := w.Write(make([]byte, kdpws.MaxMessage+1))

	return err
}

func TestTraceLimit(t *testing.T) {
	f, client := automation(t, largeTrace{}, func() {})
	result, err := client.TracingStop(f.ctx, kdp.TracingStopParams{})
	if !kdp.IsError(err, protocol.InternalError) || !strings.Contains(err.Error(), "16 MiB") {
		t.Fatalf("oversized trace: %v", err)
	}
	if len(result.Trace) != 0 {
		t.Fatal("received partial trace")
	}

	invoke(f, client.TracingStart, kdp.TracingStartParams{}, 0)
}

func TestRemovedDashboardRoutes(t *testing.T) {
	mux := routes(devtoolstest.Target{})
	paths := []string{
		"/stream", "/debug/trace/start", "/debug/trace/stop", "/debug/xray",
		"/debug/grid", "/debug/picker", "/debug/highlight", "/debug/pseudo",
		"/extensions/mini-plugin/action",
	}
	for _, path := range paths {
		for _, method := range []string{http.MethodPost, http.MethodOptions, http.MethodGet} {
			reply := devtoolstest.Request(mux, method, path, nil)
			if reply.Code != http.StatusNotFound {
				t.Errorf("%s %s: got %d, want 404", method, path, reply.Code)
			}

			for _, key := range []string{"Origin", "Methods", "Headers"} {
				if reply.Header().Get("Access-Control-Allow-"+key) != "" {
					t.Errorf("unexpected CORS %s for %s %s", key, method, path)
				}
			}
		}
	}
}
