package main

import (
	"testing"
	"time"

	"github.com/masterkeysrd/kite/core/dom/domtest"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/gfx/element"
	"github.com/masterkeysrd/kite/gfx/gfxtest"
	"github.com/masterkeysrd/kite/gfx/offscreen"
	"github.com/masterkeysrd/kite/gfx/ui/uitest"
)

func bounds(t *testing.T, env *gfxtest.Environment, id string) geom.Rect {
	t.Helper()
	el := env.GetNodeByID(id)
	if el == nil {
		t.Fatalf("missing element %q", id)
	}
	r, ok := el.GetBoundingClientRect()
	if !ok {
		t.Fatalf("missing bounds for %q", id)
	}
	return r
}

func mount(t *testing.T) *gfxtest.Environment {
	t.Helper()
	old := toastLifetime
	toastLifetime = time.Hour
	t.Cleanup(func() { toastLifetime = old })
	env := gfxtest.New(t, gfxtest.Config{
		Offscreen: offscreen.Config{Width: 600, Height: 380},
	})
	uitest.Mount(t, env, App())
	return env
}

func TestToastsStackTopRightAndFollowTheAnchor(t *testing.T) {
	env := mount(t)
	if env.GetNodeByID("toasts") != nil {
		t.Fatal("toast stack rendered before any notification")
	}
	env.User().Click(env.Screen().GetByID("notify-success"))
	env.User().Click(env.Screen().GetByID("notify-warning"))
	env.User().Click(env.Screen().GetByID("notify-error"))

	first := bounds(t, env, "toast-0")
	second := bounds(t, env, "toast-1")
	third := bounds(t, env, "toast-2")
	anchor := bounds(t, env, "toast-anchor")
	if first.Origin.Y != anchor.Origin.Y {
		t.Errorf("first toast top %g, want the anchor's top %g", first.Origin.Y, anchor.Origin.Y)
	}
	if right := first.Origin.X + first.Size.Width; right > anchor.Origin.X+0.5 ||
		right < anchor.Origin.X-0.5 {
		t.Errorf("toast right edge %g should meet the anchor at %g", right, anchor.Origin.X)
	}
	stacked := second.Origin.Y > first.Origin.Y+first.Size.Height &&
		third.Origin.Y > second.Origin.Y+second.Size.Height
	if !stacked {
		t.Errorf("toasts overlap instead of stacking: %+v %+v %+v", first, second, third)
	}
	domtest.Expect(t, env.GetNodeByID("count")).
		ToHaveExactTextContent("3 on screen. Each one closes itself after 1h0m0s.")
}

func TestToastsCapAtFourAndKeepNewest(t *testing.T) {
	env := mount(t)
	for range 6 {
		env.User().Click(env.Screen().GetByID("notify-error"))
	}
	if env.GetNodeByID("toast-0") != nil || env.GetNodeByID("toast-1") != nil {
		t.Error("the oldest toasts should have been dropped")
	}
	for _, id := range []string{"toast-2", "toast-3", "toast-4", "toast-5"} {
		if env.GetNodeByID(id) == nil {
			t.Errorf("%s missing", id)
		}
	}
}

func TestToastDismissAndClear(t *testing.T) {
	env := mount(t)
	env.User().Click(env.Screen().GetByID("notify-success"))
	env.User().Click(env.Screen().GetByID("notify-error"))
	env.User().Click(env.Screen().GetByID("toast-0-close"))
	if env.GetNodeByID("toast-0") != nil || env.GetNodeByID("toast-1") == nil {
		t.Fatal("closing a toast should remove only that toast")
	}
	env.User().Click(env.Screen().GetByID("clear"))
	if env.GetNodeByID("toasts") != nil {
		t.Fatal("Clear all left the toast stack on screen")
	}
}

func TestToastDismissesItself(t *testing.T) {
	old := toastLifetime
	toastLifetime = 25 * time.Millisecond
	t.Cleanup(func() { toastLifetime = old })
	env := gfxtest.New(t, gfxtest.Config{
		Offscreen: offscreen.Config{Width: 600, Height: 380},
	})
	uitest.Mount(t, env, App())
	env.User().Click(env.Screen().GetByID("notify-success"))
	if env.GetNodeByID("toast-0") == nil {
		t.Fatal("toast missing right after the notification")
	}
	deadline := time.Now().Add(2 * time.Second)
	for env.GetNodeByID("toast-0") != nil && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
		env.Flush()
	}
	if env.GetNodeByID("toast-0") != nil {
		t.Fatal("toast never dismissed itself")
	}
}

func TestToastFadesIn(t *testing.T) {
	env := mount(t)
	env.User().Click(env.Screen().GetByID("notify-success"))
	view, ok := env.GetNodeByID("toast-0").(*element.BoxElement)
	if !ok {
		t.Fatal("missing toast")
	}
	if opacity, set := view.RawStyle().OpacityOpt().Get(); !set || opacity >= 1 {
		t.Fatalf("toast should start transparent, opacity=%v set=%v", opacity, set)
	}
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		env.Flush()
		if view.RawStyle().OpacityOpt().UnwrapOr(0) == 1 {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("toast never finished fading in, opacity=%v", view.RawStyle().OpacityOpt().UnwrapOr(0))
}
