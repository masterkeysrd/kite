# Package animation

Package `animation` provides a generic, imperative framework for property interpolation and tweening within the Kite framework. It allows for smooth transitions of numeric values, colors, and other types over time using customizable easing functions.

<p align="center">
  <img width="1000" height="560" alt="grid_animation" src="https://github.com/user-attachments/assets/3a3430dd-2d88-4b2f-ab16-40b9a7ec8878" />
</p>

## 🚀 Key Concepts

### Animator
The core interface for any time-based animation.
```go
type Animator interface {
    // Tick updates the animation state by the given delta time.
    // Returns true if the animation has finished.
    Tick(dt time.Duration) bool
}
```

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

For style changes, animate only the properties you want to update:

```go
panel.Animate(
    style.S().Width(style.Cells(8)),
    style.S().Width(style.Cells(32)),
    animation.Options{
        Duration: time.Second,
    },
)
```

For other values, schedule an `Animator` on the document window:

```go
win := terminal.FromDocument(doc).Window()
playback := animation.Play(win, animation.Int(0, 100, time.Second, updateCount))
```

Playback requests one frame at a time. `Cancel()` prevents further ticks, and `IsDone()` reports completion or cancellation. Use `win.RequestAnimationFrame(fn)` directly for a single frame timestamp.
