package uitest

import (
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/dom/domtest"
	"github.com/masterkeysrd/kite/core/key"
	"github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/term/termtest"
	"github.com/masterkeysrd/kite/term/ui"
)

// Harness drives a terminal Kitex body root.
type Harness struct {
	// Env drives raw terminal input and frame inspection.
	Env *termtest.Environment
	// Container is the body containing the mounted tree.
	Container dom.Element
	domtest.Queries
	root *kitex.Root
	tb   testing.TB
}

// Render mounts node and flushes the first frame. With a nil tb the caller
// must unmount the tree and close Env explicitly.
func Render(tb testing.TB, node kitex.Node, cfg termtest.Config) *Harness {
	env := termtest.New(tb, cfg)
	container := env.Document().Body()
	mounted := ui.CreateRoot(container)
	if tb != nil {
		tb.Cleanup(mounted.Unmount)
	}
	h := &Harness{Env: env, root: mounted, Container: container, tb: tb, Queries: env.Queries}
	h.Rerender(node)
	return h
}

// Rerender reconciles a new root VDOM node into the harness container and flushes.
func (h *Harness) Rerender(root kitex.Node) {
	h.root.Render(root)
	h.Env.Flush()
}

// Unmount unmounts the kitex tree from the harness container and flushes.
func (h *Harness) Unmount() {
	h.root.Unmount()
	h.Env.Flush()
}

// Flush processes pending engine frames and tasks.
func (h *Harness) Flush() {
	h.Env.Flush()
}

// Document returns the logical DOM document.
func (h *Harness) Document() dom.Document {
	return h.Env.Document()
}

// GetByText returns the first deepest element matching text, failing the test if none matches.
func (h *Harness) GetByText(text string) dom.Element {
	h.tb.Helper()
	return h.Env.GetByText(h.tb, text)
}

// GetAllByText returns all deepest elements matching text, failing the test if none matches.
func (h *Harness) GetAllByText(text string) []dom.Element {
	h.tb.Helper()
	return h.Env.GetAllByText(h.tb, text)
}

// ClickElement clicks the center of el and flushes.
func (h *Harness) ClickElement(el dom.Element) {
	h.Env.ClickElement(el)
}

// ClickByID clicks the element with the given ID and flushes.
func (h *Harness) ClickByID(id string) {
	h.tb.Helper()
	h.Env.ClickByID(h.tb, id)
}

// ClickByText clicks the element matching text and flushes.
func (h *Harness) ClickByText(text string) {
	h.tb.Helper()
	h.Env.ClickByText(h.tb, text)
}

// KeyPress simulates a key press and flushes.
func (h *Harness) KeyPress(keyOrChar string, mods ...key.Mod) {
	h.Env.KeyPress(keyOrChar, mods...)
	h.Env.Flush()
}

// Type simulates typing text and flushes.
func (h *Harness) Type(text string) {
	h.Env.Type(text)
	h.Env.Flush()
}

// Play simulates a sequence of keyboard actions and flushes.
func (h *Harness) Play(actions ...string) {
	h.Env.Play(actions...)
	h.Env.Flush()
}

// Resize resizes the viewport and flushes.
func (h *Harness) Resize(width, height int) {
	h.Env.Resize(width, height)
	h.Env.Flush()
}

// Expect checks a DOM node using the harness test.
func (h *Harness) Expect(node dom.Node) *domtest.Assertion {
	h.tb.Helper()
	return domtest.Expect(h.tb, node)
}

// ExpectScreen checks the latest painted frame.
func (h *Harness) ExpectScreen() *termtest.ScreenAssertion {
	h.tb.Helper()
	return termtest.ExpectScreen(h.tb, h.Env)
}

// DumpText returns the plain-text representation of the current framebuffer.
func (h *Harness) DumpText() string {
	return h.Env.DumpText()
}
