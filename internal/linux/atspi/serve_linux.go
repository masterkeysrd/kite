//go:build linux

package atspi

import (
	"math"
	"slices"
	"strconv"

	"github.com/masterkeysrd/kite/core/a11y"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/internal/linux/dbus"
)

// AT-SPI2 interface names.
const (
	ifaceAccessible  = "org.a11y.atspi.Accessible"
	ifaceComponent   = "org.a11y.atspi.Component"
	ifaceAction      = "org.a11y.atspi.Action"
	ifaceValue       = "org.a11y.atspi.Value"
	ifaceApplication = "org.a11y.atspi.Application"
)

const (
	// coordScreen is ATSPI_COORD_TYPE_SCREEN; other types are window-relative.
	coordScreen = 0

	// layerWidget is ATSPI_LAYER_WIDGET.
	layerWidget = 3

	toolkitName    = "Kite"
	atspiVersion   = "2.1"
	emptyIntrospec = "<node/>"

	errUnknownObject = "org.freedesktop.DBus.Error.UnknownObject"
)

// object is the node a method call addresses; root is the application.
type object struct {
	root bool
	node a11y.Node
}

// result is the outcome of one method call.
type result struct {
	sig     dbus.Signature
	body    []byte
	errName string
	errMsg  string
}

// namedValue is one D-Bus property.
type namedValue struct {
	name  string
	value dbus.Variant
}

// actionEntry is one action a node offers.
type actionEntry struct {
	name string
	kind a11y.ActionKind
}

// handleMethod serves every method call on the accessibility bus.
func (b *Bridge) handleMethod(msg dbus.Message) (dbus.Signature, []byte, string, string) {
	b.mu.Lock()
	defer b.mu.Unlock()

	obj, found := b.lookupLocked(msg.Path)
	if !found {
		return "", nil, errUnknownObject, "no accessible at " + string(msg.Path)
	}

	res := b.dispatchLocked(obj, msg)

	return res.sig, res.body, res.errName, res.errMsg
}

// lookupLocked resolves an object path to the root or a node.
func (b *Bridge) lookupLocked(path dbus.ObjectPath) (object, bool) {
	if path == rootPath {
		return object{root: true}, true
	}

	text := string(path)
	if len(text) <= len(nodePrefix) || text[:len(nodePrefix)] != nodePrefix {
		return object{}, false
	}

	id, err := strconv.ParseUint(text[len(nodePrefix):], 10, 64)
	if err != nil {
		return object{}, false
	}

	position, known := b.index[a11y.NodeID(id)]
	if !known {
		return object{}, false
	}

	return object{node: b.tree.Nodes[position]}, true
}

// dispatchLocked routes a call to the interface that owns it.
func (b *Bridge) dispatchLocked(obj object, msg dbus.Message) result {
	switch msg.Interface {
	case ifaceAccessible:
		return b.accessible(obj, msg)
	case ifaceComponent:
		return b.component(obj, msg)
	case ifaceAction:
		return b.action(obj, msg)
	case dbus.PropsInterface:
		return b.properties(obj, msg)
	case dbus.IntrospectInterface:
		return replyString(emptyIntrospec)
	}

	return unknownMethod(msg)
}

func unknownMethod(msg dbus.Message) result {
	return result{errName: dbus.ErrUnknownMethod, errMsg: "unknown method " + msg.Member}
}

func invalidArgs(text string) result {
	return result{errName: dbus.ErrInvalidArgs, errMsg: text}
}

// reply encodes a successful reply body.
func reply(sig dbus.Signature, write func(enc *dbus.Encoder)) result {
	enc := dbus.NewEncoder()
	write(enc)

	return result{sig: sig, body: enc.Bytes()}
}

func replyString(text string) result {
	return reply("s", func(enc *dbus.Encoder) { enc.WriteString(text) })
}

func replyBool(value bool) result {
	return reply("b", func(enc *dbus.Encoder) { enc.WriteBool(value) })
}

func replyInt(value int32) result {
	return reply("i", func(enc *dbus.Encoder) { enc.WriteInt32(value) })
}

func replyReference(ref objectReference) result {
	return reply("(so)", func(enc *dbus.Encoder) { encodeReference(enc, ref) })
}

// role returns the AT-SPI2 role of the object.
func (o object) role() Role {
	if o.root {
		return RoleApplication
	}

	return RoleOf(o.node.Role)
}

// accessible serves org.a11y.atspi.Accessible methods.
func (b *Bridge) accessible(obj object, msg dbus.Message) result {
	switch msg.Member {
	case "GetRole":
		return reply("u", func(enc *dbus.Encoder) { enc.WriteUint32(uint32(obj.role())) })
	case "GetRoleName", "GetLocalizedRoleName":
		return replyString(obj.role().Name())
	case "GetState":
		return b.stateReply(obj)
	case "GetChildAtIndex":
		return b.childAtIndex(obj, msg)
	case "GetChildren":
		return b.childrenReply(obj)
	case "GetIndexInParent":
		return replyInt(b.indexInParent(obj))
	case "GetInterfaces":
		return b.interfacesReply(obj)
	case "GetApplication":
		return replyReference(b.reference(rootPath))
	case "GetAttributes":
		return reply("a{ss}", func(enc *dbus.Encoder) { enc.WriteArray(8, nil) })
	case "GetRelationSet":
		return reply("a(ua(so))", func(enc *dbus.Encoder) { enc.WriteArray(8, nil) })
	}

	return unknownMethod(msg)
}

// reference names a local object for clients.
func (b *Bridge) reference(path dbus.ObjectPath) objectReference {
	return objectReference{service: b.service, path: path}
}

// childIDs lists the existing children of the object.
func (b *Bridge) childIDs(obj object) []a11y.NodeID {
	candidates := obj.node.Children
	if obj.root {
		candidates = []a11y.NodeID{b.tree.Root}
	}

	ids := make([]a11y.NodeID, 0, len(candidates))

	for _, id := range candidates {
		if _, exists := b.index[id]; exists {
			ids = append(ids, id)
		}
	}

	return ids
}

func (b *Bridge) stateReply(obj object) result {
	bits := b.stateBits(obj)

	return reply("au", func(enc *dbus.Encoder) {
		enc.WriteArray(4, func(enc *dbus.Encoder) {
			enc.WriteUint32(bits[0])
			enc.WriteUint32(bits[1])
		})
	})
}

// stateBits returns the AT-SPI2 state set of the object.
func (b *Bridge) stateBits(obj object) StateBits {
	if obj.root {
		return StatesOf("", 0)
	}

	bits := StatesOf(obj.node.Role, obj.node.States)
	if b.tree.Focused == obj.node.ID {
		bits.Set(StateFocused)
	}

	return bits
}

func (b *Bridge) childAtIndex(obj object, msg dbus.Message) result {
	position, err := dbus.NewDecoder(msg.Body).ReadInt32()
	if err != nil {
		return invalidArgs("GetChildAtIndex expects an index")
	}

	ids := b.childIDs(obj)
	if position < 0 || int(position) >= len(ids) {
		return invalidArgs("child index out of range")
	}

	return replyReference(b.reference(nodePath(ids[position])))
}

func (b *Bridge) childrenReply(obj object) result {
	ids := b.childIDs(obj)

	return reply("a(so)", func(enc *dbus.Encoder) {
		enc.WriteArray(8, func(enc *dbus.Encoder) {
			for _, id := range ids {
				encodeReference(enc, b.reference(nodePath(id)))
			}
		})
	})
}

// indexInParent returns the object's position among its siblings, or -1.
func (b *Bridge) indexInParent(obj object) int32 {
	if obj.root {
		return -1
	}

	if obj.node.ID == b.tree.Root {
		return 0
	}

	parentPosition, known := b.index[obj.node.ParentID]
	if !known {
		return -1
	}

	siblings := b.childIDs(object{node: b.tree.Nodes[parentPosition]})
	for position, id := range siblings {
		if id == obj.node.ID {
			return int32(position)
		}
	}

	return -1
}

// interfaces lists the AT-SPI2 interfaces the object implements.
func (b *Bridge) interfaces(obj object) []string {
	list := []string{ifaceAccessible, ifaceComponent}

	if obj.root {
		return append(list, ifaceApplication)
	}

	if len(actionsOf(obj.node)) > 0 {
		list = append(list, ifaceAction)
	}

	if obj.node.HasValueNow {
		list = append(list, ifaceValue)
	}

	return list
}

func (b *Bridge) interfacesReply(obj object) result {
	list := b.interfaces(obj)

	return reply("as", func(enc *dbus.Encoder) {
		enc.WriteArray(4, func(enc *dbus.Encoder) {
			for _, name := range list {
				enc.WriteString(name)
			}
		})
	})
}

// actionsOf lists the actions a node accepts.
func actionsOf(node a11y.Node) []actionEntry {
	var entries []actionEntry

	if node.Actions.Has(a11y.ActionPress) {
		entries = append(entries, actionEntry{name: "press", kind: a11y.ActionKindPress})
	}

	if node.Actions.Has(a11y.ActionExpand) {
		entries = append(entries, actionEntry{name: "expand", kind: a11y.ActionKindExpand})
	}

	if node.Actions.Has(a11y.ActionCollapse) {
		entries = append(entries, actionEntry{name: "collapse", kind: a11y.ActionKindCollapse})
	}

	return entries
}

// component serves org.a11y.atspi.Component methods.
func (b *Bridge) component(obj object, msg dbus.Message) result {
	switch msg.Member {
	case "GetExtents":
		return b.extentsReply(obj, msg)
	case "GetPosition", "GetSize":
		return b.positionOrSize(obj, msg)
	case "Contains":
		return b.contains(obj, msg)
	case "GetAccessibleAtPoint":
		return b.accessibleAtPoint(msg)
	case "GrabFocus":
		return b.grabFocus(obj)
	case "GetLayer":
		return reply("u", func(enc *dbus.Encoder) { enc.WriteUint32(layerWidget) })
	}

	return unknownMethod(msg)
}

// bounds returns the object's rectangle in window coordinates.
func (b *Bridge) bounds(obj object) geom.Rect {
	if !obj.root {
		return obj.node.Bounds
	}

	if position, ok := b.index[b.tree.Root]; ok {
		return b.tree.Nodes[position].Bounds
	}

	return geom.Rect{}
}

// origin returns the window origin that screen coordinates add.
func (b *Bridge) origin(coord uint32) geom.Point {
	if coord != coordScreen || b.cfg.Origin == nil {
		return geom.Point{}
	}

	if point, ok := b.cfg.Origin(); ok {
		return point
	}

	return geom.Point{}
}

// extents returns x, y, width and height in the requested coordinates.
func (b *Bridge) extents(obj object, coord uint32) [4]int32 {
	rect := b.bounds(obj)
	origin := b.origin(coord)

	return [4]int32{
		roundPixel(rect.Origin.X + origin.X),
		roundPixel(rect.Origin.Y + origin.Y),
		roundPixel(rect.Size.Width),
		roundPixel(rect.Size.Height),
	}
}

func roundPixel(value float32) int32 {
	return int32(math.Round(float64(value)))
}

func (b *Bridge) extentsReply(obj object, msg dbus.Message) result {
	coord, err := dbus.NewDecoder(msg.Body).ReadUint32()
	if err != nil {
		return invalidArgs("GetExtents expects a coordinate type")
	}

	box := b.extents(obj, coord)

	return reply("(iiii)", func(enc *dbus.Encoder) {
		enc.WriteStruct(func(enc *dbus.Encoder) {
			for _, value := range box {
				enc.WriteInt32(value)
			}
		})
	})
}

func (b *Bridge) positionOrSize(obj object, msg dbus.Message) result {
	coord, err := dbus.NewDecoder(msg.Body).ReadUint32()
	if err != nil {
		return invalidArgs(msg.Member + " expects a coordinate type")
	}

	box := b.extents(obj, coord)
	first, second := box[0], box[1]

	if msg.Member == "GetSize" {
		first, second = box[2], box[3]
	}

	return reply("ii", func(enc *dbus.Encoder) {
		enc.WriteInt32(first)
		enc.WriteInt32(second)
	})
}

// readPoint decodes the x, y and coordinate type of a point query.
func readPoint(msg dbus.Message) (int32, int32, uint32, bool) {
	dec := dbus.NewDecoder(msg.Body)

	x, errX := dec.ReadInt32()
	y, errY := dec.ReadInt32()
	coord, errCoord := dec.ReadUint32()

	return x, y, coord, errX == nil && errY == nil && errCoord == nil
}

// within reports whether the point lies inside the box.
func within(box [4]int32, x, y int32) bool {
	return x >= box[0] && y >= box[1] && x < box[0]+box[2] && y < box[1]+box[3]
}

func (b *Bridge) contains(obj object, msg dbus.Message) result {
	x, y, coord, ok := readPoint(msg)
	if !ok {
		return invalidArgs("Contains expects x, y and a coordinate type")
	}

	return replyBool(within(b.extents(obj, coord), x, y))
}

func (b *Bridge) accessibleAtPoint(msg dbus.Message) result {
	x, y, coord, ok := readPoint(msg)
	if !ok {
		return invalidArgs("GetAccessibleAtPoint expects x, y and a coordinate type")
	}

	for _, node := range slices.Backward(b.tree.Nodes) {
		if within(b.extents(object{node: node}, coord), x, y) {
			return replyReference(b.reference(nodePath(node.ID)))
		}
	}

	return replyReference(objectReference{service: b.service, path: nullPath})
}

func (b *Bridge) grabFocus(obj object) result {
	if obj.root {
		return replyBool(false)
	}

	b.dispatch(obj.node.ID, a11y.ActionKindFocus, "")

	return replyBool(true)
}

// dispatch forwards a request from assistive technology to the engine.
func (b *Bridge) dispatch(id a11y.NodeID, kind a11y.ActionKind, value string) {
	if b.cfg.Dispatch == nil {
		return
	}

	b.cfg.Dispatch(a11y.ActionRequest{NodeID: id, Action: kind, Value: value})
}

// action serves org.a11y.atspi.Action methods.
func (b *Bridge) action(obj object, msg dbus.Message) result {
	entries := actionsOf(obj.node)

	if msg.Member == "GetActions" {
		return actionsReply(entries, obj.node.KeyShortcuts)
	}

	position, err := dbus.NewDecoder(msg.Body).ReadInt32()
	if err != nil || position < 0 || int(position) >= len(entries) {
		return invalidArgs("action index out of range")
	}

	entry := entries[position]

	switch msg.Member {
	case "GetName", "GetLocalizedName":
		return replyString(entry.name)
	case "GetDescription":
		return replyString("")
	case "GetKeyBinding":
		return replyString(obj.node.KeyShortcuts)
	case "DoAction":
		b.dispatch(obj.node.ID, entry.kind, "")

		return replyBool(true)
	}

	return unknownMethod(msg)
}

func actionsReply(entries []actionEntry, keyBinding string) result {
	return reply("a(sss)", func(enc *dbus.Encoder) {
		enc.WriteArray(8, func(enc *dbus.Encoder) {
			for _, entry := range entries {
				enc.WriteStruct(func(enc *dbus.Encoder) {
					enc.WriteString(entry.name)
					enc.WriteString("")
					enc.WriteString(keyBinding)
				})
			}
		})
	})
}

// properties serves org.freedesktop.DBus.Properties for every interface.
func (b *Bridge) properties(obj object, msg dbus.Message) result {
	dec := dbus.NewDecoder(msg.Body)

	iface, err := dec.ReadString()
	if err != nil {
		return invalidArgs("missing interface name")
	}

	values := b.propertiesOf(obj, iface)

	switch msg.Member {
	case "GetAll":
		return allPropertiesReply(values)
	case "Get":
		return propertyReply(values, dec)
	case "Set":
		return b.setProperty(obj, iface, dec)
	}

	return unknownMethod(msg)
}

func allPropertiesReply(values []namedValue) result {
	return reply("a{sv}", func(enc *dbus.Encoder) {
		enc.WriteArray(8, func(enc *dbus.Encoder) {
			for _, entry := range values {
				enc.WriteDictEntry(func(enc *dbus.Encoder) {
					enc.WriteString(entry.name)
					_ = enc.WriteVariant(entry.value)
				})
			}
		})
	})
}

func propertyReply(values []namedValue, dec *dbus.Decoder) result {
	name, err := dec.ReadString()
	if err != nil {
		return invalidArgs("missing property name")
	}

	for _, entry := range values {
		if entry.name != name {
			continue
		}

		return reply("v", func(enc *dbus.Encoder) { _ = enc.WriteVariant(entry.value) })
	}

	return result{errName: dbus.ErrUnknownProperty, errMsg: "unknown property " + name}
}

// setProperty handles the only writable property, Value.CurrentValue.
func (b *Bridge) setProperty(obj object, iface string, dec *dbus.Decoder) result {
	name, nameErr := dec.ReadString()
	variant, valueErr := dec.ReadVariant()
	number, isNumber := variant.Value.(float64)

	if nameErr != nil || valueErr != nil {
		return invalidArgs("Set expects a name and a value")
	}

	if iface != ifaceValue || name != "CurrentValue" || obj.root || !obj.node.HasValueNow {
		return result{errName: dbus.ErrPropertyReadOnly, errMsg: name + " is read-only"}
	}

	if !isNumber {
		return invalidArgs("CurrentValue is a double")
	}

	b.dispatch(obj.node.ID, a11y.ActionKindSetValue, strconv.FormatFloat(number, 'g', -1, 64))

	return result{}
}

// propertiesOf lists the properties the object has on an interface.
func (b *Bridge) propertiesOf(obj object, iface string) []namedValue {
	switch iface {
	case ifaceAccessible:
		return b.accessibleProperties(obj)
	case ifaceAction:
		return []namedValue{intProperty("NActions", int32(len(actionsOf(obj.node))))}
	case ifaceValue:
		return valueProperties(obj.node)
	case ifaceApplication:
		return applicationProperties(obj)
	}

	return nil
}

func (b *Bridge) accessibleProperties(obj object) []namedValue {
	name, description, identifier := b.cfg.AppName, "", "root"

	if !obj.root {
		name, description = obj.node.Name, obj.node.Description
		identifier = automationID(obj.node.ID)
	}

	return []namedValue{
		textProperty("Name", name),
		textProperty("Description", description),
		referenceProperty("Parent", b.parentOf(obj)),
		intProperty("ChildCount", int32(len(b.childIDs(obj)))),
		textProperty("Locale", ""),
		textProperty("AccessibleId", identifier),
	}
}

// parentOf returns the reference of the object's parent.
func (b *Bridge) parentOf(obj object) objectReference {
	switch {
	case obj.root:
		return b.parent
	case obj.node.ID == b.tree.Root:
		return b.reference(rootPath)
	}

	if _, known := b.index[obj.node.ParentID]; known {
		return b.reference(nodePath(obj.node.ParentID))
	}

	return b.reference(nullPath)
}

func valueProperties(node a11y.Node) []namedValue {
	if !node.HasValueNow {
		return nil
	}

	return []namedValue{
		doubleProperty("MinimumValue", node.ValueMin),
		doubleProperty("MaximumValue", node.ValueMax),
		doubleProperty("MinimumIncrement", 0),
		doubleProperty("CurrentValue", node.ValueNow),
	}
}

func applicationProperties(obj object) []namedValue {
	if !obj.root {
		return nil
	}

	return []namedValue{
		textProperty("ToolkitName", toolkitName),
		textProperty("Version", atspiVersion),
		textProperty("AtspiVersion", atspiVersion),
		intProperty("Id", 0),
	}
}

func textProperty(name, value string) namedValue {
	return namedValue{name: name, value: dbus.Variant{Signature: "s", Value: value}}
}

func intProperty(name string, value int32) namedValue {
	return namedValue{name: name, value: dbus.Variant{Signature: "i", Value: value}}
}

func doubleProperty(name string, value float64) namedValue {
	return namedValue{name: name, value: dbus.Variant{Signature: "d", Value: value}}
}

func referenceProperty(name string, ref objectReference) namedValue {
	return namedValue{
		name: name,
		value: dbus.Variant{
			Signature: "(so)",
			Value:     []any{ref.service, ref.path},
		},
	}
}

// automationID names a node for clients that key on identifiers.
func automationID(id a11y.NodeID) string {
	return "kite-" + strconv.FormatUint(uint64(id), 10)
}
