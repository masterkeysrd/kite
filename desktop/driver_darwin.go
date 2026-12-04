package desktop

import "github.com/masterkeysrd/kite/internal/gpu/metal"

func newWindowDriver(surface uintptr) (Driver, error) {
	return metal.NewLayerDriver(surface)
}
