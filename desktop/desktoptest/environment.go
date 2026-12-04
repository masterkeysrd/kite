package desktoptest

import (
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/desktop"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
	"github.com/masterkeysrd/kite/internal/gpu/gputest"
	"github.com/masterkeysrd/kite/internal/testutil"
	"github.com/masterkeysrd/kite/kitex"
)

// Option configures the desktop engine created by New.
type Option = desktop.Option

// WithScaleFactor sets the number of device pixels per logical pixel.
func WithScaleFactor(s float32) Option {
	return desktop.WithScaleFactor(s)
}

// FrameSnapshot holds the viewport and draw data captured for a frame.
type FrameSnapshot = gputest.FrameSnapshot

// SceneSnapshot describes one recorded scene.
type SceneSnapshot struct {
	// FrameSnapshot contains the recorded frame data.
	FrameSnapshot
	// CommandCount is the number of draw commands in the frame.
	CommandCount int
}

// Environment drives a desktop engine with an in-memory recording driver.
type Environment struct {
	// Engine is the desktop engine under test.
	Engine *desktop.Engine
	// recorder captures frames and atlas uploads from Engine.
	recorder *Recorder
	// root owns the component tree, if Render mounted one.
	root *kitex.Root
	// t receives parser and engine errors.
	t testing.TB
}

// New creates a viewport in logical pixels and registers Close with t.Cleanup.
func New(t testing.TB, w, h float32, opts ...Option) *Environment {
	recorder := new(Recorder)
	engineOpts := append([]Option{desktop.WithViewport(w, h)}, opts...)
	e := &Environment{
		Engine:   desktop.New(recorder, engineOpts...),
		recorder: recorder,
		t:        t,
	}
	t.Cleanup(e.Close)
	return e
}

// Close releases the engine's resources.
func (e *Environment) Close() {
	e.Engine.Close()
}

// Flush processes pending frame work and fails the test on engine errors.
func (e *Environment) Flush() {
	e.t.Helper()
	e.Engine.Flush()
	if err := e.Engine.Err(); err != nil {
		e.t.Fatal(err)
	}
}

// Mount replaces any rendered component tree with el and flushes the engine.
func (e *Environment) Mount(el dom.Element) {
	if e.root != nil {
		e.root.Unmount()
		e.root = nil
	}
	e.Engine.Mount(el)
	e.Flush()
}

// Render reconciles n into the environment's component root and flushes the engine.
func (e *Environment) Render(n kitex.Node) {
	if e.root == nil {
		e.root = desktop.CreateRoot(e.Engine)
	}
	e.root.Render(n)
	e.Flush()
}

// Resize changes the logical viewport dimensions and scale factor, then flushes.
func (e *Environment) Resize(w, h, s float32) {
	e.Engine.Resize(w, h, s)
	e.Flush()
}

// Click presses and releases the left mouse button at (x, y), then flushes.
func (e *Environment) Click(x, y float32) {
	e.Engine.SendMouse(x, y, event.ButtonLeft, false, false)
	e.Engine.SendMouse(x, y, event.ButtonLeft, true, false)
	e.Flush()
}

// DoubleClick clicks twice at (x, y), flushing after each click.
func (e *Environment) DoubleClick(x, y float32) {
	e.Click(x, y)
	e.Click(x, y)
}

// MoveTo moves the pointer to (x, y) without pressing a button, then flushes.
func (e *Environment) MoveTo(x, y float32) {
	e.Engine.SendMouse(x, y, event.ButtonNone, false, true)
	e.Flush()
}

// DragAndDrop drags the left mouse button from (x, y) to (x2, y2), releases it, and flushes.
func (e *Environment) DragAndDrop(x, y, x2, y2 float32) {
	e.Engine.SendMouse(x, y, event.ButtonLeft, false, false)
	e.Engine.SendMouse(x2, y2, event.ButtonLeft, false, true)
	e.Engine.SendMouse(x2, y2, event.ButtonLeft, true, false)
	e.Flush()
}

// Wheel sends wheel deltas (dx, dy) at (x, y) and flushes the engine.
func (e *Environment) Wheel(x, y, dx, dy float32) {
	e.Engine.SendWheel(x, y, dx, dy)
	e.Flush()
}

// Play types literal strings or sends bracketed chords such as "<Cmd+a>".
// It flushes after each action and fails the test on an unknown modifier or key.
func (e *Environment) Play(actions ...string) {
	e.t.Helper()
	for _, action := range actions {
		if err := testutil.PlayDesktop(action, e.Engine.SendKey); err != nil {
			e.t.Fatal(err)
		}
		e.Flush()
	}
}

// GetNodeByID returns the first matching element, including in UA subtrees, or nil.
func (e *Environment) GetNodeByID(id string) dom.Element {
	var visit func(dom.Node) dom.Element
	visit = func(n dom.Node) dom.Element {
		if el, ok := n.(dom.Element); ok && el.ID() == id {
			return el
		}
		for c := range internaldom.LayoutChildren(n) {
			if found := visit(c); found != nil {
				return found
			}
		}
		return nil
	}
	return visit(e.Engine.Document())
}

// FrameCount returns the total number of recorded frames.
func (e *Environment) FrameCount() int {
	return e.recorder.FrameCount()
}

// AtlasUploadCount returns the total number of recorded atlas uploads.
func (e *Environment) AtlasUploadCount() int {
	return len(e.recorder.Uploads())
}

// LastScene returns the most recent frame or a zero snapshot if none was recorded.
func (e *Environment) LastScene() SceneSnapshot {
	return e.recorder.LastScene()
}
