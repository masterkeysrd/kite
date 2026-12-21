package element_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/masterkeysrd/kite/core/animation"
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/promise"
	"github.com/masterkeysrd/kite/gfx/element"
	"github.com/masterkeysrd/kite/gfx/gfxtest"
	"github.com/masterkeysrd/kite/gfx/style"
)

const animSecond = time.Second

var animAuthor = style.S().Width(style.Px(100)).Opacity(0.9)

// animHarness mounts one animated box under a stepped clock.
type animHarness struct {
	t    *testing.T
	env  *gfxtest.Environment
	root *element.BoxElement
	el   *element.BoxElement
}

func newAnimHarness(t *testing.T) *animHarness {
	t.Helper()

	env := gfxtest.New(t, gfxtest.Config{
		Headless: gfxtest.WindowConfig{Start: time.Unix(1, 0)},
	})
	t.Cleanup(env.Close)

	el := element.Box(animAuthor)
	root := element.Box(el)
	env.Window.Body().AppendChild(root)
	env.Flush()

	return &animHarness{t: t, env: env, root: root, el: el}
}

// step advances the stepped clock and runs one frame.
func (h *animHarness) step(d time.Duration) {
	h.t.Helper()
	h.env.Window.Driver.Advance(d)
	h.env.Flush()
}

// start plays keyframes and runs the frame that sets the animation clock.
func (h *animHarness) start(
	keyframes []animation.Keyframe[style.Style],
	timing animation.EffectTiming,
) *animation.Animation {
	h.t.Helper()

	anim := h.el.Animate(keyframes, animation.KeyframeOptions{EffectTiming: timing})
	h.env.Flush()

	return anim
}

func (h *animHarness) requireWidth(want float32) {
	h.t.Helper()

	if got := h.el.RawStyle().WidthOpt().Value(); got != style.Px(want) {
		h.t.Fatalf("width = %v, want %vpx", got, want)
	}
}

func (h *animHarness) requireAuthor() {
	h.t.Helper()

	if !h.el.RawStyle().Equal(animAuthor) {
		h.t.Fatalf("RawStyle() = %v, want author style %v", h.el.RawStyle(), animAuthor)
	}
}

func widthFrame(px float32) style.Style {
	return style.S().Width(style.Px(px))
}

func forwards() animation.EffectTiming {
	return linearTiming(animation.FillForwards)
}

func linearTiming(fill animation.FillMode) animation.EffectTiming {
	return animation.EffectTiming{Duration: animSecond, Easing: animation.Linear, Fill: fill}
}

func settled(p *promise.Promise[*animation.Animation]) (bool, error) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := p.Await(ctx)
	if errors.Is(err, context.Canceled) {
		return false, nil
	}

	return true, err
}

type widthSample struct {
	at    time.Duration
	width float32
}

func TestAnimateDetachedElementStaysIdle(t *testing.T) {
	anim := element.Box().Animate(
		animation.FromTo(widthFrame(4), widthFrame(20)),
		animation.KeyframeOptions{EffectTiming: linearTiming(animation.FillNone)},
	)

	if anim.PlayState() != animation.PlayStateIdle {
		t.Fatalf("PlayState() = %v, want idle", anim.PlayState())
	}
}

func TestAnimateKeyframes(t *testing.T) {
	tests := []struct {
		name      string
		keyframes []animation.Keyframe[style.Style]
		timing    animation.EffectTiming
		samples   []widthSample
	}{
		{
			name:      "from to with element easing",
			keyframes: animation.FromTo(widthFrame(40), widthFrame(200)),
			timing: animation.EffectTiming{
				Duration: animSecond,
				Easing:   animation.EaseOutQuad,
				Fill:     animation.FillForwards,
			},
			samples: []widthSample{{500 * time.Millisecond, 160}},
		},
		{
			name: "explicit offsets",
			keyframes: []animation.Keyframe[style.Style]{
				animation.At(0, widthFrame(0)),
				animation.At(0.5, widthFrame(400)),
				animation.At(1, widthFrame(200)),
			},
			timing: forwards(),
			samples: []widthSample{
				{250 * time.Millisecond, 200},
				{250 * time.Millisecond, 400},
				{250 * time.Millisecond, 300},
			},
		},
		{
			name: "auto spaced offsets",
			keyframes: []animation.Keyframe[style.Style]{
				animation.Key(widthFrame(0)),
				animation.Key(widthFrame(400)),
				animation.Key(widthFrame(200)),
			},
			timing: forwards(),
			samples: []widthSample{
				{250 * time.Millisecond, 200},
				{250 * time.Millisecond, 400},
				{250 * time.Millisecond, 300},
			},
		},
		{
			name: "keyframe easing shapes its segment",
			keyframes: []animation.Keyframe[style.Style]{
				{Style: widthFrame(0), Easing: animation.EaseOutQuad},
				animation.Key(widthFrame(400)),
			},
			timing:  forwards(),
			samples: []widthSample{{500 * time.Millisecond, 300}},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			h := newAnimHarness(t)
			h.start(tc.keyframes, tc.timing)

			for _, sample := range tc.samples {
				h.step(sample.at)
				h.requireWidth(sample.width)
			}
		})
	}
}

func TestAnimateFillModes(t *testing.T) {
	tests := []struct {
		name      string
		fill      animation.FillMode
		wantWidth float32
		wantAuth  bool
		wantLive  int
	}{
		{name: "none restores author style", fill: animation.FillNone, wantAuth: true},
		{name: "auto restores author style", fill: animation.FillAuto, wantAuth: true},
		{
			name:      "forwards keeps final frame",
			fill:      animation.FillForwards,
			wantWidth: 200,
			wantLive:  1,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			h := newAnimHarness(t)
			frames := animation.FromTo(widthFrame(40), widthFrame(200))
			anim := h.start(frames, linearTiming(tc.fill))

			finishes := 0
			anim.AddEventListener(event.EventFinish, func(dom.Event) { finishes++ })

			h.step(animSecond / 2)
			h.requireWidth(120)

			h.step(animSecond)

			if tc.wantAuth {
				h.requireAuthor()
			} else {
				h.requireWidth(tc.wantWidth)
			}

			if finishes != 1 {
				t.Fatalf("finish events = %d, want 1", finishes)
			}
			if done, err := settled(anim.Finished()); !done || err != nil {
				t.Fatalf("Finished() = settled %v, err %v; want fulfilled", done, err)
			}
			if got := len(h.el.GetAnimations()); got != tc.wantLive {
				t.Fatalf("GetAnimations() = %d, want %d", got, tc.wantLive)
			}
		})
	}
}

func TestAnimateCancelRestoresAuthorStyle(t *testing.T) {
	h := newAnimHarness(t)
	anim := h.start(animation.FromTo(widthFrame(40), widthFrame(200)), forwards())

	cancels := 0
	anim.AddEventListener(event.EventCancel, func(dom.Event) { cancels++ })

	h.step(animSecond / 2)
	h.requireWidth(120)

	finished := anim.Finished()
	anim.Cancel()
	h.requireAuthor()

	if cancels != 1 {
		t.Fatalf("cancel events = %d, want 1", cancels)
	}
	if done, err := settled(finished); !done || !errors.Is(err, dom.AbortError) {
		t.Fatalf("Finished() = settled %v, err %v; want AbortError", done, err)
	}
	if got := len(h.el.GetAnimations()); got != 0 {
		t.Fatalf("GetAnimations() = %d after cancel, want 0", got)
	}
}

func TestAnimateCommitStylesPersistsIntoAuthorStyle(t *testing.T) {
	h := newAnimHarness(t)
	anim := h.start(animation.FromTo(widthFrame(40), widthFrame(200)), forwards())

	h.step(animSecond / 2)
	anim.CommitStyles()
	anim.Cancel()

	h.requireWidth(120)
	if got := h.el.RawStyle().OpacityOpt().Value(); got != 0.9 {
		t.Fatalf("CommitStyles dropped unrelated author opacity, got %v", got)
	}
}

func TestAnimateComposesConcurrentAnimations(t *testing.T) {
	h := newAnimHarness(t)
	forwards := animation.KeyframeOptions{EffectTiming: forwards()}

	fade := h.el.Animate(
		animation.FromTo(style.S().Opacity(0), style.S().Opacity(1)),
		forwards,
	)
	slide := h.el.Animate(
		animation.FromTo(
			style.S().Transform(style.TranslateX(style.Px(0))),
			style.S().Transform(style.TranslateX(style.Px(100))),
		),
		forwards,
	)
	h.env.Flush()
	h.step(animSecond / 2)

	raw := h.el.RawStyle()
	if got := raw.OpacityOpt().Value(); got != 0.5 {
		t.Fatalf("opacity = %v, want 0.5", got)
	}
	if got := raw.TransformOpt().Value().TranslateX; got != style.Px(50) {
		t.Fatalf("translateX = %v, want 50px", got)
	}
	if got := len(h.el.GetAnimations()); got != 2 {
		t.Fatalf("GetAnimations() = %d, want 2", got)
	}

	fade.Cancel()
	if got := h.el.RawStyle().OpacityOpt().Value(); got != 0.9 {
		t.Fatalf("opacity after cancel = %v, want author 0.9", got)
	}
	if !h.el.RawStyle().TransformOpt().IsSet() {
		t.Fatal("canceling fade cleared the slide animation")
	}

	h.el.Style(animAuthor.Padding(4))
	if !h.el.RawStyle().TransformOpt().IsSet() {
		t.Fatal("author Style call wiped the running animation layer")
	}
	if !h.el.RawStyle().PaddingOpt().IsSet() {
		t.Fatal("live author style update lost")
	}

	slide.Cancel()
	if h.el.RawStyle().TransformOpt().IsSet() {
		t.Fatal("transform still set after cancel")
	}
}

func TestAnimatePlaybackControls(t *testing.T) {
	t.Run("pause and play", func(t *testing.T) {
		h := newAnimHarness(t)
		anim := h.start(animation.FromTo(widthFrame(0), widthFrame(400)), forwards())

		h.step(animSecond / 4)
		anim.Pause()
		h.step(animSecond)
		h.requireWidth(100)

		anim.Play()
		h.env.Flush()
		h.step(animSecond / 4)
		h.requireWidth(200)
	})

	t.Run("finish jumps to the end", func(t *testing.T) {
		h := newAnimHarness(t)
		anim := h.start(animation.FromTo(widthFrame(0), widthFrame(400)), forwards())

		anim.Finish()
		h.env.Flush()
		h.requireWidth(400)
		if anim.PlayState() != animation.PlayStateFinished {
			t.Fatalf("PlayState() = %v, want finished", anim.PlayState())
		}
	})

	t.Run("playback rate scales time", func(t *testing.T) {
		h := newAnimHarness(t)
		anim := h.start(animation.FromTo(widthFrame(0), widthFrame(400)), forwards())

		anim.SetPlaybackRate(2)
		h.step(animSecond / 4)
		h.requireWidth(200)
	})

	t.Run("reverse plays backwards", func(t *testing.T) {
		h := newAnimHarness(t)
		anim := h.start(animation.FromTo(widthFrame(0), widthFrame(400)), forwards())

		h.step(animSecond / 2)
		anim.Reverse()
		h.step(animSecond / 4)
		h.requireWidth(100)
	})
}

func TestAnimateDisconnectCancelsAndClearsLayer(t *testing.T) {
	h := newAnimHarness(t)
	anim := h.start(animation.FromTo(widthFrame(40), widthFrame(200)), forwards())

	h.step(animSecond / 2)
	h.requireWidth(120)

	finished := anim.Finished()
	h.root.RemoveChild(h.el)
	h.step(animSecond / 10)
	h.env.Flush()

	h.requireAuthor()
	if anim.PlayState() != animation.PlayStateIdle {
		t.Fatalf("PlayState() = %v after disconnect, want idle", anim.PlayState())
	}
	if done, err := settled(finished); !done || !errors.Is(err, dom.AbortError) {
		t.Fatalf("Finished() = settled %v, err %v; want AbortError", done, err)
	}
}

func TestAnimateIdleElementPaysNothing(t *testing.T) {
	h := newAnimHarness(t)

	if got := len(h.el.GetAnimations()); got != 0 {
		t.Fatalf("GetAnimations() = %d, want 0", got)
	}
	h.requireAuthor()
}
