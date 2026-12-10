// Package platform defines the port-neutral contracts shared between the GFX
// engine, backend selection (see platform/host), and the native windowing
// backends: window and app interfaces, optional capability targets, Traits,
// and Caps. Call all window methods except Wake on the main UI thread, and
// keep that thread through Run.
package platform
