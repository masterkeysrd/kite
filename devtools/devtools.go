package devtools

import (
	"context"
	"fmt"
	"net"
	"time"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	kitelog "github.com/masterkeysrd/kite/core/log"
	"github.com/masterkeysrd/kite/devtools/inspector"
	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/internal/gfx/host"
)

const (
	DefaultXRayHotkey   = "ctrl+d"
	DefaultGridHotkey   = "ctrl+g"
	DefaultPickerHotkey = "ctrl+shift+c"
	DefaultToolsHotkey  = "f12"
	DefaultServerAddr   = "localhost:8080"
)

// Options configures the developer tools.
type Options struct {
	// XRayHotkey is the key combination used to toggle X-Ray mode.
	// Defaults to "ctrl+d" if empty.
	XRayHotkey  string
	DisableXRay bool

	// GridHotkey cycles the alignment grid overlay (off -> 8px -> 16px -> off)
	// on GridTarget engines. Defaults to "ctrl+g" if empty.
	GridHotkey  string
	DisableGrid bool

	// PickerHotkey toggles click-to-inspect element picker mode on HighlightTarget
	// engines. Defaults to "ctrl+shift+c" (with "alt+p" fallback for terminals
	// that intercept Ctrl+Shift+C for copy) if empty.
	PickerHotkey  string
	DisablePicker bool

	// ServerAddr defaults to DefaultServerAddr unless DisableServer is true.
	// If the requested address is unavailable, a loopback port is chosen automatically.
	ServerAddr string
	// ExactAddress makes a bind failure fatal instead of choosing another port.
	ExactAddress  bool
	DisableServer bool

	// ToolsHotkey opens the tools dashboard. Defaults to "f12" if empty.
	ToolsHotkey string
}

// InstallWindow attaches developer tools during setup or on the GFX window loop.
func InstallWindow(win gfx.Window, opts Options) (*inspector.Inspector, error) {
	window, err := windowHost(win)
	if err != nil {
		return nil, err
	}
	return Install(window.InspectorTarget(), opts)
}

func windowHost(win gfx.Window) (*host.Window, error) {
	if win == nil {
		return nil, fmt.Errorf("devtools: missing window")
	}
	body := win.Body()
	if body == nil {
		return nil, gfx.ErrDestroyed
	}
	window, ok := dom.HostAs[*host.Window](body.OwnerDocument())
	if !ok || window == nil {
		return nil, fmt.Errorf("devtools: missing GFX document host")
	}
	return window, nil
}

// Install registers standard developer tools on the given engine.
func Install(eng inspector.Target, opts Options) (*inspector.Inspector, error) {
	listener, err := listen(opts)
	if err != nil {
		return nil, err
	}

	server := newTarget(eng, listener)
	var open func()
	if listener != nil {
		server.trackPopups(listener, opts)
		ctx := server.start(listener)
		open = func() { openDashboard(ctx, server.insp.ServerAddr()+"/") }
	}

	server.install(opts, open)
	return server.insp, nil
}

// listen falls back to a random loopback port unless the address is exact.
func listen(opts Options) (net.Listener, error) {
	if opts.DisableServer {
		return nil, nil
	}
	if opts.ServerAddr == "" {
		opts.ServerAddr = DefaultServerAddr
	}

	host, _, splitErr := net.SplitHostPort(opts.ServerAddr)
	if splitErr != nil || (host != "localhost" && host != "" && !net.ParseIP(host).IsLoopback()) {
		return nil, fmt.Errorf("devtools: expected loopback address, got %q", opts.ServerAddr)
	}

	listener, err := listenExclusiveLoopback(opts.ServerAddr)
	if err != nil && opts.ExactAddress {
		return nil, err
	}

	if err != nil {
		kitelog.Warn("devtools: trying random port", "addr", opts.ServerAddr, "err", err)
		listener, err = net.Listen("tcp4", "127.0.0.1:0")
		if err != nil {
			return nil, fmt.Errorf("devtools: failed to find any available port: %w", err)
		}
	}

	kitelog.Info("devtools: inspector listening", "addr", listener.Addr().String())
	return listener, nil
}

// newTarget publishes the bound address only when a listener exists.
func newTarget(eng inspector.Target, listener net.Listener) *DevToolsServer {
	var addr string
	if listener != nil {
		addr = listener.Addr().String()
	}

	return NewDevToolsServer(eng, inspector.NewWithServerAddr(eng, addr))
}

func openDashboard(ctx context.Context, address string) {
	go func() {
		url := fmt.Sprintf("http://%s?v=%d", address, time.Now().UnixMilli())
		if err := OpenFloatingInspector(ctx, url); err != nil {
			kitelog.Warn("devtools: failed to open floating inspector", "err", err)
		}
	}()
}

func (s *DevToolsServer) install(opts Options, openInspector func()) {
	eng, insp := s.eng, s.insp
	if opts.XRayHotkey == "" {
		opts.XRayHotkey = DefaultXRayHotkey
	}
	if opts.GridHotkey == "" {
		opts.GridHotkey = DefaultGridHotkey
	}
	customPickerHotkey := opts.PickerHotkey != ""
	if opts.PickerHotkey == "" {
		opts.PickerHotkey = DefaultPickerHotkey
	}
	if opts.ToolsHotkey == "" {
		opts.ToolsHotkey = DefaultToolsHotkey
	}
	notify := func() {
		s.broadcast()
		eng.RequestFrame()
	}
	if openInspector != nil {
		eng.OnFrameRendered(s.broadcast)
		installHotkey(eng, opts.ToolsHotkey, openInspector)
	}

	if !opts.DisableXRay && opts.XRayHotkey != "none" {
		installHotkey(eng, opts.XRayHotkey, func() {
			eng.SetDebugXRay(!eng.DebugXRay())
			notify()
		})
	}

	if grid, ok := eng.(inspector.GridTarget); ok {
		if !opts.DisableGrid && opts.GridHotkey != "none" {
			installHotkey(eng, opts.GridHotkey, func() {
				grid.SetDebugGrid(nextGridStep(grid.DebugGrid()))
				notify()
			})
		}
	}

	if hl, ok := eng.(inspector.HighlightTarget); ok {
		if !opts.DisablePicker {
			ensureInspectorOpen := func() {
				if openInspector != nil && !s.HasClients() {
					openInspector()
				}
			}
			var pickerHotkeys []string
			if opts.PickerHotkey != "none" {
				pickerHotkeys = append(pickerHotkeys, opts.PickerHotkey)
				if !customPickerHotkey {
					pickerHotkeys = append(pickerHotkeys, "alt+p")
				}
			}
			installPicker(eng, hl, insp, pickerHotkeys, notify, ensureInspectorOpen)
		}
	}
}

func nextGridStep(current float32) float32 {
	switch {
	case current <= 0:
		return 8
	case current < 16:
		return 16
	default:
		return 0
	}
}

func installPicker(
	eng inspector.Target,
	hl inspector.HighlightTarget,
	insp *inspector.Inspector,
	hotkeys []string,
	notify func(),
	ensureOpen func(),
) {
	doc := eng.Document()
	if doc == nil {
		return
	}

	var swallowUp, swallowClick bool

	doc.AddEventListener(event.EventKeyDown, func(e event.Event) {
		ke, ok := e.(*event.KeyEvent)
		if !ok {
			return
		}
		if len(hotkeys) > 0 && ke.MatchString(hotkeys...) {
			next := !insp.PickerActive()
			insp.SetPickerActive(next)
			if next {
				if ensureOpen != nil {
					ensureOpen()
				}
			} else {
				hl.SetHighlightedNode(nil)
			}
			notify()
			e.StopPropagation()
			return
		}
		if insp.PickerActive() && ke.MatchString("escape") {
			insp.SetPickerActive(false)
			hl.SetHighlightedNode(nil)
			notify()
			e.StopPropagation()
		}
	}, event.Capture())

	pickerTarget := func(e event.Event) dom.Node {
		n, _ := e.Target().(dom.Node)
		for n != nil && n.Kind() == dom.KindText {
			n = n.Parent()
		}
		if n != nil {
			if outer, ok := n.EventTarget().(dom.Node); ok && outer != nil {
				n = outer
			}
		}
		if n == doc {
			return nil
		}
		return n
	}

	doc.AddEventListener(event.EventMouseMove, func(e event.Event) {
		if !insp.PickerActive() {
			return
		}
		hl.SetHighlightedNode(pickerTarget(e))
		e.StopPropagation()
		e.PreventDefault()
	}, event.Capture())

	doc.AddEventListener(event.EventMouseDown, func(e event.Event) {
		if !insp.PickerActive() {
			swallowUp = false
			swallowClick = false
			return
		}
		target := pickerTarget(e)
		if target != nil {
			insp.SelectNode(target)
		}
		insp.SetPickerActive(false)
		hl.SetHighlightedNode(nil)
		swallowUp = true
		swallowClick = true
		e.StopPropagation()
		e.PreventDefault()
		notify()
	}, event.Capture())

	doc.AddEventListener(event.EventMouseUp, func(e event.Event) {
		if insp.PickerActive() || swallowUp {
			swallowUp = false
			e.StopPropagation()
			e.PreventDefault()
		}
	}, event.Capture())

	doc.AddEventListener(event.EventClick, func(e event.Event) {
		if insp.PickerActive() || swallowClick {
			swallowClick = false
			e.StopPropagation()
			e.PreventDefault()
		}
	}, event.Capture())
}

func installHotkey(eng inspector.Target, hotkey string, action func()) {
	eng.Document().AddEventListener(event.EventKeyDown, func(e event.Event) {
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
