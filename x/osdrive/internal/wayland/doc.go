// Package wayland drives a Wayland desktop through xdg-desktop-portal: a
// combined RemoteDesktop and ScreenCast session with restore tokens, input
// injection, and per-monitor frame capture through a gst-launch-1.0 PipeWire
// pipeline that is composed into one image.
//
// It imports no Kite package outside osdrive's own internal packages.
package wayland
