package style

import (
	"time"

	"github.com/masterkeysrd/kite/core/animation"
)

// AnimationDirection controls how a repeating style animation traverses [0, 1].
type AnimationDirection uint8

const (
	// AnimationNormal runs from From to To and restarts at From each cycle.
	AnimationNormal AnimationDirection = iota
	// AnimationAlternate runs From -> To -> From (ping-pong) across cycles.
	AnimationAlternate
)

// Animation describes a declarative paint-only style animation evaluated by the
// painter only while the element is visible inside the active clip rect.
// Offscreen elements are skipped automatically with zero CPU overhead.
type Animation struct {
	// From and To define the paint-only properties (Transform, Opacity, Color,
	// Background, Border color/radius, BoxShadow, Outline) blended across Duration.
	From, To  Style
	Duration  time.Duration
	Ease      animation.EasingFunction `json:"-"`
	Direction AnimationDirection
	Infinite  bool
}

// Progress returns the eased interpolation factor in [0, 1] for elapsed time and
// reports whether the animation needs further frames.
func (a *Animation) Progress(elapsed time.Duration) (t float64, active bool) {
	if a == nil || a.Duration <= 0 {
		return 1, false
	}
	if elapsed < 0 {
		elapsed = 0
	}
	var raw float64
	if a.Infinite {
		active = true
		switch a.Direction {
		case AnimationAlternate:
			cycle := 2 * a.Duration
			pos := float64(elapsed%cycle) / float64(a.Duration)
			if pos > 1 {
				pos = 2 - pos
			}
			raw = pos
		default:
			raw = float64(elapsed%a.Duration) / float64(a.Duration)
		}
	} else if elapsed >= a.Duration {
		raw = 1
		active = false
	} else {
		raw = float64(elapsed) / float64(a.Duration)
		active = true
	}
	if a.Ease != nil {
		return a.Ease(raw), active
	}
	return raw, active
}

// ApplyPaint overlays the animation's paint-only properties at progress t onto
// base without affecting layout.
func (a *Animation) ApplyPaint(base Computed, t float64) Computed {
	if a == nil {
		return base
	}
	if a.From.effects != nil || a.To.effects != nil {
		a.applyEffects(&base, t)
	}

	vis := a.From.visual.set | a.To.visual.set

	if vis&visualOpacity != 0 {
		fromO, toO := base.Opacity, base.Opacity
		if a.From.visual.set&visualOpacity != 0 {
			fromO = a.From.visual.opacity
		}
		if a.To.visual.set&visualOpacity != 0 {
			toO = a.To.visual.opacity
		}
		base.Opacity = scalar(fromO, toO, t)
	}

	if vis&visualColor != 0 {
		fromC, toC := base.Color, base.Color
		if a.From.visual.set&visualColor != 0 {
			fromC = a.From.visual.color
		}
		if a.To.visual.set&visualColor != 0 {
			toC = a.To.visual.color
		}
		base.Color = tint(fromC, toC, t)
	}

	if vis&visualBackground != 0 {
		fromB, toB := base.Background, base.Background
		if a.From.visual.set&visualBackground != 0 {
			fromB = a.From.visual.background
		}
		if a.To.visual.set&visualBackground != 0 {
			toB = a.To.visual.background
		}
		base.Background = tint(fromB, toB, t)
	}

	if vis&visualBorder != 0 {
		fromB, toB := base.Border, base.Border
		if a.From.visual.set&visualBorder != 0 {
			fromB = a.From.visual.border
		}
		if a.To.visual.set&visualBorder != 0 {
			toB = a.To.visual.border
		}
		base.Border.Color = tint(fromB.Color, toB.Color, t)
		base.Border.Radius = radii(fromB.Radius, toB.Radius, t)
	}

	return base
}

func (a *Animation) applyEffects(base *Computed, t float64) {
	var fromSet, toSet uint8
	if a.From.effects != nil {
		fromSet = a.From.effects.set
	}
	if a.To.effects != nil {
		toSet = a.To.effects.set
	}

	both := fromSet | toSet
	if both&effectsTransform != 0 {
		fromT, toT := base.Transform, base.Transform
		if fromSet&effectsTransform != 0 {
			fromT = a.From.effects.transform
		}
		if toSet&effectsTransform != 0 {
			toT = a.To.effects.transform
		}
		base.Transform = transform(fromT, toT, t)
	}

	if both&effectsBoxShadow != 0 {
		fromS, toS := base.BoxShadow, base.BoxShadow
		if fromSet&effectsBoxShadow != 0 {
			fromS = a.From.effects.boxShadow
		}
		if toSet&effectsBoxShadow != 0 {
			toS = a.To.effects.boxShadow
		}
		base.BoxShadow = shadow(fromS, toS, t)
	}

	if both&effectsOutline != 0 {
		fromO, toO := base.Outline, base.Outline
		if fromSet&effectsOutline != 0 {
			fromO = a.From.effects.outline
		}
		if toSet&effectsOutline != 0 {
			toO = a.To.effects.outline
		}
		base.Outline = outline(fromO, toO, t)
	}
}
