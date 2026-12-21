package main

import (
	"testing"
	"time"

	"github.com/masterkeysrd/kite/core/animation"
	"github.com/masterkeysrd/kite/core/dom/domtest"
	"github.com/masterkeysrd/kite/gfx/element"
	"github.com/masterkeysrd/kite/gfx/gfxtest"
	"github.com/masterkeysrd/kite/gfx/ui/uitest"
)

const (
	testWidth  = 760
	testHeight = 1400
	frame      = 100 * time.Millisecond
)

func mount(t *testing.T) *gfxtest.Environment {
	t.Helper()

	env := gfxtest.New(t, gfxtest.Config{
		Headless: gfxtest.WindowConfig{
			Width:  testWidth,
			Height: testHeight,
			Start:  time.Unix(1, 0),
		},
	})
	uitest.Mount(t, env, App())

	return env
}

func click(env *gfxtest.Environment, id string) {
	env.User().Click(env.Screen().GetByID(id))
}

// step advances the stepped clock and flushes twice: once for the frame, and
// once for the re-render that its finish and cancel handlers queue.
func step(env *gfxtest.Environment, d time.Duration) {
	env.Window.Driver.Advance(d)
	env.Flush()
	env.Flush()
}

func box(t *testing.T, env *gfxtest.Environment, id string) *element.BoxElement {
	t.Helper()

	el, ok := env.GetNodeByID(id).(*element.BoxElement)
	if !ok {
		t.Fatalf("missing box %q", id)
	}

	return el
}

func expectText(t *testing.T, env *gfxtest.Environment, id, want string) {
	t.Helper()

	domtest.Expect(t, env.GetNodeByID(id)).ToHaveExactTextContent(want)
}

func TestMountRendersEveryCard(t *testing.T) {
	env := mount(t)

	for _, id := range []string{"card-playback", "card-easing", "card-layers"} {
		if env.GetNodeByID(id) == nil {
			t.Errorf("card %q missing", id)
		}
	}

	for _, entry := range lanes {
		if env.GetNodeByID("dot-"+entry.ID) == nil {
			t.Errorf("lane %q missing", entry.ID)
		}
	}

	expectText(t, env, "pb-state", "PlayState: idle")
	expectText(t, env, "pb-finished", finishedIdle)
	expectText(t, env, "race-status", raceReady)
	expectText(t, env, "layer-count", "Active animations: 0")
}

func TestPlaybackControlsWalkThePlayStates(t *testing.T) {
	env := mount(t)

	click(env, "pb-play")
	expectText(t, env, "pb-state", "PlayState: running")
	expectText(t, env, "pb-finished", finishedPending)

	step(env, frame)
	click(env, "pb-pause")
	expectText(t, env, "pb-state", "PlayState: paused")

	click(env, "pb-reverse")
	expectText(t, env, "pb-state", "PlayState: running")

	click(env, "pb-finish")
	expectText(t, env, "pb-state", "PlayState: finished")
	expectText(t, env, "pb-event", eventFinish)
	expectText(t, env, "pb-finished", finishedFulfilled)

	click(env, "pb-cancel")
	expectText(t, env, "pb-state", "PlayState: idle")
	expectText(t, env, "pb-event", eventCancel)
	if len(box(t, env, "mover").GetAnimations()) != 0 {
		t.Fatal("cancel left the animation registered")
	}
}

func TestPlaybackRunsToTheEndAndRejectsOnCancel(t *testing.T) {
	env := mount(t)

	click(env, "pb-play")
	step(env, frame)
	step(env, moverDuration)
	expectText(t, env, "pb-state", "PlayState: finished")
	expectText(t, env, "pb-event", eventFinish)
	expectText(t, env, "pb-finished", finishedFulfilled)

	click(env, "pb-play")
	expectText(t, env, "pb-finished", finishedPending)
	click(env, "pb-cancel")
	expectText(t, env, "pb-finished", finishedRejected)
}

func TestPlaybackSpeedScalesTheClock(t *testing.T) {
	env := mount(t)

	click(env, "pb-rate-double")
	click(env, "pb-play")
	step(env, frame)
	step(env, moverDuration/2)
	expectText(t, env, "pb-state", "PlayState: finished")

	click(env, "pb-cancel")
	click(env, "pb-rate-half")
	click(env, "pb-play")
	step(env, frame)
	step(env, moverDuration/2)

	mover := box(t, env, "mover")
	anims := mover.GetAnimations()
	if len(anims) != 1 || anims[0].PlaybackRate() != 0.5 {
		t.Fatalf("want one animation at rate 0.5, got %d", len(anims))
	}
	if anims[0].PlayState() != animation.PlayStateRunning {
		t.Fatalf("PlayState() = %v, want running", anims[0].PlayState())
	}
}

func TestPlaybackCommitWritesTheAnimatedStyle(t *testing.T) {
	env := mount(t)
	mover := box(t, env, "mover")
	author := mover.RawStyle()

	click(env, "pb-play")
	step(env, frame)
	step(env, moverDuration)
	click(env, "pb-commit")

	if mover.RawStyle().Equal(author) {
		t.Fatal("Commit left the author style unchanged")
	}

	click(env, "pb-cancel")
	if mover.RawStyle().Equal(author) {
		t.Fatal("Cancel should keep the committed style")
	}
}

func TestRaceAllFinishesEveryLaneAndResetRestores(t *testing.T) {
	env := mount(t)

	click(env, "race-all")
	for _, entry := range lanes {
		if got := len(box(t, env, "dot-"+entry.ID).GetAnimations()); got != 1 {
			t.Fatalf("lane %q has %d animations, want 1", entry.ID, got)
		}
	}

	step(env, frame)
	step(env, raceDuration)
	expectText(t, env, "race-status", "Finished 5/5, first across the line: Linear")

	for _, entry := range lanes {
		anims := box(t, env, "dot-"+entry.ID).GetAnimations()
		if len(anims) != 1 || anims[0].PlayState() != animation.PlayStateFinished {
			t.Fatalf("lane %q did not finish", entry.ID)
		}
	}

	click(env, "race-reset")
	expectText(t, env, "race-status", raceReady)

	for _, entry := range lanes {
		if got := len(box(t, env, "dot-"+entry.ID).GetAnimations()); got != 0 {
			t.Fatalf("lane %q kept %d animations after Reset", entry.ID, got)
		}
	}
}

func TestLayersComposeAndCancelAllRestoresTheAuthorStyle(t *testing.T) {
	env := mount(t)
	tile := box(t, env, "layer-tile")
	author := tile.RawStyle()

	click(env, "layer-slide")
	click(env, "layer-pulse")
	click(env, "layer-tint")
	if got := len(tile.GetAnimations()); got != 3 {
		t.Fatalf("GetAnimations() = %d, want 3", got)
	}

	expectText(t, env, "layer-count", "Active animations: 3")

	step(env, frame)
	step(env, slideDuration)
	if got := len(tile.GetAnimations()); got != 3 {
		t.Fatalf("filling layers = %d, want 3", got)
	}

	if tile.RawStyle().Equal(author) {
		t.Fatal("filling layers should change the style the tile shows")
	}

	click(env, "layer-cancel")
	if got := len(tile.GetAnimations()); got != 0 {
		t.Fatalf("GetAnimations() = %d after Cancel All, want 0", got)
	}

	expectText(t, env, "layer-count", "Active animations: 0")
	if !tile.RawStyle().Equal(author) {
		t.Fatal("Cancel All did not restore the author style")
	}
}
