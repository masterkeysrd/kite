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
	CmdShadow CommandKind = iota
	CmdRect
	CmdGlyphs
	CmdImage
	CmdBackdropFilter
)

// Command is one recorded command. Index and Count select a range of the
// payload slice for Kind. Clip and Layer name the clip chain and innermost
// layer the command was drawn through; look them up in the snapshot's Clips and
// Layers.
type Command struct {
	Kind         CommandKind
	Index, Count int
	Clip         backend.ClipID
	Layer        backend.LayerID
}

// ClipInfo is one clip chain of a frame: its folded rectangle and the rounded
// clips that still apply inside it, innermost first.
type ClipInfo struct {
	Bounds  geom.Rect
	Rounded []backend.Clip
}

// LayerInfo is one layer of a frame.
type LayerInfo struct {
	Options backend.LayerOptions
	Parent  backend.LayerID
	Clip    backend.ClipID
}

// FrameSnapshot is an independent copy of one submitted frame. Clips holds
// every clip chain and Layers every layer that a command refers to.
type FrameSnapshot struct {
	Viewport        geom.Size
	ScaleFactor     float32
	Commands        []Command
	Rects           []backend.Rect
	Shadows         []backend.Shadow
	Glyphs          []backend.Glyph
	Images          []backend.Image
	BackdropFilters []backend.BackdropFilter
	Clips           map[backend.ClipID]ClipInfo
	Layers          map[backend.LayerID]LayerInfo
}

// RectFor resolves a recorded rectangle command without assuming draw order.
func (f FrameSnapshot) RectFor(c Command) backend.Rect {
	if c.Kind != CmdRect || c.Index < 0 || c.Index >= len(f.Rects) {
		return backend.Rect{}
	}
	return f.Rects[c.Index]
}

// LayerChain returns the layers around id, outermost first.
func (f FrameSnapshot) LayerChain(id backend.LayerID) []backend.LayerID {
	var chain []backend.LayerID
	for ; id != backend.NoLayer; id = f.Layers[id].Parent {
		chain = append(chain, id)
	}
	slices.Reverse(chain)
	return chain
}

// HasLayerEffect reports whether any layer of the frame is faded or blended.
func (f FrameSnapshot) HasLayerEffect() bool {
	for _, l := range f.Layers {
		if l.Options != (backend.LayerOptions{}) {
			return true
		}
	}
	return false
}

// ResizeCall is one recorded surface resize.
type ResizeCall struct {
	WidthPx, HeightPx int
	ScaleFactor       float32
}

// Recorder retains independent copies of submitted data until Reset.
type Recorder struct {
	gpu.NopSurface
	frames      []FrameSnapshot
	uploads     []gpu.Upload
	definitions map[backend.TextureID]backend.TextureData
	resizes     []ResizeCall
	closed      bool
	list        *backend.DisplayList
	lists       []*backend.DisplayList
}

var _ gpu.Driver = (*Recorder)(nil)
var _ gpu.Surface = (*Recorder)(nil)

// Resize records the call.
func (r *Recorder) Resize(widthPx, heightPx int, scaleFactor float32) error {
	r.resizes = append(r.resizes, ResizeCall{widthPx, heightPx, scaleFactor})
	return nil
}

// UploadAtlas records a copy of the uploads.
func (r *Recorder) UploadAtlas(_ *gpu.DeviceAtlas, uploads []gpu.Upload) error {
	for _, upload := range uploads {
		upload.Pixels = slices.Clone(upload.Pixels)
		r.uploads = append(r.uploads, upload)
	}
	return nil
}

// Draw records a copy of list.
func (r *Recorder) Draw(list *backend.DisplayList) (gpu.DrawnFrame, error) {
	r.frames = append(r.frames, Snapshot(list))
	copyList := cloneList(list)
	r.lists = append(r.lists, copyList)
	for id, data := range copyList.Defines() {
		if r.definitions == nil {
			r.definitions = make(map[backend.TextureID]backend.TextureData)
		}
		if _, exists := r.definitions[id]; !exists {
			r.definitions[id] = data
		}
	}
	return gpu.NopSurface{}, nil
}

type surfaceKey struct {
	clip  backend.ClipID
	layer backend.LayerID
}

type cloner struct {
	src      *backend.DisplayList
	root     *backend.DisplayList
	surfaces map[surfaceKey]backend.Surface
}

func (c *cloner) surface(clip backend.ClipID, layer backend.LayerID) backend.Surface {
	if clip == backend.NoClip && layer == backend.NoLayer {
		return c.root
	}
	key := surfaceKey{clip, layer}
	if s, ok := c.surfaces[key]; ok {
		return s
	}
	var base backend.Surface = c.root
	if layer != backend.NoLayer {
		opts, parent, layerClip := c.src.LayerInfo(layer)
		base = c.layerSurface(layer, opts, parent, layerClip)
	}
	s := base
	if clip != backend.NoClip {
		s = s.Clip(c.src.ClipBounds(clip), backend.CornerRadii{})
		var rounded []backend.Clip
		for rc := range c.src.RoundedClips(clip) {
			rounded = append(rounded, rc)
		}
		for _, rc := range slices.Backward(rounded) {
			s = s.Clip(rc.Bounds, rc.Radii)
		}
	}
	c.surfaces[key] = s
	return s
}

func (c *cloner) layerSurface(
	layer backend.LayerID,
	opts backend.LayerOptions,
	parent backend.LayerID,
	clip backend.ClipID,
) backend.Surface {
	key := surfaceKey{backend.NoClip, layer}
	if s, ok := c.surfaces[key]; ok {
		return s
	}
	s := c.surface(clip, parent).Layer(opts)
	c.surfaces[key] = s
	return s
}

// cloneList returns an independent copy of list that reads back the same
// items, with the same visible clips and layers.
func cloneList(list *backend.DisplayList) *backend.DisplayList {
	out := backend.NewDisplayList()
	size, scale := list.Viewport()
	out.SetViewport(size, scale)
	for id, data := range list.Defines() {
		out.DefineTexture(id, data)
	}
	c := cloner{src: list, root: out, surfaces: map[surfaceKey]backend.Surface{}}
	for it := range list.Items() {
		s := c.surface(it.Clip(), it.Layer())
		switch it.Kind() {
		case backend.ItemShadow:
			s.DrawShadow(it.Shadow())
		case backend.ItemRect:
			s.DrawRect(it.Rect())
		case backend.ItemGlyphs:
			s.DrawGlyphs(it.Glyphs()...)
		case backend.ItemImage:
			s.DrawImage(it.Image())
		case backend.ItemBackdropFilter:
			s.DrawBackdropFilter(it.BackdropFilter())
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
	f := FrameSnapshot{
		Viewport:    size,
		ScaleFactor: scale,
		Commands:    make([]Command, 0, list.Len()),
		Clips:       map[backend.ClipID]ClipInfo{},
		Layers:      map[backend.LayerID]LayerInfo{},
	}
	for it := range list.Items() {
		cmd := Command{Count: 1, Clip: it.Clip(), Layer: it.Layer()}
		switch it.Kind() {
		case backend.ItemShadow:
			cmd.Kind, cmd.Index = CmdShadow, len(f.Shadows)
			f.Shadows = append(f.Shadows, it.Shadow())
		case backend.ItemRect:
			cmd.Kind, cmd.Index = CmdRect, len(f.Rects)
			f.Rects = append(f.Rects, it.Rect())
		case backend.ItemGlyphs:
			run := it.Glyphs()
			cmd.Kind, cmd.Index, cmd.Count = CmdGlyphs, len(f.Glyphs), len(run)
			f.Glyphs = append(f.Glyphs, run...)
		case backend.ItemImage:
			cmd.Kind, cmd.Index = CmdImage, len(f.Images)
			f.Images = append(f.Images, it.Image())
		case backend.ItemBackdropFilter:
			cmd.Kind, cmd.Index = CmdBackdropFilter, len(f.BackdropFilters)
			f.BackdropFilters = append(f.BackdropFilters, it.BackdropFilter())
		}
		f.Commands = append(f.Commands, cmd)
		f.noteClip(list, cmd.Clip)
		f.noteLayer(list, cmd.Layer)
	}
	return f
}

func (f *FrameSnapshot) noteClip(list *backend.DisplayList, id backend.ClipID) {
	if _, ok := f.Clips[id]; ok {
		return
	}
	info := ClipInfo{Bounds: list.ClipBounds(id)}
	for rc := range list.RoundedClips(id) {
		info.Rounded = append(info.Rounded, rc)
	}
	f.Clips[id] = info
}

func (f *FrameSnapshot) noteLayer(list *backend.DisplayList, id backend.LayerID) {
	for ; id != backend.NoLayer; id = f.Layers[id].Parent {
		if _, ok := f.Layers[id]; ok {
			return
		}
		opts, parent, clip := list.LayerInfo(id)
		f.Layers[id] = LayerInfo{Options: opts, Parent: parent, Clip: clip}
	}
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
	return DrawAndPresent(r, r.list)
}

// Definitions returns the read-only textures recorded across frames until Reset.
func (r *Recorder) Definitions() map[backend.TextureID]backend.TextureData {
	return r.definitions
}

// Close records that the recorder was closed.
func (r *Recorder) Close() error { r.closed = true; return nil }

// DeviceWrites returns the device updates captured by a driver probe.
func DeviceWrites(r *Recorder) []gpu.Upload { return r.uploads }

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
