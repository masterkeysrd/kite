package engine_test

import (
	"testing"

	"github.com/masterkeysrd/kite/gfx/element"
	"github.com/masterkeysrd/kite/internal/gfx/engine"
	"github.com/masterkeysrd/kite/internal/gpu"
	"github.com/masterkeysrd/kite/internal/gpu/gputest"
)

type spyDriver struct {
	events  *[]string
	uploads int
	closes  int
}

var _ gpu.Driver = (*spyDriver)(nil)

func (d *spyDriver) UploadAtlas(uploads []gpu.AtlasUpload) error {
	d.uploads += len(uploads)
	*d.events = append(*d.events, "driver.UploadAtlas")
	return nil
}

func (d *spyDriver) Close() error {
	d.closes++
	*d.events = append(*d.events, "driver.Close")
	return nil
}

type spySurface struct {
	name    string
	events  *[]string
	resizes int
	renders int
	closes  int
}

var _ gpu.Surface = (*spySurface)(nil)

func (s *spySurface) Resize(int, int, float32) error {
	s.resizes++
	*s.events = append(*s.events, s.name+".Resize")
	return nil
}

func (s *spySurface) Render(*gpu.Scene) error {
	s.renders++
	*s.events = append(*s.events, s.name+".Render")
	return nil
}

func (s *spySurface) Close() error {
	s.closes++
	*s.events = append(*s.events, s.name+".Close")
	return nil
}

func TestEngineCloseOrderAndDeduplication(t *testing.T) {
	var events []string
	drv := &spyDriver{events: &events}
	surf := &spySurface{name: "surface", events: &events}

	eng := engine.New(drv, surf, engine.Options{Width: 200, Height: 100, ScaleFactor: 1})
	eng.Close()
	eng.Close() // idempotent

	if surf.closes != 1 || drv.closes != 1 {
		t.Fatalf("closes = (surface:%d, driver:%d), want (1, 1)", surf.closes, drv.closes)
	}
	want := []string{"surface.Resize", "surface.Close", "driver.Close"}
	if len(events) != len(want) {
		t.Fatalf("events = %v, want %v", events, want)
	}
	for i := range want {
		if events[i] != want[i] {
			t.Fatalf("events[%d] = %q, want %q (all: %v)", i, events[i], want[i], events)
		}
	}

	// Combined Driver+Surface (same pointer) must only be closed once.
	combined := &recordingDriver{}
	eng2 := engine.New(combined, combined, engine.Options{Width: 100, Height: 100, ScaleFactor: 1})
	eng2.Close()
	if got := combined.closes.Load(); got != 1 {
		t.Fatalf("combined driver/surface closed %d times, want 1", got)
	}
}

func TestEngineBindDoesNotCloseTargets(t *testing.T) {
	var events []string
	drv := &spyDriver{events: &events}
	surf := &spySurface{name: "surface", events: &events}

	eng := engine.New(nil, nil, engine.Options{Width: 240, Height: 120, ScaleFactor: 2})
	eng.Mount(element.View("Bound text"))
	eng.Flush() // no surface bound yet -> must not render or upload
	if surf.renders != 0 || drv.uploads != 0 {
		t.Fatalf("presented before Bind: renders=%d uploads=%d", surf.renders, drv.uploads)
	}

	eng.Bind(drv, surf)
	if surf.resizes != 1 {
		t.Fatalf("Bind resizes = %d, want 1", surf.resizes)
	}
	eng.Flush()
	if surf.renders == 0 || drv.uploads == 0 {
		t.Fatalf("expected upload and render after Bind: renders=%d uploads=%d", surf.renders, drv.uploads)
	}

	eng.Close()
	if surf.closes != 0 || drv.closes != 0 {
		t.Fatalf("Bind targets must not be closed by Engine.Close(): surface=%d driver=%d", surf.closes, drv.closes)
	}
}

func TestEngineSharedAtlasAcrossSurfaces(t *testing.T) {
	sharedAtlas := gpu.NewAtlas(2048)
	var events []string
	drv := &spyDriver{events: &events}
	surf1 := &spySurface{name: "surf1", events: &events}
	surf2 := &spySurface{name: "surf2", events: &events}

	eng1 := engine.New(nil, nil, engine.Options{Width: 300, Height: 150, ScaleFactor: 1, Atlas: sharedAtlas})
	eng1.Bind(drv, surf1)
	eng1.Mount(element.View("Shared Atlas Text"))
	eng1.Flush()
	defer eng1.Close()

	uploadsAfterFirst := drv.uploads
	if uploadsAfterFirst == 0 {
		t.Fatal("expected first engine to upload glyphs to driver")
	}

	eng2 := engine.New(nil, nil, engine.Options{Width: 300, Height: 150, ScaleFactor: 1, Atlas: sharedAtlas})
	eng2.Bind(drv, surf2)
	eng2.Mount(element.View("Shared Atlas Text"))
	eng2.Flush()
	defer eng2.Close()

	if drv.uploads != uploadsAfterFirst {
		t.Fatalf("second engine sharing atlas caused extra uploads: before=%d after=%d", uploadsAfterFirst, drv.uploads)
	}
	if surf2.renders == 0 {
		t.Fatal("expected second surface to render")
	}

	// Recorder also works when passed as both driver and surface.
	rec := new(gputest.Recorder)
	eng3 := engine.New(nil, nil, engine.Options{Width: 200, Height: 100, ScaleFactor: 1, Atlas: sharedAtlas})
	eng3.Bind(rec, rec)
	eng3.Mount(element.View("Shared Atlas Text"))
	eng3.Flush()
	eng3.Close()
	if len(rec.Uploads()) != 0 {
		t.Fatalf("expected 0 uploads on third engine sharing warmed atlas, got %d", len(rec.Uploads()))
	}
	if rec.Closed() {
		t.Fatal("bound Recorder must not be closed on Engine.Close()")
	}
}
