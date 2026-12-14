//go:build linux && (amd64 || arm64 || ppc64 || ppc64le || s390x || riscv64 || loong64)

package skyglow

import (
	"strings"
	"testing"

	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/internal/gfx/handle"
	"github.com/masterkeysrd/kite/internal/gfx/platform/platformtest"
	"github.com/masterkeysrd/kite/internal/gpu"
)

// surfaceWindow is a frame-only target: openGPU reads its native surface.
type surfaceWindow struct {
	platformtest.Window
	surface handle.Surface
}

var _ backend.Window = surfaceWindow{}

func (w surfaceWindow) NativeSurface() handle.Surface { return w.surface }

func TestOpenGPULinuxSelection(t *testing.T) {
	drv, open, err := openGPU(backend.GPUOptions{})
	if err != nil {
		t.Fatalf("openGPU: %v", err)
	}
	defer drv.Close()

	list := backend.NewDisplayList()
	list.DefineTexture(backend.GlyphTextureID(1, 1, 0), backend.TextureData{
		Width: 1, Height: 1, Pixels: []byte{255},
	})
	atlas := gpu.NewDeviceAtlas(16)
	atlas.Apply(list)
	if err := atlas.Upload(drv); err == nil {
		t.Fatal("UploadAtlas before any surface opened succeeded")
	}
	_, err = open(surfaceWindow{surface: handle.Wayland{}})
	if err == nil || !strings.Contains(err.Error(), "Wayland") {
		t.Fatalf("Wayland(0,0) err = %v, want Wayland error", err)
	}
	_, err = open(surfaceWindow{surface: handle.Xlib{}})
	if err == nil || !strings.Contains(err.Error(), "X11") {
		t.Fatalf("Xlib(0,0) err = %v, want X11 error", err)
	}
	if _, err := open(surfaceWindow{surface: handle.HWND{}}); err == nil {
		t.Fatal("expected error for unsupported Linux surface")
	}
	if _, err := open(struct{ backend.Window }{}); err == nil {
		t.Fatal("expected error for window without a native surface")
	}
}
