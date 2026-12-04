---
title: Animation
description: Animate values and grid tracks using the engine frame clock.
---

## Animate element styles

Pass two sparse styles to `el.Animate(from, to, animation.Options{Duration: time.Second})`. Only the animated properties are merged into the current author style on each frame. Matching dimensions, colors, spacing and grid tracks interpolate; discrete properties and mismatched units switch halfway through eased progress.

For an entrance animation, register `panel.OnConnect(replay)` before mounting. The panel can call `Animate` from that callback without an engine reference, and the same callback can power a Replay button.

<kite-example name="doc-animation" title="Loading" hint="Replay the 8-to-32-cell width tween."></kite-example>

Easing defaults to `animation.EaseOutQuad`. Set `Options.Easing` to change the curve or `Options.OnComplete` to run code after the final update. Keep the returned playback and call `Cancel()` before replaying. Cancellation leaves the last applied style in place and skips completion. A disconnected element stops updating on its next tick.

<kite-example name="doc-animation-color" title="Color tween" hint="Replay the deployment transition."></kite-example>

<kite-example name="doc-animation-grid" title="Animated tracks" hint="Toggle the sidebar width."></kite-example>

## Drive a custom value or schedule a single frame

For a counter or scroll position, pass a tween to `animation.Play`. Its first tick has zero elapsed time; subsequent ticks use the window's frame timestamps. A custom `animation.Animator` can return `true` from `Tick` to finish.

```go
win := terminal.FromDocument(doc).Window()
tween := animation.Int(0, 100, time.Second, func(y int) {
    panel.ScrollTo(0, y)
})
playback := animation.Play(win, tween)
```

For a one-shot callback, use `cancel := win.RequestAnimationFrame(func(now time.Time) { ... })`. Call `cancel()` before execution to skip it. All callbacks in a frame receive the same timestamp; requesting another frame inside a callback schedules it for the next frame.

## Built-in easings and interpolators

| Symbol | Kind | Behavior |
| --- | --- | --- |
| `animation.Linear` | `EasingFunction` | Constant speed (`t`) |
| `animation.EaseInQuad` | `EasingFunction` | Accelerates from zero velocity (`t * t`) |
| `animation.EaseOutQuad` | `EasingFunction` | Decelerates to zero velocity; default for `Int`, `Float`, `Color` |
| `animation.EaseInOutCubic` | `EasingFunction` | Softens both acceleration and deceleration |
| `animation.IntInterpolator` | `Interpolator[int]` | Linearly interpolates `int` values (shorthand: `animation.Int`) |
| `animation.FloatInterpolator` | `Interpolator[float64]` | Linearly interpolates `float64` values (shorthand: `animation.Float`) |
| `animation.ColorInterpolator` | `Interpolator[color.Color]` | Interpolates alpha-premultiplied RGBA64 channels (shorthand: `animation.Color`) |
| `style.Interpolate` / `style.InterpolateGridTracks` | Style interpolators | Blend sparse `style.Style` values and matching numeric grid tracks (snapping discrete/mismatched kinds at `0.5`) |
