//go:build darwin

package foundation

import "structs"

type Point struct {
	_ structs.HostLayout
	X float64
	Y float64
}

type Size struct {
	_      structs.HostLayout
	Width  float64
	Height float64
}

type Rect struct {
	_      structs.HostLayout
	Origin Point
	Size   Size
}
