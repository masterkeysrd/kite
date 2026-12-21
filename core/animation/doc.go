// Package animation interpolates values on the host frame clock.
// [New] implements the Web Animations model: typed [Keyframe]
// lists, [EffectTiming] with delay, fill, iterations and direction, CSS
// easings ([CubicBezier], [Steps]) and an [Animation] with play, pause,
// reverse, finish and cancel. An Animation is a dom.EventTarget that fires
// finish and cancel events, exposes Ready and Finished promises, and is
// listed by [GetAnimations]. It advances only with the timestamps of the
// host's RequestAnimationFrame, so a stepped test clock drives it exactly.
package animation
