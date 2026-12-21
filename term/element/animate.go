package element

import (
	"slices"

	"github.com/masterkeysrd/kite/core/animation"
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/term/style"
)

// animLayer is the style one running animation contributes on top of the
// author style. Layers never write the author style, so canceling an
// animation restores it exactly.
type animLayer struct {
	style style.Style
	next  *animLayer
}

// Animate plays keyframes on the element like Element.animate in the Web
// Animations API and returns the running animation. Keyframe styles overlay
// the author style without replacing unrelated properties, and several
// animations on the same element compose in creation order. Conditional
// rules (pseudo-state and media) in keyframe styles are ignored. Canceling
// the animation, disconnecting the element, or finishing without a fill
// restores the author style; [animation.Animation.CommitStyles] writes the
// animated style into it. Without a connected element and a frame scheduler
// the animation stays idle.
func (b *elementBase[Self]) Animate(
	keyframes []animation.Keyframe[style.Style],
	opts animation.KeyframeOptions,
) *animation.Animation {
	var host dom.Host
	if doc := b.OwnerDocument(); doc != nil {
		host = doc.Host()
	}

	layer := &animLayer{}

	return animation.New(host, animation.KeyframeEffect[style.Style]{
		Target:      b.element(),
		Keyframes:   withoutRules(keyframes),
		Interpolate: style.Interpolate,
		Apply:       func(frame style.Style) { b.applyAnimLayer(layer, frame) },
		Commit:      b.commitAnimStyle,
		Clear:       func() { b.clearAnimLayer(layer) },
		Options:     opts,
	})
}

// GetAnimations returns the animations of the element that are running,
// paused or filling, in creation order.
func (b *elementBase[Self]) GetAnimations() []*animation.Animation {
	return animation.GetElementAnimations(b.element())
}

// element returns the concrete element as a [dom.Element], or nil.
func (b *elementBase[Self]) element() dom.Element {
	el, _ := any(b.self).(dom.Element)

	return el
}

// applyAnimLayer stores frame as the output of layer and restyles.
func (b *elementBase[Self]) applyAnimLayer(layer *animLayer, frame style.Style) {
	layer.style = frame.WithoutRules()

	if b.animHead == nil {
		b.animHead = layer
	} else {
		cur := b.animHead
		for cur != layer && cur.next != nil {
			cur = cur.next
		}
		if cur != layer {
			cur.next = layer
		}
	}

	b.markDirtyStyle()
}

// clearAnimLayer removes the output of layer and restyles.
func (b *elementBase[Self]) clearAnimLayer(layer *animLayer) {
	if b.animHead == nil {
		return
	}

	if b.animHead == layer {
		b.animHead = layer.next
		layer.next = nil
		b.markDirtyStyle()

		return
	}

	prev := b.animHead
	for prev.next != nil && prev.next != layer {
		prev = prev.next
	}
	if prev.next != layer {
		return
	}

	prev.next = layer.next
	layer.next = nil
	b.markDirtyStyle()
}

// commitAnimStyle writes frame into the author style.
func (b *elementBase[Self]) commitAnimStyle(frame style.Style) {
	b.rawStyle = b.rawStyle.Merge(frame.WithoutRules())
	b.markDirtyStyle()
}

// animatedStyle overlays the active animation layers on the author style.
func (b *elementBase[Self]) animatedStyle() style.Style {
	merged := b.rawStyle
	for layer := b.animHead; layer != nil; layer = layer.next {
		merged = merged.Merge(layer.style)
	}

	return merged
}

// withoutRules copies keyframes with their conditional rules removed, so
// merging a frame never duplicates the rules of the author style.
func withoutRules(keyframes []animation.Keyframe[style.Style]) []animation.Keyframe[style.Style] {
	out := slices.Clone(keyframes)
	for i := range out {
		out[i].Style = out[i].Style.WithoutRules()
	}

	return out
}
