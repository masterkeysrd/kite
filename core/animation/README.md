# Package animation

Package `animation` provides a generic, imperative framework for property interpolation and tweening within the Kite framework. It allows for smooth transitions of numeric values, colors, and other types over time using customizable easing functions. The package is port-neutral: it drives the Terminal and GFX ports alike, and only the style package you animate with differs.

## 🚀 Key Concepts

### Animation
`animation.New(host, animation.KeyframeEffect[S]{...})` creates and plays a W3C Web Animations `Animation` over typed `Keyframe[S]` stops, with `EffectTiming` (delay, fill, iterations, direction, easing), play/pause/reverse/finish/cancel, finish and cancel events, and `Ready`/`Finished` promises.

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

For style changes, call `el.Animate(animation.FromTo(from, to), animation.KeyframeOptions{...})` on an element; each port animates its own `Style` (terminal cells or GFX logical pixels). See the [animation example](../../examples/term/animation/).

For other values, animate a typed value with `animation.New` and apply it in `Apply`. Both ports' hosts satisfy `animation.FrameScheduler`; pass the document's `dom.Host`:

```go
func countUp(host dom.Host, update func(int)) *animation.Animation {
    return animation.New(host, animation.KeyframeEffect[int]{
        Keyframes:   animation.FromTo(0, 100),
        Interpolate: animation.IntInterpolator,
        Apply:       update,
        Options: animation.KeyframeOptions{
            EffectTiming: animation.EffectTiming{Duration: time.Second},
        },
    })
}
```

Call `Cancel()` on the returned `Animation` to stop it; `Finished()` settles on completion.

## Examples

- [`examples/term/animation`](../../examples/term/animation/): style animation (`go run ./examples/term/animation`).

## Learn more

- [Animation guide](../../docs/core/animation.md)
