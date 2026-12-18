package devtools_test

import (
	"context"
	"encoding/base64"
	"fmt"
	"image"
	"image/png"
	"strings"
	"testing"
	"time"

	"github.com/masterkeysrd/kite/devtools"
	"github.com/masterkeysrd/kite/devtools/kdp"
	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/gfx/backend/headless"
	"github.com/masterkeysrd/kite/gfx/element"
)

// pixelBackend supplies blank pixels for capture tests without a GPU.
type pixelBackend struct{ *headless.Backend }

// pixelWindow advertises capture on a headless window.
type pixelWindow struct{ backend.Window }

var _ backend.Backend = (*pixelBackend)(nil)
var _ backend.Window = (*pixelWindow)(nil)

// Capabilities adds frame capture to the underlying window flags.
func (w *pixelWindow) Capabilities() backend.Caps {
	return w.Window.Capabilities() | backend.CapCapture
}

// CreateWindow wraps headless windows with capture support.
func (b *pixelBackend) CreateWindow(
	options backend.WindowOptions,
	inbox backend.Inbox,
) (backend.Window, error) {
	win, err := b.Backend.CreateWindow(options, inbox)
	if err != nil {
		return nil, err
	}

	return &pixelWindow{Window: win}, nil
}

// Capture returns an empty frame at the scaled viewport size.
func (b *pixelBackend) Capture(req backend.CaptureRequest) {
	size, scale := req.List.Viewport()
	area := image.Rect(0, 0, int(size.Width*scale), int(size.Height*scale))
	go req.Done(image.NewRGBA(area), nil)
}

func TestKDPCapture(t *testing.T) {
	driver := &pixelBackend{Backend: headless.New(headless.Config{ScaleFactor: 2})}
	app, err := gfx.New(driver, gfx.AppConfig{Fonts: gfx.NewFontRegistry()})
	if err != nil {
		t.Fatal(err)
	}

	win := app.CreateWindow(gfx.WindowConfig{Width: 160, Height: 80})
	field := element.TextInput("")
	win.Body().AppendChild(field)

	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()

	targets, err := devtools.InstallWindows(
		ctx,
		map[string]gfx.Window{"Main": win},
		devtools.Options{ServerAddr: "127.0.0.1:0"},
	)
	if err != nil {
		t.Fatal(err)
	}

	base := "http://" + targets["Main"].ServerAddr()
	app.OnStart(func(ctx context.Context) error {
		defer app.Quit()

		if _, err := win.Open().Await(ctx); err != nil {
			return err
		}
		win.Post(field.Focus)

		list, err := kdp.List(ctx, base)
		if err != nil || len(list) != 1 || list[0].Title != "Main" {
			return fmt.Errorf("targets %v: %v", list, err)
		}

		client, err := kdp.Dial(ctx, list[0].URL)
		if err != nil {
			return err
		}
		defer client.Close()

		return captureRoundTrip(ctx, client)
	})

	if err := app.Run(ctx); err != nil {
		t.Fatal(err)
	}
}

// captureRoundTrip checks both the full viewport and the cropped control.
func captureRoundTrip(ctx context.Context, client *kdp.Client) error {
	query, err := client.DOMQuery(ctx, kdp.DOMQueryParams{Q: "role=textbox"})
	if err != nil || len(query.Nodes) != 1 {
		return fmt.Errorf("query %v: %v", query, err)
	}

	if _, err = client.InputInsertText(ctx, kdp.InputInsertTextParams{Text: "kite"}); err != nil {
		return err
	}

	node, err := client.DOMDescribe(ctx, kdp.DOMDescribeParams{Node: query.Nodes[0]})
	if err != nil || node.Text == nil || node.Text.Value != "kite" {
		return fmt.Errorf("control %v: %v", node.Text, err)
	}

	for _, id := range []uint64{0, query.Nodes[0]} {
		params := kdp.DocumentCaptureScreenshotParams{Node: id}
		shot, err := client.DocumentCaptureScreenshot(ctx, params)
		if err != nil {
			return err
		}

		data := base64.NewDecoder(base64.StdEncoding, strings.NewReader(shot.Data))
		img, err := png.Decode(data)
		if err != nil {
			return err
		}

		size := img.Bounds().Size()
		wrongViewport := id == 0 && size != image.Pt(320, 160)
		wrongCrop := id != 0 && size.Y >= 160
		if shot.Format != "png" || wrongViewport || wrongCrop {
			return fmt.Errorf("screenshot %d: %s %v", id, shot.Format, size)
		}
	}

	return nil
}
