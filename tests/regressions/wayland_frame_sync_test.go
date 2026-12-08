// Regression tests for Wayland frame synchronization — covers unresponsive stalls when OnFrame skips Vulkan presentation.
package regressions

import (
	"testing"

	"github.com/masterkeysrd/kite/gfx/element"
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/internal/gfx/engine"
	"github.com/masterkeysrd/kite/internal/gfx/platform/contract"
	"github.com/masterkeysrd/kite/internal/gpu"
)

type countingGPUDriver struct {
	renders int
}

var (
	_ gpu.Driver  = (*countingGPUDriver)(nil)
	_ gpu.Surface = (*countingGPUDriver)(nil)
)

func (d *countingGPUDriver) Resize(int, int, float32) error      { return nil }
func (d *countingGPUDriver) UploadAtlas([]gpu.AtlasUpload) error { return nil }
func (d *countingGPUDriver) Render(*gpu.Scene) error             { d.renders++; return nil }
func (d *countingGPUDriver) Close() error                        { return nil }

type recordingFrameSync struct {
	results []bool
}

var _ contract.FrameSyncTarget = (*recordingFrameSync)(nil)

func (r *recordingFrameSync) EndFrame(presented bool) {
	r.results = append(r.results, presented)
}

func TestGFXEnginePresentCountDistinguishesNonPresentingFrames(t *testing.T) {
	drv := &countingGPUDriver{}

	eng := engine.New(drv, drv, engine.Options{
		Width:       200,
		Height:      120,
		ScaleFactor: 1,
	})
	defer eng.Close()

	box := element.View("idle").Style(style.S().Width(style.Px(100)).Height(style.Px(40)))
	eng.Mount(box)

	var sync recordingFrameSync

	stepAndSync := func() {
		before := engine.PresentCount(eng)
		eng.StepFrame()
		sync.EndFrame(engine.PresentCount(eng) != before)
	}

	// First frame renders and presents the initial tree.
	stepAndSync()
	if len(sync.results) != 1 || !sync.results[0] || drv.renders != 1 {
		t.Fatalf("initial frame EndFrame = %v (renders=%d), want [true] (1)", sync.results, drv.renders)
	}

	// A Wayland configure/libdecor wake invokes OnFrame while eng.requested is false.
	// StepFrame skips Present, so EndFrame must receive presented=false to destroy the
	// uncommitted wl_surface.frame callback immediately.
	stepAndSync()
	if len(sync.results) != 2 || sync.results[1] || drv.renders != 1 {
		t.Fatalf("configure/idle frame EndFrame = %v (renders=%d), want [true false] (1)", sync.results, drv.renders)
	}

	// A wake on a hidden window drains scheduled tasks without submitting a GPU present.
	eng.SetVisible(false)
	eng.RequestFrame()
	stepAndSync()
	if len(sync.results) != 3 || sync.results[2] || drv.renders != 1 {
		t.Fatalf("hidden window frame EndFrame = %v (renders=%d), want [true false false] (1)", sync.results, drv.renders)
	}

	// Becoming visible again and mutating visual style presents a new frame.
	eng.SetVisible(true)
	box.SetStyle(style.S().Width(style.Px(100)).Height(style.Px(40)).Background(style.RGB(20, 40, 80)))
	eng.RequestFrame()
	stepAndSync()
	if len(sync.results) != 4 || !sync.results[3] || drv.renders != 2 {
		t.Fatalf("dirty paint frame EndFrame = %v (renders=%d), want [true false false true] (2)", sync.results, drv.renders)
	}
}
