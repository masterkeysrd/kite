package atspi

import (
	"errors"
	"hash/fnv"
	"image"
	"strconv"
	"strings"

	"github.com/masterkeysrd/kite/x/osdrive/internal/dbus"
)

// AtspiStateType values from atspi-constants.h.
const (
	stateEditable  = 7
	stateEnabled   = 8
	stateFocused   = 12
	stateSensitive = 24
	stateActive    = 1
	stateShowing   = 25
)

const (
	registryBus  = "org.a11y.atspi.Registry"
	registryPath = "/org/a11y/atspi/accessible/root"
	nullPath     = "/org/a11y/atspi/null" // Reference to no object.
	coordScreen  = 0                      // ATSPI_COORD_TYPE_SCREEN
	firstHandle  = 1                      // Walker handles start above zero.

	ifaceAccessible = "org.a11y.atspi.Accessible"
	ifaceComponent  = "org.a11y.atspi.Component"
	ifaceAction     = "org.a11y.atspi.Action"
	ifaceText       = "org.a11y.atspi.Text"
	ifaceValue      = "org.a11y.atspi.Value"

	passwordRole = "password text"
	unknownRole  = "unknown"
	maxValue     = 1 << 16 // Bound text copied from one control.
)

// passiveRoles never carry an enabled or sensitive state in many
// toolkits, so their absence must not read as disabled.
var passiveRoles = map[string]bool{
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

// Ref names one remote accessible: a bus name and an object path.
type Ref struct {
	Bus  string
	Path string
}

// interfaceSet is the set of interface names an accessible implements.
type interfaceSet map[string]bool

func (i interfaceSet) has(name string) bool { return i[name] }

// ErrNotFound reports that no matching accessible exists.
var ErrNotFound = errors.New("osdrive: not found")

// App identifies the process and name behind an accessibility application.
type App struct {
	PID  int
	Name string
}

// Frame is one top-level window found on the accessibility bus.
type Frame struct {
	Ref     Ref
	Owner   App
	Title   string
	Pixels  image.Rectangle
	Active  bool
	Showing bool
}

// Candidate is a top-level frame of one process, before it is matched to a
// live window.
type Candidate struct {
	Ref    Ref
	Title  string
	Pixels image.Rectangle
}

// Node is one accessible copied from the bus. Pixels are screen pixels and
// empty for objects without extents.
type Node struct {
	Role        string
	Secure      bool
	Enabled     bool
	Focused     bool
	Title       string
	Description string
	Value       string
	Pixels      image.Rectangle
	Actions     []string
}

// Reader walks accessibility trees over one D-Bus connection. Handles are
// indexes into refs, so no integer is ever converted back to a pointer.
// Remote errors leave an attribute empty; a transport failure or timeout is
// sticky and reported by Err.
type Reader struct {
	conn *dbus.Conn
	refs map[uintptr]Ref
	next uintptr
	pids map[string]int
}

// NewReader returns a reader for the accessibility bus connection conn.
func NewReader(conn *dbus.Conn) *Reader {
	return &Reader{
		conn: conn,
		refs: map[uintptr]Ref{},
		next: firstHandle,
		pids: map[string]int{},
	}
}

// Err returns the sticky transport failure of the connection, if any.
func (r *Reader) Err() error { return r.conn.Failure() }

// Adopt registers ref and returns the handle that Node accepts.
func (r *Reader) Adopt(ref Ref) uintptr {
	id := r.next
	r.next++
	r.refs[id] = ref

	return id
}

// Candidates lists the frames of every application owned by process pid.
func (r *Reader) Candidates(pid int) ([]Candidate, error) {
	registry := Ref{Bus: registryBus, Path: registryPath}
	var out []Candidate
	for _, app := range r.children(registry) {
		if r.processID(app.Bus) != pid {
			continue
		}
		for _, frame := range r.children(app) {
			out = append(out, r.candidate(frame))
		}
	}
	if err := r.Err(); err != nil {
		return nil, err
	}

	return out, nil
}

// Node copies one accessible and feeds its children to visit in order.
func (r *Reader) Node(id uintptr, visit func(uintptr) bool) Node {
	ref, ok := r.refs[id]
	if !ok {
		return Node{}
	}

	n := r.attributes(ref)
	for _, child := range r.children(ref) {
		childID := r.Adopt(child)
		more := visit(childID)
		delete(r.refs, childID)
		if !more {
			break
		}
	}

	return n
}

// ListFrames returns the top-level frames of every application on the bus.
// Transport failures are sticky on conn and reported as the error.
func ListFrames(conn *dbus.Conn) ([]Frame, error) {
	r := NewReader(conn)
	registry := Ref{Bus: registryBus, Path: registryPath}

	var frames []Frame
	for _, app := range r.children(registry) {
		owner := r.application(app)
		for _, ref := range r.children(app) {
			frames = append(frames, r.frame(ref, owner))
		}
	}
	if err := r.Err(); err != nil {
		return nil, err
	}

	return frames, nil
}

// ActiveApp returns the application owning the frame in the ACTIVE state, or
// ErrNotFound. It reads states only, so guards stay cheap.
func ActiveApp(conn *dbus.Conn) (App, error) {
	r := NewReader(conn)
	registry := Ref{Bus: registryBus, Path: registryPath}
	for _, app := range r.children(registry) {
		for _, ref := range r.children(app) {
			states := r.states(ref)
			if hasState(states, stateActive) {
				return r.verifiedApplication(app)
			}
		}
	}
	if err := r.Err(); err != nil {
		return App{}, err
	}

	return App{}, ErrNotFound
}

// WindowID derives a stable non-zero window ID from the frame's bus name and
// object path, so refreshes find the same frame again.
func (r Ref) WindowID() uint32 {
	h := fnv.New32a()
	h.Write([]byte(r.Bus))
	h.Write([]byte{0})
	h.Write([]byte(r.Path))
	if id := h.Sum32(); id != 0 {
		return id
	}

	return 1
}

func (r *Reader) candidate(frame Ref) Candidate {
	title, _ := r.property(frame, ifaceAccessible, "Name").(string)

	return Candidate{Ref: frame, Title: title, Pixels: r.pixels(frame)}
}

// application identifies the process and name behind an accessibility app.
func (r *Reader) application(app Ref) App {
	name, _ := r.property(app, ifaceAccessible, "Name").(string)

	return App{PID: r.processID(app.Bus), Name: name}
}

func (r *Reader) frame(ref Ref, owner App) Frame {
	states := r.states(ref)
	title, _ := r.property(ref, ifaceAccessible, "Name").(string)

	return Frame{
		Ref:     ref,
		Owner:   owner,
		Title:   title,
		Pixels:  r.pixels(ref),
		Active:  hasState(states, stateActive),
		Showing: len(states) == 0 || hasState(states, stateShowing),
	}
}

// verifiedApplication fails closed: guards need a real PID.
func (r *Reader) verifiedApplication(app Ref) (App, error) {
	owner := r.application(app)
	if owner.PID <= 0 {
		return App{}, ErrNotFound
	}

	return owner, nil
}

// processID returns the process behind a bus name, or zero when unknown.
func (r *Reader) processID(bus string) int {
	if pid, ok := r.pids[bus]; ok {
		return pid
	}
	pid, err := r.conn.ProcessID(bus)
	if err != nil {
		pid = 0
	}
	r.pids[bus] = pid

	return pid
}

// call runs a method on a remote accessible; failures read as no values.
func (r *Reader) call(ref Ref, iface, member, sig string, body []byte) []any {
	values, err := r.conn.Values(dbus.Method{
		Dest:   ref.Bus,
		Path:   ref.Path,
		Iface:  iface,
		Member: member,
		Sig:    sig,
		Body:   body,
	})
	if err != nil {
		return nil
	}

	return values
}

func (r *Reader) property(ref Ref, iface, name string) any {
	if r.Err() != nil {
		return nil
	}
	value, err := r.conn.Property(ref.Bus, ref.Path, iface, name)
	if err != nil {
		return nil
	}

	return value
}

func (r *Reader) children(ref Ref) []Ref {
	return toRefs(dbus.FirstValue(r.call(ref, ifaceAccessible, "GetChildren", "", nil)))
}

func (r *Reader) states(ref Ref) []uint32 {
	return toStates(dbus.FirstValue(r.call(ref, ifaceAccessible, "GetState", "", nil)))
}

// pixels reads the screen-pixel extents of a component. Hidden objects report
// negative or empty extents and map to the empty rectangle. On Wayland
// toolkits cannot see global positions, so these may be window-relative.
func (r *Reader) pixels(ref Ref) image.Rectangle {
	body := &dbus.Encoder{}
	body.PutUint32(coordScreen)

	reply := r.call(ref, ifaceComponent, "GetExtents", "u", body.Buf)
	x, y, width, height, ok := toExtents(dbus.FirstValue(reply))
	if !ok || width <= 0 || height <= 0 {
		return image.Rectangle{}
	}

	return image.Rect(int(x), int(y), int(x)+int(width), int(y)+int(height))
}

func (r *Reader) attributes(ref Ref) Node {
	roleName, _ := dbus.FirstValue(r.call(ref, ifaceAccessible, "GetRoleName", "", nil)).(string)
	roleName = strings.ToLower(strings.TrimSpace(roleName))
	states := r.states(ref)
	ifaces := r.interfaces(ref)

	n := Node{
		Role:    normalizeRole(roleName),
		Secure:  roleName == passwordRole,
		Enabled: isEnabled(states, roleName),
		Focused: hasState(states, stateFocused),
	}
	n.Title, _ = r.property(ref, ifaceAccessible, "Name").(string)
	n.Description, _ = r.property(ref, ifaceAccessible, "Description").(string)
	if ifaces.has(ifaceComponent) {
		n.Pixels = r.pixels(ref)
	}
	if ifaces.has(ifaceAction) {
		actions := r.call(ref, ifaceAction, "GetActions", "", nil)
		n.Actions = toActionNames(dbus.FirstValue(actions))
	}
	if !n.Secure {
		n.Value = r.value(ref, ifaces, states)
	}

	return n
}

func (r *Reader) interfaces(ref Ref) interfaceSet {
	return toInterfaces(dbus.FirstValue(r.call(ref, ifaceAccessible, "GetInterfaces", "", nil)))
}

// value reads editable text or a numeric value; read-only text is already in
// the title.
func (r *Reader) value(ref Ref, ifaces interfaceSet, states []uint32) string {
	switch {
	case ifaces.has(ifaceText) && hasState(states, stateEditable):
		body := &dbus.Encoder{}
		body.PutInt32(0)
		body.PutInt32(-1)
		reply := r.call(ref, ifaceText, "GetText", "ii", body.Buf)

		return valueText(dbus.FirstValue(reply))
	case ifaces.has(ifaceValue):
		return valueText(r.property(ref, ifaceValue, "CurrentValue"))
	}

	return ""
}

// hasState tests one bit of the two-word state set.
func hasState(states []uint32, state uint) bool {
	word := state / 32
	if word >= uint(len(states)) {
		return false
	}

	return states[word]&(1<<(state%32)) != 0
}

// isEnabled maps the state set to Node.Enabled. Enabled defaults to true
// when the states are unavailable. Otherwise an object is enabled when it has
// either the enabled or the sensitive state; passive containers and labels
// that carry neither are not reported as disabled.
func isEnabled(states []uint32, role string) bool {
	if len(states) == 0 {
		return true
	}
	if hasState(states, stateEnabled) || hasState(states, stateSensitive) {
		return true
	}

	return passiveRoles[role]
}

// normalizeRole normalizes a role name such as "push button" to "pushbutton"; the
// shared walker lowercases it like roles from the other platforms.
func normalizeRole(name string) string {
	name = strings.ReplaceAll(strings.TrimSpace(name), " ", "")
	if name == "" {
		return unknownRole
	}

	return name
}

// isNull reports whether a reference points at nothing.
func isNull(ref Ref) bool {
	return ref.Bus == "" || ref.Path == "" || ref.Path == nullPath
}

// toRefs converts a decoded a(so) into references, dropping null ones.
func toRefs(value any) []Ref {
	items, _ := value.([]any)
	var refs []Ref
	for _, item := range items {
		pair, _ := item.([]any)
		if len(pair) != 2 {
			continue
		}
		bus, _ := pair[0].(string)
		objectPath, _ := pair[1].(string)
		ref := Ref{Bus: bus, Path: objectPath}
		if !isNull(ref) {
			refs = append(refs, ref)
		}
	}

	return refs
}

// toStrings converts a decoded as.
func toStrings(value any) []string {
	items, _ := value.([]any)
	var out []string
	for _, item := range items {
		if text, ok := item.(string); ok {
			out = append(out, text)
		}
	}

	return out
}

// toInterfaces converts a decoded as into a lookup set.
func toInterfaces(value any) interfaceSet {
	set := interfaceSet{}
	for _, name := range toStrings(value) {
		set[name] = true
	}

	return set
}

// toStates converts a decoded au.
func toStates(value any) []uint32 {
	items, _ := value.([]any)
	var out []uint32
	for _, item := range items {
		if word, ok := item.(uint32); ok {
			out = append(out, word)
		}
	}

	return out
}

// toExtents converts a decoded (iiii).
func toExtents(value any) (x, y, width, height int32, ok bool) {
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

// toActionNames converts a decoded a(sss) into action names.
func toActionNames(value any) []string {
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

// valueText formats a text or numeric value, bounded to maxValue
// bytes on a rune boundary.
func valueText(value any) string {
	var text string
	switch v := value.(type) {
	case string:
		text = v
	case float64:
		text = strconv.FormatFloat(v, 'g', -1, 64)
	case int32:
		text = strconv.FormatInt(int64(v), 10)
	}
	if len(text) > maxValue {
		text = strings.ToValidUTF8(text[:maxValue], "")
	}

	return text
}
