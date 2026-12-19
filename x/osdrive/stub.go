//go:build !darwin && !windows && !linux

package osdrive

func displays() ([]Display, error)            { return nil, ErrUnsupported }
func windows(WindowOptions) ([]Window, error) { return nil, ErrUnsupported }
func frontmost() (App, error)                 { return App{}, ErrUnsupported }
func focus(Window) error                      { return ErrUnsupported }
func read(Window, ReadOptions) (*Tree, error) { return nil, ErrUnsupported }
func capture(capturePlan) (Capture, error)    { return Capture{}, ErrUnsupported }

// Frontmost fails closed on unsupported platforms.
func (ProcessGuard) Frontmost() (bool, error) { return false, ErrUnsupported }

// Check reports no permissions on unsupported desktops.
func Check() Permissions { return Permissions{} }

// Request reports that unsupported desktops cannot grant permissions.
func Request() (Permissions, error) { return Permissions{}, ErrUnsupported }

func open(Guard) (*Session, error)               { return nil, ErrUnsupported }
func sources(InputSource) ([]InputSource, error) { return nil, ErrUnsupported }
