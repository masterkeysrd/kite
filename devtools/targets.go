package devtools

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net"
	"net/http"
	"slices"
	"strings"
	"sync"
	"sync/atomic"

	kitelog "github.com/masterkeysrd/kite/core/log"
	"github.com/masterkeysrd/kite/devtools/inspector"
	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/internal/gfx/runtime"
)

// InstallWindows attaches named GFX windows and panels to one dashboard during
// setup. The returned inspectors share a listener until ctx is canceled. Each
// floating popup appears as a separate target for the lifetime of its document.
func InstallWindows(
	ctx context.Context,
	windows map[string]gfx.Window,
	opts Options,
) (map[string]*inspector.Inspector, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if len(windows) == 0 {
		return nil, errors.New("devtools: no windows")
	}
	hosts := make(map[*runtime.Window]string, len(windows))
	for name, win := range windows {
		eng, err := windowEngine(win)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		if _, exists := hosts[eng]; exists || strings.TrimSpace(name) == "" {
			return nil, fmt.Errorf("devtools: missing name or duplicate window %q", name)
		}
		hosts[eng] = name
	}
	l, err := listen(opts)
	if err != nil {
		return nil, err
	}
	hub := &targetHub{ctx: ctx, listener: l, opts: opts, open: openDashboard}
	out := make(map[string]*inspector.Inspector, len(windows))
	for _, eng := range slices.SortedFunc(maps.Keys(hosts), func(a, b *runtime.Window) int {
		return strings.Compare(hosts[a], hosts[b])
	}) {
		name := hosts[eng]
		out[name] = hub.attach(name, eng)
	}
	if l != nil {
		hub.start()
	}
	return out, nil
}

// targetHub shares a listener across windows and their popup targets.
type targetHub struct {
	ctx      context.Context
	listener net.Listener
	opts     Options
	open     func(context.Context, string)
	next     atomic.Uint64
	mu       sync.RWMutex
	routes   []targetRoute
}

// targetRoute keeps routing details private in the dashboard listing.
type targetRoute struct {
	Name    string `json:"name"`
	Path    string `json:"path"`
	handler http.Handler
	kind    string
}

var _ http.Handler = (*targetHub)(nil)

func (h *targetHub) start() {
	srv := &http.Server{
		Handler:     h,
		BaseContext: func(net.Listener) context.Context { return h.ctx },
	}
	context.AfterFunc(h.ctx, func() { _ = srv.Close() })
	go func() {
		if err := srv.Serve(h.listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
			kitelog.Error("devtools: server error", "err", err)
		}
	}()
}

func (h *targetHub) attach(name string, eng *runtime.Window) *inspector.Inspector {
	return h.register(name, eng, targetKind(eng))
}

// register publishes a route before the loop starts and retires it on host stop.
func (h *targetHub) register(
	name string,
	eng *runtime.Window,
	kind string,
) *inspector.Inspector {
	server := newTarget(eng, h.listener)
	if h.opts.DisableServer {
		server.install(h.opts, nil)

		return server.insp
	}

	path := fmt.Sprintf("/targets/%d/", h.next.Add(1))
	removed := make(chan struct{})
	server.removed = removed
	server.install(h.opts, func() { h.open(h.ctx, server.insp.ServerAddr()+path) })

	var popup int
	eng.OnInspectPopup(func(child *runtime.Window) {
		if h.ctx.Err() != nil {
			return
		}

		popup++
		h.register(fmt.Sprintf("%s / Popup %d", name, popup), child, "popup")
	})

	mux := http.NewServeMux()
	server.SetupRoutes(mux)
	handler := http.StripPrefix(strings.TrimSuffix(path, "/"), mux)
	route := targetRoute{Name: name, Path: path, handler: handler, kind: kind}

	h.mu.Lock()
	h.routes = append(h.routes, route)
	h.mu.Unlock()

	eng.OnStop(func() {
		h.mu.Lock()
		h.routes = slices.DeleteFunc(h.routes, func(r targetRoute) bool { return r.Path == path })
		h.mu.Unlock()
		close(removed)
	})

	return server.insp
}

// ServeHTTP releases the registry lock before inspecting a target.
func (h *targetHub) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	routes := h.snapshotRoutes()

	if strings.HasPrefix(r.URL.Path, "/json/") {
		discover(w, r, "gfx", routes)

		return
	}
	if r.URL.Path == "/targets" {
		w.Header().Set("Cache-Control", "no-store")
		writeJSONResponse(w, http.StatusOK, routes)
		return
	}
	if r.URL.Path == "/" && len(routes) != 0 {
		http.Redirect(w, r, routes[0].Path, http.StatusFound)
		return
	}
	for _, route := range routes {
		if strings.HasPrefix(r.URL.Path, route.Path) {
			route.handler.ServeHTTP(w, r)
			return
		}
	}
	http.NotFound(w, r)
}
