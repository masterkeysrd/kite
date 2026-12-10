package gfx

// AppMenuConfig configures how a window presents its application menu. It is
// data only: renderers belong to the [AppMenu] slot, never to config.
type AppMenuConfig struct {
	// Presentation says who shows the application menu. [PresentAuto] uses
	// the OS global menu bar where the backend has one (macOS, KDE) and Kite's
	// [AppMenu] slot elsewhere; [PresentNative] insists on the OS menu bar and
	// falls back to the slot where there is none; [PresentManaged] always
	// uses the slot.
	Presentation Presentation
}
