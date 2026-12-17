// Package termtest drives the terminal runtime over term/backend/headless.
// Create an environment with New(t, Config{}), mount an element and flush
// before checking layout or cells. Keyboard dispatch uses the mounted
// document's listener checkpoints.
//
// Use core/dom/domtest for shared queries, state checks and event spies.
// Use term/ui/uitest to render Kitex components.
//
// Third-party terminal backends should run [TestBackend] in their own tests.
// Pass a factory that honors [BackendConfig] to check frame sizing, blank
// frames, clipping and cell and row operations in both display modes.
package termtest
