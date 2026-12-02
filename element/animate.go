package element

import (
	"github.com/masterkeysrd/kite/animation"
	"github.com/masterkeysrd/kite/style"
)

// Animate interpolates style properties from start to end on the element over
// opts.Duration using the document window's frame clock. Unrelated author
// styles are preserved via sparse merging, and the animation cancels
// automatically if the element disconnects from the document.
func (b *elementBase[Self]) Animate(
	from, to style.Style,
	opts animation.Options,
) *animation.Playback {
	doc := b.OwnerDocument()
	if !b.IsConnected() || doc == nil || doc.Terminal() == nil {
		return animation.Play(nil, nil)
	}

	win := doc.Terminal().Window()
	easing := opts.Easing
	if easing == nil {
		easing = animation.EaseOutQuad
	}

	from = from.WithoutRules()
	to = to.WithoutRules()

	var playback *animation.Playback
	tween := animation.NewTween(
		from,
		to,
		opts.Duration,
		easing,
		animation.InterpolateStyle,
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
