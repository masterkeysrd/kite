package devtools

import (
	_ "embed"
	"net"
	"net/http"
	"runtime/debug"
	"slices"
	"strings"

	"github.com/masterkeysrd/kite/devtools/inspector"
	"github.com/masterkeysrd/kite/devtools/kdp"
	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/internal/gfx/runtime"
	"github.com/masterkeysrd/kite/internal/kdpws"
)

//go:embed protocol/kdp.json
var schema []byte

// trackPopups gives a standalone GFX listener a registry for transient targets.
func (s *DevToolsServer) trackPopups(listener net.Listener, opts Options) {
	window, ok := s.eng.(*runtime.Window)
	if !ok {
		return
	}

	hub := &targetHub{listener: listener, opts: opts, open: openDashboard}
	s.popups = hub
	window.OnInspectPopup(func(child *runtime.Window) {
		if hub.ctx.Err() == nil {
			hub.register("Popup", child, "popup")
		}
	})
}

// protocolRoutes binds target sockets. Shared hubs own discovery.
func (s *DevToolsServer) protocolRoutes(mux *http.ServeMux) {
	idle := &frameWaits{target: s.eng}
	mux.HandleFunc("GET /kdp", func(w http.ResponseWriter, r *http.Request) {
		conn := kdpws.Upgrade(w, r)
		if conn == nil {
			return
		}

		session := &rpcSession{server: s, eng: s.eng, conn: conn, idle: idle}
		session.run(r.Context(), s.removed)
	})

	if s.removed != nil {
		return
	}

	kind := targetKind(s.eng)
	port, title := "term", "Terminal"
	if kind != "terminal" {
		port = "gfx"
		title = gfx.HostOf(s.eng.Document()).State().Title
	}

	root := targetRoute{Name: title, Path: "/", kind: kind}
	mux.HandleFunc("/json/", func(w http.ResponseWriter, r *http.Request) {
		routes := []targetRoute{root}
		if s.popups != nil {
			routes = append(routes, s.popups.snapshotRoutes()...)
		}

		discover(w, r, port, routes)
	})

	if s.popups != nil {
		mux.Handle("/targets/", s.popups)
	}
}

// snapshotRoutes releases the registry lock before any request is served.
func (h *targetHub) snapshotRoutes() []targetRoute {
	h.mu.RLock()
	defer h.mu.RUnlock()

	return slices.Clone(h.routes)
}

// discover serves only metadata captured during registration, never live nodes.
func discover(w http.ResponseWriter, r *http.Request, port string, routes []targetRoute) {
	if !kdpws.Allowed(r) {
		http.Error(w, "forbidden", http.StatusForbidden)

		return
	}
	if r.Method != http.MethodGet {
		http.Error(w, "expected GET", http.StatusMethodNotAllowed)

		return
	}

	w.Header().Set("Cache-Control", "no-store")
	switch r.URL.Path {
	case "/json/protocol":
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(schema)

	case "/json/version":
		version := kdp.Version{
			ProtocolVersion: kdp.ProtocolVersion,
			Kite:            kiteVersion(),
			Port:            port,
		}
		writeJSONResponse(w, http.StatusOK, version)

	case "/json/list":
		writeJSONResponse(w, http.StatusOK, targetList(r.Host, routes))

	default:
		http.NotFound(w, r)
	}
}

// targetList reserves ID zero for the standalone document at the root path.
func targetList(authority string, routes []targetRoute) []kdp.Target {
	list := make([]kdp.Target, 0, len(routes))
	for _, route := range routes {
		id := strings.Trim(strings.TrimPrefix(route.Path, "/targets/"), "/")
		if id == "" {
			id = "0"
		}

		target := kdp.Target{
			ID:    id,
			Type:  route.kind,
			Title: route.Name,
			URL:   "ws://" + authority + route.Path + "kdp",
		}
		list = append(list, target)
	}

	return list
}

// targetKind identifies the owning surface during setup on the document loop.
func targetKind(eng inspector.Target) string {
	window, ok := eng.(*runtime.Window)
	if !ok {
		return "terminal"
	}

	doc := window.Document()
	if gfx.PanelOf(doc) != nil {
		return "panel"
	}
	if gfx.WindowOf(doc) != nil {
		return "window"
	}

	return "popup"
}

// kiteVersion supports both dependency builds and programs in the Kite module.
func kiteVersion() string {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return "(devel)"
	}

	for _, module := range append(info.Deps, &info.Main) {
		if module.Path == "github.com/masterkeysrd/kite" && module.Version != "" {
			return module.Version
		}
	}

	return "(devel)"
}
