//go:build !linux

package atspi

import "github.com/masterkeysrd/kite/core/a11y"

// Bridge publishes an accessibility tree on the AT-SPI2 bus. Outside Linux
// it does nothing.
type Bridge struct{}

// New returns a bridge that ignores every call.
func New(Config) *Bridge { return &Bridge{} }

// Update ignores the tree.
func (*Bridge) Update(a11y.Tree) {}

// Announce ignores the message.
func (*Bridge) Announce(a11y.Announcement) {}

// Close does nothing.
func (*Bridge) Close() {}
