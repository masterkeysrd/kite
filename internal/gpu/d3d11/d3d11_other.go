//go:build !windows

package d3d11

import "github.com/masterkeysrd/kite/internal/gpu"

// Driver is a stub on non-Windows platforms where Direct3D 11 is unavailable.
type Driver struct{}

func NewHWNDDriver(uintptr) (*Driver, error)                  { return nil, ErrUnsupported }
func NewHWNDDriverWithOptions(uintptr, bool) (*Driver, error) { return nil, ErrUnsupported }
func NewOffscreenDriver(int, int, float32) (*Driver, error)   { return nil, ErrUnsupported }
func (*Driver) Resize(int, int, float32) error                { return ErrUnsupported }
func (*Driver) UploadAtlas([]gpu.AtlasUpload) error           { return ErrUnsupported }
func (*Driver) Render(*gpu.Scene) error                       { return ErrUnsupported }
func (*Driver) ReadRGBA([]byte) error                         { return ErrUnsupported }
func (*Driver) SetTransparent(bool)                           {}
func (*Driver) SupportsTransparent() bool                     { return false }
func (*Driver) Close() error                                  { return nil }
