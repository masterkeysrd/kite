package element

import (
	"github.com/masterkeysrd/kite/core/animation"
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/desktop/style"
)

// Animate interpolates from one style to another without replacing unrelated
// author styles. It uses [animation.EaseOutQuad] if opts.Easing is nil.
// Playback requires a connected element and a frame scheduler. If a frame
// runs after the element is disconnected, playback is canceled.
func (b *elementBase[Self]) Animate(
	from, to style.Style,
	opts animation.Options,
) *animation.Playback {
	doc := b.OwnerDocument()
	win, ok := dom.HostAs[animation.FrameScheduler](doc)
	if !b.IsConnected() || !ok {
		return animation.Play(nil, nil)
	}

	easing := opts.Easing
	if easing == nil {
		easing = animation.EaseOutQuad
	}

	var playback *animation.Playback
	tween := animation.NewTween(
		from,
		to,
		opts.Duration,
		easing,
		style.Interpolate,
		func(frame style.Style) {
			if !b.IsConnected() {
				playback.Cancel()
				return
			}
			b.Style(b.RawStyle().Merge(frame))
		},
	)
	tween.OnComplete(opts.OnComplete)

	playback = animation.Play(win, tween)
	return playback
}
