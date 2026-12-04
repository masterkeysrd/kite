package kitextest

import (
	"context"
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/element"
	"github.com/masterkeysrd/kite/extras/kitex"
	"github.com/masterkeysrd/kite/core/key"
	"github.com/masterkeysrd/kite/style"
	"github.com/masterkeysrd/kite/testenv"
)

const (
	defaultWidth  = 80
	defaultHeight = 24
)

// Harness wraps a testenv.Environment and mounted kitex container for ergonomic
// component testing.
type Harness struct {
	Env       *testenv.Environment
	Container dom.Element
	tb        testing.TB
}

type options struct {
	width   int
	height  int
	envOpts []testenv.Option
}

// Option configures a Harness created with Render.
type Option func(*options)

// WithSize sets the viewport dimensions for the test environment.
// Defaults to 80x24.
func WithSize(width, height int) Option {
	return func(o *options) {
		o.width = width
		o.height = height
	}
}

// WithEnvOptions passes additional options to testenv.New.
func WithEnvOptions(opts ...testenv.Option) Option {
	return func(o *options) {
		o.envOpts = append(o.envOpts, opts...)
	}
}

// Render mounts root into a full-viewport container inside a headless testenv
// environment, flushes the initial frame, and returns the Harness.
// When tb is non-nil, cleanup unmounts the kitex tree before the environment
// closes.
func Render(tb testing.TB, root kitex.Node, opts ...Option) *Harness {
	cfg := options{
		width:  defaultWidth,
		height: defaultHeight,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}

	env := testenv.New(tb, cfg.width, cfg.height, cfg.envOpts...)
	container := element.NewBox(env.Document())
	container.Style(style.S().Width(style.Percent(100)).Height(style.Percent(100)))
	env.Mount(container)

	if tb != nil {
		tb.Cleanup(func() {
			kitex.Unmount(container)
		})
	}

	kitex.Render(root, container)
	env.Flush()

	return &Harness{
		Env:       env,
		Container: container,
		tb:        tb,
	}
}

// Rerender reconciles a new root VDOM node into the harness container and flushes.
func (h *Harness) Rerender(root kitex.Node) {
	kitex.Render(root, h.Container)
	h.Env.Flush()
}

// Unmount unmounts the kitex tree from the harness container and flushes.
func (h *Harness) Unmount() {
	kitex.Unmount(h.Container)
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

// GetNodeByID returns the element with the given ID from the logical DOM.
func (h *Harness) GetNodeByID(id string) dom.Element {
	return h.Env.GetNodeByID(id)
}

// QueryByText returns the first deepest element matching text, or nil if none matches.
func (h *Harness) QueryByText(text string) dom.Element {
	return h.Env.QueryByText(text)
}

// GetByText returns the first deepest element matching text, failing the test if none matches.
func (h *Harness) GetByText(text string) dom.Element {
	h.tb.Helper()
	return h.Env.GetByText(h.tb, text)
}

// QueryAllByText returns all deepest elements matching text.
func (h *Harness) QueryAllByText(text string) []dom.Element {
	return h.Env.QueryAllByText(text)
}

// GetAllByText returns all deepest elements matching text, failing the test if none matches.
func (h *Harness) GetAllByText(text string) []dom.Element {
	h.tb.Helper()
	return h.Env.GetAllByText(h.tb, text)
}

// FindByText flushes and polls until an element matching text appears or ctx is done.
func (h *Harness) FindByText(ctx context.Context, text string) (dom.Element, error) {
	return h.Env.FindByText(ctx, text)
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

// Expect returns an ElementAssertion for node. Panics if the harness was not
// created with a *testing.T.
func (h *Harness) Expect(node dom.Node) *testenv.ElementAssertion {
	t, ok := h.tb.(*testing.T)
	if !ok {
		panic("kitextest.Harness.Expect requires *testing.T")
	}
	return testenv.Expect(t, node)
}

// ExpectScreen returns a ScreenAssertion for the current framebuffer. Panics if
// the harness was not created with a *testing.T.
func (h *Harness) ExpectScreen() *testenv.ScreenAssertion {
	t, ok := h.tb.(*testing.T)
	if !ok {
		panic("kitextest.Harness.ExpectScreen requires *testing.T")
	}
	return testenv.ExpectScreen(t, h.Env)
}

// DumpText returns the plain-text representation of the current framebuffer.
func (h *Harness) DumpText() string {
	return h.Env.DumpText()
}
