// Package inspectortest provides a test implementation of the inspector.Target interface and
// helper functions for testing HTTP routes related to the inspector.
package inspectortest

import (
	"io"
	"net/http"
	"net/http/httptest"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/devtools"
	"github.com/masterkeysrd/kite/devtools/inspector"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
)

// Target handles extension requests without a live port.
type Target struct{}

// Document supplies an empty logical document for extension tests.
func (Target) Document() dom.Document { return internaldom.NewDocument() }

// InspectWindow reports no native surface.
func (Target) InspectWindow(done func(*inspector.Window)) { done(nil) }

// InspectionFrame reports no presentation activity.
func (Target) InspectionFrame() (uint64, bool) { return 0, true }

// Repaint has no effect without a renderer.
func (Target) Repaint() {}

var _ inspector.Target = Target{}

func (Target) InspectionSnapshot() *inspector.InspectorPayload { return &inspector.InspectorPayload{} }
func (Target) DebugXRay() bool                                 { return false }
func (Target) SetDebugXRay(bool)                               {}
func (Target) OnStop(func())                                   {}
func (Target) OnFrameRendered(func())                          {}
func (Target) PostMacro(fn func())                             { fn() }
func (Target) RequestFrame()                                   {}
func (Target) StartProfiling()                                 {}
func (Target) WriteProfile(io.Writer) error                    { return nil }

func Routes(insp *inspector.Inspector) *http.ServeMux {
	mux := http.NewServeMux()
	devtools.NewDevToolsServer(Target{}, insp).SetupRoutes(mux)
	return mux
}

func Request(handler http.Handler, method, path string, body io.Reader) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, body)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp := httptest.NewRecorder()
	handler.ServeHTTP(resp, req)
	return resp
}
