// Package animation interpolates styles and custom values on the host frame clock.
// Elements use [Options] and [InterpolateStyle] for sparse style transitions.
// For non-style values, pass a [Tween] or another [Animator] to [Play] and
// use the returned [Playback] to cancel future ticks.
package animation
