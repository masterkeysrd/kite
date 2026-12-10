package platform

// Presentation says who handles a window-chrome slot such as the context
// menu: the OS or Kite. What a Kite-handled slot looks like is decided by a
// renderer, which never lives in configuration.
type Presentation uint8

const (
	// PresentAuto lets Traits and Caps decide. It is the zero value.
	PresentAuto Presentation = iota
	// PresentNative lets the OS draw and handle the slot.
	PresentNative
	// PresentManaged lets Kite handle the slot, drawn by a renderer or by the
	// built-in look.
	PresentManaged
)

var presentationNames = [...]string{"Auto", "Native", "Managed"}

// String returns the presentation name.
func (p Presentation) String() string {
	if int(p) < len(presentationNames) {
		return presentationNames[p]
	}
	return "Presentation(?)"
}

// Valid reports whether p is one of the defined presentations.
func (p Presentation) Valid() bool { return p <= PresentManaged }
