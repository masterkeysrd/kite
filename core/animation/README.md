# Package animation

Package `animation` provides a generic, imperative framework for property interpolation and tweening within the Kite framework. It allows for smooth transitions of numeric values, colors, and other types over time using customizable easing functions. The package is port-neutral: it drives the Terminal and GFX ports alike, and only the style package you animate with differs.

## 🚀 Key Concepts

### Animator
The core interface for any time-based animation: `Tick(dt time.Duration) bool` advances the animation and reports whether it has finished.

### Tween
A `Tween[T]` is a concrete implementation of `Animator` that interpolates a value of type `T` from a `Start` value to an `End` value over a specific `Duration`.

### Easing Functions
Easing functions control the rate of change of a parameter over time. The package includes several common easing functions:
- `Linear`
- `EaseInQuad`
- `EaseOutQuad`
- `EaseInOutCubic`

### Interpolators
Interpolators define how to calculate a value between two points given a progress value (`0.0` to `1.0`).
- `FloatInterpolator`: For `float64` values.
- `IntInterpolator`: For `int` values.
- `ColorInterpolator`: For `image/color.Color` (handles alpha-premultiplied RGBA).

## 🛠 Usage Example

For style changes, call `el.Animate(from, to, animation.Options{Duration: time.Second})` on an element; each port animates its own `Style` (terminal cells or GFX logical pixels). See the [animation example](../../examples/term/animation/).

For other values, schedule an `Animator` on a frame clock. Both ports' engines satisfy `animation.FrameScheduler` (the terminal engine is `*term.Engine`; a GFX window's is `w.Engine()`):

```go
// countUp runs on any port: both engines satisfy animation.FrameScheduler.
func countUp(win animation.FrameScheduler, update func(int)) *animation.Playback {
    return animation.Play(win, animation.Int(0, 100, time.Second, update))
}
```

Playback requests one frame at a time. `Cancel()` prevents further ticks, and `IsDone()` reports completion or cancellation. Use `win.RequestAnimationFrame(fn)` directly for a single frame timestamp.

## Examples

- [`examples/term/animation`](../../examples/term/animation/): tweens and style animation (`go run ./examples/term/animation`).

## Learn more

- [Animation guide](../../docs/core/animation.md)
