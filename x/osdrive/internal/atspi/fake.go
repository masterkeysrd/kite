package atspi

import "github.com/masterkeysrd/kite/x/osdrive/internal/dbus"

// Process IDs of the two fake applications.
const (
	TestPID  = 200
	OtherPID = 100

	errUnknownObject = "org.freedesktop.DBus.Error.UnknownObject"
)

// FakeAccessible is one scripted AT-SPI2 object.
type FakeAccessible struct {
	Role     string
	Name     string
	Desc     string
	States   []uint32
	Ifaces   []string
	Extents  [4]int32
	Children []Ref
	Actions  []string
	Text     string
	Number   float64
	NoState  bool
}

// FakeAtspi scripts the registry, application roots and their descendants.
type FakeAtspi struct {
	Nodes map[Ref]*FakeAccessible
	PIDs  map[string]uint32
}

// Add registers node under ref and returns ref.
func (f *FakeAtspi) Add(ref Ref, node *FakeAccessible) Ref {
	f.Nodes[ref] = node

	return ref
}

// Handle answers the D-Bus calls of the scripted desktop.
func (f *FakeAtspi) Handle(msg dbus.Message) dbus.FakeReply {
	args, _ := msg.Values()
	if msg.Dest == "org.freedesktop.DBus" && msg.Member == "GetConnectionUnixProcessID" {
		return f.processID(args)
	}

	node, ok := f.Nodes[Ref{Bus: msg.Dest, Path: string(msg.Path)}]
	if !ok {
		return dbus.FakeReply{ErrName: errUnknownObject}
	}
	out := &dbus.Encoder{}

	switch msg.Iface + "." + msg.Member {
	case ifaceAccessible + ".GetChildren":
		putRefs(out, node.Children)

		return dbus.FakeReply{Sig: "a(so)", Body: out.Buf}
	case ifaceAccessible + ".GetRoleName":
		out.PutString(node.Role)

		return dbus.FakeReply{Sig: "s", Body: out.Buf}
	case ifaceAccessible + ".GetState":
		if node.NoState {
			return dbus.FakeReply{ErrName: "org.freedesktop.DBus.Error.NoReply"}
		}
		putWords(out, node.States)

		return dbus.FakeReply{Sig: "au", Body: out.Buf}
	case ifaceAccessible + ".GetInterfaces":
		putStrings(out, node.Ifaces)

		return dbus.FakeReply{Sig: "as", Body: out.Buf}
	case ifaceComponent + ".GetExtents":
		putExtents(out, node.Extents)

		return dbus.FakeReply{Sig: "(iiii)", Body: out.Buf}
	case ifaceAction + ".GetActions":
		putActions(out, node.Actions)

		return dbus.FakeReply{Sig: "a(sss)", Body: out.Buf}
	case ifaceText + ".GetText":
		out.PutString(node.Text)

		return dbus.FakeReply{Sig: "s", Body: out.Buf}
	case "org.freedesktop.DBus.Properties" + ".Get":
		return f.property(node, args)
	}

	return dbus.FakeReply{ErrName: "org.freedesktop.DBus.Error.UnknownMethod"}
}

func (f *FakeAtspi) processID(args []any) dbus.FakeReply {
	name, _ := args[0].(string)
	pid, ok := f.PIDs[name]
	if !ok {
		return dbus.FakeReply{ErrName: "org.freedesktop.DBus.Error.NameHasNoOwner"}
	}
	out := &dbus.Encoder{}
	out.PutUint32(pid)

	return dbus.FakeReply{Sig: "u", Body: out.Buf}
}

func (f *FakeAtspi) property(node *FakeAccessible, args []any) dbus.FakeReply {
	out := &dbus.Encoder{}
	switch args[1] {
	case "Name":
		putVariantString(out, node.Name)
	case "Description":
		putVariantString(out, node.Desc)
	case "CurrentValue":
		putVariantFloat(out, node.Number)
	default:
		return dbus.FakeReply{ErrName: "org.freedesktop.DBus.Error.UnknownProperty"}
	}

	return dbus.FakeReply{Sig: "v", Body: out.Buf}
}

var (
	registryNode = Ref{Bus: registryBus, Path: registryPath}
	AppA         = Ref{Bus: ":1.10", Path: "/org/a11y/atspi/accessible/root"}
	AppB         = Ref{Bus: ":1.11", Path: "/org/a11y/atspi/accessible/root"}
)

func ObjectRef(index string) Ref {
	return Ref{Bus: AppB.Bus, Path: "/org/a11y/atspi/accessible/" + index}
}

// NewEditorApp builds the fake desktop: application A belongs to another
// process, application B owns a titled editor frame and a decoy frame.
func NewEditorApp() *FakeAtspi {
	f := &FakeAtspi{
		Nodes: map[Ref]*FakeAccessible{},
		PIDs:  map[string]uint32{AppA.Bus: OtherPID, AppB.Bus: TestPID},
	}
	editor, decoy := ObjectRef("1"), ObjectRef("2")
	f.Add(registryNode, &FakeAccessible{Role: "desktop frame", Children: []Ref{AppA, AppB}})
	f.Add(AppA, &FakeAccessible{Role: "application", Children: []Ref{ObjectRef("90")}})
	f.Add(ObjectRef("90"), &FakeAccessible{
		Role:    "frame",
		Name:    "Editor",
		Ifaces:  []string{ifaceComponent},
		Extents: [4]int32{100, 50, 400, 300},
	})
	f.Add(AppB, &FakeAccessible{Role: "application", Children: []Ref{editor, decoy}})
	f.Add(decoy, &FakeAccessible{
		Role:    "frame",
		Name:    "Other",
		Ifaces:  []string{ifaceComponent},
		Extents: [4]int32{0, 0, 10, 10},
	})
	f.Add(editor, &FakeAccessible{
		Role:     "frame",
		Name:     "Editor",
		Desc:     "main window",
		States:   StateWords(stateShowing),
		Ifaces:   []string{ifaceAccessible, ifaceComponent},
		Extents:  [4]int32{100, 50, 400, 300},
		Children: []Ref{ObjectRef("10"), ObjectRef("11"), ObjectRef("12"), ObjectRef("13")},
	})
	f.Add(ObjectRef("10"), &FakeAccessible{
		Role:    "push button",
		Name:    "Save",
		Desc:    "Save the file",
		States:  StateWords(stateEnabled, stateSensitive, stateFocused),
		Ifaces:  []string{ifaceComponent, ifaceAction},
		Extents: [4]int32{110, 60, 80, 24},
		Actions: []string{"click", "press"},
	})
	f.Add(ObjectRef("11"), &FakeAccessible{
		Role:    "password text",
		Name:    "Password",
		States:  StateWords(stateEnabled, stateEditable),
		Ifaces:  []string{ifaceComponent, ifaceText},
		Extents: [4]int32{110, 100, 200, 24},
		Text:    "hunter2",
	})
	f.Add(ObjectRef("12"), &FakeAccessible{
		Role:    "entry",
		Name:    "Name",
		States:  StateWords(stateSensitive, stateEditable),
		Ifaces:  []string{ifaceComponent, ifaceText},
		Extents: [4]int32{110, 140, 200, 24},
		Text:    "Ada",
	})
	f.Add(ObjectRef("13"), &FakeAccessible{
		Role:     "filler",
		States:   StateWords(stateShowing),
		Ifaces:   []string{ifaceComponent},
		Extents:  [4]int32{-1, -1, 0, 0},
		Children: []Ref{ObjectRef("14"), ObjectRef("15")},
	})
	f.Add(ObjectRef("14"), &FakeAccessible{
		Role:    "slider",
		Name:    "Volume",
		States:  StateWords(stateSensitive),
		Ifaces:  []string{ifaceValue},
		Number:  0.5,
		NoState: false,
	})
	f.Add(ObjectRef("15"), &FakeAccessible{
		Role:    "check box",
		Name:    "Broken",
		NoState: true,
	})

	return f
}

// NewWaylandApps extends the editor desktop with an active frame in app A.
func NewWaylandApps() *FakeAtspi {
	f := NewEditorApp()
	f.Nodes[AppA].Name = "viewer"
	f.Nodes[AppB].Name = "editor-app"
	f.Nodes[ObjectRef("90")].States = StateWords(stateActive, stateShowing)

	return f
}

// StateWords builds the two-word AT-SPI state set with the given bits.
func StateWords(states ...uint) []uint32 {
	words := make([]uint32, 2)
	for _, state := range states {
		words[state/32] |= 1 << (state % 32)
	}

	return words
}

func putRefs(e *dbus.Encoder, refs []Ref) {
	e.PutArray(8, func() {
		for _, ref := range refs {
			e.Align(8)
			e.PutString(ref.Bus)
			e.PutString(ref.Path)
		}
	})
}

func putStrings(e *dbus.Encoder, items []string) {
	e.PutArray(4, func() {
		for _, item := range items {
			e.PutString(item)
		}
	})
}

func putWords(e *dbus.Encoder, words []uint32) {
	e.PutArray(4, func() {
		for _, word := range words {
			e.PutUint32(word)
		}
	})
}

func putActions(e *dbus.Encoder, names []string) {
	e.PutArray(8, func() {
		for _, name := range names {
			e.Align(8)
			e.PutString(name)
			e.PutString("")
			e.PutString("")
		}
	})
}

func putExtents(e *dbus.Encoder, values [4]int32) {
	e.Align(8)
	for _, value := range values {
		e.PutInt32(value)
	}
}

func putVariantString(e *dbus.Encoder, text string) { e.PutVariant(dbus.Var(text)) }

func putVariantFloat(e *dbus.Encoder, number float64) { e.PutVariant(dbus.Var(number)) }
