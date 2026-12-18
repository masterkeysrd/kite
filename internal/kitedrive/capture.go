package kitedrive

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"sync"

	"github.com/masterkeysrd/kite/x/osdrive"
)

type captureResponse struct {
	Bounds struct{ X, Y, Width, Height float64 }
	Scale  float64
	Width  int
	Height int
	Error  string
	Kind   string
}

type captureTool struct {
	once   sync.Once
	binary string
	err    error
}

var tool captureTool

// CaptureWindow runs one isolated capture with window-relative options.
func CaptureWindow(
	ctx context.Context,
	id osdrive.WindowID,
	opts osdrive.CaptureOptions,
) (osdrive.Capture, error) {
	modes := [...]string{
		osdrive.WindowOnly: "window",
		osdrive.WithFrame:  "frame",
		osdrive.OnScreen:   "screen",
	}
	if int(opts.Mode) >= len(modes) {
		return osdrive.Capture{}, fmt.Errorf("invalid capture mode %d", opts.Mode)
	}
	args := []string{"-window", strconv.Itoa(int(id)), "-mode", modes[opts.Mode]}

	return tool.run(ctx, args, opts.Region)
}

// CaptureDisplay runs one isolated capture with a display-relative region.
func CaptureDisplay(
	ctx context.Context,
	id osdrive.DisplayID,
	region osdrive.Rect,
) (osdrive.Capture, error) {
	return tool.run(ctx, []string{"-display", strconv.Itoa(int(id))}, region)
}

// RemoveCaptureTool discards the cached executable after all captures finish.
func RemoveCaptureTool() error {
	if tool.binary == "" {
		return nil
	}

	return os.RemoveAll(filepath.Dir(tool.binary))
}

func (c *captureTool) build(ctx context.Context) error {
	c.once.Do(func() {
		dir, err := os.MkdirTemp("", "kitedrive-capture-")
		if err != nil {
			c.err = err

			return
		}
		c.binary = filepath.Join(dir, "osdcapture")
		_, c.err = buildBinary(ctx, c.binary, "./internal/tools/osdcapture")
		if c.err != nil {
			os.RemoveAll(dir)
		}
	})

	return c.err
}

func (c *captureTool) run(
	ctx context.Context,
	args []string,
	region osdrive.Rect,
) (osdrive.Capture, error) {
	if err := c.build(ctx); err != nil {
		return osdrive.Capture{}, err
	}
	dir, err := os.MkdirTemp("", "kitedrive-shot-")
	if err != nil {
		return osdrive.Capture{}, err
	}
	defer os.RemoveAll(dir)

	path := filepath.Join(dir, "capture.png")
	args = append(args, "-out", path)
	if region != (osdrive.Rect{}) {
		p, s := region.Origin, region.Size
		args = append(args, "-region", fmt.Sprintf("%g,%g,%g,%g", p.X, p.Y, s.Width, s.Height))
	}
	data, err := exec.CommandContext(ctx, c.binary, args...).Output()
	if ctx.Err() != nil {
		return osdrive.Capture{}, ctx.Err()
	}

	return decodeCapture(data, path, err)
}

func decodeCapture(data []byte, path string, runErr error) (osdrive.Capture, error) {
	var reply captureResponse
	if err := json.Unmarshal(data, &reply); err != nil {
		return osdrive.Capture{}, fmt.Errorf("osdcapture response: %w", errors.Join(err, runErr))
	}
	if reply.Kind != "" || reply.Error != "" {
		return osdrive.Capture{}, reply.failure()
	}
	if runErr != nil {
		return osdrive.Capture{}, runErr
	}

	file, err := os.Open(path)
	if err != nil {
		return osdrive.Capture{}, err
	}
	defer file.Close()
	img, err := png.Decode(file)
	if err != nil {
		return osdrive.Capture{}, err
	}
	size := img.Bounds().Size()
	if size.X != reply.Width || size.Y != reply.Height || reply.Scale <= 0 {
		return osdrive.Capture{}, errors.New("osdcapture: invalid image metadata")
	}

	b := reply.Bounds

	return osdrive.Capture{
		Image: img,
		Bounds: osdrive.Rect{
			Origin: osdrive.Point{X: b.X, Y: b.Y},
			Size:   osdrive.Size{Width: b.Width, Height: b.Height},
		},
		Scale: reply.Scale,
	}, nil
}

func (r captureResponse) failure() error {
	causes := map[string]error{
		"permission":  osdrive.ErrPermission,
		"not_found":   osdrive.ErrNotFound,
		"timeout":     osdrive.ErrTimeout,
		"unsupported": osdrive.ErrUnsupported,
	}
	if cause := causes[r.Kind]; cause != nil {
		return fmt.Errorf("osdcapture: %s: %w", r.Error, cause)
	}

	return fmt.Errorf("osdcapture %s: %s", r.Kind, r.Error)
}
