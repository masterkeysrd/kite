package wayland

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"time"
)

// Frame capture for the Wayland portal driver. The portal hands out a PipeWire
// connection (a file descriptor), and a frame has to be pulled from the
// stream's node. libpipewire needs the SPA pod builder, whose C API is made
// of arch-dependent inline functions and macros over raw structs, plus stream
// event tables with versioned callbacks. Re-creating that through purego
// cannot be verified without a Linux desktop and would crash on an ABI slip,
// so the driver instead runs one gst-launch-1.0 pipeline per frame:
//
//	pipewiresrc fd=3 path=<node> num-buffers=1 ! videoconvert ! pngenc
//
// The PipeWire descriptor is passed as the child's fd 3 and the PNG goes to a
// private temporary file. This needs GStreamer with the PipeWire plugin,
// which desktops that ship the portal normally have; its absence is reported
// as ErrUnsupported. Everything here is portable so tests run anywhere.

const (
	GstLaunchName   = "gst-launch-1.0"
	GstInspectName  = "gst-inspect-1.0"
	gstInspectLimit = 3 * time.Second        // Bounds the plugin probe.
	gstKillDelay    = 500 * time.Millisecond // Grace before a stuck pipeline is killed.
	gstChildFD      = 3                      // First ExtraFiles descriptor in the child.
	gstStderrTail   = 512                    // Bytes of stderr kept for errors.
	frameDirPrefix  = "osdrive-wayland-"
	pixelBytes      = 4 // Eight bits per RGBA component.
)

// LookGst finds the GStreamer tools; tests replace it.
var LookGst = exec.LookPath

// GrabFunc fetches one frame of a PipeWire node.
type GrabFunc func(ctx context.Context, node uint32) (image.Image, error)

// Frame is one monitor's frame and the logical pixels it covers.
type Frame struct {
	Pixels image.Rectangle
	Img    *image.RGBA
}

// Available reports whether frames can be grabbed, without prompting.
func Available() error {
	if _, err := LookGst(GstLaunchName); err != nil {
		return fmt.Errorf(
			"%w: Wayland capture needs %s with the PipeWire plugin "+
				"(install GStreamer and gstreamer1.0-pipewire)",
			ErrUnsupported,
			GstLaunchName,
		)
	}
	inspect, err := LookGst(GstInspectName)
	if err != nil {
		return nil
	}

	ctx, cancel := context.WithTimeout(context.Background(), gstInspectLimit)
	defer cancel()

	if err := exec.CommandContext(ctx, inspect, "--exists", "pipewiresrc").Run(); err != nil {
		return fmt.Errorf(
			"%w: GStreamer has no pipewiresrc element (install gstreamer1.0-pipewire)",
			ErrUnsupported,
		)
	}

	return nil
}

// Grab decodes one frame of node, read from the PipeWire connection remote.
func Grab(ctx context.Context, remote *os.File, node uint32) (image.Image, error) {
	launch, err := LookGst(GstLaunchName)
	if err != nil {
		return nil, fmt.Errorf("%s: %w: %w", GstLaunchName, ErrUnsupported, err)
	}
	dir, err := os.MkdirTemp("", frameDirPrefix)
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)

	output := filepath.Join(dir, "frame.png")
	cmd := exec.CommandContext(ctx, launch, gstArguments(node, output)...)
	cmd.ExtraFiles = []*os.File{remote}
	cmd.WaitDelay = gstKillDelay
	var stderr bytes.Buffer
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return nil, fmt.Errorf("%w: %w", ErrTimeout, ctx.Err())
		}

		return nil, fmt.Errorf("%s: %w: %s", GstLaunchName, err, tail(stderr.Bytes()))
	}

	return decodeFrame(output)
}

func gstArguments(node uint32, output string) []string {
	return []string{
		"-q",
		"pipewiresrc",
		"fd=" + strconv.Itoa(gstChildFD),
		"path=" + strconv.FormatUint(uint64(node), 10),
		"num-buffers=1",
		"!", "videoconvert",
		"!", "pngenc",
		"!", "filesink", "location=" + output,
	}
}

func tail(data []byte) string {
	if len(data) > gstStderrTail {
		data = data[len(data)-gstStderrTail:]
	}

	return string(bytes.TrimSpace(data))
}

func decodeFrame(file string) (image.Image, error) {
	f, err := os.Open(file)
	if err != nil {
		return nil, fmt.Errorf("pipeline produced no frame: %w", err)
	}
	defer f.Close()

	return png.Decode(f)
}

func toRGBA(img image.Image) *image.RGBA {
	if rgba, ok := img.(*image.RGBA); ok && rgba.Rect.Min == (image.Point{}) {
		return rgba
	}
	dst := image.NewRGBA(image.Rectangle{Max: img.Bounds().Size()})
	draw.Draw(dst, dst.Bounds(), img, img.Bounds().Min, draw.Src)

	return dst
}

// Compose paints every frame's part of area onto one image whose scale
// is the largest pixels-per-logical-pixel among the frames.
func Compose(area image.Rectangle, frames []Frame) (*image.RGBA, float64) {
	scale := 0.0
	for _, f := range frames {
		scale = math.Max(scale, float64(f.Img.Bounds().Dx())/float64(f.Pixels.Dx()))
	}
	if scale <= 0 {
		scale = 1
	}

	width := int(math.Round(float64(area.Dx()) * scale))
	height := int(math.Round(float64(area.Dy()) * scale))
	dst := image.NewRGBA(image.Rect(0, 0, width, height))
	for _, f := range frames {
		paintFrame(dst, area, scale, f)
	}

	return dst, scale
}

// paintFrame copies the part of f inside area, resampling by nearest
// neighbour when the frame's scale differs from the output's.
func paintFrame(dst *image.RGBA, area image.Rectangle, scale float64, f Frame) {
	part := area.Intersect(f.Pixels)
	if part.Empty() {
		return
	}
	ratioX := float64(f.Img.Bounds().Dx()) / float64(f.Pixels.Dx())
	ratioY := float64(f.Img.Bounds().Dy()) / float64(f.Pixels.Dy())

	target := image.Rect(
		scaled(part.Min.X-area.Min.X, scale),
		scaled(part.Min.Y-area.Min.Y, scale),
		scaled(part.Max.X-area.Min.X, scale),
		scaled(part.Max.Y-area.Min.Y, scale),
	)
	source := image.Rect(
		scaled(part.Min.X-f.Pixels.Min.X, ratioX),
		scaled(part.Min.Y-f.Pixels.Min.Y, ratioY),
		scaled(part.Max.X-f.Pixels.Min.X, ratioX),
		scaled(part.Max.Y-f.Pixels.Min.Y, ratioY),
	)
	if target.Size() == source.Size() {
		draw.Draw(dst, target, f.Img, source.Min, draw.Src)

		return
	}
	resample(dst, target, f.Img, source)
}

func scaled(v int, scale float64) int { return int(math.Round(float64(v) * scale)) }

// resample stretches source onto target by nearest neighbour.
func resample(dst *image.RGBA, target image.Rectangle, src *image.RGBA, source image.Rectangle) {
	if target.Empty() || source.Empty() {
		return
	}
	for y := target.Min.Y; y < target.Max.Y; y++ {
		sy := source.Min.Y + (y-target.Min.Y)*source.Dy()/target.Dy()
		for x := target.Min.X; x < target.Max.X; x++ {
			sx := source.Min.X + (x-target.Min.X)*source.Dx()/target.Dx()
			from := src.PixOffset(sx, sy)
			to := dst.PixOffset(x, y)
			copy(dst.Pix[to:to+pixelBytes], src.Pix[from:from+pixelBytes])
		}
	}
}

// Monitor is one stream's place in the logical pixel space.
type Monitor struct {
	ID     uint32
	Pixels image.Rectangle
}

// GrabFrames fetches the frame of every monitor that intersects area.
func GrabFrames(
	ctx context.Context,
	monitors []Monitor,
	area image.Rectangle,
	grab GrabFunc,
) ([]Frame, error) {
	var frames []Frame
	for _, m := range monitors {
		if !area.Overlaps(m.Pixels) {
			continue
		}
		img, err := grab(ctx, m.ID)
		if err != nil {
			if errors.Is(ctx.Err(), context.DeadlineExceeded) && !errors.Is(err, ErrTimeout) {
				err = fmt.Errorf("%w: %w", ErrTimeout, err)
			}

			return nil, fmt.Errorf("display %d: %w", m.ID, err)
		}
		frames = append(frames, Frame{Pixels: m.Pixels, Img: toRGBA(img)})
	}

	return frames, nil
}
