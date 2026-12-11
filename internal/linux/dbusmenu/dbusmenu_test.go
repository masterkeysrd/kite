package dbusmenu

import (
	"bufio"
	"bytes"
	"image"
	"image/color"
	"image/png"
	"net"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/masterkeysrd/kite/core/menu"
	"github.com/masterkeysrd/kite/internal/linux/dbus"
)

func TestTintTemplateImage(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 2, 1))
	src.SetNRGBA(0, 0, color.NRGBA{R: 0, G: 0, B: 0, A: 200})
	src.SetNRGBA(1, 0, color.NRGBA{R: 12, G: 34, B: 56, A: 0})

	untouched := TintTemplateImage(src, false, true)
	if got := color.NRGBAModel.Convert(untouched.At(0, 0)).(color.NRGBA); got != (color.NRGBA{R: 0, G: 0, B: 0, A: 200}) {
		t.Fatalf("template=false mutated pixel to %+v", got)
	}

	darkImg := TintTemplateImage(src, true, true)
	if got := color.NRGBAModel.Convert(darkImg.At(0, 0)).(color.NRGBA); got != (color.NRGBA{R: 0xF5, G: 0xF5, B: 0xF5, A: 200}) {
		t.Fatalf("dark template pixel = %+v, want {245 245 245 200}", got)
	}
	if got := color.NRGBAModel.Convert(darkImg.At(1, 0)).(color.NRGBA); got.A != 0 {
		t.Fatalf("transparent pixel became opaque: %+v", got)
	}

	lightImg := TintTemplateImage(src, true, false)
	if got := color.NRGBAModel.Convert(lightImg.At(0, 0)).(color.NRGBA); got != (color.NRGBA{R: 0x1C, G: 0x1C, B: 0x1C, A: 200}) {
		t.Fatalf("light template pixel = %+v, want {28 28 28 200}", got)
	}
}

func TestDBusMenuLayoutAndDispatch(t *testing.T) {
	srv := NewServer()
	var calls []string

	iconImg := image.NewNRGBA(image.Rect(0, 0, 4, 4))
	iconImg.SetNRGBA(0, 0, color.NRGBA{R: 0, G: 128, B: 255, A: 255})

	m1 := menu.New(
		menu.Item{
			ID:       "open",
			Label:    "Open",
			Shortcut: "primary+o",
			Checked:  true,
			Icon:     menu.Icon{Image: iconImg},
			OnClick:  func() { calls = append(calls, "open") },
		},
		menu.Separator(),
		menu.Submenu("Recent",
			menu.Item{ID: "doc1", Label: "Doc 1", OnClick: func() { calls = append(calls, "doc1") }},
			menu.Item{ID: "disabled", Label: "Disabled", Disabled: true, OnClick: func() { calls = append(calls, "bad") }},
		),
	)
	rev := srv.SetMenu(m1)
	if rev != 2 {
		t.Fatalf("rev = %d, want 2", rev)
	}

	gotRev, root, ok := srv.GetLayout(0, -1, nil)
	if !ok || gotRev != 2 || len(root.Children) != 3 {
		t.Fatalf("GetLayout = (%d, %+v, %v)", gotRev, root, ok)
	}

	openNode := root.Children[0]
	if openNode.Props["label"].Value != "Open" || openNode.Props["toggle-type"].Value != "checkmark" || openNode.Props["toggle-state"].Value != int32(1) {
		t.Fatalf("unexpected open props: %+v", openNode.Props)
	}
	if !reflect.DeepEqual(openNode.Props["shortcut"].Value, [][]string{{"Control", "o"}}) {
		t.Fatalf("unexpected shortcut: %#v", openNode.Props["shortcut"].Value)
	}
	if pngBytes, _ := openNode.Props["icon-data"].Value.([]byte); len(pngBytes) == 0 {
		t.Fatal("expected icon-data PNG bytes")
	}

	if root.Children[1].Props["type"].Value != "separator" {
		t.Fatalf("expected separator, got %+v", root.Children[1].Props)
	}

	recent := root.Children[2]
	if recent.Props["children-display"].Value != "submenu" || len(recent.Children) != 2 {
		t.Fatalf("unexpected submenu: %+v", recent)
	}

	if fn, ok := srv.LookupClick(openNode.ID); !ok || fn == nil {
		t.Fatal("expected click handler for Open")
	} else {
		fn()
	}
	if fn, ok := srv.LookupClick(recent.Children[0].ID); !ok || fn == nil {
		t.Fatal("expected click handler for Doc 1")
	} else {
		fn()
	}
	if fn, _ := srv.LookupClick(recent.Children[1].ID); fn != nil {
		t.Fatal("disabled item must not return click handler")
	}
	if !reflect.DeepEqual(calls, []string{"open", "doc1"}) {
		t.Fatalf("calls = %v, want [open doc1]", calls)
	}

	// Replacing the menu preserves stable int32 IDs for matching string IDs.
	rev2 := srv.SetMenu(menu.New(menu.Item{ID: "open", Label: "Open Updated"}))
	if rev2 != 3 {
		t.Fatalf("rev2 = %d, want 3", rev2)
	}
	_, root2, _ := srv.GetLayout(0, 1, nil)
	if len(root2.Children) != 1 || root2.Children[0].ID != openNode.ID {
		t.Fatalf("expected stable ID %d, got %+v", openNode.ID, root2.Children)
	}
}

func TestDBusMenuDarkTemplateIconTintsAndRebuilds(t *testing.T) {
	srv := NewServer()
	img := image.NewNRGBA(image.Rect(0, 0, 2, 2))
	img.SetNRGBA(0, 0, color.NRGBA{R: 0, G: 0, B: 0, A: 255})

	m := menu.New(menu.Item{ID: "a", Label: "Action", Icon: menu.TemplateIcon(img)})
	rev1 := srv.SetMenu(m)

	_, lightLayout, ok := srv.GetLayout(0, 2, nil)
	if !ok || len(lightLayout.Children) != 1 {
		t.Fatalf("light GetLayout ok=%v children=%d", ok, len(lightLayout.Children))
	}
	lightIcon := lightLayout.Children[0].Props["icon-data"].Value.([]byte)
	rev2, changed := srv.SetDarkIcons(true)
	if !changed || rev2 <= rev1 {
		t.Fatalf("SetDarkIcons(true) = (%d, %v), want changed and rev > %d", rev2, changed, rev1)
	}
	_, darkLayout, ok := srv.GetLayout(0, 2, nil)
	if !ok || len(darkLayout.Children) != 1 {
		t.Fatalf("dark GetLayout ok=%v children=%d", ok, len(darkLayout.Children))
	}
	darkIcon := darkLayout.Children[0].Props["icon-data"].Value.([]byte)
	if bytes.Equal(lightIcon, darkIcon) {
		t.Fatal("expected dark mode template menu icon PNG to differ from light mode PNG")
	}

	decoded, err := png.Decode(bytes.NewReader(darkIcon))
	if err != nil {
		t.Fatalf("png.Decode: %v", err)
	}
	if got := color.NRGBAModel.Convert(decoded.At(0, 0)).(color.NRGBA); got != (color.NRGBA{R: 0xF5, G: 0xF5, B: 0xF5, A: 255}) {
		t.Fatalf("dark menu icon pixel = %+v, want {245 245 245 255}", got)
	}
}

func TestAppMenuWireProtocolOverPipe(t *testing.T) {
	clientConn, busConn := net.Pipe()
	defer clientConn.Close()
	defer busConn.Close()

	var (
		mu             sync.Mutex
		signals        []dbus.Message
		registeredXID  uint32
		registeredPath dbus.ObjectPath
		unregisteredID uint32
	)
	outgoing := make(chan dbus.Message, 16)
	busDone := make(chan struct{})

	go func() {
		defer close(busDone)
		br := bufio.NewReader(busConn)
		b, err := br.ReadByte()
		if err != nil || b != 0 {
			return
		}
		line, err := br.ReadString('\n')
		if err != nil || !strings.HasPrefix(line, "AUTH EXTERNAL ") {
			return
		}
		_, _ = busConn.Write([]byte("OK 0123456789abcdef\r\n"))
		line, err = br.ReadString('\n')
		if err != nil || strings.TrimSpace(line) != "BEGIN" {
			return
		}

		var wmu sync.Mutex
		sendMsg := func(m dbus.Message) {
			raw, err := dbus.MarshalMessage(m)
			if err != nil {
				return
			}
			wmu.Lock()
			_, _ = busConn.Write(raw)
			wmu.Unlock()
		}

		go func() {
			for m := range outgoing {
				sendMsg(m)
			}
		}()

		var seq uint32 = 1
		nextBusSerial := func() uint32 {
			seq++
			return seq
		}

		for {
			msg, err := dbus.ReadMessage(br)
			if err != nil {
				return
			}
			switch msg.Type {
			case dbus.TypeSignal, dbus.TypeMethodReturn, dbus.TypeError:
				mu.Lock()
				signals = append(signals, msg)
				mu.Unlock()
			case dbus.TypeMethodCall:
				switch {
				case msg.Interface == dbus.Interface && msg.Member == "Hello":
					e := dbus.NewEncoder()
					e.WriteString(":1.99")
					sendMsg(dbus.Message{
						Type:        dbus.TypeMethodReturn,
						Serial:      nextBusSerial(),
						Destination: ":1.99",
						ReplySerial: msg.Serial,
						Signature:   "s",
						Body:        e.Bytes(),
					})
				case msg.Interface == appMenuRegistrarInterface && msg.Member == "RegisterWindow":
					d := dbus.NewDecoder(msg.Body)
					xid, _ := d.ReadUint32()
					path, _ := d.ReadObjectPath()
					mu.Lock()
					registeredXID = xid
					registeredPath = path
					mu.Unlock()
					sendMsg(dbus.Message{
						Type:        dbus.TypeMethodReturn,
						Serial:      nextBusSerial(),
						Destination: ":1.99",
						ReplySerial: msg.Serial,
					})
				case msg.Interface == appMenuRegistrarInterface && msg.Member == "UnregisterWindow":
					xid, _ := dbus.NewDecoder(msg.Body).ReadUint32()
					mu.Lock()
					unregisteredID = xid
					mu.Unlock()
					sendMsg(dbus.Message{
						Type:        dbus.TypeMethodReturn,
						Serial:      nextBusSerial(),
						Destination: ":1.99",
						ReplySerial: msg.Serial,
					})
				}
			}
		}
	}()

	br, err := dbus.AuthenticateExternal(clientConn, 1000)
	if err != nil {
		t.Fatalf("AuthenticateExternal: %v", err)
	}
	am, err := newAppMenuWithConn(clientConn, br)
	if err != nil {
		t.Fatalf("newAppMenuWithConn: %v", err)
	}

	if am.ServiceName() != ":1.99" {
		t.Fatalf("ServiceName = %q, want :1.99", am.ServiceName())
	}
	if !strings.HasPrefix(string(am.ObjectPath()), "/MenuBar/") {
		t.Fatalf("ObjectPath = %q, want /MenuBar/ prefix", am.ObjectPath())
	}

	var clicked bool
	var dispatched bool
	am.SetDispatcher(func(fn func()) {
		dispatched = true
		fn()
	})
	am.SetMenu(menu.New(
		menu.Submenu("File",
			menu.Item{ID: "new", Label: "New", OnClick: func() { clicked = true }},
		),
	))

	am.RegisterX11Window(0x12345)
	mu.Lock()
	gotXID, gotPath := registeredXID, registeredPath
	mu.Unlock()
	if gotXID != 0x12345 || gotPath != am.ObjectPath() {
		t.Fatalf("RegisterX11Window recorded (%#x, %q), want (0x12345, %q)", gotXID, gotPath, am.ObjectPath())
	}

	layEnc := dbus.NewEncoder()
	layEnc.WriteInt32(0)
	layEnc.WriteInt32(-1)
	_ = layEnc.WriteValue("as", []string{})
	outgoing <- dbus.Message{
		Type:      dbus.TypeMethodCall,
		Serial:    201,
		Sender:    ":1.1",
		Path:      am.ObjectPath(),
		Interface: Interface,
		Member:    "GetLayout",
		Signature: "iias",
		Body:      layEnc.Bytes(),
	}

	_, layout, ok := am.server.GetLayout(0, -1, nil)
	if !ok || len(layout.Children) != 1 || len(layout.Children[0].Children) != 1 {
		t.Fatalf("unexpected menu layout: %+v", layout)
	}
	leafID := layout.Children[0].Children[0].ID

	evEnc := dbus.NewEncoder()
	evEnc.WriteInt32(leafID)
	evEnc.WriteString("clicked")
	_ = evEnc.WriteVariant(dbus.Variant{Signature: "s", Value: ""})
	evEnc.WriteUint32(0)
	outgoing <- dbus.Message{
		Type:      dbus.TypeMethodCall,
		Serial:    202,
		Sender:    ":1.1",
		Path:      am.ObjectPath(),
		Interface: Interface,
		Member:    "Event",
		Signature: "isvu",
		Body:      evEnc.Bytes(),
	}

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		mu.Lock()
		gotLayout := false
		for _, m := range signals {
			if m.Type == dbus.TypeMethodReturn && m.ReplySerial == 201 {
				gotLayout = true
			}
		}
		mu.Unlock()
		if gotLayout && clicked && dispatched {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if !clicked || !dispatched {
		t.Fatalf("expected menu click dispatched (clicked=%v dispatched=%v)", clicked, dispatched)
	}

	am.UnregisterX11Window(0x12345)
	mu.Lock()
	gotUnreg := unregisteredID
	mu.Unlock()
	if gotUnreg != 0x12345 {
		t.Fatalf("UnregisterX11Window recorded %#x, want 0x12345", gotUnreg)
	}

	if err := am.Close(); err != nil {
		t.Fatalf("am.Close: %v", err)
	}
	close(outgoing)
	_ = busConn.Close()
	<-busDone
}

func BenchmarkServerGetLayout(b *testing.B) {
	srv := NewServer()
	srv.SetMenu(menu.New(
		menu.Submenu("File",
			menu.Item{ID: "new", Label: "New", Shortcut: "primary+n"},
			menu.Item{ID: "open", Label: "Open...", Shortcut: "primary+o"},
			menu.Item{ID: "save", Label: "Save", Shortcut: "primary+s"},
			menu.Item{ID: "saveas", Label: "Save As...", Shortcut: "primary+shift+s"},
			menu.Separator(),
			menu.Submenu("Recent",
				menu.Item{ID: "r1", Label: "main.go"},
				menu.Item{ID: "r2", Label: "window.go"},
				menu.Item{ID: "r3", Label: "menu.go"},
				menu.Item{ID: "r4", Label: "tray.go"},
			),
			menu.Separator(),
			menu.RoleItem(menu.RoleQuit),
		),
		menu.Submenu("Edit",
			menu.RoleItem(menu.RoleUndo),
			menu.RoleItem(menu.RoleRedo),
			menu.Separator(),
			menu.RoleItem(menu.RoleCut),
			menu.RoleItem(menu.RoleCopy),
			menu.RoleItem(menu.RolePaste),
			menu.RoleItem(menu.RoleSelectAll),
		),
		menu.Submenu("View",
			menu.Item{ID: "zoom.in", Label: "Zoom In", Shortcut: "primary+plus"},
			menu.Item{ID: "zoom.out", Label: "Zoom Out", Shortcut: "primary+minus"},
			menu.Item{ID: "sidebar", Label: "Show Sidebar", Checked: true},
			menu.Item{ID: "status", Label: "Show Status Bar", Checked: true},
		),
	))

	reqEnc := dbus.NewEncoder()
	reqEnc.WriteInt32(0)
	reqEnc.WriteInt32(-1)
	_ = reqEnc.WriteValue("as", []string{})
	req := dbus.Message{
		Type:      dbus.TypeMethodCall,
		Serial:    1,
		Path:      DefaultPath,
		Interface: Interface,
		Member:    "GetLayout",
		Signature: "iias",
		Body:      reqEnc.Bytes(),
	}

	b.ReportAllocs()
	var sink []byte
	for b.Loop() {
		_, sink, _, _ = srv.HandleMethodCall(req, nil)
	}
	_ = sink
}

func BenchmarkTintTemplateImage(b *testing.B) {
	img := image.NewNRGBA(image.Rect(0, 0, 24, 24))
	for y := range 24 {
		for x := range 24 {
			img.SetNRGBA(x, y, color.NRGBA{R: 0, G: 0, B: 0, A: uint8((x + y) * 5)})
		}
	}

	b.ReportAllocs()
	var sink image.Image
	for b.Loop() {
		sink = TintTemplateImage(img, true, true)
	}
	_ = sink
}

func BenchmarkEncodePNG(b *testing.B) {
	img := image.NewNRGBA(image.Rect(0, 0, 24, 24))
	for y := range 24 {
		for x := range 24 {
			img.SetNRGBA(x, y, color.NRGBA{R: uint8(x * 10), G: uint8(y * 10), B: 180, A: 255})
		}
	}

	b.ReportAllocs()
	var sink []byte
	for b.Loop() {
		sink = EncodePNG(img)
	}
	_ = sink
}

func ownerChanged(name, oldOwner, newOwner string) dbus.Message {
	e := dbus.NewEncoder()
	e.WriteString(name)
	e.WriteString(oldOwner)
	e.WriteString(newOwner)
	return dbus.Message{
		Type:      dbus.TypeSignal,
		Interface: dbus.Interface,
		Member:    "NameOwnerChanged",
		Body:      e.Bytes(),
	}
}

func TestRegistrarOwnerChange(t *testing.T) {
	tests := []struct {
		name        string
		msg         dbus.Message
		wantPresent bool
		wantOK      bool
	}{
		{"registrar appears", ownerChanged(appMenuRegistrarService, "", ":1.7"), true, true},
		{"registrar disappears", ownerChanged(appMenuRegistrarService, ":1.7", ""), false, true},
		{"other name", ownerChanged("org.example.Other", "", ":1.8"), false, false},
		{"other member", dbus.Message{
			Type: dbus.TypeSignal, Interface: dbus.Interface, Member: "NameAcquired",
		}, false, false},
		{"not a signal", dbus.Message{Type: dbus.TypeMethodCall}, false, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			present, ok := registrarOwnerChange(tc.msg)
			if present != tc.wantPresent || ok != tc.wantOK {
				t.Errorf("got (%v, %v), want (%v, %v)", present, ok, tc.wantPresent, tc.wantOK)
			}
		})
	}
}

func TestRegistrarWatcherReportsEachChangeOnce(t *testing.T) {
	var got []bool
	w := &RegistrarWatcher{onChange: func(present bool) { got = append(got, present) }}
	if w.Present() {
		t.Fatal("a new watcher must report no registrar")
	}
	for _, msg := range []dbus.Message{
		ownerChanged(appMenuRegistrarService, "", ":1.7"),
		ownerChanged(appMenuRegistrarService, ":1.7", ":1.9"),
		ownerChanged("org.example.Other", "", ":1.8"),
		ownerChanged(appMenuRegistrarService, ":1.9", ""),
	} {
		w.handleSignal(msg)
	}
	if want := []bool{true, false}; len(got) != 2 || got[0] != want[0] || got[1] != want[1] {
		t.Errorf("changes = %v, want %v (an owner handover is not a change)", got, want)
	}
	if w.Present() {
		t.Error("Present() = true after the registrar disappeared")
	}
}
