---
title: Animation
description: Animate values and grid tracks using the engine frame clock.
---

An `animation.Tween[T]` maps elapsed time to a value between `Start` and `End`. An `EasingFunction` shapes progress, an `Interpolator[T]` computes the intermediate value, and `OnUpdate` applies each step to your UI.

## Drive tweens with the engine clock

Register an animation with `eng.RegisterAnimation(anim)`. The engine ticks every active `animation.Animator` at the start of each frame using its internal clock and automatically requests the next frame until every animation finishes—never create a manual `time.Ticker` or `SetInterval` just to drive a tween.

<div class="doc-split">
<div class="doc-split-code">

```go
func mountDocAnimation(eng *kite.Engine) {
	panel := element.Box("Loading").Style(style.S().
		Width(style.Cells(8)).
		Background(style.Hex("#0f766e")).
		Foreground(style.Hex("#f8fafc")).
		Bold(true))
	animID := 0
	replay := func() {
		animID++
		current := animID
		panel.Style(panel.RawStyle().Width(style.Cells(8)))
		grow := animation.Int(8, 32, 1200*time.Millisecond, func(width int) {
			if current == animID {
				panel.Style(panel.RawStyle().Width(style.Cells(width)))
			}
		})
		eng.RegisterAnimation(grow)
	}
	button := element.Button("Replay").Style(primaryButtonStyle).OnPress(replay)
	root := element.Box(panel, button).Style(demoContainerStyle.
		Display(style.DisplayFlex).
		FlexDirection(style.FlexColumn).
		AlignItems(style.AlignStart).
		Gap(1, 0))
	eng.Mount(root)
	replay()
}
```

</div>
<div class="doc-split-preview">

<kite-demo name="doc-animation" title="Loading" hint="Replay the 8-to-32-cell width tween."></kite-demo>

</div>
</div>

Start style updates from `panel.RawStyle()` so each tick preserves the element's other author properties instead of replacing them. `animation.Int` and `animation.Float` default to `animation.EaseOutQuad`; call `.Ease(...)` to choose a different curve:

```go
var progress float64
fade := animation.Float(0, 1, 250*time.Millisecond, func(v float64) {
	progress = v
}).Ease(animation.Linear)

eng.RegisterAnimation(fade)
```

## Color tweens, NewTween, and completion

Use `animation.NewTween` when you need to specify both an easing and an interpolator explicitly, or use `animation.Color` as shorthand for `color.Color` transitions. Chain `.OnComplete(fn)` to run a callback once after the final `OnUpdate(End)` call:

<div class="doc-split">
<div class="doc-split-code">

```go
func mountColor(eng *kite.Engine) {
	label := element.Text("Ready")
	badge := element.Box(label).Style(style.S().Background(colorAccentSoft).Padding(0, 1))
	replay := element.Button("Replay").Style(buttonStyle)
	replay.OnPress(func() {
		replay.Disabled(true)
		label.SetData("Deploying...")
		update := func(c color.Color) {
			badge.Style(badge.RawStyle().Background(c))
		}
		tint := animation.NewTween(colorAccentSoft, style.Hex("#0f766e"), 1200*time.Millisecond,
			animation.EaseInOutCubic, animation.ColorInterpolator, update,
		).OnComplete(func() {
			label.SetData("Deployment complete")
			replay.Disabled(false)
		})
		eng.RegisterAnimation(tint)
	})
	eng.Mount(element.Box(badge, replay).Style(columnStyle))
}
```

</div>
<div class="doc-split-preview">

<kite-demo name="doc-animation-color" title="Color tween" hint="Replay the deployment transition."></kite-demo>

</div>
</div>

When a tween reaches `Duration` (including a zero duration), `Tick` delivers `End` to `OnUpdate`, clears its internal references, invokes `OnComplete` once, and returns `true` so the engine unregisters it automatically. For custom timing, looping, or cancellation, implement the single-method `animation.Animator` interface (`Tick(dt time.Duration) bool`) and return `true` when the engine should stop ticking it.

## Animate grid tracks

Use `animation.InterpolateGridTracks` with `animation.NewTween` to transition CSS Grid column or row templates smoothly, applying the result via `GridTemplateColumns(tracks...)` or `GridTemplateRows(tracks...)`:

<div class="doc-split">
<div class="doc-split-code">

```go
func mountTrackTween(eng *kite.Engine) {
	from := []style.GridTrackSize{style.Cells(7), style.Fr(1)}
	to := []style.GridTrackSize{style.Cells(18), style.Fr(1)}
	sidebar := element.Box("Sidebar").Style(style.S().Background(colorAccentSoft))
	tracks := style.S().Width(style.Cells(30)).Display(style.DisplayGrid).GridTemplateColumns(from...)
	grid := element.Box(sidebar, element.Box("Content")).Style(tracks)
	toggle := element.Button("Toggle").Style(buttonStyle)
	toggle.OnPress(func() {
		toggle.Disabled(true)
		update := func(tracks []style.GridTrackSize) {
			grid.Style(grid.RawStyle().GridTemplateColumns(tracks...))
		}
		tween := animation.NewTween(from, to, 1000*time.Millisecond,
			animation.EaseOutQuad, animation.InterpolateGridTracks, update,
		).OnComplete(func() {
			from, to = to, from
			toggle.Disabled(false)
		})
		eng.RegisterAnimation(tween)
	})
	eng.Mount(element.Box(grid, toggle).Style(columnStyle))
}
```

</div>
<div class="doc-split-preview">

<kite-demo name="doc-animation-grid" title="Animated tracks" hint="Toggle the sidebar width."></kite-demo>

</div>
</div>

For each track index, matching numeric kinds (`style.KindCells`, `style.KindPercent`, `style.KindFr`) interpolate smoothly. Differing track kinds (such as `style.Auto` to `style.Fr(1)`) or tracks present in only one slice snap at `progress >= 0.5`.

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
| `animation.InterpolateGridTracks` | `Interpolator[[]style.GridTrackSize]` | Interpolates matching numeric grid tracks; snaps mismatched kinds or lengths at `0.5` |
