//go:build linux && (amd64 || arm64 || ppc64 || ppc64le || s390x || riscv64 || loong64)

package wayland

import (
	"sync/atomic"

	"github.com/masterkeysrd/kite/core/a11y"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/internal/linux/atspi"
)

// a11yAppName names the application root on the accessibility bus.
const a11yAppName = "Kite"

// a11yHost holds the window's AT-SPI bridge. Wayland clients cannot read
// their screen position, so extents stay relative to the window.
type a11yHost struct {
	bridge atomic.Pointer[atspi.Bridge]
}

// UpdateAccessibility publishes the tree on the AT-SPI bus. Without an
// accessibility bus the bridge stays idle.
func (w *Window) UpdateAccessibility(tree a11y.Tree) {
	if w.closed.Load() {
		return
	}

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

// closeAccessibility leaves the accessibility bus.
func (w *Window) closeAccessibility() {
	if bridge := w.a11y.bridge.Load(); bridge != nil {
		bridge.Close()
	}
}
