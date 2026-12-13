// Package termtest provides an ergonomic testing environment for Kite components.
// It includes a headless mock backend, event dispatchers, and fluent assertion
// helpers to verify DOM state, layout fragments, and rendered output. Keyboard
// dispatch uses the mounted document's listener checkpoints.
//
// Use New(t, width, height) to create an environment, and then use the provided
// helpers like Mount, Flush, and various assertion types to test UI components
// in isolation.
//
// Third-party terminal backends should run [TestBackend] in their own tests.
// Pass a factory that honors [BackendConfig] to check frame sizing, blank
// frames, clipping and cell and row operations in both display modes.
package termtest
