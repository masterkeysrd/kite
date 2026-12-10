package gfxtest

import (
	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/internal/gpu"
	"github.com/masterkeysrd/kite/internal/gpu/gputest"
)

// CommandKind identifies an operation in a recorded frame's command list.
type CommandKind = gpu.CommandKind

const (
	// PushClip restricts subsequent drawing to a clip region.
	PushClip = gpu.CmdPushClip
	// PopClip restores the previous clip region.
	PopClip = gpu.CmdPopClip
	// DrawQuad draws a box with its background and border.
	DrawQuad = gpu.CmdQuad
	// DrawShadow draws a box shadow.
	DrawShadow = gpu.CmdShadow
	// DrawGlyphs draws a run of glyphs from the atlas.
	DrawGlyphs = gpu.CmdGlyphs
	// DrawImage draws an image from the atlas.
	DrawImage = gpu.CmdImage
)

// Recorder is an in-memory GFX driver. Its zero value is ready to use.
type Recorder struct{ gputest.Recorder }

var _ gfx.Driver = (*Recorder)(nil)
var _ gfx.Surface = (*Recorder)(nil)

// LastScene returns the most recently recorded frame, or a zero snapshot if none was recorded.
func (r *Recorder) LastScene() SceneSnapshot {
	frame, _ := r.LastFrame()
	return SceneSnapshot{frame, len(frame.Commands)}
}

// DumpSVG returns the last recorded scene as SVG without advancing the engine.
func (e *Environment) DumpSVG() string {
	return e.recorder.DumpSVG()
}
