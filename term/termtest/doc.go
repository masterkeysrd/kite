// Package termtest drives the terminal runtime over term/backend/headless.
// Create an environment with New(t, Config{}), mount an element and flush
// before checking layout or cells. Keyboard dispatch uses the host
// loop's listener checkpoints. Supply [NewClock] in [Config.Clock] to step
// host timeouts with [Clock.Advance] followed by [Environment.Flush].
//
// [New] and [Bind] with a nil app install a single-format memory clipboard
// unless given a provider. [Environment.MemoryClipboard] returns it for
// assertions and seeding. Binding an existing app preserves its provider.
//
// Use core/dom/domtest for shared queries, state checks and event spies.
// Use term/ui/uitest to render Kitex components.
//
// Third-party terminal backends should run [TestBackend] in their own tests.
// Pass a factory that honors [BackendConfig] to check frame sizing, blank
// frames, clipping and cell and row operations in both display modes.
package termtest
