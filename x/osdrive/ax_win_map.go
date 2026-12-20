package osdrive

import (
	"fmt"
	"image"
	"unicode/utf16"
)

// Pure UI Automation mapping helpers. They carry no Windows imports so every
// platform exercises them in tests.

const (
	uiaControlTypeBase = 50000 // UIA_ButtonControlTypeId; later types follow densely.
	uiaCustomRole      = "Custom"
	uiaSecureSubrole   = "SecureTextField" // Matches macOS so secure() redacts values.
)

// UI Automation pattern identifiers from UIAutomationClient.h.
const (
	uiaInvokePattern         = 10000
	uiaValuePattern          = 10002
	uiaScrollPattern         = 10004
	uiaExpandCollapsePattern = 10005
	uiaSelectionItemPattern  = 10010
	uiaTogglePattern         = 10015
)

// HRESULT values that map to osdrive errors.
const (
	hresultAccessDenied      = 0x80070005 // E_ACCESSDENIED
	hresultInvalidWindow     = 0x80070578 // ERROR_INVALID_WINDOW_HANDLE
	hresultElementGone       = 0x80040201 // UIA_E_ELEMENTNOTAVAILABLE
	hresultNotEnabled        = 0x80040200 // UIA_E_ELEMENTNOTENABLED
	hresultAutomationTimeout = 0x80040405 // UIA_E_TIMEOUT
	hresultChangedMode       = 0x80010106 // RPC_E_CHANGED_MODE
)

// uiaRoles is indexed by control type minus uiaControlTypeBase.
var uiaRoles = [...]string{
	"Button",
	"Calendar",
	"CheckBox",
	"ComboBox",
	"Edit",
	"Hyperlink",
	"Image",
	"ListItem",
	"List",
	"Menu",
	"MenuBar",
	"MenuItem",
	"ProgressBar",
	"RadioButton",
	"ScrollBar",
	"Slider",
	"Spinner",
	"StatusBar",
	"Tab",
	"TabItem",
	"Text",
	"ToolBar",
	"ToolTip",
	"Tree",
	"TreeItem",
	uiaCustomRole,
	"Group",
	"Thumb",
	"DataGrid",
	"DataItem",
	"Document",
	"SplitButton",
	"Window",
	"Pane",
	"Header",
	"HeaderItem",
	"Table",
	"TitleBar",
	"Separator",
	"SemanticZoom",
	"AppBar",
}

// uiaPattern pairs a control pattern with the action name it enables.
type uiaPattern struct {
	id     int32
	action string
}

// uiaPatterns lists probed patterns in the order actions are reported.
var uiaPatterns = []uiaPattern{
	{id: uiaInvokePattern, action: "Invoke"},
	{id: uiaTogglePattern, action: "Toggle"},
	{id: uiaValuePattern, action: "SetValue"},
	{id: uiaSelectionItemPattern, action: "Select"},
	{id: uiaExpandCollapsePattern, action: "ExpandCollapse"},
	{id: uiaScrollPattern, action: "Scroll"},
}

// uiaRole names a UIA control type; unknown types report Custom.
func uiaRole(controlType int32) string {
	index := int(controlType) - uiaControlTypeBase
	if index < 0 || index >= len(uiaRoles) {
		return uiaCustomRole
	}

	return uiaRoles[index]
}

// uiaSubrole marks password fields so the shared walker redacts them.
func uiaSubrole(password bool) string {
	if password {
		return uiaSecureSubrole
	}

	return ""
}

// uiaActions names the actions of every pattern the element supports.
func uiaActions(supported func(patternID int32) bool) []string {
	var actions []string
	for _, p := range uiaPatterns {
		if supported(p.id) {
			actions = append(actions, p.action)
		}
	}

	return actions
}

// uiaBounds converts physical pixels to global points on the best-fit monitor.
func uiaBounds(d desktop, pixels image.Rectangle) Rect {
	return d.window(nativeWindow{pixels: pixels}).Bounds
}

// decodeBSTR converts the UTF-16 payload of a BSTR to a Go string.
func decodeBSTR(units []uint16) string {
	return string(utf16.Decode(units))
}

// failedHRESULT reports whether the code has the failure severity bit set.
func failedHRESULT(code uint32) bool { return int32(code) < 0 }

// hresultError maps a failing HRESULT to the package's error values.
func hresultError(operation string, code uint32) error {
	switch code {
	case hresultAccessDenied:
		return fmt.Errorf("%s: %w", operation, ErrPermission)
	case hresultInvalidWindow, hresultElementGone, hresultNotEnabled:
		return fmt.Errorf("%s: %w", operation, ErrNotFound)
	case hresultAutomationTimeout:
		return fmt.Errorf("%s: %w", operation, ErrTimeout)
	default:
		return fmt.Errorf("osdrive: %s: HRESULT %#08x", operation, code)
	}
}
