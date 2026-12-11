package gfxtest

import (
	"github.com/masterkeysrd/kite/gfx/offscreen"
	"github.com/masterkeysrd/kite/internal/gpu/gputest"
)

// CommandKind identifies an operation in a recorded frame's command list.
type CommandKind = gputest.CommandKind

// Command is one operation of a recorded frame; Index and Count select its
// payload in the frame's slices.
type Command = gputest.Command

const (
	// PushClip restricts subsequent drawing to a clip region.
	PushClip = gputest.CmdPushClip
	// PopClip restores the previous clip region.
	PopClip = gputest.CmdPopClip
	// DrawRect draws a box with its background and border.
	DrawRect = gputest.CmdRect
	// DrawShadow draws a box shadow.
	DrawShadow = gputest.CmdShadow
	// DrawGlyphs draws a run of glyphs from the atlas.
	DrawGlyphs = gputest.CmdGlyphs
	// DrawImage draws an image from the atlas.
	DrawImage = gputest.CmdImage
)

// Recorder is an in-memory frame sink: it keeps a copy of every display list
// it is given. Its zero value is ready to use.
type Recorder struct{ gputest.Recorder }

var _ offscreen.Frames = (*Recorder)(nil)

// LastScene returns the most recently recorded frame, or a zero snapshot if none was recorded.
func (r *Recorder) LastScene() SceneSnapshot {
	frame, _ := r.LastFrame()
	return SceneSnapshot{frame, len(frame.Commands)}
}

// DumpSVG returns the last recorded scene as SVG without advancing the engine.
func (e *Environment) DumpSVG() string {
	return e.recorder.DumpSVG()
}
