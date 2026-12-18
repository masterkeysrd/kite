package osdrive

import (
	"errors"
	"fmt"
	"math"
)

// ErrPermission indicates missing Accessibility or Screen Recording access.
var ErrPermission = errors.New("osdrive: permission denied")

// ErrNotFound indicates a missing desktop object.
var ErrNotFound = errors.New("osdrive: not found")

// DisplayID identifies a Quartz display.
type DisplayID uint32

// Display describes an active display in global points and pixels per point.
type Display struct {
	ID      DisplayID
	Bounds  Rect
	Scale   float64
	Main    bool
	Builtin bool
	Asleep  bool
}

// App describes a running application.
type App struct {
	PID      int
	Name     string
	BundleID string
}

// WindowID identifies a window in the current desktop session.
type WindowID uint32

// Window is a snapshot. Display holds the largest part of Bounds.
// Titles of other applications can be empty without Screen Recording.
type Window struct {
	ID       WindowID
	Owner    App
	Title    string
	Bounds   Rect
	Layer    int
	OnScreen bool
	Display  DisplayID
}

// WindowOptions filters by owner and includes only visible, titled or sized
// layer-zero windows unless IncludeAll is set. Zero PID matches all owners.
type WindowOptions struct {
	PID        int
	IncludeAll bool
}

// Displays lists active displays, main first.
func Displays() ([]Display, error) { return displays() }

// DisplayByID refreshes a display snapshot.
func DisplayByID(id DisplayID) (Display, error) {
	all, err := Displays()
	if err != nil {
		return Display{}, err
	}

	for _, d := range all {
		if d.ID == id {
			return d, nil
		}
	}

	return Display{}, fmt.Errorf("display %d: %w", id, ErrNotFound)
}

// Frontmost returns the foreground process.
func Frontmost() (App, error) { return frontmost() }

// Windows lists matching windows in front-to-back order.
func Windows(opts WindowOptions) ([]Window, error) { return windows(opts) }

// WindowByID refreshes a window snapshot, including off-screen windows.
func WindowByID(id WindowID) (Window, error) {
	all, err := Windows(WindowOptions{IncludeAll: true})
	if err != nil {
		return Window{}, err
	}

	for _, w := range all {
		if w.ID == id {
			return w, nil
		}
	}

	return Window{}, fmt.Errorf("window %d: %w", id, ErrNotFound)
}

// Focus activates the owner and raises this window without posting input.
func (w Window) Focus() error { return focus(w) }

func (w Window) refresh() (Window, error) {
	live, err := WindowByID(w.ID)
	if err != nil {
		return Window{}, err
	}
	if live.Owner.PID != w.Owner.PID {
		return Window{}, fmt.Errorf("window %d changed owner: %w", w.ID, ErrNotFound)
	}

	return live, nil
}

func (r Rect) intersect(other Rect) Rect {
	x := math.Max(r.Origin.X, other.Origin.X)
	y := math.Max(r.Origin.Y, other.Origin.Y)
	right := math.Min(r.Origin.X+r.Size.Width, other.Origin.X+other.Size.Width)
	bottom := math.Min(r.Origin.Y+r.Size.Height, other.Origin.Y+other.Size.Height)
	if right <= x || bottom <= y {
		return Rect{}
	}

	return Rect{Origin: Point{X: x, Y: y}, Size: Size{Width: right - x, Height: bottom - y}}
}

func (r Rect) display(all []Display) DisplayID {
	var best float64
	var id DisplayID
	for _, d := range all {
		s := r.intersect(d.Bounds).Size
		if area := s.Width * s.Height; area > best {
			best, id = area, d.ID
		}
	}

	return id
}
