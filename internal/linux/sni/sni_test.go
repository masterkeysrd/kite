package sni

import (
	"bufio"
	"bytes"
	"fmt"
	"image"
	"image/color"
	"net"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/masterkeysrd/kite/core/menu"
	"github.com/masterkeysrd/kite/core/mouse"
	"github.com/masterkeysrd/kite/core/tray"
	"github.com/masterkeysrd/kite/internal/linux/dbus"
	"github.com/masterkeysrd/kite/internal/linux/dbusmenu"
)

func TestEncodeSNIPixmap(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 2, 1))
	img.SetNRGBA(0, 0, color.NRGBA{R: 0x11, G: 0x22, B: 0x33, A: 0xFF})
	img.SetNRGBA(1, 0, color.NRGBA{R: 0xAA, G: 0xBB, B: 0xCC, A: 0x80})

	w, h, argb := EncodeSNIPixmap(img)
	if w != 2 || h != 1 {
		t.Fatalf("size = (%d, %d), want (2, 1)", w, h)
	}
	want := []byte{
		0xFF, 0x11, 0x22, 0x33,
		0x80, 0xAA, 0xBB, 0xCC,
	}
	if !bytes.Equal(argb, want) {
		t.Fatalf("argb = %x, want %x", argb, want)
	}

	if w0, h0, b0 := EncodeSNIPixmap(nil); w0 != 0 || h0 != 0 || b0 != nil {
		t.Fatalf("nil EncodeSNIPixmap = (%d, %d, %v)", w0, h0, b0)
	}
}

func TestIsDarkTrayBar(t *testing.T) {
	if !isDarkTrayBar(false, "ubuntu:GNOME") {
		t.Fatal("expected GNOME/Ubuntu top tray bar to be treated as dark")
	}
	if isDarkTrayBar(false, "KDE") {
		t.Fatal("expected KDE light mode tray bar to be treated as light")
	}
	if !isDarkTrayBar(true, "KDE") {
		t.Fatal("expected KDE dark mode tray bar to be treated as dark")
	}
}

func TestItemWireProtocolOverPipe(t *testing.T) {
	clientConn, busConn := net.Pipe()
	defer clientConn.Close()
	defer busConn.Close()

	var (
		mu      sync.Mutex
		signals []dbus.Message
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
					e.WriteString(":1.42")
					sendMsg(dbus.Message{
						Type:        dbus.TypeMethodReturn,
						Serial:      nextBusSerial(),
						Destination: ":1.42",
						ReplySerial: msg.Serial,
						Signature:   "s",
						Body:        e.Bytes(),
					})
				case msg.Interface == dbus.Interface && msg.Member == "RequestName":
					e := dbus.NewEncoder()
					e.WriteUint32(1)
					sendMsg(dbus.Message{
						Type:        dbus.TypeMethodReturn,
						Serial:      nextBusSerial(),
						Destination: ":1.42",
						ReplySerial: msg.Serial,
						Signature:   "u",
						Body:        e.Bytes(),
					})
				case msg.Interface == dbus.Interface && msg.Member == "AddMatch":
					sendMsg(dbus.Message{
						Type:        dbus.TypeMethodReturn,
						Serial:      nextBusSerial(),
						Destination: ":1.42",
						ReplySerial: msg.Serial,
					})
				case msg.Interface == sniWatcherInterface && msg.Member == "RegisterStatusNotifierItem":
					svc, _ := dbus.NewDecoder(msg.Body).ReadString()
					wantPrefix := fmt.Sprintf("org.kde.StatusNotifierItem-%d-", os.Getpid())
					if !strings.HasPrefix(svc, wantPrefix) {
						t.Errorf("registered service = %q, want prefix %q", svc, wantPrefix)
					}
					sendMsg(dbus.Message{
						Type:        dbus.TypeMethodReturn,
						Serial:      nextBusSerial(),
						Destination: ":1.42",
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
	item, err := newItemWithConn(clientConn, br)
	if err != nil {
		t.Fatalf("newItemWithConn: %v", err)
	}

	var clicks []tray.ClickEvent
	var menuClicks int
	item.OnClick(func(ev tray.ClickEvent) {
		mu.Lock()
		clicks = append(clicks, ev)
		mu.Unlock()
	})

	img := image.NewNRGBA(image.Rect(0, 0, 2, 2))
	img.SetNRGBA(0, 0, color.NRGBA{R: 10, G: 20, B: 30, A: 255})
	item.SetIcon(tray.Icon{Image: img})
	item.SetTitle("KiteTray")
	item.SetTooltip("Kite Status")
	item.SetMenu(menu.New(
		menu.Item{ID: "quit", Label: "Quit", OnClick: func() {
			mu.Lock()
			menuClicks++
			mu.Unlock()
		}},
	))

	// Send Activate(120, 24) from the simulated host.
	actEnc := dbus.NewEncoder()
	actEnc.WriteInt32(120)
	actEnc.WriteInt32(24)
	outgoing <- dbus.Message{
		Type:      dbus.TypeMethodCall,
		Serial:    101,
		Sender:    ":1.1",
		Path:      sniPath,
		Interface: sniInterface,
		Member:    "Activate",
		Signature: "ii",
		Body:      actEnc.Bytes(),
	}

	// Send dbusmenu Event(id=1, "clicked").
	evEnc := dbus.NewEncoder()
	evEnc.WriteInt32(1)
	evEnc.WriteString("clicked")
	_ = evEnc.WriteVariant(dbus.Variant{Signature: "s", Value: ""})
	evEnc.WriteUint32(0)
	outgoing <- dbus.Message{
		Type:      dbus.TypeMethodCall,
		Serial:    102,
		Sender:    ":1.1",
		Path:      dbusmenu.DefaultPath,
		Interface: dbusmenu.Interface,
		Member:    "Event",
		Signature: "isvu",
		Body:      evEnc.Bytes(),
	}

	// Query SNI Properties.GetAll.
	propEnc := dbus.NewEncoder()
	propEnc.WriteString(sniInterface)
	outgoing <- dbus.Message{
		Type:      dbus.TypeMethodCall,
		Serial:    103,
		Sender:    ":1.1",
		Path:      sniPath,
		Interface: dbus.PropsInterface,
		Member:    "GetAll",
		Signature: "s",
		Body:      propEnc.Bytes(),
	}

	// Query dbusmenu GetLayout.
	layEnc := dbus.NewEncoder()
	layEnc.WriteInt32(0)
	layEnc.WriteInt32(-1)
	_ = layEnc.WriteValue("as", []string{})
	outgoing <- dbus.Message{
		Type:      dbus.TypeMethodCall,
		Serial:    104,
		Sender:    ":1.1",
		Path:      dbusmenu.DefaultPath,
		Interface: dbusmenu.Interface,
		Member:    "GetLayout",
		Signature: "iias",
		Body:      layEnc.Bytes(),
	}

	repliedTo := func(serial uint32) bool {
		for _, m := range signals {
			if m.Type == dbus.TypeMethodReturn && m.ReplySerial == serial {
				return true
			}
		}
		return false
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		mu.Lock()
		done := len(clicks) == 1 && menuClicks == 1 && len(signals) >= 8 &&
			repliedTo(103) && repliedTo(104)
		mu.Unlock()
		if done {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}

	mu.Lock()
	if len(clicks) != 1 ||
		clicks[0].Button != mouse.ButtonLeft ||
		!clicks[0].HasAnchor ||
		clicks[0].Anchor.Origin.X != 120 ||
		clicks[0].Anchor.Origin.Y != 24 {
		t.Fatalf("unexpected clicks: %+v", clicks)
	}
	if menuClicks != 1 {
		t.Fatalf("menuClicks = %d, want 1", menuClicks)
	}

	var gotNewIcon, gotNewTitle, gotNewTip, gotLayoutUpdated, gotGetAll, gotGetLayout bool
	for _, m := range signals {
		switch {
		case m.Type == dbus.TypeSignal && m.Member == "NewIcon":
			gotNewIcon = true
		case m.Type == dbus.TypeSignal && m.Member == "NewTitle":
			gotNewTitle = true
		case m.Type == dbus.TypeSignal && m.Member == "NewToolTip":
			gotNewTip = true
		case m.Type == dbus.TypeSignal && m.Member == "LayoutUpdated":
			gotLayoutUpdated = true
		case m.Type == dbus.TypeMethodReturn && m.ReplySerial == 103:
			raw, err := dbus.NewDecoder(m.Body).ReadValue("a{sv}")
			if err != nil {
				t.Fatalf("decode GetAll: %v", err)
			}
			props := raw.(map[string]dbus.Variant)
			if props["Title"].Value != "KiteTray" || props["Menu"].Value != dbusmenu.DefaultPath {
				t.Fatalf("unexpected SNI GetAll props: %+v", props)
			}
			pix := props["IconPixmap"].Value.([]any)
			if len(pix) != 1 {
				t.Fatalf("expected 1 IconPixmap, got %d", len(pix))
			}
			gotGetAll = true
		case m.Type == dbus.TypeMethodReturn && m.ReplySerial == 104:
			d := dbus.NewDecoder(m.Body)
			rev, err := d.ReadUint32()
			if err != nil || rev != 2 {
				t.Fatalf("GetLayout rev = (%d, %v), want 2", rev, err)
			}
			gotGetLayout = true
		}
	}
	mu.Unlock()

	if !gotNewIcon || !gotNewTitle || !gotNewTip || !gotLayoutUpdated || !gotGetAll || !gotGetLayout {
		t.Fatalf("missing expected signals/replies: icon=%v title=%v tip=%v layoutUpd=%v getAll=%v getLayout=%v",
			gotNewIcon, gotNewTitle, gotNewTip, gotLayoutUpdated, gotGetAll, gotGetLayout)
	}

	if err := item.Close(); err != nil {
		t.Fatalf("item.Close: %v", err)
	}
	close(outgoing)
	_ = busConn.Close()
	<-busDone
}

func TestItemDegradesGracefullyWithoutWatcher(t *testing.T) {
	clientConn, busConn := net.Pipe()
	defer clientConn.Close()
	defer busConn.Close()

	busDone := make(chan struct{})
	go func() {
		defer close(busDone)
		br := bufio.NewReader(busConn)
		if b, err := br.ReadByte(); err != nil || b != 0 {
			return
		}
		if line, err := br.ReadString('\n'); err != nil || !strings.HasPrefix(line, "AUTH EXTERNAL ") {
			return
		}
		_, _ = busConn.Write([]byte("OK 0123456789abcdef\r\n"))
		if line, err := br.ReadString('\n'); err != nil || strings.TrimSpace(line) != "BEGIN" {
			return
		}
		serial := uint32(1)
		send := func(m dbus.Message) {
			raw, err := dbus.MarshalMessage(m)
			if err == nil {
				_, _ = busConn.Write(raw)
			}
		}
		for {
			msg, err := dbus.ReadMessage(br)
			if err != nil {
				return
			}
			if msg.Type != dbus.TypeMethodCall {
				continue
			}
			serial++
			switch {
			case msg.Interface == dbus.Interface && msg.Member == "Hello":
				e := dbus.NewEncoder()
				e.WriteString(":1.99")
				send(dbus.Message{Type: dbus.TypeMethodReturn, Serial: serial, Destination: ":1.99", ReplySerial: msg.Serial, Signature: "s", Body: e.Bytes()})
			case msg.Interface == dbus.Interface && msg.Member == "RequestName":
				e := dbus.NewEncoder()
				e.WriteUint32(1)
				send(dbus.Message{Type: dbus.TypeMethodReturn, Serial: serial, Destination: ":1.99", ReplySerial: msg.Serial, Signature: "u", Body: e.Bytes()})
			case msg.Interface == dbus.Interface && msg.Member == "AddMatch":
				send(dbus.Message{Type: dbus.TypeMethodReturn, Serial: serial, Destination: ":1.99", ReplySerial: msg.Serial})
			case msg.Interface == sniWatcherInterface && msg.Member == "RegisterStatusNotifierItem":
				e := dbus.NewEncoder()
				e.WriteString("The name org.kde.StatusNotifierWatcher was not provided by any .service files")
				send(dbus.Message{
					Type:        dbus.TypeError,
					Serial:      serial,
					Destination: ":1.99",
					ReplySerial: msg.Serial,
					ErrorName:   "org.freedesktop.DBus.Error.ServiceUnknown",
					Signature:   "s",
					Body:        e.Bytes(),
				})
			}
		}
	}()

	br, err := dbus.AuthenticateExternal(clientConn, 1000)
	if err != nil {
		t.Fatalf("AuthenticateExternal: %v", err)
	}
	item, err := newItemWithConn(clientConn, br)
	if err != nil {
		t.Fatalf("newItemWithConn should degrade gracefully when StatusNotifierWatcher is absent: %v", err)
	}
	if err := item.Close(); err != nil {
		t.Fatalf("item.Close: %v", err)
	}
	_ = busConn.Close()
	<-busDone
}

// TestWatcherPresent checks the tray host query: true only when the bus says
// org.kde.StatusNotifierWatcher has an owner; any error means no tray.
func TestWatcherPresent(t *testing.T) {
	tests := []struct {
		name  string
		reply func(serial, replyTo uint32) dbus.Message
		want  bool
	}{
		{"owned", ownerReply(true), true},
		{"not owned", ownerReply(false), false},
		{"bus error", func(serial, replyTo uint32) dbus.Message {
			return dbus.Message{
				Type:        dbus.TypeError,
				Serial:      serial,
				ReplySerial: replyTo,
				ErrorName:   "org.freedesktop.DBus.Error.Failed",
			}
		}, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			conn, stop := fakeOwnerBus(t, tc.reply)
			defer stop()
			if got := watcherPresent(conn); got != tc.want {
				t.Errorf("watcherPresent = %v, want %v", got, tc.want)
			}
		})
	}
}

func ownerReply(owned bool) func(serial, replyTo uint32) dbus.Message {
	return func(serial, replyTo uint32) dbus.Message {
		e := dbus.NewEncoder()
		e.WriteBool(owned)
		return dbus.Message{
			Type:        dbus.TypeMethodReturn,
			Serial:      serial,
			ReplySerial: replyTo,
			Signature:   "b",
			Body:        e.Bytes(),
		}
	}
}

// fakeOwnerBus serves Hello and answers NameHasOwner with reply, returning a
// client connection and a function that shuts the fake bus down.
func fakeOwnerBus(
	t *testing.T,
	reply func(serial, replyTo uint32) dbus.Message,
) (*dbus.Conn, func()) {
	t.Helper()
	clientConn, busConn := net.Pipe()
	done := make(chan struct{})
	go func() {
		defer close(done)
		br := bufio.NewReader(busConn)
		if b, err := br.ReadByte(); err != nil || b != 0 {
			return
		}
		if _, err := br.ReadString('\n'); err != nil {
			return
		}
		_, _ = busConn.Write([]byte("OK 0123456789abcdef\r\n"))
		if _, err := br.ReadString('\n'); err != nil {
			return
		}
		serial := uint32(1)
		for {
			msg, err := dbus.ReadMessage(br)
			if err != nil {
				return
			}
			if msg.Type != dbus.TypeMethodCall {
				continue
			}
			serial++
			var out dbus.Message
			switch msg.Member {
			case "Hello":
				e := dbus.NewEncoder()
				e.WriteString(":1.99")
				out = dbus.Message{
					Type:        dbus.TypeMethodReturn,
					Serial:      serial,
					ReplySerial: msg.Serial,
					Signature:   "s",
					Body:        e.Bytes(),
				}
			case "NameHasOwner":
				out = reply(serial, msg.Serial)
			default:
				continue
			}
			if raw, err := dbus.MarshalMessage(out); err == nil {
				_, _ = busConn.Write(raw)
			}
		}
	}()
	br, err := dbus.AuthenticateExternal(clientConn, 1000)
	if err != nil {
		t.Fatalf("AuthenticateExternal: %v", err)
	}
	conn, err := dbus.NewConn(clientConn, br)
	if err != nil {
		t.Fatalf("NewConn: %v", err)
	}
	return conn, func() {
		_ = conn.Close()
		_ = busConn.Close()
		<-done
	}
}

func ownerChangedSignal(name, oldOwner, newOwner string) dbus.Message {
	e := dbus.NewEncoder()
	e.WriteString(name)
	e.WriteString(oldOwner)
	e.WriteString(newOwner)
	return dbus.Message{
		Type:      dbus.TypeSignal,
		Interface: dbus.Interface,
		Member:    "NameOwnerChanged",
		Signature: "sss",
		Body:      e.Bytes(),
	}
}

// TestSupportWatcherReportsTrayHostChanges checks that the watcher reports
// every appearance and disappearance of the tray host in order, and nothing for
// other bus names, repeated state or other signals.
func TestSupportWatcherReportsTrayHostChanges(t *testing.T) {
	tests := []struct {
		name string
		msgs []dbus.Message
		want []bool
	}{
		{
			"appears then disappears",
			[]dbus.Message{
				ownerChangedSignal(sniWatcherService, "", ":1.5"),
				ownerChangedSignal(sniWatcherService, ":1.5", ""),
			},
			[]bool{true, false},
		},
		{
			"other names are ignored",
			[]dbus.Message{ownerChangedSignal("org.example.Other", "", ":1.6")},
			nil,
		},
		{
			"an unchanged state is not reported twice",
			[]dbus.Message{
				ownerChangedSignal(sniWatcherService, "", ":1.5"),
				ownerChangedSignal(sniWatcherService, ":1.5", ":1.7"),
			},
			[]bool{true},
		},
		{
			"other signals are ignored",
			[]dbus.Message{{Type: dbus.TypeSignal, Interface: dbus.Interface, Member: "Other"}},
			nil,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var got []bool
			w := &SupportWatcher{onChange: func(present bool) { got = append(got, present) }}
			for _, msg := range tc.msgs {
				w.handleSignal(msg)
			}
			if !slices.Equal(got, tc.want) {
				t.Fatalf("reported %v, want %v", got, tc.want)
			}
			if wantPresent := len(tc.want) > 0 && tc.want[len(tc.want)-1]; w.Present() != wantPresent {
				t.Fatalf("Present() = %v, want %v", w.Present(), wantPresent)
			}
		})
	}
}

func BenchmarkEncodeSNIPixmap(b *testing.B) {
	img := image.NewNRGBA(image.Rect(0, 0, 24, 24))
	for y := range 24 {
		for x := range 24 {
			img.SetNRGBA(x, y, color.NRGBA{R: uint8(x * 10), G: uint8(y * 10), B: 200, A: 255})
		}
	}

	b.ReportAllocs()
	var sink []byte
	for b.Loop() {
		_, _, sink = EncodeSNIPixmap(img)
	}
	_ = sink
}
