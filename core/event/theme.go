package event

import "github.com/masterkeysrd/kite/core/theme"

// ThemeEvent is dispatched on the host whenever the resolved theme changes.
type ThemeEvent struct {
	BaseEvent
	Theme theme.Theme
}

var _ Event = (*ThemeEvent)(nil)

// BackdropEvent reports a change in native backdrop activation or material.
type BackdropEvent struct {
	BaseEvent
	Active   bool
	Backdrop theme.Backdrop
}

var _ Event = (*BackdropEvent)(nil)

// NewThemeEvent constructs a [ThemeEvent] carrying snapshot t.
func NewThemeEvent(t theme.Theme) *ThemeEvent {
	return &ThemeEvent{
		BaseEvent: newBase(EventThemeChange, Init{}),
		Theme:     t,
	}
}

// NewBackdropEvent reports the effective material, always opaque when inactive.
func NewBackdropEvent(active bool, backdrop ...theme.Backdrop) *BackdropEvent {
	var b theme.Backdrop
	if active && len(backdrop) > 0 {
		b = backdrop[0]
	}

	return &BackdropEvent{
		BaseEvent: newBase(EventBackdropChange, Init{}),
		Active:    active,
		Backdrop:  b,
	}
}
