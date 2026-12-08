//go:build !darwin

package metal

import "github.com/masterkeysrd/kite/internal/gpu"

type Driver struct{}

func NewLayerDriver(uintptr) (*Driver, error)                    { return nil, ErrUnsupported }
func NewLayerDriverWithOptions(uintptr, bool) (*Driver, error)   { return nil, ErrUnsupported }
func NewOffscreenDriver(int, int, float32) (*Driver, error)      { return nil, ErrUnsupported }
func (*Driver) Resize(int, int, float32) error              { return ErrUnsupported }
func (*Driver) UploadAtlas([]gpu.AtlasUpload) error         { return ErrUnsupported }
func (*Driver) Render(*gpu.Scene) error                     { return ErrUnsupported }
func (*Driver) ReadRGBA([]byte) error                       { return ErrUnsupported }
func (*Driver) Close() error                                { return nil }
