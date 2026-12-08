package gfxtest

import (
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/menu"
	"github.com/masterkeysrd/kite/core/tray"
	"github.com/masterkeysrd/kite/gfx"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
	"github.com/masterkeysrd/kite/internal/gfx/engine"
	"github.com/masterkeysrd/kite/internal/gpu/gputest"
	"github.com/masterkeysrd/kite/internal/testutil"
	"github.com/masterkeysrd/kite/kitex"
)

// Option configures the GFX engine created by New.
type Option = gfx.Option

// WithScaleFactor sets the number of device pixels per logical pixel.
func WithScaleFactor(s float32) Option {
	return gfx.WithScaleFactor(s)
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

// Environment drives a GFX engine with an in-memory recording driver.
type Environment struct {
	// Engine is the GFX engine under test.
	Engine *gfx.Engine
	// recorder captures frames and atlas uploads from Engine.
	recorder *Recorder
	// root owns the component tree, if Render mounted one.
	root *kitex.Root
	// t receives parser and engine errors.
	t testing.TB
}

type simulatedBackdropHost struct{}

func (simulatedBackdropHost) SetBackdrop(b gfx.Backdrop) bool {
	return b != gfx.BackdropNone
}

// New creates a viewport in logical pixels and registers Close with t.Cleanup.
// It auto-wires a [tray.MemoryTray] unless overridden via [gfx.WithTray].
func New(t testing.TB, w, h float32, opts ...Option) *Environment {
	memTray := tray.NewMemoryTray()
	allOpts := make([]Option, 0, len(opts)+1)
	allOpts = append(allOpts, gfx.WithTray(memTray))
	allOpts = append(allOpts, opts...)

	recorder := new(Recorder)
	eng := gfx.New(gfx.Custom(recorder, recorder, w, h), allOpts...)
	engine.ConfigureBackdropHost(eng, simulatedBackdropHost{})
	gfx.AttachContextMenuFallback(eng)
	e := &Environment{
		Engine:   eng,
		recorder: recorder,
		t:        t,
	}
	t.Cleanup(e.Close)
	return e
}

// NewTrayPanel creates a tray-panel test environment that starts hidden and
// wires its [tray.MemoryTray] so left-clicking the tray toggles panel
// visibility automatically.
func NewTrayPanel(t testing.TB, w, h float32, opts ...Option) *Environment {
	allOpts := make([]Option, 0, len(opts)+1)
	allOpts = append(allOpts, gfx.WithHidden(true))
	allOpts = append(allOpts, opts...)
	e := New(t, w, h, allOpts...)
	if mt := e.Tray(); mt != nil {
		mt.OnClick(func(ev tray.ClickEvent) {
			if ev.Button == tray.ButtonLeft {
				e.Engine.SetVisible(!e.Engine.Visible())
			}
		})
	}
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
		e.root = gfx.CreateRoot(e.Engine)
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
		if err := testutil.PlayGfx(action, e.Engine.SendKey); err != nil {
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

// Tray returns the engine's [tray.MemoryTray], or nil if overridden with a
// non-MemoryTray backend.
func (e *Environment) Tray() *tray.MemoryTray {
	mt, _ := e.Engine.Tray().(*tray.MemoryTray)
	return mt
}

// MenuBar returns a clone of the engine's current menu bar.
func (e *Environment) MenuBar() menu.Menu {
	return e.Engine.MenuBar()
}

// ContextMenu returns the active fallback context menu, its origin, and
// whether one is open.
func (e *Environment) ContextMenu() (menu.Menu, geom.Point, bool) {
	return engine.ContextMenu(e.Engine)
}

// SetMenuStyle sets the simulated resolved menu style on the headless test
// engine ([gfx.MenuStyleNative] or [gfx.MenuStyleCustom]) and flushes so
// components using [gfx.UseMenuStyle] re-render.
func (e *Environment) SetMenuStyle(s gfx.MenuStyle) {
	e.t.Helper()
	engine.SetNativeMenus(e.Engine, s == gfx.MenuStyleNative)
	e.Flush()
}

// SetAutoHeight marks whether the headless test engine behaves like an
// auto-height panel during layout and [gfx.CreateRoot].
func (e *Environment) SetAutoHeight(v bool) {
	engine.SetAutoHeight(e.Engine, v)
}

// MeasureContentHeight measures the laid-out content height of the mounted root
// at width in logical pixels.
func (e *Environment) MeasureContentHeight(width float32) float32 {
	return engine.MeasureContentHeight(e.Engine, width)
}

// TriggerMenu triggers the enabled menu item with id (searching the active
// context menu first, then the menu bar) and flushes the engine.
func (e *Environment) TriggerMenu(id string) bool {
	e.t.Helper()
	ok := e.Engine.TriggerMenu(id)
	e.Flush()
	return ok
}

// ClickTray simulates a tray click on the bound [tray.MemoryTray] and flushes.
func (e *Environment) ClickTray(ev tray.ClickEvent) {
	e.t.Helper()
	if mt := e.Tray(); mt != nil {
		mt.Click(ev)
	}
	e.Flush()
}

// SetVisible updates the engine's visibility and flushes.
func (e *Environment) SetVisible(v bool) {
	e.t.Helper()
	e.Engine.SetVisible(v)
	e.Flush()
}

// Visible reports whether the engine is currently visible.
func (e *Environment) Visible() bool {
	return e.Engine.Visible()
}

// ShowContextMenu opens m at (x, y) and flushes.
func (e *Environment) ShowContextMenu(m menu.Menu, x, y float32) {
	e.t.Helper()
	e.Engine.ShowContextMenu(m, x, y)
	e.Flush()
}

// Theme returns the engine's current resolved [gfx.Theme].
func (e *Environment) Theme() gfx.Theme {
	return e.Engine.Theme()
}

// SetTheme replaces the simulated OS/app theme snapshot on the headless test
// engine and flushes so components using [gfx.UseTheme], [gfx.UseColorScheme],
// or `@media` color-scheme rules update immediately.
func (e *Environment) SetTheme(t gfx.Theme) {
	e.t.Helper()
	e.Engine.SetTheme(t)
	e.Flush()
}

// SetColorSchemePreference updates the app-level color-scheme override on the
// headless test engine and flushes.
func (e *Environment) SetColorSchemePreference(p gfx.Preference) {
	e.t.Helper()
	e.Engine.SetColorSchemePreference(p)
	e.Flush()
}

// Backdrop returns the headless engine's configured [gfx.Backdrop] preference.
func (e *Environment) Backdrop() gfx.Backdrop {
	return e.Engine.Backdrop()
}

// EffectiveBackdrop returns the headless engine's active [gfx.Backdrop], or
// [gfx.BackdropNone] when inactive.
func (e *Environment) EffectiveBackdrop() gfx.Backdrop {
	return e.Engine.EffectiveBackdrop()
}

// SetBackdrop updates the simulated backdrop material on the headless test
// engine and flushes so components using [gfx.UseBackdrop],
// [gfx.UseBackdropActive], or style.Q().Backdrop() re-render.
func (e *Environment) SetBackdrop(b gfx.Backdrop) bool {
	e.t.Helper()
	active := e.Engine.SetBackdrop(b)
	e.Flush()
	return active
}

// BackdropActive reports whether the simulated native backdrop is active.
func (e *Environment) BackdropActive() bool {
	return e.Engine.BackdropActive()
}

// SetBackdropActive updates the simulated native backdrop activation state and
// flushes so components using [gfx.UseBackdropActive] re-render.
func (e *Environment) SetBackdropActive(active bool) {
	e.t.Helper()
	e.Engine.SetBackdropActive(active)
	e.Flush()
}
