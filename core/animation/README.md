# Package animation

Package `animation` provides a generic, imperative framework for property interpolation and tweening within the Kite framework. It allows for smooth transitions of numeric values, colors, and other types over time using customizable easing functions. The package is port-neutral: it drives the Terminal and GFX ports alike, and only the style package you animate with differs.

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

For style changes, animate only the properties you want to update. Each port animates its own `Style` (terminal cells or GFX logical pixels):

```go
package main

import (
    "time"

    "github.com/masterkeysrd/kite/core/animation"
    gfxelement "github.com/masterkeysrd/kite/gfx/element"
    gfxstyle "github.com/masterkeysrd/kite/gfx/style"
    termelement "github.com/masterkeysrd/kite/term/element"
    termstyle "github.com/masterkeysrd/kite/term/style"
)

// widenTerm animates a terminal element from 8 to 32 cells.
func widenTerm(panel *termelement.BoxElement) {
    panel.Animate(
        termstyle.S().Width(termstyle.Cells(8)),
        termstyle.S().Width(termstyle.Cells(32)),
        animation.Options{Duration: time.Second},
    )
}

// widenGFX animates a GFX element from 80 to 320 logical pixels.
func widenGFX(panel *gfxelement.ViewElement) {
    panel.Animate(
        gfxstyle.S().Width(gfxstyle.Px(80)),
        gfxstyle.S().Width(gfxstyle.Px(320)),
        animation.Options{Duration: time.Second},
    )
}
```

For other values, schedule an `Animator` on a frame clock. Both ports' engines satisfy `animation.FrameScheduler` (the terminal engine is `*term.Engine`; a GFX window's is `w.Engine()`):

```go
// countUp runs on any port: both engines satisfy animation.FrameScheduler.
func countUp(win animation.FrameScheduler, update func(int)) *animation.Playback {
    return animation.Play(win, animation.Int(0, 100, time.Second, update))
}
```

Playback requests one frame at a time. `Cancel()` prevents further ticks, and `IsDone()` reports completion or cancellation. Use `win.RequestAnimationFrame(fn)` directly for a single frame timestamp.
