//go:build !windows

package d3d11

import (
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/internal/gpu"
)

// Driver is a stub on non-Windows platforms where Direct3D 11 is unavailable.
type Driver struct{}

// Surface is a stub on non-Windows platforms where Direct3D 11 is unavailable.
type Surface struct{ gpu.NopSurface }

func NewDriver() (*Driver, error)                                       { return nil, ErrUnsupported }
func (*Driver) NewHWNDSurface(uintptr, bool) (*Surface, error)          { return nil, ErrUnsupported }
func (*Driver) NewOffscreenSurface(int, int, float32) (*Surface, error) { return nil, ErrUnsupported }
func (*Driver) UploadAtlas(*gpu.DeviceAtlas, []gpu.Upload) error        { return ErrUnsupported }
func (*Driver) Close() error                                            { return nil }

func (*Surface) Resize(int, int, float32) error                    { return ErrUnsupported }
func (*Surface) Draw(*backend.DisplayList) (gpu.DrawnFrame, error) { return nil, ErrUnsupported }
func (*Surface) ReadRGBA([]byte) error                             { return ErrUnsupported }
func (*Surface) SetTransparent(bool) error                         { return ErrUnsupported }
func (*Surface) SupportsTransparent() bool                         { return false }
func (*Surface) SetSyncInterval(uint32)                            {}
func (*Surface) Close() error                                      { return nil }
