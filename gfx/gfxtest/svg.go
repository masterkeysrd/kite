package gfxtest

import (
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/internal/gfx/paint"
	"github.com/masterkeysrd/kite/internal/gpu/gputest"
)

// CommandKind identifies an operation in a recorded frame's command list.
type CommandKind = gputest.CommandKind

// Command is one operation of a recorded frame; Index and Count select its
// payload in the frame's slices.
type Command = gputest.Command

const (
	// DrawRect draws a box with its background and border.
	DrawRect = gputest.CmdRect
	// DrawShadow draws a box shadow.
	DrawShadow = gputest.CmdShadow
	// DrawGlyphs draws a run of glyphs by texture ID.
	DrawGlyphs = gputest.CmdGlyphs
	// DrawImage draws an image by texture ID.
	DrawImage = gputest.CmdImage
)

// Recorder is an in-memory frame sink: it keeps a copy of every display list
// it is given. Its zero value is ready to use.
type Recorder struct{ gputest.Recorder }

var _ Frames = (*Recorder)(nil)

// Record copies the borrowed list and definitions before returning to the renderer.
func (r *Recorder) Record(list *backend.DisplayList) error {
	_, err := r.Draw(list)

	return err
}

// LastScene returns the most recently recorded frame, or a zero snapshot if none was recorded.
func (r *Recorder) LastScene() SceneSnapshot {
	frame, _ := r.LastFrame()
	return SceneSnapshot{frame, len(frame.Commands)}
}

// DumpSVG serializes the latest list on the test goroutine, including earlier textures.
func (r *Recorder) DumpSVG() string {
	list, _ := r.LastList()

	return paint.SVG(list, r.Definitions())
}

// DumpSVG returns the last recorded scene as SVG without advancing the engine.
func (e *Environment) DumpSVG() string {
	return e.recorder.DumpSVG()
}
