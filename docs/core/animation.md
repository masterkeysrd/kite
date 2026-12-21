---
title: Animation
description: Animate values and styles on the terminal and GFX ports using the engine frame clock.
---

Animation is shared by the terminal and GFX ports. `core/animation` supplies the Web Animations model (`animation.New`), easings and interpolators. Each port supplies its own style package, so the style you animate and the units differ; live previews below offer both **Terminal** and **GFX** tabs.

## Animate element styles

Call `el.Animate(keyframes, animation.KeyframeOptions{...})`, which follows the Web Animations API `Element.animate`. `animation.FromTo(from, to)` builds two keyframes; `animation.At(offset, style)` and `animation.Key(style)` add more stops with explicit or evenly spaced offsets. Timing lives in `KeyframeOptions.EffectTiming` (`Duration`, `Delay`, `Fill`, `Iterations`, `Direction`, `Easing`). The returned `*animation.Animation` has `Play`, `Pause`, `Reverse`, `Finish`, `Cancel`, `SetPlaybackRate`, `CommitStyles`, `Ready()` and `Finished()`, and fires `finish` and `cancel` events. `el.GetAnimations()` lists the running, paused or filling animations of the element.

Animated styles are a layer over the author style, never written into it. Concurrent animations on different properties compose in creation order, `el.Style(...)` calls keep working while they run, and cancelling, disconnecting or finishing without a fill restores the author style. Use `FillForwards` to hold the last frame, and `CommitStyles()` to write the current animated style into the author style. Matching dimensions, colors, and spacing interpolate on both ports; discrete properties and mismatched units switch halfway through eased progress. The element must be connected to a running engine, or the animation stays idle.

<kite-platforms>

<kite-platform label="Terminal"></kite-platform>

Import `term/style`. Lengths are in cells, and grid tracks also interpolate.

```go
panel.Animate(
	animation.FromTo(
		style.S().Width(style.Cells(8)),
		style.S().Width(style.Cells(32)),
	),
	animation.KeyframeOptions{
		EffectTiming: animation.EffectTiming{
			Duration: time.Second,
			Easing:   animation.EaseOutQuad,
			Fill:     animation.FillForwards,
		},
	},
)
```

For an entrance animation, register `panel.OnConnect(replay)` before mounting. The panel can call `Animate` from that callback without an engine reference, and the same callback can power a Replay button.

<kite-platform label="GFX"></kite-platform>

Import `gfx/style`. Lengths are in pixels. Width, height, min and max sizes, padding, margin, colors, borders, shadows, font size, and opacity interpolate; grid tracks do not (see below).

```go
panel.Animate(
	animation.FromTo(
		style.S().Width(style.Px(120)).Opacity(0),
		style.S().Width(style.Px(480)).Opacity(1),
	),
	animation.KeyframeOptions{
		EffectTiming: animation.EffectTiming{
			Duration: 300 * time.Millisecond,
			Fill:     animation.FillForwards,
		},
	},
)
```

GFX elements have no `OnConnect`. Start the animation from an effect or event handler after the element is mounted.

</kite-platforms>

<kite-platforms>

<kite-platform label="Terminal"></kite-platform>

<kite-example name="doc-animation" title="Loading" hint="Replay the 8-to-32-cell width tween."></kite-example>

<kite-platform label="GFX"></kite-platform>

<kite-example port="gfx" name="doc-animation" title="Loading" hint="Replay the 28%-to-100% width tween."></kite-example>

</kite-platforms>

Easing defaults to linear. Set `EffectTiming.Easing` (or a keyframe's `Easing` for one segment) to change the curve, and listen for `event.EventFinish` or await `Finished()` to run code after the final update. Keep the returned animation and call `Cancel()` before replaying; cancelling restores the author style and rejects `Finished()` with `dom.AbortError`. A disconnected element cancels its animations on the next tick.

The two previews below show a color tween and animated grid tracks. On GFX, `style.Interpolate` doesn't blend grid tracks, so the GFX tab animates a number with `animation.New` and `animation.FloatInterpolator` and rebuilds the tracks in `Apply`.

<kite-platforms>

<kite-platform label="Terminal"></kite-platform>

<kite-example name="doc-animation-color" title="Color tween" hint="Replay the deployment transition."></kite-example>

<kite-platform label="GFX"></kite-platform>

<kite-example port="gfx" name="doc-animation-color" title="Color tween" hint="Replay the deployment transition."></kite-example>

</kite-platforms>

<kite-platforms>

<kite-platform label="Terminal"></kite-platform>

<kite-example name="doc-animation-grid" title="Animated tracks" hint="Toggle the sidebar width."></kite-example>

<kite-platform label="GFX"></kite-platform>

<kite-example port="gfx" name="doc-animation-grid" title="Animated tracks" hint="Toggle the sidebar width."></kite-example>

</kite-platforms>

## Drive a custom value or schedule a single frame

For a counter or scroll position, call `animation.New(host, animation.KeyframeEffect[S]{...})` with the document's host.
Look it up during setup or on the document loop. `Keyframes` holds the stops, `Interpolate` blends two of them
and `Apply` receives each sampled value; `Options` carries the timing. The animation is the same
`*animation.Animation` that `el.Animate` returns, so it can be paused, reversed or cancelled. This works on both ports:

```go
win := panel.OwnerDocument().Host()
if win == nil {
    return
}
anim := animation.New(win, animation.KeyframeEffect[float64]{
    Target:      panel,
    Keyframes:   animation.FromTo(0.0, 100.0),
    Interpolate: animation.FloatInterpolator,
    Apply: func(y float64) {
        panel.ScrollTo(0, float32(y))
    },
    Options: animation.KeyframeOptions{
        EffectTiming: animation.EffectTiming{
            Duration: time.Second,
            Fill:     animation.FillForwards,
        },
    },
})
```

For a one-shot callback, use `cancel := win.RequestAnimationFrame(func(now time.Time) { ... })`. Call `cancel()` before execution to skip it. All callbacks in a frame receive the same timestamp; requesting another frame inside a callback schedules it for the next frame.

## Built-in easings and interpolators

| Symbol | Kind | Behavior |
| --- | --- | --- |
| `animation.Linear` | `EasingFunction` | Constant speed (`t`) |
| `animation.EaseInQuad` | `EasingFunction` | Accelerates from zero velocity (`t * t`) |
| `animation.EaseOutQuad` | `EasingFunction` | Decelerates to zero velocity |
| `animation.EaseInOutCubic` | `EasingFunction` | Softens both acceleration and deceleration |
| `animation.IntInterpolator` | `Interpolator[int]` | Linearly interpolates `int` values |
| `animation.FloatInterpolator` | `Interpolator[float64]` | Linearly interpolates `float64` values |
| `animation.ColorInterpolator` | `Interpolator[color.Color]` | Interpolates alpha-premultiplied RGBA64 channels |
| `style.Interpolate` | Style interpolator in `term/style` and `gfx/style` | Blends sparse `style.Style` values, snapping discrete or mismatched kinds at `0.5` |
| `style.InterpolateGridTracks` | Style interpolator in `term/style` only | Blends matching numeric grid tracks |
