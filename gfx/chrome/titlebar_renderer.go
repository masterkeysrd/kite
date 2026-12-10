package chrome

import (
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/geom"
)

// ControlKind names a window control.
type ControlKind uint8

// The window controls. [ControlRestore] is the maximize control of a
// maximized window; both bind to the same action and hit-test role.
const (
	// ControlNone is the zero value and stands for no control.
	ControlNone ControlKind = iota
	// ControlMinimize iconifies the window.
	ControlMinimize
	// ControlMaximize maximizes the window.
	ControlMaximize
	// ControlRestore returns a maximized window to its normal size.
	ControlRestore
	// ControlClose closes the window.
	ControlClose
)

// String names the control.
func (k ControlKind) String() string {
	switch k {
	case ControlMinimize:
		return "minimize"
	case ControlMaximize:
		return "maximize"
	case ControlRestore:
		return "restore"
	case ControlClose:
		return "close"
	}
	return "none"
}

// ControlsVisibility says whether a titlebar shows the window controls Kite
// draws. It never affects native controls.
type ControlsVisibility uint8

const (
	// ControlsAuto shows the controls whenever Kite draws them. It is the zero
	// value.
	ControlsAuto ControlsVisibility = iota
	// ControlsHidden hides them, for example for a window that only closes
	// from a menu.
	ControlsHidden
)

// Side is an edge of the titlebar, relative to the reading direction.
type Side uint8

const (
	// SideTrailing is the end edge, where Windows and Linux put the window
	// controls. It is the zero value.
	SideTrailing Side = iota
	// SideLeading is the start edge, where the macOS traffic lights sit.
	SideLeading
)

// TitleBarState is the part of a window's state a titlebar follows.
type TitleBarState struct {
	// Focused reports that the window has keyboard focus. Titlebars dim
	// while it is false.
	Focused bool
	// Maximized reports that the window is maximized.
	Maximized bool
}

// TitleBarRenderer draws the bar frame of a titlebar: it arranges the title
// and the content slots and leaves room for the window controls. The controls
// themselves come from a [WindowControlsRenderer]. Embed
// [DefaultTitleBarRenderer] and override only the methods that should differ.
type TitleBarRenderer interface {
	// CreateTitleBar builds the bar.
	CreateTitleBar(p TitleBarFaceProps) dom.Element
	// UpdateTitleBar refreshes the bar after its props changed.
	UpdateTitleBar(el dom.Element, p TitleBarFaceProps)
}

// TitleBarFaceProps describes a titlebar to a [TitleBarRenderer].
type TitleBarFaceProps struct {
	// Title is the window title. Renderers show it where Center is nil.
	Title string
	// Leading, Center and Trailing are the content slots, nil when empty.
	Leading, Center, Trailing dom.Element
	// Controls is the rendered window controls group. It is nil when the OS
	// draws the controls or the controls are hidden.
	Controls dom.Element
	// ControlsSide is the edge the controls, drawn or native, sit on.
	ControlsSide Side
	// SafeInset is the part of the bar the native controls cover, such as
	// the traffic lights; renderers keep content out of it.
	SafeInset geom.Edges
	// State is the window state the bar follows.
	State TitleBarState
	// Regions marks drag regions and binds controls the renderer builds
	// itself.
	Regions *TitleBarRegions
	// Env is the environment of the window showing the bar.
	Env MenuEnv
}

// WindowControlsRenderer draws the window controls Kite owns. It is called
// only when the controls resolve to Managed: never while the OS draws them.
// Embed [DefaultWindowControlsRenderer] and override only the methods that
// should differ: its CreateControls builds every control through
// [WindowControlsProps.Controller], so overriding only CreateControl restyles
// the controls of the default group.
type WindowControlsRenderer interface {
	// CreateControls builds the group holding the controls.
	CreateControls(p WindowControlsProps) dom.Element
	// UpdateControls refreshes the group after the window state changed.
	UpdateControls(el dom.Element, p WindowControlsProps)
	// CreateControl builds one control.
	CreateControl(p WindowControlProps) dom.Element
	// UpdateControl restyles one control after its state changed.
	UpdateControl(el dom.Element, p WindowControlProps)
}

// WindowControlsProps describes the controls group to a
// [WindowControlsRenderer].
type WindowControlsProps struct {
	// State is the window state the controls follow.
	State TitleBarState
	// Env is the environment of the window showing the controls.
	Env MenuEnv
	// Controller builds and binds the controls.
	Controller ControlsController
}

// WindowControlProps describes one control to a [WindowControlsRenderer].
type WindowControlProps struct {
	// Kind is the control: minimize, maximize or restore, or close.
	Kind ControlKind
	// State is the window state the control follows.
	State TitleBarState
	// Hovered reports that the pointer is over the control.
	Hovered bool
	// Env is the environment of the window showing the control.
	Env MenuEnv
	// Controller drives the controls group the control belongs to.
	Controller ControlsController
}

// ControlsController is the handle a renderer gets for one controls group. It
// builds and binds controls through the renderer the app passed, so overrides
// take effect even when a default method does the building.
type ControlsController interface {
	// Kinds returns the controls of the group in order for the current window
	// state: minimize, then maximize or restore, then close.
	Kinds() []ControlKind
	// CreateControl builds the control of kind through the outer renderer and
	// binds it.
	CreateControl(kind ControlKind) dom.Element
	// UpdateControls restyles every control built by CreateControl through the
	// outer renderer.
	UpdateControls()
	// BindControl wires click handling, the hit-test role and the drag opt-out
	// of el for kind. Renderers that build controls themselves call it for
	// every control.
	BindControl(el dom.Element, kind ControlKind)
}
