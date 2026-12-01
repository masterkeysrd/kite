package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"testing"
	"time"

	"github.com/masterkeysrd/kite/backend/mock"
	"github.com/masterkeysrd/kite/dom"
	"github.com/masterkeysrd/kite/engine"
)

func TestExampleApp_StartAndStop(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	_ = logger // prevent unused variable error
	b := mock.New(80, 24)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	eng = engine.New(b, engine.Options{})
	eng.Mount(build())
	refreshControls()
	errCh := make(chan error, 1)
	go func() { errCh <- eng.Run(ctx) }()

	// Let it run for a moment, then stop the engine before inspecting frames and DOM.
	time.Sleep(500 * time.Millisecond)

	logger.Info("TEST: calling cancel()")
	cancel()

	// Wait indefinitely for the error. If it hangs, go test will time out and dump stack trace.
	err := <-errCh
	if err != nil && err != context.Canceled {
		t.Errorf("Example app exited with error: %v", err)
	}

	if b.FrameCount() > 0 {
		frame := b.LastFrame()
		surface := frame.Surface
		bounds := surface.Bounds()
		t.Logf("Frame buffer size: %dx%d", bounds.Size.Width, bounds.Size.Height)
		for y := 0; y < bounds.Size.Height; y++ {
			line := ""
			for x := 0; x < bounds.Size.Width; x++ {
				cell := surface.CellAt(x, y)
				if cell.Content == "" {
					line += " "
				} else {
					line += cell.Content
				}
			}
			t.Logf("%02d: %s", y, line)
		}
	} else {
		t.Log("No frames rendered yet!")
	}

	if eng != nil {
		t.Log("DOM and Layout Tree:")
		dumpDOMTree(t, eng.Document(), "")
	}
}

func dumpDOMTree(t *testing.T, n dom.Node, indent string) {
	if n == nil {
		return
	}
	tag := "text"
	if el, ok := n.(dom.Element); ok {
		tag = el.TagName()
	}
	fragSize := "nil"
	offset := "nil"
	if eng != nil {
		if ro := eng.RenderObject(n); ro != nil {
			if f := ro.Fragment(); f != nil {
				fragSize = fmt.Sprintf("%dx%d", f.Size.Width, f.Size.Height)
			}
			p := ro.Offset()
			offset = fmt.Sprintf("%d,%d", p.X, p.Y)
		}
	}
	t.Logf("%s<%s> size=%s offset=%s", indent, tag, fragSize, offset)
	for child := range n.ChildNodes() {
		dumpDOMTree(t, child, indent+"  ")
	}
}
