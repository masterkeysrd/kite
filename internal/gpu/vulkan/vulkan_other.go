//go:build !((darwin || linux) && (amd64 || arm64 || ppc64 || ppc64le || s390x || riscv64 || loong64))

package vulkan

import (
	"errors"

	"github.com/masterkeysrd/kite/internal/gpu"
)

// Driver stands in for the real driver on platforms the purego-based loader cannot drive
// without cgo (everything outside 64-bit macOS and Linux). Every operation reports
// ErrUnsupported so callers keep a single code path.
type Driver struct{}

func NewOffscreenDriver(int, int, float32) (*Driver, error)                  { return nil, ErrUnsupported }
func NewSurfaceDriver(Surface, int, int, float32) (*Driver, error)           { return nil, ErrUnsupported }
func NewMetalLayerDriver(uintptr) (*Driver, error)                           { return nil, ErrUnsupported }
func NewMetalLayerDriverWithOptions(uintptr, bool) (*Driver, error)          { return nil, ErrUnsupported }
func NewWaylandDriver(uintptr, uintptr) (*Driver, error)                     { return nil, ErrUnsupported }
func NewWaylandDriverWithOptions(uintptr, uintptr, bool) (*Driver, error)    { return nil, ErrUnsupported }
func NewXlibDriver(uintptr, uintptr) (*Driver, error)                        { return nil, ErrUnsupported }
func NewXlibDriverWithOptions(uintptr, uintptr, bool) (*Driver, error)       { return nil, ErrUnsupported }
func (*Driver) Resize(int, int, float32) error                               { return ErrUnsupported }
func (*Driver) UploadAtlas([]gpu.AtlasUpload) error                { return ErrUnsupported }
func (*Driver) Render(*gpu.Scene) error                            { return ErrUnsupported }
func (*Driver) ReadRGBA([]byte) error                              { return ErrUnsupported }
func (*Driver) SetTransparent(bool)                                {}
func (*Driver) SupportsTransparent() bool                          { return false }
func (*Driver) Close() error                                       { return nil }

// IsUnavailable reports whether an error from this package means the machine simply cannot
// run Vulkan. On unsupported architectures every driver error qualifies.
func IsUnavailable(err error) bool {
	return errors.Is(err, ErrUnsupported)
}

// Surface is the presentation surface contract, declared here so ports compile on every
// architecture even though only the 64-bit driver can act on one.
type Surface struct {
	Handle            uintptr
	InstanceExtension string
	Create            func(instance uintptr, resolve func(name string) uintptr) (uintptr, error)
	Transparent       bool
}

// Extensions returns the instance extensions a surface needs.
func (s Surface) Extensions() []string {
	names := []string{"VK_KHR_surface"}
	if s.InstanceExtension != "" && s.InstanceExtension != "VK_KHR_surface" {
		names = append(names, s.InstanceExtension)
	}
	return names
}
