package uitest

import (
	"testing"

	"github.com/masterkeysrd/kite/gfx/gfxtest"
	"github.com/masterkeysrd/kite/gfx/ui"
	"github.com/masterkeysrd/kite/kitex"
)

// Harness drives a Kitex body root and its offscreen window.
type Harness struct {
	*gfxtest.Environment
	root *kitex.Root
}

// Render creates a window, mounts node and flushes its first frame.
func Render(tb testing.TB, node kitex.Node, cfg gfxtest.Config) *Harness {
	tb.Helper()
	return Mount(tb, gfxtest.New(tb, cfg), node)
}

// Mount binds node to an existing window and unmounts it before window cleanup.
func Mount(tb testing.TB, env *gfxtest.Environment, node kitex.Node) *Harness {
	tb.Helper()
	h := &Harness{Environment: env, root: ui.CreateRoot(env.Window.Body())}
	tb.Cleanup(h.root.Unmount)
	h.Rerender(node)
	return h
}

// Rerender reconciles node in the same root and flushes the window.
func (h *Harness) Rerender(node kitex.Node) {
	h.root.Render(node)
	h.Flush()
}

// Unmount removes the tree and flushes the window.
func (h *Harness) Unmount() {
	h.root.Unmount()
	h.Flush()
}
