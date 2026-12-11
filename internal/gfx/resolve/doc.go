// Package resolve holds the settings rules of the GFX app: validation of a
// surface's settings, the fallbacks for features the backend cannot provide,
// and the warnings that report them.
//
// A [Resolver] is built from the [backend.Traits] of the running backend.
// [Resolver.Resolve] is a pure function of one [SurfaceSpec] that reports
// settings the operating system ignores. Capabilities belong to each window,
// so the Resolver holds none: [Resolver.ResolveFor] and [Resolver.ResolveLive]
// take the capabilities of the one surface they judge and apply the capability
// fallbacks for it, and [Resolver.ResolveUnopened] checks a surface whose
// window does not exist yet. Live setters get the same checks and fallbacks as
// creation-time settings; an invalid live value becomes a warning and is
// ignored. Warnings are deduplicated and, when debugging is on, written as
// they are recorded.
//
// [Source], [Setting] and [Warning] are the shared vocabulary of every
// resolution that follows the precedence explicit config field, then KITE_*
// environment variable, then auto-detection. This package never reads the
// process environment.
package resolve
