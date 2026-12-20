package osdrive

import (
	"image"
	"strconv"
	"strings"
)

// Pure AT-SPI2 mapping helpers. They carry no Linux imports so every platform
// exercises them in tests.

// AtspiStateType values from atspi-constants.h.
const (
	atspiStateEditable  = 7
	atspiStateEnabled   = 8
	atspiStateFocused   = 12
	atspiStateSensitive = 24
)

const (
	atspiRegistryBus  = "org.a11y.atspi.Registry"
	atspiRegistryPath = "/org/a11y/atspi/accessible/root"
	atspiNullPath     = "/org/a11y/atspi/null" // Reference to no object.
	atspiCoordScreen  = 0                      // ATSPI_COORD_TYPE_SCREEN
	atspiFirstHandle  = 1                      // Walker handles start above zero.

	atspiAccessible = "org.a11y.atspi.Accessible"
	atspiComponent  = "org.a11y.atspi.Component"
	atspiAction     = "org.a11y.atspi.Action"
	atspiText       = "org.a11y.atspi.Text"
	atspiValue      = "org.a11y.atspi.Value"

	atspiPasswordRole = "password text"
	atspiUnknownRole  = "unknown"
	atspiMaxValue     = 1 << 16 // Bound text copied from one control.
)

// atspiPassiveRoles never carry an enabled or sensitive state in many
// toolkits, so their absence must not read as disabled.
var atspiPassiveRoles = map[string]bool{
	"application":      true,
	"frame":            true,
	"window":           true,
	"dialog":           true,
	"alert":            true,
	"panel":            true,
	"filler":           true,
	"scroll pane":      true,
	"viewport":         true,
	"split pane":       true,
	"layered pane":     true,
	"root pane":        true,
	"glass pane":       true,
	"internal frame":   true,
	"tool bar":         true,
	"menu bar":         true,
	"status bar":       true,
	"label":            true,
	"static":           true,
	"image":            true,
	"separator":        true,
	"section":          true,
	"document frame":   true,
	"document web":     true,
	"heading":          true,
	"paragraph":        true,
	"table":            true,
	"tree table":       true,
	"list":             true,
	"tree":             true,
	"table row":        true,
	"table cell":       true,
	"icon":             true,
	"unknown":          true,
	"redundant object": true,
}

// atspiRef names one remote accessible: a bus name and an object path.
type atspiRef struct {
	bus  string
	path string
}

// atspiInterfaces is the set of interface names an accessible implements.
type atspiInterfaces map[string]bool

func (i atspiInterfaces) has(name string) bool { return i[name] }

// atspiHasState tests one bit of the two-word state set.
func atspiHasState(states []uint32, state uint) bool {
	word := state / 32
	if word >= uint(len(states)) {
		return false
	}

	return states[word]&(1<<(state%32)) != 0
}

// atspiEnabled maps the state set to Node.Enabled. Enabled defaults to true
// when the states are unavailable. Otherwise an object is enabled when it has
// either the enabled or the sensitive state; passive containers and labels
// that carry neither are not reported as disabled.
func atspiEnabled(states []uint32, role string) bool {
	if len(states) == 0 {
		return true
	}
	if atspiHasState(states, atspiStateEnabled) || atspiHasState(states, atspiStateSensitive) {
		return true
	}

	return atspiPassiveRoles[role]
}

// atspiRole normalizes a role name such as "push button" to "pushbutton"; the
// shared walker lowercases it like roles from the other platforms.
func atspiRole(name string) string {
	name = strings.ReplaceAll(strings.TrimSpace(name), " ", "")
	if name == "" {
		return atspiUnknownRole
	}

	return name
}

// atspiSubrole marks password fields so the shared walker redacts them.
func atspiSubrole(name string) string {
	if name == atspiPasswordRole {
		return uiaSecureSubrole
	}

	return ""
}

// atspiBounds converts screen pixels to global points. Hidden objects report
// negative or empty extents and map to the zero Rect.
func atspiBounds(d desktop, x, y, width, height int32) Rect {
	if width <= 0 || height <= 0 {
		return Rect{}
	}
	pixels := image.Rect(int(x), int(y), int(x)+int(width), int(y)+int(height))

	return uiaBounds(d, pixels)
}

// atspiNull reports whether a reference points at nothing.
func atspiNull(ref atspiRef) bool {
	return ref.bus == "" || ref.path == "" || ref.path == atspiNullPath
}

// atspiRefs converts a decoded a(so) into references, dropping null ones.
func atspiRefs(value any) []atspiRef {
	items, _ := value.([]any)
	var refs []atspiRef
	for _, item := range items {
		pair, _ := item.([]any)
		if len(pair) != 2 {
			continue
		}
		bus, _ := pair[0].(string)
		objectPath, _ := pair[1].(string)
		ref := atspiRef{bus: bus, path: objectPath}
		if !atspiNull(ref) {
			refs = append(refs, ref)
		}
	}

	return refs
}

// atspiStrings converts a decoded as.
func atspiStrings(value any) []string {
	items, _ := value.([]any)
	var out []string
	for _, item := range items {
		if text, ok := item.(string); ok {
			out = append(out, text)
		}
	}

	return out
}

// atspiInterfaceSet converts a decoded as into a lookup set.
func atspiInterfaceSet(value any) atspiInterfaces {
	set := atspiInterfaces{}
	for _, name := range atspiStrings(value) {
		set[name] = true
	}

	return set
}

// atspiStates converts a decoded au.
func atspiStates(value any) []uint32 {
	items, _ := value.([]any)
	var out []uint32
	for _, item := range items {
		if word, ok := item.(uint32); ok {
			out = append(out, word)
		}
	}

	return out
}

// atspiExtents converts a decoded (iiii).
func atspiExtents(value any) (x, y, width, height int32, ok bool) {
	fields, _ := value.([]any)
	if len(fields) != 4 {
		return 0, 0, 0, 0, false
	}
	var out [4]int32
	for i, field := range fields {
		number, isNumber := field.(int32)
		if !isNumber {
			return 0, 0, 0, 0, false
		}
		out[i] = number
	}

	return out[0], out[1], out[2], out[3], true
}

// atspiActionNames converts a decoded a(sss) into action names.
func atspiActionNames(value any) []string {
	items, _ := value.([]any)
	var names []string
	for _, item := range items {
		fields, _ := item.([]any)
		if len(fields) == 0 {
			continue
		}
		if name, _ := fields[0].(string); name != "" {
			names = append(names, name)
		}
	}

	return names
}

// atspiValueText formats a text or numeric value, bounded to atspiMaxValue
// bytes on a rune boundary.
func atspiValueText(value any) string {
	var text string
	switch v := value.(type) {
	case string:
		text = v
	case float64:
		text = strconv.FormatFloat(v, 'g', -1, 64)
	case int32:
		text = strconv.FormatInt(int64(v), 10)
	}
	if len(text) > atspiMaxValue {
		text = strings.ToValidUTF8(text[:atspiMaxValue], "")
	}

	return text
}
