package testutil

import (
	"fmt"
	"strings"
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/dom/domtest"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/key"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
)

// Driver keeps input state on the test goroutine.
type Driver struct {
	tb      testing.TB
	pointer func(dom.Element, event.MouseButton, key.Mod) (geom.Point, error)
	send    func(key.Key)
	settle  func()

	position geom.Point
	mods     key.Mod
}

// NewDriver connects raw port input and settling on the test goroutine.
func NewDriver(
	tb testing.TB,
	pointer func(dom.Element, event.MouseButton, key.Mod) (geom.Point, error),
	send func(key.Key),
	settle func(),
) domtest.User {
	return &Driver{tb: tb, pointer: pointer, send: send, settle: settle}
}

var _ domtest.User = (*Driver)(nil)

// Center validates the target and returns the center of its scrolled box.
func Center(el dom.Element) (geom.Point, error) {
	if el == nil {
		return geom.Point{}, fmt.Errorf("missing target")
	}
	aria, _ := el.Attribute("aria-disabled")
	state, ok := el.(dom.DisabledState)
	if aria == "true" || ok && state.IsDisabled() {
		return geom.Point{}, fmt.Errorf("disabled <%s> %q", el.TagName(), dom.AccessibleName(el))
	}
	r, ok := el.GetBoundingClientRect()
	if !ok || r.Size.Width <= 0 || r.Size.Height <= 0 {
		return geom.Point{}, fmt.Errorf(
			"<%s> #%s has no clickable bounds: %v", el.TagName(), el.ID(), r,
		)
	}
	return geom.Point{X: r.Origin.X + r.Size.Width/2, Y: r.Origin.Y + r.Size.Height/2}, nil
}

// CheckHit accepts the target, its public descendants and retargeted UA hits.
func CheckHit(el dom.Element, p geom.Point, target event.EventTarget) error {
	if n, ok := target.(dom.Node); ok {
		if outer := internaldom.Outer(n); el == outer || el.Contains(outer) {
			return nil
		}
	}
	return fmt.Errorf("<%s> #%s center %v hit %T instead", el.TagName(), el.ID(), p, target)
}

func (u *Driver) point(el dom.Element, button event.MouseButton) error {
	if u.tb != nil {
		u.tb.Helper()
	}
	p, err := u.pointer(el, button, u.mods)
	if err != nil {
		return err
	}
	u.position = p
	u.settle()
	return nil
}

// TryClick returns target errors without marking the test failed.
func (u *Driver) TryClick(el dom.Element) error {
	if u.tb != nil {
		u.tb.Helper()
	}
	return u.point(el, event.ButtonLeft)
}

func (u *Driver) must(err error) {
	if u.tb != nil {
		u.tb.Helper()
	}
	if err != nil {
		u.tb.Fatalf("user input: %v", err)
	}
}

// Click presses and releases the primary button.
func (u *Driver) Click(el dom.Element) {
	if u.tb != nil {
		u.tb.Helper()
	}
	u.must(u.TryClick(el))
}

// DoubleClick sends two clicks.
func (u *Driver) DoubleClick(el dom.Element) {
	if u.tb != nil {
		u.tb.Helper()
	}
	u.Click(el)
	u.Click(el)
}

// ContextClick presses and releases the secondary button.
func (u *Driver) ContextClick(el dom.Element) {
	if u.tb != nil {
		u.tb.Helper()
	}
	u.must(u.point(el, event.ButtonRight))
}

// Hover sends motion without a button press.
func (u *Driver) Hover(el dom.Element) {
	if u.tb != nil {
		u.tb.Helper()
	}
	u.must(u.point(el, event.ButtonNone))
}

func (u *Driver) press(k key.Key) {
	k.Mod |= u.mods
	if k.Mod & ^key.ModShift != 0 {
		k.Text = ""
	}
	u.send(k)
	u.settle()
}

// Type clicks the control and enters literal text.
func (u *Driver) Type(el dom.Element, text string) {
	if u.tb != nil {
		u.tb.Helper()
	}
	u.Click(el)
	TypeText(text, u.press)
}

// Tab advances focus with the held modifiers.
func (u *Driver) Tab() {
	if u.tb != nil {
		u.tb.Helper()
	}
	u.press(key.Key{Code: key.KeyTab})
}

// Keyboard interprets {Tab}, {Ctrl>} and {/Ctrl} alongside literal text.
func (u *Driver) Keyboard(sequence string) {
	if u.tb != nil {
		u.tb.Helper()
	}
	for sequence != "" {
		text, rest, found := strings.Cut(sequence, "{")
		TypeText(text, u.press)
		if !found {
			break
		}
		name, tail, ok := strings.Cut(rest, "}")
		if !ok {
			u.tb.Fatalf("unterminated key: {%s", rest)
			return
		}
		sequence = tail
		name = strings.ToLower(name)
		mod := modifiers[strings.TrimSuffix(strings.TrimPrefix(name, "/"), ">")]
		switch {
		case mod != 0 && strings.HasPrefix(name, "/"):
			u.mods &^= mod
		case mod != 0 && strings.HasSuffix(name, ">"):
			u.mods |= mod
		case name == "escape":
			u.press(key.Key{Code: key.KeyEscape})
		default:
			u.must(PlayGfx("<"+name+">", u.press))
		}
	}
	u.settle()
}
