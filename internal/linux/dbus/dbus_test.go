package dbus

import (
	"bufio"
	"bytes"
	"encoding/hex"
	"fmt"
	"net"
	"reflect"
	"strings"
	"testing"
)

func TestDBusWirePrimitivesAndAlignment(t *testing.T) {
	e := NewEncoder()
	e.WriteUint8(0xAB)
	e.WriteBool(true)
	e.WriteInt32(-42)
	e.WriteUint32(0x12345678)
	e.WriteString("hello")
	e.WriteObjectPath("/StatusNotifierItem")
	e.WriteSignature("a{sv}")
	e.WriteUint64(0x1122334455667788)

	d := NewDecoder(e.Bytes())
	if b, err := d.ReadByte(); err != nil || b != 0xAB {
		t.Fatalf("ReadByte = (%#x, %v)", b, err)
	}
	if v, err := d.ReadBool(); err != nil || !v {
		t.Fatalf("ReadBool = (%v, %v)", v, err)
	}
	if v, err := d.ReadInt32(); err != nil || v != -42 {
		t.Fatalf("ReadInt32 = (%d, %v)", v, err)
	}
	if v, err := d.ReadUint32(); err != nil || v != 0x12345678 {
		t.Fatalf("ReadUint32 = (%#x, %v)", v, err)
	}
	if v, err := d.ReadString(); err != nil || v != "hello" {
		t.Fatalf("ReadString = (%q, %v)", v, err)
	}
	if v, err := d.ReadObjectPath(); err != nil || v != "/StatusNotifierItem" {
		t.Fatalf("ReadObjectPath = (%q, %v)", v, err)
	}
	if v, err := d.ReadSignature(); err != nil || v != "a{sv}" {
		t.Fatalf("ReadSignature = (%q, %v)", v, err)
	}
	if v, err := d.ReadUint64(); err != nil || v != 0x1122334455667788 {
		t.Fatalf("ReadUint64 = (%#x, %v)", v, err)
	}
}

func TestDBusWireEmptyStructArrayAlignment(t *testing.T) {
	e := NewEncoder()
	e.WriteUint8(1)
	if err := e.WriteValue("a(iiay)", []any(nil)); err != nil {
		t.Fatalf("WriteValue empty struct array: %v", err)
	}
	e.WriteUint32(99)

	d := NewDecoder(e.Bytes())
	if b, err := d.ReadByte(); err != nil || b != 1 {
		t.Fatalf("byte = (%d, %v)", b, err)
	}
	v, err := d.ReadValue("a(iiay)")
	if err != nil {
		t.Fatalf("ReadValue empty struct array: %v", err)
	}
	if items := v.([]any); len(items) != 0 {
		t.Fatalf("got %d items, want 0", len(items))
	}
	if tail, err := d.ReadUint32(); err != nil || tail != 99 {
		t.Fatalf("tail uint32 = (%d, %v), want 99", tail, err)
	}
}

func TestDBusWireMessageRoundTrip(t *testing.T) {
	body := NewEncoder()
	if err := body.WriteValue("a{sv}", map[string]Variant{
		"Title":  {Signature: "s", Value: "Kite"},
		"Active": {Signature: "b", Value: true},
		"Pixmap": {Signature: "a(iiay)", Value: []any{[]any{int32(2), int32(2), []byte{1, 2, 3, 4}}}},
	}); err != nil {
		t.Fatalf("encode body: %v", err)
	}

	orig := Message{
		Type:        TypeMethodReturn,
		Flags:       FlagNoReplyExpected,
		Serial:      7,
		ReplySerial: 3,
		Destination: ":1.99",
		Signature:   "a{sv}",
		Body:        body.Bytes(),
	}
	raw, err := MarshalMessage(orig)
	if err != nil {
		t.Fatalf("MarshalMessage: %v", err)
	}
	got, err := ReadMessage(bufio.NewReader(bytes.NewReader(raw)))
	if err != nil {
		t.Fatalf("ReadMessage: %v", err)
	}
	if got.Type != orig.Type || got.Serial != orig.Serial || got.ReplySerial != orig.ReplySerial || got.Signature != orig.Signature {
		t.Fatalf("header mismatch: got %+v, want %+v", got, orig)
	}
	decoded, err := NewDecoder(got.Body).ReadValue("a{sv}")
	if err != nil {
		t.Fatalf("decode body: %v", err)
	}
	props := decoded.(map[string]Variant)
	if props["Title"].Value != "Kite" || props["Active"].Value != true {
		t.Fatalf("unexpected decoded props: %+v", props)
	}
}

func TestParseBusAddress(t *testing.T) {
	tests := []struct {
		name    string
		in      string
		want    []BusAddress
		wantErr bool
	}{
		{
			name: "unix path",
			in:   "unix:path=/run/user/1000/bus",
			want: []BusAddress{{Transport: "unix", Params: map[string]string{"path": "/run/user/1000/bus"}}},
		},
		{
			name: "percent-escaped path and abstract with multiple entries",
			in:   "unix:abstract=/tmp/dbus-abc%20def,guid=1234;unix:path=/run/user/1000/bus",
			want: []BusAddress{
				{Transport: "unix", Params: map[string]string{"abstract": "/tmp/dbus-abc def", "guid": "1234"}},
				{Transport: "unix", Params: map[string]string{"path": "/run/user/1000/bus"}},
			},
		},
		{
			name:    "empty",
			in:      "   ",
			wantErr: true,
		},
		{
			name:    "bad escape",
			in:      "unix:path=/tmp/%ZZ",
			wantErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ParseBusAddress(tc.in)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error for %q", tc.in)
				}
				return
			}
			if err != nil {
				t.Fatalf("ParseBusAddress(%q) error: %v", tc.in, err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("ParseBusAddress(%q) = %+v, want %+v", tc.in, got, tc.want)
			}
		})
	}
}

func TestAuthenticateExternal(t *testing.T) {
	c1, c2 := net.Pipe()
	defer c1.Close()
	defer c2.Close()

	uid := 1000
	wantHex := hex.EncodeToString([]byte(fmt.Sprintf("%d", uid)))
	errCh := make(chan error, 1)

	go func() {
		br := bufio.NewReader(c2)
		b, err := br.ReadByte()
		if err != nil || b != 0 {
			errCh <- fmt.Errorf("expected nul byte, got %v, %v", b, err)
			return
		}
		line, err := br.ReadString('\n')
		if err != nil {
			errCh <- err
			return
		}
		if strings.TrimSpace(line) != "AUTH EXTERNAL "+wantHex {
			errCh <- fmt.Errorf("unexpected AUTH line %q", line)
			return
		}
		_, _ = c2.Write([]byte("OK 0123456789abcdef\r\n"))
		line, err = br.ReadString('\n')
		if err != nil || strings.TrimSpace(line) != "BEGIN" {
			errCh <- fmt.Errorf("expected BEGIN, got %q, %v", line, err)
			return
		}
		errCh <- nil
	}()

	br, err := AuthenticateExternal(c1, uid)
	if err != nil {
		t.Fatalf("AuthenticateExternal: %v", err)
	}
	if br == nil {
		t.Fatal("expected non-nil reader")
	}
	if serr := <-errCh; serr != nil {
		t.Fatalf("server error: %v", serr)
	}
}

func BenchmarkMarshalMessage(b *testing.B) {
	enc := NewEncoder()
	_ = enc.WriteValue("a{sv}", map[string]Variant{
		"label":        {Signature: "s", Value: "Save As..."},
		"enabled":      {Signature: "b", Value: true},
		"visible":      {Signature: "b", Value: true},
		"toggle-type":  {Signature: "s", Value: "checkmark"},
		"toggle-state": {Signature: "i", Value: int32(1)},
	})
	msg := Message{
		Type:        TypeMethodReturn,
		Serial:      42,
		Destination: ":1.99",
		ReplySerial: 7,
		Signature:   "a{sv}",
		Body:        enc.Bytes(),
	}

	b.ReportAllocs()
	var sink []byte
	for b.Loop() {
		var err error
		sink, err = MarshalMessage(msg)
		if err != nil {
			b.Fatal(err)
		}
	}
	_ = sink
}

func BenchmarkReadMessage(b *testing.B) {
	enc := NewEncoder()
	_ = enc.WriteValue("a{sv}", map[string]Variant{
		"label":        {Signature: "s", Value: "Save As..."},
		"enabled":      {Signature: "b", Value: true},
		"visible":      {Signature: "b", Value: true},
		"toggle-type":  {Signature: "s", Value: "checkmark"},
		"toggle-state": {Signature: "i", Value: int32(1)},
	})
	raw, err := MarshalMessage(Message{
		Type:        TypeMethodReturn,
		Serial:      42,
		Destination: ":1.99",
		ReplySerial: 7,
		Signature:   "a{sv}",
		Body:        enc.Bytes(),
	})
	if err != nil {
		b.Fatal(err)
	}

	var br bytes.Reader
	buf := bufio.NewReaderSize(&br, len(raw))
	b.ReportAllocs()
	var sink Message
	for b.Loop() {
		br.Reset(raw)
		buf.Reset(&br)
		sink, err = ReadMessage(buf)
		if err != nil {
			b.Fatal(err)
		}
	}
	_ = sink
}
