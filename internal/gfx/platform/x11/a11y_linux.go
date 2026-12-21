//go:build linux && (amd64 || arm64 || ppc64 || ppc64le || s390x || riscv64 || loong64)

package x11

import (
	"sync/atomic"

	"github.com/masterkeysrd/kite/core/a11y"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/internal/linux/atspi"
)

// a11yAppName names the application root on the accessibility bus.
const a11yAppName = "Kite"

// a11yHost holds the window's AT-SPI bridge and the screen origin its
// extents add.
type a11yHost struct {
	bridge atomic.Pointer[atspi.Bridge]
	origin atomic.Pointer[geom.Point]
}

// UpdateAccessibility publishes the tree on the AT-SPI bus. Without an
// accessibility bus the bridge stays idle.
func (w *Window) UpdateAccessibility(tree a11y.Tree) {
	if w.closed.Load() {
		return
	}

	w.refreshAccessibilityOrigin()
	w.accessibility().Update(tree)
}

// AnnounceAccessibility emits an AT-SPI announcement event.
func (w *Window) AnnounceAccessibility(msg a11y.Announcement) {
	if w.closed.Load() {
		return
	}

	w.accessibility().Announce(msg)
}

// accessibility returns the window's bridge, creating it on first use.
func (w *Window) accessibility() *atspi.Bridge {
	if existing := w.a11y.bridge.Load(); existing != nil {
		return existing
	}

	created := atspi.New(atspi.Config{
		AppName: a11yAppName,
		Dispatch: func(request a11y.ActionRequest) {
			w.emit(&backend.RawAccessibilityActionEvent{Request: request})
		},
		Origin: w.accessibilityOrigin,
	})

	if !w.a11y.bridge.CompareAndSwap(nil, created) {
		created.Close()

		return w.a11y.bridge.Load()
	}

	if w.closed.Load() {
		created.Close()
	}

	return created
}

// refreshAccessibilityOrigin caches the screen position of the client area;
// the bridge reads it from the D-Bus goroutine, which must not call Xlib.
func (w *Window) refreshAccessibilityOrigin() {
	if origin, ok := w.ClientToScreen(0, 0); ok {
		w.a11y.origin.Store(&origin)
	}
}

// accessibilityOrigin reports the cached client origin.
func (w *Window) accessibilityOrigin() (geom.Point, bool) {
	origin := w.a11y.origin.Load()
	if origin == nil {
		return geom.Point{}, false
	}

	return *origin, true
}

// closeAccessibility leaves the accessibility bus.
func (w *Window) closeAccessibility() {
	if bridge := w.a11y.bridge.Load(); bridge != nil {
		bridge.Close()
	}
}
