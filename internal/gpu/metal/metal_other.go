//go:build !darwin

package metal

import "github.com/masterkeysrd/kite/internal/gpu"

type Driver struct{}

type Surface struct{}

func NewDriver() (*Driver, error) { return nil, ErrUnsupported }
func (*Driver) UploadAtlas([]gpu.AtlasUpload) error {
	return ErrUnsupported
}
func (*Driver) NewLayerSurface(uintptr, bool) (*Surface, error) {
	return nil, ErrUnsupported
}
func (*Driver) NewOffscreenSurface(int, int, float32) (*Surface, error) {
	return nil, ErrUnsupported
}
func (*Driver) Close() error { return nil }

func (*Surface) Resize(int, int, float32) error { return ErrUnsupported }
func (*Surface) Render(*gpu.Scene) error        { return ErrUnsupported }
func (*Surface) ReadRGBA([]byte) error          { return ErrUnsupported }
func (*Surface) SetTransparent(bool)            {}
func (*Surface) SupportsTransparent() bool      { return false }
func (*Surface) Close() error                   { return nil }
