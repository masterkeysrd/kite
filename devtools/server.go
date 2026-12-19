package devtools

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	kitelog "github.com/masterkeysrd/kite/core/log"
	"github.com/masterkeysrd/kite/devtools/inspector"
	"github.com/masterkeysrd/kite/internal/dom"
)

//go:embed static/index.html
var dashboardHTML []byte

const inspectionTimeout = time.Second

// DevToolsServer serves a document's dashboard, automation and KDP sessions.
type DevToolsServer struct {
	httpServer   *http.Server
	eng          inspector.Target
	insp         *inspector.Inspector
	mu           sync.RWMutex
	clients      map[*rpcSession]struct{}
	lastSnapshot []byte
	stopProbe    context.CancelFunc
	removed      <-chan struct{}
	popups       *targetHub
}

// NewDevToolsServer binds a target and inspector without starting a listener.
func NewDevToolsServer(eng inspector.Target, insp *inspector.Inspector) *DevToolsServer {
	return &DevToolsServer{eng: eng, insp: insp, clients: make(map[*rpcSession]struct{})}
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

	dom.LoopFor(s.eng.Document()).OnStop(func() {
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

// HasClients reports whether any KDP sessions subscribe to Inspector snapshots.
func (s *DevToolsServer) HasClients() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()

	return len(s.clients) > 0
}

// SetupRoutes registers the dashboard and KDP endpoints.
func (s *DevToolsServer) SetupRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/", s.handleIndex)
	mux.HandleFunc("GET /extensions/{id}/plugin.js", s.handleExtensionScript)
	s.protocolRoutes(mux)
}

func (s *DevToolsServer) handleIndex(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" && r.URL.Path != "/index.html" {
		if strings.HasSuffix(r.URL.Path, ".js") {
			w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
			w.Header().Set("Cache-Control", "no-store, no-cache, must-revalidate")
			w.Header().Set("Clear-Site-Data", `"cache", "storage"`)
			w.Write([]byte(`(async function(){
if('serviceWorker' in navigator){
  const regs=await navigator.serviceWorker.getRegistrations();
  for(const r of regs){await r.unregister();}
}
if('caches' in window){
  const keys=await caches.keys();
  for(const k of keys){await caches.delete(k);}
}
} )().catch(()=>{}).finally(()=>{
  if(!window.__kiteSwCleared){window.__kiteSwCleared=true;window.location.reload();}
});`))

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

func (s *DevToolsServer) handleExtensionScript(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), inspectionTimeout)
	defer cancel()

	id := r.PathValue("id")
	reply := make(chan []byte, 1)
	s.runOnEngine(func() {
		if ctx.Err() != nil {
			return
		}

		var script []byte
		if s.insp != nil {
			if ext := s.insp.GetExtension(id); ext != nil {
				script = ext.UIScript()
			}
		}
		reply <- script
	})

	w.Header().Set("Access-Control-Allow-Origin", "*")
	select {
	case <-ctx.Done():
		http.Error(w, "not responding", http.StatusGatewayTimeout)
	case script := <-reply:
		if len(script) == 0 {
			http.NotFound(w, r)

			return
		}

		w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		w.Write(script)
	}
}

func (s *DevToolsServer) runOnEngine(fn func()) {
	if s.eng == nil {
		fn()

		return
	}

	s.eng.PostMacro(fn)
	s.eng.RequestFrame()
}

func writeJSONResponse(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
