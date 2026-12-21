package element_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/masterkeysrd/kite/core/animation"
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/promise"
	"github.com/masterkeysrd/kite/term/element"
	"github.com/masterkeysrd/kite/term/style"
	"github.com/masterkeysrd/kite/term/termtest"
)

const animSecond = time.Second

// animHarness mounts one animated box under a stepped clock.
type animHarness struct {
	t     *testing.T
	env   *termtest.Environment
	clock *termtest.Clock
	root  *element.BoxElement
	el    *element.BoxElement
}

var animAuthor = style.S().Width(style.Cells(10)).Bold(true)

func newAnimHarness(t *testing.T) *animHarness {
	t.Helper()

	clock := termtest.NewClock(time.Unix(1, 0))
	env := termtest.New(t, termtest.Config{Width: 60, Height: 10, Clock: clock})
	t.Cleanup(env.Close)

	el := element.Box(animAuthor)
	root := element.Box(el)
	env.Mount(root)
	env.Flush()

	return &animHarness{t: t, env: env, clock: clock, root: root, el: el}
}

// step advances the stepped clock and runs one frame.
func (h *animHarness) step(d time.Duration) {
	h.t.Helper()
	h.clock.Advance(d)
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

func (h *animHarness) width() style.Dimension {
	h.t.Helper()

	return h.el.RawStyle().WidthOpt().Value()
}

func (h *animHarness) requireWidth(want int) {
	h.t.Helper()

	if got := h.width(); got != style.Cells(want) {
		h.t.Fatalf("width = %v, want %d cells", got, want)
	}
}

func (h *animHarness) requireAuthor() {
	h.t.Helper()

	if !h.el.RawStyle().Equal(animAuthor) {
		h.t.Fatalf("RawStyle() = %v, want author style %v", h.el.RawStyle(), animAuthor)
	}
}

func widthFrame(cells int) style.Style {
	return style.S().Width(style.Cells(cells))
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
		samples   map[time.Duration]int
	}{
		{
			name:      "from to with element easing",
			keyframes: animation.FromTo(widthFrame(4), widthFrame(20)),
			timing: animation.EffectTiming{
				Duration: animSecond,
				Easing:   animation.EaseOutQuad,
				Fill:     animation.FillForwards,
			},
			samples: map[time.Duration]int{500 * time.Millisecond: 16},
		},
		{
			name: "explicit offsets",
			keyframes: []animation.Keyframe[style.Style]{
				animation.At(0, widthFrame(0)),
				animation.At(0.5, widthFrame(40)),
				animation.At(1, widthFrame(20)),
			},
			timing: forwards(),
			samples: map[time.Duration]int{
				250 * time.Millisecond:     20,
				250 * time.Millisecond * 2: 40,
				250 * time.Millisecond * 3: 30,
			},
		},
		{
			name: "auto spaced offsets",
			keyframes: []animation.Keyframe[style.Style]{
				animation.Key(widthFrame(0)),
				animation.Key(widthFrame(40)),
				animation.Key(widthFrame(20)),
			},
			timing: forwards(),
			samples: map[time.Duration]int{
				250 * time.Millisecond:     20,
				250 * time.Millisecond * 2: 40,
				250 * time.Millisecond * 3: 30,
			},
		},
		{
			name: "keyframe easing shapes its segment",
			keyframes: []animation.Keyframe[style.Style]{
				{Style: widthFrame(0), Easing: animation.EaseOutQuad},
				animation.Key(widthFrame(40)),
			},
			timing:  forwards(),
			samples: map[time.Duration]int{500 * time.Millisecond: 30},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			h := newAnimHarness(t)
			h.start(tc.keyframes, tc.timing)

			var elapsed time.Duration
			for _, at := range sortedOffsets(tc.samples) {
				h.step(at - elapsed)
				elapsed = at
				h.requireWidth(tc.samples[at])
			}
		})
	}
}

func sortedOffsets(samples map[time.Duration]int) []time.Duration {
	var out []time.Duration
	for at := range samples {
		out = append(out, at)
	}

	for i := range out {
		for j := i + 1; j < len(out); j++ {
			if out[j] < out[i] {
				out[i], out[j] = out[j], out[i]
			}
		}
	}

	return out
}

func TestAnimateFillModes(t *testing.T) {
	tests := []struct {
		name      string
		fill      animation.FillMode
		wantWidth int
		wantAuth  bool
		wantLive  int
	}{
		{name: "none restores author style", fill: animation.FillNone, wantAuth: true},
		{name: "auto restores author style", fill: animation.FillAuto, wantAuth: true},
		{
			name:      "forwards keeps final frame",
			fill:      animation.FillForwards,
			wantWidth: 20,
			wantLive:  1,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			h := newAnimHarness(t)
			anim := h.start(animation.FromTo(widthFrame(4), widthFrame(20)), linearTiming(tc.fill))

			finishes := 0
			anim.AddEventListener(event.EventFinish, func(dom.Event) { finishes++ })

			h.step(animSecond / 2)
			h.requireWidth(12)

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
	anim := h.start(animation.FromTo(widthFrame(4), widthFrame(20)), forwards())

	cancels := 0
	anim.AddEventListener(event.EventCancel, func(dom.Event) { cancels++ })

	h.step(animSecond / 2)
	h.requireWidth(12)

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
	anim := h.start(animation.FromTo(widthFrame(4), widthFrame(20)), forwards())

	h.step(animSecond / 2)
	anim.CommitStyles()
	anim.Cancel()

	h.requireWidth(12)
	if !h.el.RawStyle().BoldOpt().Value() {
		t.Fatal("CommitStyles dropped unrelated author style")
	}
}

func TestAnimateComposesConcurrentAnimations(t *testing.T) {
	h := newAnimHarness(t)
	red, blue := style.RGB(255, 0, 0), style.RGB(0, 0, 255)

	widthAnim := h.el.Animate(
		animation.FromTo(widthFrame(4), widthFrame(20)),
		animation.KeyframeOptions{EffectTiming: forwards()},
	)
	colorAnim := h.el.Animate(
		animation.FromTo(style.S().Background(red), style.S().Background(blue)),
		animation.KeyframeOptions{EffectTiming: forwards()},
	)
	h.env.Flush()
	h.step(animSecond / 2)

	h.requireWidth(12)
	if got := h.el.RawStyle().BackgroundOpt(); !got.IsSet() {
		t.Fatal("background animation lost while width animates")
	}
	if got := len(h.el.GetAnimations()); got != 2 {
		t.Fatalf("GetAnimations() = %d, want 2", got)
	}

	widthAnim.Cancel()
	if got := h.width(); got != style.Cells(10) {
		t.Fatalf("width after cancel = %v, want author 10 cells", got)
	}
	if !h.el.RawStyle().BackgroundOpt().IsSet() {
		t.Fatal("canceling width animation cleared the background animation")
	}

	h.el.Style(animAuthor.Italic(true))
	if !h.el.RawStyle().BackgroundOpt().IsSet() {
		t.Fatal("author Style call wiped the running animation layer")
	}

	colorAnim.Cancel()
	if h.el.RawStyle().BackgroundOpt().IsSet() {
		t.Fatal("background still set after cancel")
	}
	if !h.el.RawStyle().ItalicOpt().Value() {
		t.Fatal("live author style update lost")
	}
}

func TestAnimatePlaybackControls(t *testing.T) {
	t.Run("pause and play", func(t *testing.T) {
		h := newAnimHarness(t)
		anim := h.start(animation.FromTo(widthFrame(0), widthFrame(40)), forwards())

		h.step(animSecond / 4)
		anim.Pause()
		h.step(animSecond)
		h.requireWidth(10)

		anim.Play()
		h.env.Flush()
		h.step(animSecond / 4)
		h.requireWidth(20)
	})

	t.Run("finish jumps to the end", func(t *testing.T) {
		h := newAnimHarness(t)
		anim := h.start(animation.FromTo(widthFrame(0), widthFrame(40)), forwards())

		anim.Finish()
		h.env.Flush()
		h.requireWidth(40)
		if anim.PlayState() != animation.PlayStateFinished {
			t.Fatalf("PlayState() = %v, want finished", anim.PlayState())
		}
	})

	t.Run("playback rate scales time", func(t *testing.T) {
		h := newAnimHarness(t)
		anim := h.start(animation.FromTo(widthFrame(0), widthFrame(40)), forwards())

		anim.SetPlaybackRate(2)
		h.step(animSecond / 4)
		h.requireWidth(20)
	})

	t.Run("reverse plays backwards", func(t *testing.T) {
		h := newAnimHarness(t)
		anim := h.start(animation.FromTo(widthFrame(0), widthFrame(40)), forwards())

		h.step(animSecond / 2)
		anim.Reverse()
		h.step(animSecond / 4)
		h.requireWidth(10)
	})
}

func TestAnimateDisconnectCancelsAndClearsLayer(t *testing.T) {
	h := newAnimHarness(t)
	anim := h.start(animation.FromTo(widthFrame(4), widthFrame(20)), forwards())

	h.step(animSecond / 2)
	h.requireWidth(12)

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

func TestAnimateStripsConditionalRules(t *testing.T) {
	h := newAnimHarness(t)

	hoverColor := style.Hex("#222222")
	mediaColor := style.Hex("#444444")
	author := animAuthor.
		Hover(style.S().Background(hoverColor)).
		Media(style.Q().MinWidth(20), style.S().Background(mediaColor))
	h.el.Style(author)

	for range 2 {
		anim := h.start(
			animation.FromTo(h.el.RawStyle(), widthFrame(20)),
			forwards(),
		)
		h.step(animSecond)
		anim.CommitStyles()
		anim.Cancel()
	}

	hover := h.el.RawStyle().EvaluatePseudo(style.PseudoHover)
	if hover.BackgroundOpt().Value() != hoverColor {
		t.Fatalf("hover background = %v, want %v", hover.BackgroundOpt(), hoverColor)
	}

	media := h.el.RawStyle().EvaluateMedia(geom.Size{Width: 30, Height: 10})
	if media.BackgroundOpt().Value() != mediaColor {
		t.Fatalf("media background = %v, want %v", media.BackgroundOpt(), mediaColor)
	}
}

func TestAnimateIdleElementPaysNothing(t *testing.T) {
	h := newAnimHarness(t)

	if got := len(h.el.GetAnimations()); got != 0 {
		t.Fatalf("GetAnimations() = %d, want 0", got)
	}
	h.requireAuthor()
}
