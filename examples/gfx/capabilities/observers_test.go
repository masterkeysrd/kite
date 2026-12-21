package main

import (
	"strings"
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/dom/domtest"
	"github.com/masterkeysrd/kite/core/mouse"
	"github.com/masterkeysrd/kite/gfx/gfxtest"
	"github.com/masterkeysrd/kite/gfx/ui/uitest"
)

// observersEnv mounts the app on the Observers tab.
func observersEnv(t *testing.T) *gfxtest.Environment {
	t.Helper()

	env := gfxtest.New(t, gfxtest.Config{
		Headless: gfxtest.WindowConfig{Width: mainWindowWidth, Height: mainWindowHeight},
	})
	uitest.Mount(t, env, App.Props(AppProps{Store: newCapabilitiesStore()}))
	env.User().Click(env.Screen().GetByID("nav-observers"))

	return env
}

// textOf returns the text of the element with id.
func textOf(t *testing.T, env *gfxtest.Environment, id string) string {
	t.Helper()

	return domtest.ByID[dom.Element](t, env, id).TextContent()
}

func TestObserversTabShowsEveryCard(t *testing.T) {
	env := observersEnv(t)

	for _, id := range []string{
		"card-observers-mutation", "card-observers-resize",
		"card-observers-intersection", "card-observers-geometry",
	} {
		domtest.Expect(t, env.Screen().GetByID(id)).ToBeInTheDocument()
	}
}

func TestMutationCardCountsEdits(t *testing.T) {
	env := observersEnv(t)

	if got := textOf(t, env, "mutation-count"); got != "Mutations: 0" {
		t.Fatalf("initial count = %q", got)
	}

	env.User().Click(env.Screen().GetByID("mutation-add"))
	env.Flush()

	if got := textOf(t, env, "mutation-count"); got != "Mutations: 1" {
		t.Errorf("count after add = %q", got)
	}

	if got := textOf(t, env, "mutation-last"); !strings.Contains(got, "childList +1 -0") {
		t.Errorf("last after add = %q", got)
	}

	env.User().Click(env.Screen().GetByID("mutation-toggle"))
	env.Flush()

	if got := textOf(t, env, "mutation-last"); !strings.Contains(got, "attributes data-flag") {
		t.Errorf("last after toggle = %q", got)
	}

	env.User().Click(env.Screen().GetByID("mutation-remove"))
	env.Flush()

	if got := textOf(t, env, "mutation-count"); got != "Mutations: 3" {
		t.Errorf("count after remove = %q", got)
	}
}

func TestResizeCardReportsBothBoxes(t *testing.T) {
	env := observersEnv(t)
	env.Flush()

	narrow := textOf(t, env, "resize-border")
	if !strings.Contains(narrow, "160 × 50") {
		t.Fatalf("initial border box = %q", narrow)
	}

	env.User().Click(env.Screen().GetByID("resize-width"))
	env.Flush()

	if got := textOf(t, env, "resize-border"); !strings.Contains(got, "280 × 50") {
		t.Errorf("border box after widening = %q", got)
	}

	content := textOf(t, env, "resize-content")
	if strings.Contains(content, "not reported") || strings.Contains(content, "280 × 50") {
		t.Errorf("content box = %q, want a size smaller than the border box", content)
	}
}

func TestIntersectionCardTracksSentinel(t *testing.T) {
	env := observersEnv(t)
	env.Flush()

	if got := textOf(t, env, "ix-state"); !strings.Contains(got, "IsIntersecting: false") {
		t.Fatalf("initial state = %q", got)
	}

	env.User().Click(env.Screen().GetByID("ix-reveal"))
	env.Flush()

	const wantVisible = "IsIntersecting: true • ratio 1.00"
	if got := textOf(t, env, "ix-state"); !strings.Contains(got, wantVisible) {
		t.Errorf("state after reveal = %q", got)
	}

	env.User().Click(env.Screen().GetByID("ix-top"))
	env.Flush()

	if got := textOf(t, env, "ix-state"); !strings.Contains(got, "IsIntersecting: false") {
		t.Errorf("state after scrolling back = %q", got)
	}
}

func TestGeometryCardReadsElementUnderPointer(t *testing.T) {
	env := observersEnv(t)

	at := centerOf(t, env, "geo-probe")
	sendMouse(env, at, mouse.ActionMove)

	hit := textOf(t, env, "geo-hit")
	if !strings.Contains(hit, "ElementFromPoint") || strings.Contains(hit, "nothing") {
		t.Fatalf("hit readout = %q", hit)
	}

	if got := textOf(t, env, "geo-rect"); !strings.HasPrefix(got, "GetBoundingClientRect: (") {
		t.Errorf("rect readout = %q", got)
	}
}
