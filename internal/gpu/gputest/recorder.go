package gputest

import (
	"slices"

	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/internal/gpu"
)

// CommandKind identifies one recorded drawing command and the payload slice
// of [FrameSnapshot] it indexes.
type CommandKind uint8

// Command kinds.
const (
	CmdPushClip CommandKind = iota
	CmdPopClip
	CmdShadow
	CmdRect
	CmdGlyphs
	CmdImage
	CmdBackdropFilter
	CmdPushBlend
	CmdPopBlend
)

// Command is one recorded command. Index and Count select a range of the
// payload slice for Kind; commands without a payload leave both zero.
type Command struct {
	Kind         CommandKind
	Index, Count int
}

// FrameSnapshot is an independent copy of one submitted frame.
type FrameSnapshot struct {
	Viewport        geom.Size
	ScaleFactor     float32
	ClearColor      backend.Color
	Commands        []Command
	Rects           []backend.Rect
	Shadows         []backend.Shadow
	Glyphs          []backend.Glyph
	Images          []backend.Image
	Clips           []backend.Clip
	BackdropFilters []backend.BackdropFilter
	Blends          []backend.BlendMode
}

// ResizeCall is one recorded surface resize.
type ResizeCall struct {
	WidthPx, HeightPx int
	ScaleFactor       float32
}

// Recorder retains independent copies of submitted data until Reset.
type Recorder struct {
	frames  []FrameSnapshot
	uploads []backend.TextureUpload
	resizes []ResizeCall
	closed  bool
	list    *backend.DisplayList
	lists   []*backend.DisplayList
}

var _ gpu.Driver = (*Recorder)(nil)
var _ gpu.Surface = (*Recorder)(nil)

// Resize records the call.
func (r *Recorder) Resize(widthPx, heightPx int, scaleFactor float32) error {
	r.resizes = append(r.resizes, ResizeCall{widthPx, heightPx, scaleFactor})
	return nil
}

// UploadAtlas records a copy of the uploads.
func (r *Recorder) UploadAtlas(uploads []backend.TextureUpload) error {
	for _, upload := range uploads {
		upload.Pixels = slices.Clone(upload.Pixels)
		r.uploads = append(r.uploads, upload)
	}
	return nil
}

// Render records a copy of list.
func (r *Recorder) Render(list *backend.DisplayList) error {
	r.frames = append(r.frames, Snapshot(list))
	r.lists = append(r.lists, cloneList(list))
	return nil
}

// cloneList returns an independent copy of list that reads back the same
// items. Recorded clips are already intersected, so replaying them is exact.
func cloneList(list *backend.DisplayList) *backend.DisplayList {
	out := backend.NewDisplayList()
	size, scale := list.Viewport()
	out.SetViewport(size, scale)
	out.SetClearColor(list.ClearColor())
	for it := range list.Items() {
		switch it.Kind() {
		case backend.ItemPushClip:
			clip := it.Clip()
			out.PushClip(clip.Bounds, clip.Radii)
		case backend.ItemPopClip:
			out.PopClip()
		case backend.ItemShadow:
			out.DrawShadow(it.Shadow())
		case backend.ItemRect:
			out.DrawRect(it.Rect())
		case backend.ItemGlyphs:
			out.DrawGlyphs(it.Glyphs()...)
		case backend.ItemImage:
			out.DrawImage(it.Image())
		case backend.ItemBackdropFilter:
			out.DrawBackdropFilter(it.BackdropFilter())
		case backend.ItemPushBlend:
			out.PushBlend(it.Blend())
		case backend.ItemPopBlend:
			out.PopBlend()
		}
	}
	return out
}

// LastList returns an independent copy of the most recent frame as a display
// list, and whether one exists.
func (r *Recorder) LastList() (*backend.DisplayList, bool) {
	if len(r.lists) == 0 {
		return nil, false
	}
	return r.lists[len(r.lists)-1], true
}

// Lists returns independent copies of every recorded frame, oldest first.
func (r *Recorder) Lists() []*backend.DisplayList { return r.lists }

// Snapshot copies list into a [FrameSnapshot].
func Snapshot(list *backend.DisplayList) FrameSnapshot {
	size, scale := list.Viewport()
	f := FrameSnapshot{Viewport: size, ScaleFactor: scale, ClearColor: list.ClearColor()}
	for it := range list.Items() {
		switch it.Kind() {
		case backend.ItemPushClip:
			f.Commands = append(f.Commands, Command{CmdPushClip, len(f.Clips), 1})
			f.Clips = append(f.Clips, it.Clip())
		case backend.ItemPopClip:
			f.Commands = append(f.Commands, Command{Kind: CmdPopClip})
		case backend.ItemShadow:
			f.Commands = append(f.Commands, Command{CmdShadow, len(f.Shadows), 1})
			f.Shadows = append(f.Shadows, it.Shadow())
		case backend.ItemRect:
			f.Commands = append(f.Commands, Command{CmdRect, len(f.Rects), 1})
			f.Rects = append(f.Rects, it.Rect())
		case backend.ItemGlyphs:
			run := it.Glyphs()
			f.Commands = append(f.Commands, Command{CmdGlyphs, len(f.Glyphs), len(run)})
			f.Glyphs = append(f.Glyphs, run...)
		case backend.ItemImage:
			f.Commands = append(f.Commands, Command{CmdImage, len(f.Images), 1})
			f.Images = append(f.Images, it.Image())
		case backend.ItemBackdropFilter:
			index := len(f.BackdropFilters)
			f.Commands = append(f.Commands, Command{CmdBackdropFilter, index, 1})
			f.BackdropFilters = append(f.BackdropFilters, it.BackdropFilter())
		case backend.ItemPushBlend:
			f.Commands = append(f.Commands, Command{CmdPushBlend, len(f.Blends), 1})
			f.Blends = append(f.Blends, it.Blend())
		case backend.ItemPopBlend:
			f.Commands = append(f.Commands, Command{Kind: CmdPopBlend})
		}
	}
	return f
}

// BeginFrame hands out the recorder's display list, emptied, so a Recorder can
// stand in for a window's frame source. The engine sizes the list through
// [Recorder.SetViewport].
func (r *Recorder) BeginFrame() backend.Surface {
	if r.list == nil {
		r.list = backend.NewDisplayList()
	}
	r.list.Reset()
	return r.list
}

// SetViewport sets the size and scale of the frames handed out by BeginFrame.
func (r *Recorder) SetViewport(size geom.Size, scale float32) {
	if r.list == nil {
		r.list = backend.NewDisplayList()
	}
	r.list.SetViewport(size, scale)
}

// EndFrame records the frame begun by BeginFrame.
func (r *Recorder) EndFrame() error {
	if r.list == nil {
		return nil
	}
	return r.Render(r.list)
}

// UploadTextures records the uploads like [Recorder.UploadAtlas], so a Recorder
// can stand in for an app's texture sink.
func (r *Recorder) UploadTextures(uploads []backend.TextureUpload) error {
	return r.UploadAtlas(uploads)
}

// Close records that the recorder was closed.
func (r *Recorder) Close() error { r.closed = true; return nil }

// Uploads returns the recorded texture uploads.
func (r *Recorder) Uploads() []backend.TextureUpload { return r.uploads }

// Resizes returns the recorded resize calls.
func (r *Recorder) Resizes() []ResizeCall { return r.resizes }

// FrameCount returns the number of recorded frames.
func (r *Recorder) FrameCount() int { return len(r.frames) }

// LastFrame returns the most recent frame and whether one exists.
func (r *Recorder) LastFrame() (FrameSnapshot, bool) {
	if len(r.frames) == 0 {
		return FrameSnapshot{}, false
	}
	return r.frames[len(r.frames)-1], true
}

// Closed reports whether Close was called.
func (r *Recorder) Closed() bool { return r.closed }

// Reset discards everything recorded.
func (r *Recorder) Reset() { *r = Recorder{} }
