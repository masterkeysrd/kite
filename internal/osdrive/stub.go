//go:build !darwin

package osdrive

import (
	"image"

	"github.com/masterkeysrd/kite/core/geom"
)

// Frontmost fails closed on unsupported platforms.
func (ProcessGuard) Frontmost() (bool, error) { return false, ErrUnsupported }

// Check reports no permissions on unsupported desktops.
func Check() Permissions { return Permissions{} }

// Request reports that unsupported desktops cannot grant permissions.
func Request() (Permissions, error) { return Permissions{}, ErrUnsupported }

func open(Guard) (*Session, error)               { return nil, ErrUnsupported }
func sources(InputSource) ([]InputSource, error) { return nil, ErrUnsupported }
func screenshot(geom.Rect) (image.Image, error)  { return nil, ErrUnsupported }
