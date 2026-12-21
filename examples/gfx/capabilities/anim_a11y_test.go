package main

import (
	"strings"
	"testing"
	"time"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/dom/domtest"
	"github.com/masterkeysrd/kite/gfx/element"
	"github.com/masterkeysrd/kite/gfx/gfxtest"
	"github.com/masterkeysrd/kite/gfx/ui/uitest"
)

// animA11yEnv mounts the app on the Animations & A11y tab under a stepped
// clock.
func animA11yEnv(t *testing.T) *gfxtest.Environment {
	t.Helper()

	env := gfxtest.New(t, gfxtest.Config{
		Headless: gfxtest.WindowConfig{
			Width:  mainWindowWidth,
			Height: mainWindowHeight,
			Start:  time.Unix(1, 0),
		},
	})
	uitest.Mount(t, env, App.Props(AppProps{Store: newCapabilitiesStore()}))
	env.User().Click(env.Screen().GetByID("nav-" + string(tabAnimA11y)))
	env.Flush()

	return env
}

// press clicks the control with id and runs the follow-up frame.
func press(env *gfxtest.Environment, id string) {
	env.User().Click(env.Screen().GetByID(id))
	env.Flush()
}

// advance moves the stepped clock and runs the frames it triggers.
func advance(env *gfxtest.Environment, d time.Duration) {
	env.Window.Driver.Advance(d)
	env.Flush()
	env.Flush()
}

func TestAnimA11yTabShowsEveryCard(t *testing.T) {
	env := animA11yEnv(t)

	for _, id := range []string{"card-anim-waapi", "card-anim-aria"} {
		domtest.Expect(t, env.Screen().GetByID(id)).ToBeInTheDocument()
	}
}

func TestWebAnimationsCardPlaysAndFinishes(t *testing.T) {
	env := animA11yEnv(t)

	if got := textOf(t, env, "anim-state"); got != "PlayState: idle" {
		t.Fatalf("initial state = %q", got)
	}

	press(env, "anim-play")

	if got := textOf(t, env, "anim-state"); got != "PlayState: running" {
		t.Fatalf("state after play = %q", got)
	}

	mover := domtest.ByID[*element.BoxElement](t, env, "anim-mover")
	if got := len(mover.GetAnimations()); got != 1 {
		t.Fatalf("GetAnimations() = %d while playing, want 1", got)
	}

	advance(env, moverDuration*2)

	if got := textOf(t, env, "anim-state"); got != "PlayState: finished" {
		t.Errorf("state after the end = %q", got)
	}

	if got := textOf(t, env, "anim-banner"); !strings.Contains(got, "finish event") {
		t.Errorf("banner after the end = %q", got)
	}
}

func TestWebAnimationsCardPauseReverseAndCancel(t *testing.T) {
	env := animA11yEnv(t)

	press(env, "anim-play")
	advance(env, moverDuration/4)
	press(env, "anim-pause")

	if got := textOf(t, env, "anim-state"); got != "PlayState: paused" {
		t.Fatalf("state after pause = %q", got)
	}

	press(env, "anim-play")
	press(env, "anim-reverse")

	if got := textOf(t, env, "anim-state"); got != "PlayState: running" {
		t.Errorf("state after reverse = %q", got)
	}

	press(env, "anim-cancel")

	if got := textOf(t, env, "anim-state"); got != "PlayState: idle" {
		t.Errorf("state after cancel = %q", got)
	}

	if got := textOf(t, env, "anim-banner"); !strings.Contains(got, "cancel event") {
		t.Errorf("banner after cancel = %q", got)
	}

	mover := domtest.ByID[*element.BoxElement](t, env, "anim-mover")
	if got := len(mover.GetAnimations()); got != 0 {
		t.Errorf("GetAnimations() = %d after cancel, want 0", got)
	}
}

func TestWebAnimationsCardFinishAndCommit(t *testing.T) {
	env := animA11yEnv(t)

	press(env, "anim-play")
	advance(env, moverDuration/2)
	press(env, "anim-commit")

	if got := textOf(t, env, "anim-banner"); !strings.Contains(got, "committed") {
		t.Errorf("banner after commit = %q", got)
	}

	press(env, "anim-finish")

	if got := textOf(t, env, "anim-state"); got != "PlayState: finished" {
		t.Errorf("state after finish = %q", got)
	}
}

func TestAriaCardDisclosureToggleAndValue(t *testing.T) {
	env := animA11yEnv(t)

	disclosure := env.Screen().GetByID(ariaDisclosureID)
	domtest.Expect(t, disclosure).ToHaveRole(dom.RoleButton).ToBeCollapsed()

	press(env, ariaDisclosureID)
	domtest.Expect(t, env.Screen().GetByID(ariaDisclosureID)).ToBeExpanded()
	domtest.Expect(t, env.Screen().GetByID(ariaPanelID)).ToBeInTheDocument()

	press(env, "aria-toggle")
	domtest.Expect(t, env.Screen().GetByID("aria-toggle")).ToBePressed()

	press(env, "aria-louder")

	slider := env.Screen().GetByID("aria-slider")
	domtest.Expect(t, slider).
		ToHaveRole(dom.RoleSlider).
		ToHaveAccessibleName("Volume").
		ToHaveValueNow(volumeStart + 1)

	want := "AriaOf: expanded=true pressed=true value=4/10 role=slider"
	if got := textOf(t, env, "aria-state"); got != want {
		t.Errorf("state readout = %q, want %q", got, want)
	}
}

func TestAriaCardAnnounceReachesScreenReader(t *testing.T) {
	env := animA11yEnv(t)

	if got := textOf(t, env, "aria-announcement"); !strings.Contains(got, "none yet") {
		t.Fatalf("initial announcement = %q", got)
	}

	press(env, "aria-announce")

	announcements := env.Window.Driver.Announcements()
	if len(announcements) != 1 || announcements[0].Text != "#1, volume is 3" {
		t.Fatalf("announcements = %+v", announcements)
	}

	if got := textOf(t, env, "aria-announcement"); !strings.Contains(got, "#1, volume is 3") {
		t.Errorf("announcement readout = %q", got)
	}
}
