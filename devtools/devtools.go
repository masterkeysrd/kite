package devtools

import (
	"fmt"
	"net"
	"time"

	"github.com/masterkeysrd/kite/devtools/inspector"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	kitelog "github.com/masterkeysrd/kite/core/log"
)

const (
	DefaultXRayHotkey  = "ctrl+d"
	DefaultToolsHotkey = "f12"
	DefaultServerAddr  = "localhost:8080"
)

// Options configures the developer tools.
type Options struct {
	// XRayHotkey is the key combination used to toggle X-Ray mode.
	// Defaults to "ctrl+d" if empty.
	XRayHotkey  string
	DisableXRay bool

	// ServerAddr defaults to DefaultServerAddr unless DisableServer is true.
	// If the requested address is unavailable, a loopback port is chosen automatically.
	ServerAddr    string
	DisableServer bool

	// ToolsHotkey opens the tools dashboard. Defaults to "f12" if empty.
	ToolsHotkey string
}

// Install registers standard developer tools on the given engine.
func Install(eng inspector.Target, opts Options) (*inspector.Inspector, error) {
	if opts.XRayHotkey == "" {
		opts.XRayHotkey = DefaultXRayHotkey
	}
	if opts.ToolsHotkey == "" {
		opts.ToolsHotkey = DefaultToolsHotkey
	}
	if opts.ServerAddr == "" {
		opts.ServerAddr = DefaultServerAddr
	}

	var (
		addr string
		l    net.Listener
	)

	if !opts.DisableServer {
		var err error
		l, err = listenExclusiveLoopback(opts.ServerAddr)
		if err != nil {
			kitelog.Warn("devtools: requested address failed, trying random port", "addr", opts.ServerAddr, "err", err)
			l, err = net.Listen("tcp4", "127.0.0.1:0")
			if err != nil {
				return nil, fmt.Errorf("devtools: failed to find any available port: %w", err)
			}
		}
		addr = l.Addr().String()
	}

	insp := inspector.NewWithServerAddr(eng, addr)

	if !opts.DisableXRay && opts.XRayHotkey != "none" {
		installHotkey(eng, opts.XRayHotkey, func() {
			eng.SetDebugXRay(!eng.DebugXRay())
		})
	}

	if l != nil {
		srv := NewDevToolsServer(eng, insp)
		ctx := srv.start(l)
		eng.OnFrameRendered(srv.Broadcast)

		kitelog.Info("devtools: inspector server started", "addr", addr)

		installHotkey(eng, opts.ToolsHotkey, func() {
			go func() {
				url := fmt.Sprintf("http://%s/?v=%d", addr, time.Now().UnixMilli())
				if err := OpenFloatingInspector(ctx, url); err != nil {
					kitelog.Warn("devtools: failed to open floating inspector", "err", err)
				}
			}()
		})
	}

	return insp, nil
}

func installHotkey(eng inspector.Target, hotkey string, action func()) {
	docHost, ok := eng.(interface{ Document() dom.Document })
	if !ok {
		return
	}
	docHost.Document().AddEventListener(event.EventKeyDown, func(e event.Event) {
		ke, ok := e.(*event.KeyEvent)
		if !ok || !ke.MatchString(hotkey) {
			return
		}

		action()
		e.StopPropagation()
	}, event.Capture())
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
