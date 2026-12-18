package kitedrive

import (
	"context"
	"errors"
	"fmt"
	"image"
	"strings"
	"unicode/utf8"

	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/devtools/kdp"
	"github.com/masterkeysrd/kite/x/osdrive"
)

// Node is a detached snapshot. Selection and caret use UTF-8 byte offsets.
type Node struct {
	Role      string     `json:"role"`
	Name      string     `json:"name"`
	ID        string     `json:"id"`
	Rect      geom.Rect  `json:"rect"`
	Screen    *geom.Rect `json:"screen"`
	Focused   bool       `json:"focused"`
	Disabled  bool       `json:"disabled"`
	Value     string     `json:"value"`
	Selection [2]int     `json:"selection"`
	Caret     int        `json:"caret"`
	Preedit   *Preedit   `json:"preedit"`
}

// Preedit describes the provisional text and conversion targets in display bytes.
type Preedit struct {
	Text        string   `json:"text"`
	Start       int      `json:"start"`
	End         int      `json:"end"`
	Targets     [][2]int `json:"targets"`
	CaretHidden bool     `json:"caretHidden"`
}

// Query requires exactly one public element matching a domtest query.
func (a *App) Query(ctx context.Context, q string) (Node, error) {
	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()

	matches, err := a.client.DOMQuery(ctx, kdp.DOMQueryParams{Q: q})
	if err != nil {
		return Node{}, err
	}
	if count := len(matches.Nodes); count != 1 {
		return Node{}, fmt.Errorf("%q: expected one node, got %d", q, count)
	}

	id := matches.Nodes[0]
	info, err := a.client.DOMDescribe(ctx, kdp.DOMDescribeParams{Node: id})
	if err != nil {
		return Node{}, err
	}
	box, err := a.client.DOMGetBoxModel(ctx, kdp.DOMGetBoxModelParams{Node: id})
	if err != nil {
		return Node{}, err
	}

	n := Node{
		Role:     info.Role,
		Name:     info.Name,
		ID:       info.ID,
		Focused:  info.States.Focused,
		Disabled: info.States.Disabled,
		Rect:     boundsRect(box.Window),
	}
	if box.Screen != nil {
		screen := boundsRect(*box.Screen)
		n.Screen = &screen
	}
	if text := info.Text; text != nil {
		n.Value = text.Value
		n.Selection = text.Selection
		n.Caret = text.Caret
		n.Preedit = (*Preedit)(text.Preedit)
	}

	return n, nil
}

func (a *App) bounds(ctx context.Context, q string) (geom.Rect, error) {
	n, err := a.Query(ctx, q)
	if err != nil {
		return geom.Rect{}, err
	}
	if n.Screen == nil || n.Screen.Size.Width <= 0 || n.Screen.Size.Height <= 0 {
		return geom.Rect{}, fmt.Errorf("%q: no screen bounds", q)
	}

	return *n.Screen, nil
}

// Screenshot captures the visible element, or the content window for an empty query.
func (a *App) Screenshot(ctx context.Context, q string) (image.Image, error) {
	win, err := a.window(ctx)
	if err != nil {
		return nil, err
	}
	if win.ScreenOrigin == nil || !win.Focused {
		return nil, errors.New("no focused window with screen coordinates")
	}

	r := boundsRect(kdp.Rect{Origin: *win.ScreenOrigin, Size: win.Size})
	if q != "" {
		bounds, err := a.bounds(ctx, q)
		if err != nil {
			return nil, err
		}
		r = r.Intersect(bounds)
	}
	if r.Size.Width <= 0 || r.Size.Height <= 0 {
		return nil, errors.New("empty capture area")
	}
	front, err := a.guard.Frontmost()
	if err != nil {
		return nil, err
	}
	if !front {
		return nil, errors.New("target not frontmost")
	}

	target, err := a.Window()
	if err != nil {
		return nil, err
	}

	origin := screenPoint(r.Origin)
	origin.X -= target.Bounds.Origin.X
	origin.Y -= target.Bounds.Origin.Y
	region := osdrive.Rect{
		Origin: origin,
		Size:   osdrive.Size{Width: float64(r.Size.Width), Height: float64(r.Size.Height)},
	}
	opts := osdrive.CaptureOptions{Mode: osdrive.OnScreen, Region: region}
	shot, err := CaptureWindow(ctx, target.ID, opts)

	return shot.Image, err
}

// Window returns the launched process's frontmost visible application window.
func (a *App) Window() (osdrive.Window, error) {
	windows, err := osdrive.Windows(osdrive.WindowOptions{PID: int(a.guard)})
	if err != nil {
		return osdrive.Window{}, err
	}
	if len(windows) == 0 {
		return osdrive.Window{}, fmt.Errorf("example window: %w", osdrive.ErrNotFound)
	}

	return windows[0], nil
}

// Click activates the center of the matching element.
func (a *App) Click(ctx context.Context, q string) error {
	r, err := a.bounds(ctx, q)
	if err != nil {
		return err
	}
	p := geom.Point{X: r.Origin.X + r.Size.Width/2, Y: r.Origin.Y + r.Size.Height/2}

	return a.deliver(ctx, "mouseup", 1, func() error {
		return a.session.Mouse(osdrive.MouseEvent{Position: screenPoint(p)})
	})
}

// Type sends physical keystrokes through the selected input source.
func (a *App) Type(ctx context.Context, s string) error {
	return a.deliver(ctx, "keydown", utf8.RuneCountInString(s), func() error {
		return a.session.Type(s, osdrive.Keys)
	})
}

// Press sends both transitions of a key.
func (a *App) Press(ctx context.Context, name string) error {
	return a.Key(ctx, name, osdrive.Press)
}

// Key sends a character or named key, optionally prefixed with cmd+.
func (a *App) Key(ctx context.Context, name string, action osdrive.KeyAction) error {
	k, err := osdrive.ParseKey(strings.ToLower(name))
	if err != nil {
		return err
	}
	typ := "keydown"
	if action == osdrive.Up {
		typ = "keyup"
	}

	return a.deliver(ctx, typ, 1, func() error {
		return a.session.Key(k, action)
	})
}

// SelectInputSource switches the live keyboard layout or IME.
func (a *App) SelectInputSource(ctx context.Context, src osdrive.InputSource) error {
	if err := a.session.SelectInputSource(src); err != nil {
		return err
	}

	return a.WaitIdle(ctx, 0)
}

func boundsRect(r kdp.Rect) geom.Rect {
	return geom.Rect{Origin: geom.Point(r.Origin), Size: geom.Size(r.Size)}
}

func screenPoint(p geom.Point) osdrive.Point {
	return osdrive.Point{X: float64(p.X), Y: float64(p.Y)}
}
