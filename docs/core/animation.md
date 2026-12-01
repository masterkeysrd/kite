---
title: Animation
description: Animate values and grid tracks using the engine frame clock.
---

# Animate a property

An `animation.Tween[T]` maps elapsed time to a value. Easing adjusts progress; an interpolator turns progress into a value between the endpoints. The update callback decides what that value changes.

```go
panel := element.Box("Loading")
grow := animation.Int(8, 32, 300*time.Millisecond, func(width int) {
    panel.Style(panel.RawStyle().Width(style.Cells(width)))
}).Ease(animation.EaseOutQuad)

eng.RegisterAnimation(grow)
```

Mount the panel in the document to see it. Starting from `RawStyle()` preserves the panel's other author properties. The engine advances registered animations during frames and requests another frame while any remain active; do not add a timer just to drive the tween.

Use `Linear` for constant speed, `EaseInQuad` to accelerate, `EaseOutQuad` to decelerate, or `EaseInOutCubic` to soften both ends. `NewTween` takes the endpoints, duration, easing, interpolator, and callback. `IntInterpolator`, `FloatInterpolator`, and `ColorInterpolator` handle common value types. Use `InterpolateGridTracks` for a slice of `style.GridTrackSize`: matching numeric track kinds transition smoothly; differing kinds switch at the midpoint. Apply the result with `GridTemplateColumns(tracks...)`.
