---
title: Animation
description: Animate values and styles on the terminal and GFX ports using the engine frame clock.
---

Animation is shared by the terminal and GFX ports. `core/animation` supplies tweens, easings, and `animation.Play`. Each port supplies its own style package, so the style you animate and the units differ; live previews below offer both **Terminal** and **GFX** tabs.

## Animate element styles

Pass two sparse styles to `el.Animate(from, to, animation.Options{Duration: time.Second})`. Only the animated properties are merged into the current author style on each frame. Matching dimensions, colors, and spacing interpolate on both ports; discrete properties and mismatched units switch halfway through eased progress. The element must be connected to a running engine, or nothing plays.

<kite-platforms>

<kite-platform label="Terminal"></kite-platform>

Import `term/style`. Lengths are in cells, and grid tracks also interpolate.

```go
panel.Animate(
	style.S().Width(style.Cells(8)),
	style.S().Width(style.Cells(32)),
	animation.Options{Duration: time.Second},
)
```

For an entrance animation, register `panel.OnConnect(replay)` before mounting. The panel can call `Animate` from that callback without an engine reference, and the same callback can power a Replay button.

<kite-platform label="GFX"></kite-platform>

Import `gfx/style`. Lengths are in pixels. Width, height, min and max sizes, padding, margin, colors, borders, shadows, font size, and opacity interpolate; grid tracks do not (see below).

```go
panel.Animate(
	style.S().Width(style.Px(120)).Opacity(0),
	style.S().Width(style.Px(480)).Opacity(1),
	animation.Options{Duration: 300 * time.Millisecond},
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

Easing defaults to `animation.EaseOutQuad`. Set `Options.Easing` to change the curve or `Options.OnComplete` to run code after the final update. Keep the returned playback and call `Cancel()` before replaying. Cancellation leaves the last applied style in place and skips completion. A disconnected element stops updating on its next tick.

The two previews below show a color tween and animated grid tracks. On GFX, `style.Interpolate` doesn't blend grid tracks, so the GFX tab tweens a number with `animation.Float` and rebuilds the tracks in its update callback.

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

For a counter or scroll position, pass the document's host directly to `animation.Play`.
Look it up during setup or on the document loop. With the host in hand, you can request
or cancel a frame from any goroutine. The callback runs on the document loop.
The first tick has zero elapsed time; subsequent ticks use the host's frame timestamps.
A custom `animation.Animator` can return `true` from `Tick` to finish. This works on both ports:

```go
win := panel.OwnerDocument().Host()
if win == nil {
    return
}
tween := animation.Float(0, 100, time.Second, func(y float64) {
    panel.ScrollTo(0, float32(y))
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
| `style.Interpolate` | Style interpolator in `term/style` and `gfx/style` | Blends sparse `style.Style` values, snapping discrete or mismatched kinds at `0.5` |
| `style.InterpolateGridTracks` | Style interpolator in `term/style` only | Blends matching numeric grid tracks |
