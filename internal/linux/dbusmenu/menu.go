package dbusmenu

import (
	"fmt"
	"maps"
	"sort"
	"strconv"
	"sync"
	"unicode"

	"github.com/masterkeysrd/kite/core/key"
	"github.com/masterkeysrd/kite/core/menu"
	"github.com/masterkeysrd/kite/internal/linux/dbus"
)

const (
	// Interface is the com.canonical.dbusmenu D-Bus interface name.
	Interface = "com.canonical.dbusmenu"
	// DefaultPath is the standard com.canonical.dbusmenu object path used by SNI tray items.
	DefaultPath = dbus.ObjectPath("/MenuBar")
)

// IntrospectXML describes the com.canonical.dbusmenu D-Bus introspection node.
const IntrospectXML = `<node>
  <interface name="org.freedesktop.DBus.Introspectable">
    <method name="Introspect">
      <arg name="xml_data" type="s" direction="out"/>
    </method>
  </interface>
  <interface name="org.freedesktop.DBus.Properties">
    <method name="Get">
      <arg name="interface_name" type="s" direction="in"/>
      <arg name="property_name" type="s" direction="in"/>
      <arg name="value" type="v" direction="out"/>
    </method>
    <method name="GetAll">
      <arg name="interface_name" type="s" direction="in"/>
      <arg name="properties" type="a{sv}" direction="out"/>
    </method>
  </interface>
  <interface name="com.canonical.dbusmenu">
    <property name="Version" type="u" access="read"/>
    <property name="TextDirection" type="s" access="read"/>
    <property name="Status" type="s" access="read"/>
    <property name="IconThemePath" type="as" access="read"/>
    <method name="GetLayout">
      <arg name="parentId" type="i" direction="in"/>
      <arg name="recursionDepth" type="i" direction="in"/>
      <arg name="propertyNames" type="as" direction="in"/>
      <arg name="revision" type="u" direction="out"/>
      <arg name="layout" type="(ia{sv}av)" direction="out"/>
    </method>
    <method name="GetGroupProperties">
      <arg name="ids" type="ai" direction="in"/>
      <arg name="propertyNames" type="as" direction="in"/>
      <arg name="properties" type="a(ia{sv})" direction="out"/>
    </method>
    <method name="GetProperty">
      <arg name="id" type="i" direction="in"/>
      <arg name="name" type="s" direction="in"/>
      <arg name="value" type="v" direction="out"/>
    </method>
    <method name="Event">
      <arg name="id" type="i" direction="in"/>
      <arg name="eventId" type="s" direction="in"/>
      <arg name="data" type="v" direction="in"/>
      <arg name="timestamp" type="u" direction="in"/>
    </method>
    <method name="EventGroup">
      <arg name="events" type="a(isvu)" direction="in"/>
      <arg name="idErrors" type="ai" direction="out"/>
    </method>
    <method name="AboutToShow">
      <arg name="id" type="i" direction="in"/>
      <arg name="needUpdate" type="b" direction="out"/>
    </method>
    <method name="AboutToShowGroup">
      <arg name="ids" type="ai" direction="in"/>
      <arg name="updatesNeeded" type="ai" direction="out"/>
      <arg name="idErrors" type="ai" direction="out"/>
    </method>
    <signal name="LayoutUpdated">
      <arg name="revision" type="u"/>
      <arg name="parent" type="i"/>
    </signal>
  </interface>
</node>`

type menuNode struct {
	id       int32
	kind     menu.Kind
	disabled bool
	props    map[string]dbus.Variant
	onClick  func()
	children []*menuNode
}

// MenuNodeView is a depth-bounded snapshot of a com.canonical.dbusmenu layout node.
type MenuNodeView struct {
	ID       int32
	Props    map[string]dbus.Variant
	Children []MenuNodeView
}

// MenuGroupProps represents an (ia{sv}) entry returned by GetGroupProperties.
type MenuGroupProps struct {
	ID    int32
	Props map[string]dbus.Variant
}

// Server maintains a com.canonical.dbusmenu tree, stable item IDs, and click callbacks.
type Server struct {
	mu        sync.RWMutex
	revision  uint32
	nextID    int32
	darkIcons bool
	hasMenu   bool
	lastMenu  menu.Menu
	root      *menuNode
	byID      map[int32]*menuNode
	strToID   map[string]int32
}

// NewServer creates an empty com.canonical.dbusmenu Server.
func NewServer() *Server {
	root := &menuNode{
		id:   0,
		kind: menu.KindSubmenu,
		props: map[string]dbus.Variant{
			"children-display": {Signature: "s", Value: "submenu"},
		},
	}
	return &Server{
		revision: 1,
		nextID:   1,
		root:     root,
		byID:     map[int32]*menuNode{0: root},
		strToID:  make(map[string]int32),
	}
}

// SetMenu replaces the menu tree, preserving stable int32 IDs for items with
// matching non-empty string IDs, and returns the new revision.
func (s *Server) SetMenu(src menu.Menu) uint32 {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.lastMenu = src.Clone()
	s.hasMenu = true
	return s.rebuildLocked(s.lastMenu)
}

// SetDarkIcons updates the background polarity used when tinting monochrome
// template item icons, rebuilding the menu tree if needed.
func (s *Server) SetDarkIcons(dark bool) (uint32, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.darkIcons == dark {
		return s.revision, false
	}
	s.darkIcons = dark
	if !s.hasMenu || s.lastMenu.IsEmpty() {
		return s.revision, false
	}
	return s.rebuildLocked(s.lastMenu), true
}

func (s *Server) rebuildLocked(src menu.Menu) uint32 {
	s.revision++
	newByID := make(map[int32]*menuNode)
	newStrToID := make(map[string]int32)
	usedIDs := map[int32]bool{0: true}

	root := &menuNode{
		id:   0,
		kind: menu.KindSubmenu,
		props: map[string]dbus.Variant{
			"children-display": {Signature: "s", Value: "submenu"},
		},
	}
	newByID[0] = root

	darkIcons := s.darkIcons
	var build func(items []menu.Item) []*menuNode
	build = func(items []menu.Item) []*menuNode {
		if len(items) == 0 {
			return nil
		}
		nodes := make([]*menuNode, 0, len(items))
		for _, it := range items {
			var id int32
			if it.ID != "" {
				if prev, ok := s.strToID[it.ID]; ok && !usedIDs[prev] {
					id = prev
				}
			}
			if id == 0 {
				for usedIDs[s.nextID] || s.nextID <= 0 {
					s.nextID++
				}
				id = s.nextID
				s.nextID++
			}
			usedIDs[id] = true
			if it.ID != "" {
				newStrToID[it.ID] = id
			}

			node := &menuNode{
				id:       id,
				kind:     it.Kind,
				disabled: it.Disabled,
				props:    buildMenuItemProps(it, darkIcons),
				onClick:  it.OnClick,
			}
			if it.Kind == menu.KindSubmenu || len(it.Submenu.Items) > 0 {
				node.children = build(it.Submenu.Items)
			}
			newByID[id] = node
			nodes = append(nodes, node)
		}
		return nodes
	}

	root.children = build(src.Items)
	s.root = root
	s.byID = newByID
	s.strToID = newStrToID
	return s.revision
}

func buildMenuItemProps(it menu.Item, darkIcons bool) map[string]dbus.Variant {
	if it.Kind == menu.KindSeparator {
		return map[string]dbus.Variant{
			"type":    {Signature: "s", Value: "separator"},
			"visible": {Signature: "b", Value: true},
		}
	}

	props := map[string]dbus.Variant{
		"label":   {Signature: "s", Value: it.Label},
		"enabled": {Signature: "b", Value: !it.Disabled},
		"visible": {Signature: "b", Value: true},
	}

	if it.Kind == menu.KindSubmenu || len(it.Submenu.Items) > 0 {
		props["children-display"] = dbus.Variant{Signature: "s", Value: "submenu"}
	} else if it.IsCheckable() {
		props["toggle-type"] = dbus.Variant{Signature: "s", Value: "checkmark"}
		state := int32(0)
		if it.Checked {
			state = 1
		}
		props["toggle-state"] = dbus.Variant{Signature: "i", Value: state}
	}

	if !it.Icon.IsZero() {
		img := TintTemplateImage(it.Icon.Image, it.Icon.Template, darkIcons)
		if pngBytes := EncodePNG(img); len(pngBytes) > 0 {
			props["icon-data"] = dbus.Variant{Signature: "ay", Value: pngBytes}
		}
	}

	if it.Shortcut != "" {
		if chord := formatDBusMenuShortcut(it.Shortcut); len(chord) > 0 {
			props["shortcut"] = dbus.Variant{Signature: "aas", Value: [][]string{chord}}
		}
	}

	return props
}

func formatDBusMenuShortcut(shortcut string) []string {
	spec, ok := menu.ParseShortcut(shortcut, "linux")
	if !ok {
		return nil
	}
	var parts []string
	if spec.Mod&key.ModCtrl != 0 {
		parts = append(parts, "Control")
	}
	if spec.Mod&key.ModAlt != 0 {
		parts = append(parts, "Alt")
	}
	if spec.Mod&key.ModShift != 0 {
		parts = append(parts, "Shift")
	}
	if spec.Mod&(key.ModSuper|key.ModMeta) != 0 {
		parts = append(parts, "Super")
	}
	keyName := dbusMenuKeyName(spec.Key.Code)
	if keyName == "" {
		return nil
	}
	parts = append(parts, keyName)
	return parts
}

func dbusMenuKeyName(r rune) string {
	switch r {
	case key.KeyEnter:
		return "Return"
	case key.KeyEscape:
		return "Escape"
	case key.KeyTab:
		return "Tab"
	case key.KeySpace:
		return "space"
	case key.KeyBackspace:
		return "BackSpace"
	case key.KeyDelete:
		return "Delete"
	case key.KeyInsert:
		return "Insert"
	case key.KeyUp:
		return "Up"
	case key.KeyDown:
		return "Down"
	case key.KeyLeft:
		return "Left"
	case key.KeyRight:
		return "Right"
	case key.KeyHome:
		return "Home"
	case key.KeyEnd:
		return "End"
	case key.KeyPgUp:
		return "Page_Up"
	case key.KeyPgDown:
		return "Page_Down"
	case '+':
		return "plus"
	case '-':
		return "minus"
	case ',':
		return "comma"
	case '.':
		return "period"
	case '/':
		return "slash"
	case '\\':
		return "backslash"
	case '=':
		return "equal"
	}
	if r >= key.KeyF1 && r <= key.KeyF24 {
		return "F" + strconv.Itoa(int(r-key.KeyF1)+1)
	}
	if unicode.IsLetter(r) {
		return string(unicode.ToLower(r))
	}
	if unicode.IsPrint(r) {
		return string(r)
	}
	return ""
}

func filterProps(src map[string]dbus.Variant, names []string) map[string]dbus.Variant {
	if len(names) == 0 {
		out := make(map[string]dbus.Variant, len(src))
		maps.Copy(out, src)
		return out
	}
	out := make(map[string]dbus.Variant)
	for _, name := range names {
		if v, ok := src[name]; ok {
			out[name] = v
		}
	}
	return out
}

// GetLayout returns the dbusmenu revision and layout subtree rooted at parentID.
func (s *Server) GetLayout(parentID, recursionDepth int32, propertyNames []string) (uint32, MenuNodeView, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	node, ok := s.byID[parentID]
	if !ok {
		return s.revision, MenuNodeView{}, false
	}

	var snapshot func(n *menuNode, depth int32) MenuNodeView
	snapshot = func(n *menuNode, depth int32) MenuNodeView {
		view := MenuNodeView{
			ID:    n.id,
			Props: filterProps(n.props, propertyNames),
		}
		if depth != 0 && len(n.children) > 0 {
			nextDepth := depth
			if depth > 0 {
				nextDepth = depth - 1
			}
			view.Children = make([]MenuNodeView, len(n.children))
			for i, ch := range n.children {
				view.Children[i] = snapshot(ch, nextDepth)
			}
		}
		return view
	}

	return s.revision, snapshot(node, recursionDepth), true
}

// GetGroupProperties returns filtered properties for all requested IDs that exist.
func (s *Server) GetGroupProperties(ids []int32, propertyNames []string) []MenuGroupProps {
	s.mu.RLock()
	defer s.mu.RUnlock()

	out := make([]MenuGroupProps, 0, len(ids))
	for _, id := range ids {
		n, ok := s.byID[id]
		if !ok {
			continue
		}
		out = append(out, MenuGroupProps{
			ID:    n.id,
			Props: filterProps(n.props, propertyNames),
		})
	}
	return out
}

// GetProperty returns a single property for node id.
func (s *Server) GetProperty(id int32, name string) (dbus.Variant, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	n, ok := s.byID[id]
	if !ok {
		return dbus.Variant{}, false
	}
	v, ok := n.props[name]
	return v, ok
}

// LookupClick returns the OnClick callback for an enabled KindAction node.
func (s *Server) LookupClick(id int32) (func(), bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	n, ok := s.byID[id]
	if !ok || n.disabled || n.kind != menu.KindAction {
		return nil, ok
	}
	return n.onClick, true
}

// Revision returns the current menu revision.
func (s *Server) Revision() uint32 {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.revision
}

// Properties returns the com.canonical.dbusmenu D-Bus interface properties.
func (s *Server) Properties() map[string]dbus.Variant {
	return map[string]dbus.Variant{
		"Version":       {Signature: "u", Value: uint32(3)},
		"TextDirection": {Signature: "s", Value: "ltr"},
		"Status":        {Signature: "s", Value: "normal"},
		"IconThemePath": {Signature: "as", Value: []string{}},
	}
}

func encodeMenuNodeView(e *dbus.Encoder, node MenuNodeView) error {
	var encodeErr error
	e.WriteStruct(func(e *dbus.Encoder) {
		e.WriteInt32(node.ID)
		if err := encodeVariantDict(e, node.Props); err != nil {
			encodeErr = err
			return
		}
		e.WriteArray(1, func(e *dbus.Encoder) {
			for _, child := range node.Children {
				e.WriteSignature("(ia{sv}av)")
				if err := encodeMenuNodeView(e, child); err != nil && encodeErr == nil {
					encodeErr = err
				}
			}
		})
	})
	return encodeErr
}

func encodeVariantDict(e *dbus.Encoder, props map[string]dbus.Variant) error {
	keys := make([]string, 0, len(props))
	for k := range props {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	var encodeErr error
	e.WriteArray(8, func(e *dbus.Encoder) {
		for _, k := range keys {
			e.WriteDictEntry(func(e *dbus.Encoder) {
				e.WriteString(k)
				if err := e.WriteVariant(props[k]); err != nil && encodeErr == nil {
					encodeErr = err
				}
			})
		}
	})
	return encodeErr
}

// HandleMethodCall handles an incoming com.canonical.dbusmenu D-Bus method call.
func (s *Server) HandleMethodCall(msg dbus.Message, dispatch func(func())) (dbus.Signature, []byte, string, string) {
	switch msg.Member {
	case "GetLayout":
		d := dbus.NewDecoder(msg.Body)
		parentID, err := d.ReadInt32()
		if err != nil {
			return "", nil, dbus.ErrInvalidArgs, err.Error()
		}
		depth, err := d.ReadInt32()
		if err != nil {
			return "", nil, dbus.ErrInvalidArgs, err.Error()
		}
		propNamesRaw, err := d.ReadValue("as")
		if err != nil {
			return "", nil, dbus.ErrInvalidArgs, err.Error()
		}
		propNames, _ := propNamesRaw.([]string)
		rev, layout, ok := s.GetLayout(parentID, depth, propNames)
		if !ok {
			return "", nil, dbus.ErrInvalidArgs, fmt.Sprintf("menu item %d not found", parentID)
		}
		e := dbus.NewEncoder()
		e.WriteUint32(rev)
		if err := encodeMenuNodeView(e, layout); err != nil {
			return "", nil, dbus.ErrFailed, err.Error()
		}
		return "u(ia{sv}av)", e.Bytes(), "", ""

	case "GetGroupProperties":
		d := dbus.NewDecoder(msg.Body)
		idsRaw, err := d.ReadValue("ai")
		if err != nil {
			return "", nil, dbus.ErrInvalidArgs, err.Error()
		}
		propNamesRaw, err := d.ReadValue("as")
		if err != nil {
			return "", nil, dbus.ErrInvalidArgs, err.Error()
		}
		ids, _ := idsRaw.([]int32)
		propNames, _ := propNamesRaw.([]string)
		group := s.GetGroupProperties(ids, propNames)
		e := dbus.NewEncoder()
		var encodeErr error
		e.WriteArray(8, func(e *dbus.Encoder) {
			for _, g := range group {
				e.WriteStruct(func(e *dbus.Encoder) {
					e.WriteInt32(g.ID)
					if err := encodeVariantDict(e, g.Props); err != nil && encodeErr == nil {
						encodeErr = err
					}
				})
			}
		})
		if encodeErr != nil {
			return "", nil, dbus.ErrFailed, encodeErr.Error()
		}
		return "a(ia{sv})", e.Bytes(), "", ""

	case "GetProperty":
		d := dbus.NewDecoder(msg.Body)
		id, err := d.ReadInt32()
		if err != nil {
			return "", nil, dbus.ErrInvalidArgs, err.Error()
		}
		name, err := d.ReadString()
		if err != nil {
			return "", nil, dbus.ErrInvalidArgs, err.Error()
		}
		val, ok := s.GetProperty(id, name)
		if !ok {
			return "", nil, dbus.ErrInvalidArgs, fmt.Sprintf("property %q on item %d not found", name, id)
		}
		e := dbus.NewEncoder()
		if err := e.WriteVariant(val); err != nil {
			return "", nil, dbus.ErrFailed, err.Error()
		}
		return "v", e.Bytes(), "", ""

	case "Event":
		d := dbus.NewDecoder(msg.Body)
		id, err := d.ReadInt32()
		if err != nil {
			return "", nil, dbus.ErrInvalidArgs, err.Error()
		}
		eventID, err := d.ReadString()
		if err != nil {
			return "", nil, dbus.ErrInvalidArgs, err.Error()
		}
		if _, err := d.ReadVariant(); err != nil {
			return "", nil, dbus.ErrInvalidArgs, err.Error()
		}
		if _, err := d.ReadUint32(); err != nil {
			return "", nil, dbus.ErrInvalidArgs, err.Error()
		}
		if eventID == "clicked" {
			if fn, ok := s.LookupClick(id); ok && fn != nil {
				dispatch(fn)
			}
		}
		return "", nil, "", ""

	case "EventGroup":
		d := dbus.NewDecoder(msg.Body)
		var idErrs []int32
		if err := d.ReadArray(8, func(d *dbus.Decoder) error {
			id, err := d.ReadInt32()
			if err != nil {
				return err
			}
			eventID, err := d.ReadString()
			if err != nil {
				return err
			}
			if _, err := d.ReadVariant(); err != nil {
				return err
			}
			if _, err := d.ReadUint32(); err != nil {
				return err
			}
			if eventID == "clicked" {
				fn, ok := s.LookupClick(id)
				if !ok {
					idErrs = append(idErrs, id)
				} else if fn != nil {
					dispatch(fn)
				}
			}
			return nil
		}); err != nil {
			return "", nil, dbus.ErrInvalidArgs, err.Error()
		}
		e := dbus.NewEncoder()
		_ = e.WriteValue("ai", idErrs)
		return "ai", e.Bytes(), "", ""

	case "AboutToShow":
		d := dbus.NewDecoder(msg.Body)
		if _, err := d.ReadInt32(); err != nil {
			return "", nil, dbus.ErrInvalidArgs, err.Error()
		}
		e := dbus.NewEncoder()
		e.WriteBool(false)
		return "b", e.Bytes(), "", ""

	case "AboutToShowGroup":
		d := dbus.NewDecoder(msg.Body)
		if _, err := d.ReadValue("ai"); err != nil {
			return "", nil, dbus.ErrInvalidArgs, err.Error()
		}
		e := dbus.NewEncoder()
		_ = e.WriteValue("ai", []int32{})
		_ = e.WriteValue("ai", []int32{})
		return "aiai", e.Bytes(), "", ""

	default:
		return "", nil, dbus.ErrUnknownMethod, fmt.Sprintf("unknown method %s.%s", msg.Interface, msg.Member)
	}
}
