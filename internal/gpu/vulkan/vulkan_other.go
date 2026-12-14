//go:build !((darwin || linux) && (amd64 || arm64 || ppc64 || ppc64le || s390x || riscv64 || loong64))

package vulkan

import (
	"errors"

	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/internal/gpu"
)

// Driver stands in for the real driver on platforms the purego-based loader cannot drive
// without cgo (everything outside 64-bit macOS and Linux). Every operation reports
// ErrUnsupported so callers keep a single code path.
type Driver struct{}

// Surface stands in for the real presentation surface on unsupported platforms.
type Surface struct{ gpu.NopSurface }

func NewDriver(...Option) (*Driver, error)                              { return nil, ErrUnsupported }
func NewSurfaceDriver(SurfaceDesc, ...Option) (*Driver, error)          { return nil, ErrUnsupported }
func NewMetalLayerDriver(uintptr, ...Option) (*Driver, error)           { return nil, ErrUnsupported }
func NewWaylandDriver(uintptr, uintptr, ...Option) (*Driver, error)     { return nil, ErrUnsupported }
func NewXlibDriver(uintptr, uintptr, ...Option) (*Driver, error)        { return nil, ErrUnsupported }
func (*Driver) UploadAtlas(*gpu.DeviceAtlas, []gpu.Upload) error        { return ErrUnsupported }
func (*Driver) NewOffscreenSurface(int, int, float32) (*Surface, error) { return nil, ErrUnsupported }
func (*Driver) NewSurface(SurfaceDesc, int, int, float32) (*Surface, error) {
	return nil, ErrUnsupported
}
func (*Driver) NewMetalLayerSurface(uintptr, bool) (*Surface, error) { return nil, ErrUnsupported }
func (*Driver) NewWaylandSurface(uintptr, uintptr, bool) (*Surface, error) {
	return nil, ErrUnsupported
}
func (*Driver) NewXlibSurface(uintptr, uintptr, bool) (*Surface, error) { return nil, ErrUnsupported }
func (*Driver) Close() error                                            { return nil }

func (*Surface) Resize(int, int, float32) error                    { return ErrUnsupported }
func (*Surface) Draw(*backend.DisplayList) (gpu.DrawnFrame, error) { return nil, ErrUnsupported }
func (*Surface) ReadRGBA([]byte) error                             { return ErrUnsupported }
func (*Surface) SetTransparent(bool) error                         { return ErrUnsupported }
func (*Surface) SupportsTransparent() bool                         { return false }
func (*Surface) Close() error                                      { return nil }

// IsUnavailable reports whether an error from this package means the machine simply cannot
// run Vulkan. On unsupported architectures every driver error qualifies.
func IsUnavailable(err error) bool {
	return errors.Is(err, ErrUnsupported)
}

// SurfaceDesc is the presentation surface contract, declared here so ports compile on every
// architecture even though only the 64-bit driver can act on one.
type SurfaceDesc struct {
	Handle            uintptr
	InstanceExtension string
	Create            func(instance uintptr, resolve func(name string) uintptr) (uintptr, error)
	Transparent       bool
}

// Extensions returns the instance extensions a surface needs.
func (s SurfaceDesc) Extensions() []string {
	names := []string{"VK_KHR_surface"}
	if s.InstanceExtension != "" && s.InstanceExtension != "VK_KHR_surface" {
		names = append(names, s.InstanceExtension)
	}
	return names
}
