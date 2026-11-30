package devtools

import (
	"context"
	"fmt"
	kitelog "github.com/masterkeysrd/kite/log"
	"net"
	"net/http"
	"time"

	"github.com/masterkeysrd/kite/devtools/inspector"
	"github.com/masterkeysrd/kite/engine"
	"github.com/masterkeysrd/kite/event"
)

const DefautlXRayHotkey = "ctrl+d"
const DefaultToolsHotkey = "f12"
const DefaultServerAddr = "localhost:8080"

// Options configures the developer tools.
type Options struct {
	// XRayHotkey is the key combination used to toggle X-Ray mode.
	// Defaults to "ctrl+d" if empty.
	XRayHotkey string

	// ServerAddr is the address to listen on for the devtools server (e.g. "127.0.0.1:8080").
	// If empty, the devtools server is not started.
	ServerAddr string

	// ToolsHotkey is the key combination used to toggle the tools dashboard.
	// Defaults to "f12" if empty.
	ToolsHotkey string
}

// Install registers standard developer tools on the given engine.
func Install(eng *engine.Engine, opts Options) (*inspector.Inspector, error) {
	ctx, cancel := context.WithCancel(context.Background())
	eng.OnStop(func() {
		kitelog.Info("devtools: engine stopping, cancelling context")
		cancel()
		time.Sleep(100 * time.Millisecond)
	})

	if opts.XRayHotkey == "" {
		opts.XRayHotkey = DefautlXRayHotkey
	}
	if opts.ServerAddr == "" {
		opts.ServerAddr = DefaultServerAddr
	}
	if opts.ToolsHotkey == "" {
		opts.ToolsHotkey = DefaultToolsHotkey
	}

	kitelog.Info("devtools: installing with options", "xrayHotkey", opts.XRayHotkey, "toolsHotkey", opts.ToolsHotkey, "serverAddr", opts.ServerAddr)
	var insp *inspector.Inspector
	if opts.ServerAddr != "" {
		insp = inspector.New(eng)
		srv := NewDevToolsServer(eng, insp)
		mux := http.NewServeMux()
		srv.SetupRoutes(mux)

		kitelog.Info("devtools: starting inspector server", "requestedAddr", opts.ServerAddr)
		l, err := listenExclusiveLoopback(opts.ServerAddr)
		if err != nil {
			kitelog.Warn("devtools: requested address failed, trying random port", "addr", opts.ServerAddr, "err", err)
			l, err = net.Listen("tcp4", "127.0.0.1:0")
			if err != nil {
				return nil, fmt.Errorf("devtools: failed to find any available port: %w", err)
			}
		}

		go func() {
			kitelog.Info("devtools: starting HTTP server", "addr", l.Addr().String())
			if err := http.Serve(l, mux); err != nil {
				kitelog.Error("devtools: server error", "err", err)
			}
		}()
		kitelog.Info("devtools: inspector server started", "addr", l.Addr().String())
		eng.OnFrameRendered(srv.Broadcast)

		// Hook tools hotkey to open inspector
		inspectorHotkey := opts.ToolsHotkey
		kitelog.Info("devtools: setting up inspector hotkey", "hotkey", inspectorHotkey)
		eng.Document().AddEventListener(event.EventKeyDown, func(e event.Event) {
			ke, ok := e.(*event.KeyEvent)
			if !ok {
				return
			}

			if !ke.MatchString(inspectorHotkey) {
				return
			}
			kitelog.Info("devtools: inspector hotkey matched", "hotkey", inspectorHotkey)
			kitelog.Info("devtools: opening floating inspector window")
			go func() {
				url := fmt.Sprintf("http://%s/?v=%d", l.Addr().String(), time.Now().UnixMilli())
				if err := OpenFloatingInspector(ctx, url); err != nil {
					kitelog.Warn("devtools: failed to open floating inspector", "err", err)
				}
			}()
			e.StopPropagation()
		}, event.Capture())
	}

	return insp, nil
}

// listenExclusiveLoopback ensures no process (such as Docker listening on IPv6
// *:port) is already accepting connections on either IPv4 (127.0.0.1) or IPv6 ([::1])
// for a loopback port before binding on 127.0.0.1. For explicit non-loopback
// hosts, it delegates directly to net.Listen("tcp", addr).
func listenExclusiveLoopback(addr string) (net.Listener, error) {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return net.Listen("tcp", addr)
	}
	if host != "" && host != "localhost" && host != "127.0.0.1" {
		return net.Listen("tcp", addr)
	}
	if port != "" && port != "0" {
		for _, probe := range []string{"127.0.0.1:" + port, "[::1]:" + port} {
			if conn, dialErr := net.DialTimeout("tcp", probe, 25*time.Millisecond); dialErr == nil {
				_ = conn.Close()
				return nil, fmt.Errorf("port %s is already in use on %s", port, probe)
			}
		}
	}
	return net.Listen("tcp4", "127.0.0.1:"+port)
}
