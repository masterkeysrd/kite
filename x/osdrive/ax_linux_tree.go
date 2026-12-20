package osdrive

import (
	"fmt"
	"strings"
)

// atspiReader walks one application's accessibility tree over D-Bus. Handles
// are indexes into refs, so no integer is ever converted back to a pointer.
// Remote errors leave an attribute empty; a transport failure or timeout is
// sticky and fails the whole read.
type atspiReader struct {
	conn *dbusConn
	desk desktop
	refs map[uintptr]atspiRef
	next uintptr
	pids map[string]int
}

func newAtspiReader(conn *dbusConn, d desktop) *atspiReader {
	return &atspiReader{
		conn: conn,
		desk: d,
		refs: map[uintptr]atspiRef{},
		next: atspiFirstHandle,
		pids: map[string]int{},
	}
}

// readAtspi finds the live window among the applications on the accessibility
// bus and copies its tree.
func readAtspi(conn *dbusConn, live Window, d desktop, opts ReadOptions) (*Tree, error) {
	r := newAtspiReader(conn, d)
	frame, err := r.findWindow(live)
	if err != nil {
		return nil, err
	}

	tree := snapshot(r.adopt(frame), opts, r.node)
	if conn.failure != nil {
		return nil, conn.failure
	}

	return tree, nil
}

func (r *atspiReader) adopt(ref atspiRef) uintptr {
	id := r.next
	r.next++
	r.refs[id] = ref

	return id
}

// findWindow matches the live window against the frames of every application
// owned by the same process.
func (r *atspiReader) findWindow(live Window) (atspiRef, error) {
	registry := atspiRef{bus: atspiRegistryBus, path: atspiRegistryPath}
	var frames []atspiRef
	var candidates []Window
	for _, app := range r.children(registry) {
		if r.processID(app.bus) != live.Owner.PID {
			continue
		}
		for _, frame := range r.children(app) {
			frames = append(frames, frame)
			candidates = append(candidates, r.candidate(frame, live.Owner))
		}
	}
	if r.conn.failure != nil {
		return atspiRef{}, r.conn.failure
	}

	index := matchAX(live, candidates)
	if index < 0 {
		return atspiRef{}, fmt.Errorf("window %d: %w", live.ID, ErrNotFound)
	}

	return frames[index], nil
}

func (r *atspiReader) candidate(frame atspiRef, owner App) Window {
	title, _ := r.property(frame, atspiAccessible, "Name").(string)

	return Window{Owner: owner, Title: title, Bounds: r.bounds(frame)}
}

// processID returns the process behind a bus name, or zero when unknown.
func (r *atspiReader) processID(bus string) int {
	if pid, ok := r.pids[bus]; ok {
		return pid
	}
	pid, err := r.conn.processID(bus)
	if err != nil {
		pid = 0
	}
	r.pids[bus] = pid

	return pid
}

// call runs a method on a remote accessible; failures read as no values.
func (r *atspiReader) call(ref atspiRef, iface, member, sig string, body []byte) []any {
	values, err := r.conn.values(dbusMethod{
		dest:   ref.bus,
		path:   ref.path,
		iface:  iface,
		member: member,
		sig:    sig,
		body:   body,
	})
	if err != nil {
		return nil
	}

	return values
}

func (r *atspiReader) property(ref atspiRef, iface, name string) any {
	if r.conn.failure != nil {
		return nil
	}
	value, err := r.conn.property(ref.bus, ref.path, iface, name)
	if err != nil {
		return nil
	}

	return value
}

func (r *atspiReader) children(ref atspiRef) []atspiRef {
	return atspiRefs(firstValue(r.call(ref, atspiAccessible, "GetChildren", "", nil)))
}

func (r *atspiReader) bounds(ref atspiRef) Rect {
	body := &dbusEncoder{}
	body.putUint32(atspiCoordScreen)

	reply := r.call(ref, atspiComponent, "GetExtents", "u", body.buf)
	x, y, width, height, ok := atspiExtents(firstValue(reply))
	if !ok {
		return Rect{}
	}

	return atspiBounds(r.desk, x, y, width, height)
}

// node copies one accessible and feeds its children to visit in order.
func (r *atspiReader) node(id uintptr, visit func(uintptr) bool) Node {
	ref, ok := r.refs[id]
	if !ok {
		return Node{}
	}

	n := r.attributes(ref)
	for _, child := range r.children(ref) {
		childID := r.adopt(child)
		more := visit(childID)
		delete(r.refs, childID)
		if !more {
			break
		}
	}

	return n
}

func (r *atspiReader) attributes(ref atspiRef) Node {
	roleName, _ := firstValue(r.call(ref, atspiAccessible, "GetRoleName", "", nil)).(string)
	roleName = strings.ToLower(strings.TrimSpace(roleName))
	states := atspiStates(firstValue(r.call(ref, atspiAccessible, "GetState", "", nil)))
	ifaces := r.interfaces(ref)

	n := Node{
		Role:    atspiRole(roleName),
		Subrole: atspiSubrole(roleName),
		Enabled: atspiEnabled(states, roleName),
		Focused: atspiHasState(states, atspiStateFocused),
	}
	n.Title, _ = r.property(ref, atspiAccessible, "Name").(string)
	n.Description, _ = r.property(ref, atspiAccessible, "Description").(string)
	if ifaces.has(atspiComponent) {
		n.Bounds = r.bounds(ref)
	}
	if ifaces.has(atspiAction) {
		n.Actions = atspiActionNames(firstValue(r.call(ref, atspiAction, "GetActions", "", nil)))
	}
	if n.Subrole == "" {
		n.Value = r.value(ref, ifaces, states)
	}

	return n
}

func (r *atspiReader) interfaces(ref atspiRef) atspiInterfaces {
	return atspiInterfaceSet(firstValue(r.call(ref, atspiAccessible, "GetInterfaces", "", nil)))
}

// value reads editable text or a numeric value; read-only text is already in
// the title.
func (r *atspiReader) value(ref atspiRef, ifaces atspiInterfaces, states []uint32) string {
	switch {
	case ifaces.has(atspiText) && atspiHasState(states, atspiStateEditable):
		body := &dbusEncoder{}
		body.putInt32(0)
		body.putInt32(-1)

		return atspiValueText(firstValue(r.call(ref, atspiText, "GetText", "ii", body.buf)))
	case ifaces.has(atspiValue):
		return atspiValueText(r.property(ref, atspiValue, "CurrentValue"))
	}

	return ""
}
