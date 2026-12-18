package devtools

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/masterkeysrd/kite/devtools/inspector"

	kitelog "github.com/masterkeysrd/kite/core/log"
	"github.com/masterkeysrd/kite/internal/collections"
)

//go:embed static/index.html
var dashboardHTML []byte

// DevToolsServer serves a document's dashboard, automation and KDP sessions.
type DevToolsServer struct {
	httpServer   *http.Server
	eng          inspector.Target
	insp         *inspector.Inspector
	mu           sync.RWMutex
	clients      []chan []byte
	lastSnapshot []byte
	removed      <-chan struct{}
	popups       *targetHub
}

// NewDevToolsServer binds a target and inspector without starting a listener.
func NewDevToolsServer(eng inspector.Target, insp *inspector.Inspector) *DevToolsServer {
	return &DevToolsServer{eng: eng, insp: insp}
}

// start ties the HTTP server and popup registry to the target lifetime.
func (s *DevToolsServer) start(listener net.Listener) context.Context {
	ctx, cancel := context.WithCancel(context.Background())
	if s.popups != nil {
		s.popups.ctx = ctx
	}

	mux := http.NewServeMux()
	s.SetupRoutes(mux)
	s.httpServer = &http.Server{
		Handler: mux,
		BaseContext: func(net.Listener) context.Context {
			return ctx
		},
	}

	done := make(chan struct{})
	go func() {
		defer close(done)
		err := s.httpServer.Serve(listener)
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			kitelog.Error("devtools: server error", "err", err)
		}
	}()

	s.eng.OnStop(func() {
		cancel()
		shutdownCtx, stop := context.WithTimeout(context.Background(), time.Second)
		defer stop()
		if err := s.httpServer.Shutdown(shutdownCtx); err != nil {
			_ = s.httpServer.Close()
		}
		<-done
	})
	return ctx
}

// HasClients reports whether any SSE clients are currently connected.
func (s *DevToolsServer) HasClients() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return len(s.clients) > 0
}

// SetupRoutes registers the dashboard, HTTP automation and KDP endpoints.
func (s *DevToolsServer) SetupRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/", s.handleIndex)
	mux.HandleFunc("/stream", s.handleStream)
	s.automationRoutes(mux)
	s.protocolRoutes(mux)

	onLoop := func(pattern string, handle http.HandlerFunc) {
		mux.HandleFunc(pattern, s.inspect(handle))
	}
	onLoop("/debug/trace/start", s.handleTraceStart)
	onLoop("/debug/trace/stop", s.handleTraceStop)
	onLoop("POST /debug/xray", s.handleDebugXRay)
	mux.HandleFunc("OPTIONS /debug/xray", s.handleExtensionActionOptions)
	onLoop("POST /debug/grid", s.handleDebugGrid)
	mux.HandleFunc("OPTIONS /debug/grid", s.handleExtensionActionOptions)
	onLoop("POST /debug/picker", s.handleDebugPicker)
	mux.HandleFunc("OPTIONS /debug/picker", s.handleExtensionActionOptions)
	onLoop("POST /debug/highlight", s.handleDebugHighlight)
	mux.HandleFunc("OPTIONS /debug/highlight", s.handleExtensionActionOptions)
	onLoop("POST /debug/pseudo", s.handleDebugPseudo)
	mux.HandleFunc("OPTIONS /debug/pseudo", s.handleExtensionActionOptions)
	onLoop("GET /extensions/{id}/plugin.js", s.handleExtensionScript)
	onLoop("POST /extensions/{id}/action", s.handleExtensionAction)
	mux.HandleFunc("OPTIONS /extensions/{id}/action", s.handleExtensionActionOptions)
}

const inspectionTimeout = time.Second

type inspectionReply struct {
	bytes.Buffer
	header http.Header
	status int
}

var _ http.ResponseWriter = (*inspectionReply)(nil)

// Header returns the loop-local response headers.
func (r *inspectionReply) Header() http.Header { return r.header }

// WriteHeader records the status for the requesting goroutine.
func (r *inspectionReply) WriteHeader(code int) { r.status = code }

func (s *DevToolsServer) inspect(handle http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), inspectionTimeout)
		defer cancel()
		req := r.Clone(ctx)
		req.Body = io.NopCloser(bytes.NewReader(body))
		replies := make(chan *inspectionReply, 1)
		s.runOnEngine(func() {
			if ctx.Err() != nil {
				return
			}
			reply := &inspectionReply{header: make(http.Header), status: http.StatusOK}
			handle(reply, req)
			replies <- reply
		})
		select {
		case reply := <-replies:
			maps.Copy(w.Header(), reply.header)
			w.WriteHeader(reply.status)
			_, _ = reply.WriteTo(w)
		case <-ctx.Done():
			setExtensionActionCORS(w)
			http.Error(w, "not responding", http.StatusGatewayTimeout)
		}
	}
}

func (s *DevToolsServer) handleIndex(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" && r.URL.Path != "/index.html" {
		// If a stale Service Worker registered by another app on this port
		// intercepts "/" and serves its cached HTML shell requesting "/assets/*.js",
		// serve a self-healing JS module that unregisters the rogue Service Worker,
		// clears Cache Storage for this origin, and reloads into Kite DevTools.
		if strings.HasSuffix(r.URL.Path, ".js") {
			w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
			w.Header().Set("Cache-Control", "no-store, no-cache, must-revalidate")
			w.Header().Set("Clear-Site-Data", `"cache", "storage"`)
			w.Write([]byte(`(async function(){try{if('serviceWorker' in navigator){const regs=await navigator.serviceWorker.getRegistrations();for(const r of regs){await r.unregister();}}if('caches' in window){const keys=await caches.keys();for(const k of keys){await caches.delete(k);}}}catch(e){}if(!window.__kiteSwCleared){window.__kiteSwCleared=true;window.location.reload();}})();`))
			return
		}
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store, no-cache, must-revalidate")
	w.Header().Set("Pragma", "no-cache")
	w.Header().Set("Expires", "0")
	w.Write(dashboardHTML)
}

func (s *DevToolsServer) handleStream(w http.ResponseWriter, r *http.Request) {
	// ... (implementation remains same)
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "Streaming unsupported!", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("Access-Control-Allow-Origin", "*")

	ch := make(chan []byte, 2)
	s.mu.Lock()
	s.clients = append(s.clients, ch)
	if s.lastSnapshot != nil {
		ch <- s.lastSnapshot
	}
	s.mu.Unlock()

	defer func() {
		s.mu.Lock()
		for idx, c := range s.clients {
			if c == ch {
				s.clients = collections.DeleteAt(s.clients, idx)
				break
			}
		}
		empty := len(s.clients) == 0
		s.mu.Unlock()
		if empty {
			s.resetDebugOverlays()
		}
	}()

	initial := make(chan struct{})
	s.runOnEngine(func() {
		s.broadcast()
		close(initial)
	})

	w.WriteHeader(http.StatusOK)
	flusher.Flush()

	probe := time.NewTicker(inspectionTimeout)
	defer probe.Stop()
	answer := initial
	for {
		select {
		case <-probe.C:
			if answer != nil {
				fmt.Fprint(w, "data: {\"status\":\"not responding\"}\n\n")
				flusher.Flush()
				continue
			}
			pong := make(chan struct{})
			answer = pong
			s.runOnEngine(func() { close(pong) })
		case <-answer:
			answer = nil
		case data := <-ch:
			fmt.Fprintf(w, "data: %s\n\n", data)
			flusher.Flush()
		case <-s.removed:
			return
		case <-r.Context().Done():
			return
		}
	}
}

// Broadcast requests a snapshot on the document loop from any goroutine.
func (s *DevToolsServer) Broadcast() {
	if s.HasClients() {
		s.runOnEngine(s.broadcast)
	}
}

func (s *DevToolsServer) broadcast() {
	if !s.HasClients() {
		return
	}
	payload := s.insp.TakeSnapshot()
	data, err := json.Marshal(payload)
	if err != nil {
		return
	}

	s.mu.Lock()
	s.lastSnapshot = data
	for _, ch := range s.clients {
		select {
		case ch <- data:
		default:
			// Evict the oldest unread snapshot so the newest state (e.g. a
			// pick selection arriving right after rapid hover frames) is never dropped.
			select {
			case <-ch:
			default:
			}
			select {
			case ch <- data:
			default:
			}
		}
	}
	s.mu.Unlock()
}

func (s *DevToolsServer) handleTraceStart(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	if r.Method != http.MethodPost && r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	s.eng.StartProfiling()
	w.Header().Set("Content-Type", "application/json")
	w.Write([]byte(`{"status":"started"}`))
}

func (s *DevToolsServer) handleTraceStop(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	if r.Method != http.MethodPost && r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	if err := s.eng.WriteProfile(w); err != nil {
		http.Error(w, fmt.Sprintf("Failed to write trace: %v", err), http.StatusInternalServerError)
	}
}

func (s *DevToolsServer) handleExtensionScript(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	if s.insp == nil {
		http.NotFound(w, r)
		return
	}
	id := r.PathValue("id")
	ext := s.insp.GetExtension(id)
	if ext == nil {
		http.NotFound(w, r)
		return
	}
	script := ext.UIScript()
	if len(script) == 0 {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.Write(script)
}

func setExtensionActionCORS(w http.ResponseWriter) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Methods", "POST, OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
}

func writeJSONResponse(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func (s *DevToolsServer) handleExtensionActionOptions(w http.ResponseWriter, r *http.Request) {
	setExtensionActionCORS(w)
	w.WriteHeader(http.StatusNoContent)
}

func (s *DevToolsServer) handleExtensionAction(w http.ResponseWriter, r *http.Request) {
	setExtensionActionCORS(w)

	type actionError struct {
		OK    bool   `json:"ok"`
		Error string `json:"error"`
	}
	type actionSuccess struct {
		OK     bool `json:"ok"`
		Result any  `json:"result"`
	}

	if s.insp == nil {
		writeJSONResponse(w, http.StatusNotFound, actionError{OK: false, Error: "extension not found"})
		return
	}

	id := r.PathValue("id")
	ext := s.insp.GetExtension(id)
	if ext == nil {
		writeJSONResponse(w, http.StatusNotFound, actionError{OK: false, Error: "extension not found"})
		return
	}

	actExt, ok := ext.(inspector.ActionExtension)
	if !ok {
		writeJSONResponse(w, http.StatusBadRequest, actionError{OK: false, Error: "extension does not support actions"})
		return
	}

	var body struct {
		Action string          `json:"action"`
		Params json.RawMessage `json:"params"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSONResponse(w, http.StatusBadRequest, actionError{OK: false, Error: err.Error()})
		return
	}

	res, err := actExt.HandleAction(s.eng, body.Action, body.Params)
	if err != nil {
		writeJSONResponse(w, http.StatusBadRequest, actionError{OK: false, Error: err.Error()})
		return
	}

	if s.eng != nil {
		s.eng.PostMacro(s.broadcast)
		s.eng.RequestFrame()
	} else {
		s.Broadcast()
	}

	writeJSONResponse(w, http.StatusOK, actionSuccess{OK: true, Result: res})
}

func (s *DevToolsServer) runOnEngine(fn func()) {
	if s.eng != nil {
		s.eng.PostMacro(fn)
		s.eng.RequestFrame()
		return
	}
	fn()
}

func (s *DevToolsServer) resetDebugOverlays() {
	s.runOnEngine(func() {
		if s.eng != nil && s.eng.DebugXRay() {
			s.eng.SetDebugXRay(false)
		}
		if s.insp != nil && s.insp.PickerActive() {
			s.insp.SetPickerActive(false)
		}
		if grid, ok := s.eng.(inspector.GridTarget); ok {
			if grid.DebugGrid() != 0 {
				grid.SetDebugGrid(0)
			}
		}
		if hl, ok := s.eng.(inspector.HighlightTarget); ok {
			if hl.HighlightedNode() != nil {
				hl.SetHighlightedNode(nil)
			}
		}
		if pt, ok := s.eng.(inspector.PseudoTarget); ok {
			pt.ClearForcedPseudoStates()
		}
	})
}

func (s *DevToolsServer) handleDebugXRay(w http.ResponseWriter, r *http.Request) {
	setExtensionActionCORS(w)
	var body struct {
		Enabled bool `json:"enabled"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSONResponse(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	if s.eng != nil {
		s.eng.SetDebugXRay(body.Enabled)
	}
	s.broadcast()
	writeJSONResponse(w, http.StatusOK, map[string]any{"ok": true, "enabled": body.Enabled})
}

func (s *DevToolsServer) handleDebugGrid(w http.ResponseWriter, r *http.Request) {
	setExtensionActionCORS(w)
	grid, ok := s.eng.(inspector.GridTarget)
	if !ok {
		writeJSONResponse(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "target does not support grid overlay"})
		return
	}
	var body struct {
		Step float32 `json:"step"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSONResponse(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	grid.SetDebugGrid(body.Step)
	s.broadcast()
	writeJSONResponse(w, http.StatusOK, map[string]any{"ok": true, "step": body.Step})
}

func (s *DevToolsServer) handleDebugPicker(w http.ResponseWriter, r *http.Request) {
	setExtensionActionCORS(w)
	hl, ok := s.eng.(inspector.HighlightTarget)
	if !ok {
		writeJSONResponse(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "target does not support element picker"})
		return
	}
	var body struct {
		Active bool `json:"active"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSONResponse(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	if s.insp != nil {
		s.insp.SetPickerActive(body.Active)
	}
	if !body.Active {
		hl.SetHighlightedNode(nil)
	}
	s.broadcast()
	writeJSONResponse(w, http.StatusOK, map[string]any{"ok": true, "active": body.Active})
}

func (s *DevToolsServer) handleDebugHighlight(w http.ResponseWriter, r *http.Request) {
	setExtensionActionCORS(w)
	hl, ok := s.eng.(inspector.HighlightTarget)
	if !ok {
		writeJSONResponse(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "target does not support element highlight"})
		return
	}
	var body struct {
		Key string `json:"key"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSONResponse(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	hl.SetHighlightedNode(hl.NodeByKey(body.Key))
	writeJSONResponse(w, http.StatusOK, map[string]any{"ok": true, "key": body.Key})
}

func (s *DevToolsServer) handleDebugPseudo(w http.ResponseWriter, r *http.Request) {
	setExtensionActionCORS(w)
	pt, ok := s.eng.(inspector.PseudoTarget)
	if !ok {
		writeJSONResponse(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "target does not support pseudo-state forcing"})
		return
	}
	var body struct {
		Key     string `json:"key"`
		State   string `json:"state"`
		Enabled bool   `json:"enabled"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSONResponse(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	if body.Key == "" {
		writeJSONResponse(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "node key is required"})
		return
	}
	node := pt.NodeByKey(body.Key)
	if node == nil {
		writeJSONResponse(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "unknown node key"})
		return
	}
	pt.SetForcedPseudoState(node, body.State, body.Enabled)
	s.broadcast()
	writeJSONResponse(w, http.StatusOK, map[string]any{
		"ok":      true,
		"key":     body.Key,
		"state":   body.State,
		"enabled": body.Enabled,
	})
}
