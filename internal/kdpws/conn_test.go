package kdpws

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// Bound both ends of a test exchange if the peer stops responding.
const socketTimeout = 3 * time.Second

func TestHandshake(t *testing.T) {
	for _, tc := range []struct {
		host, origin string
		status       int
	}{
		{host: "localhost", origin: "", status: http.StatusBadRequest},
		{host: "[::1]:80", origin: "http://[::1]:80", status: http.StatusBadRequest},
		{host: "127.0.0.1:90", origin: "http://127.0.0.1:91", status: http.StatusForbidden},
		{host: "localhost", origin: "null", status: http.StatusForbidden},
		{host: "other.invalid", origin: "", status: http.StatusForbidden},
		{host: "localhost.other.invalid", origin: "", status: http.StatusForbidden},
	} {
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		r.RemoteAddr = "127.0.0.1:9000"
		r.Host = tc.host
		if tc.origin != "" {
			r.Header.Set("Origin", tc.origin)
		}

		w := httptest.NewRecorder()
		if Upgrade(w, r) != nil || w.Code != tc.status {
			t.Errorf("%+v: %d", tc, w.Code)
		}
	}

	if accept("dGhlIHNhbXBsZSBub25jZQ==") != "s3pPLMBiTxaQ9kYGzzhZRbK+xOo=" {
		t.Fatal("RFC accept")
	}

	srv := httptest.NewServer(http.HandlerFunc(echoMessages))
	defer srv.Close()

	conn, err := Dial(t.Context(), "ws"+strings.TrimPrefix(srv.URL, "http"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.stop()
	_ = conn.socket.SetReadDeadline(time.Now().Add(socketTimeout))

	for _, size := range []int{0, 125, 126, 65535, 65536} {
		msg := bytes.Repeat([]byte("a"), size)
		if !conn.Send(msg) {
			t.Fatal("queue full")
		}

		got, err := conn.Read()
		if err != nil || !bytes.Equal(got, msg) {
			t.Fatalf("%d: %v %d", size, err, len(got))
		}
	}

	conn.Close()
	if _, err = conn.Read(); !errors.Is(err, io.EOF) {
		t.Errorf("close: %v", err)
	}
}

// echoMessages sends each complete message back to the test client.
func echoMessages(w http.ResponseWriter, r *http.Request) {
	conn := Upgrade(w, r)
	if conn == nil {
		return
	}

	for {
		msg, err := conn.Read()
		if err != nil {
			return
		}
		conn.Send(msg)
	}
}

// pair connects a server to a peer that sends raw frames.
func pair(t *testing.T) (*Conn, net.Conn) {
	t.Helper()

	socket, peer := net.Pipe()
	conn := start(socket, bufio.NewReader(socket), server)
	t.Cleanup(func() {
		conn.stop()
		_ = peer.Close()
	})

	_ = peer.SetDeadline(time.Now().Add(socketTimeout))

	return conn, peer
}

func TestLatestWhileWriterBlocked(t *testing.T) {
	conn, peer := pair(t)
	conn.ReplaceLatest([]byte("first"))
	if _, err := peer.Read(make([]byte, 1)); err != nil {
		t.Fatal(err)
	}

	for range queueSize * 2 {
		conn.ReplaceLatest([]byte("old"))
	}
	conn.ReplaceLatest([]byte("new"))

	select {
	case <-conn.Done():
		t.Fatal("state overflow closed the connection")
	case msg := <-conn.latest:
		if string(msg.data) != "new" || len(conn.queue) != 0 {
			t.Fatal("stale state retained or queued with ordered messages")
		}
	default:
		t.Fatal("missing unread state")
	}
}

func TestInvalidFrames(t *testing.T) {
	for _, tc := range []struct {
		name string
		wire []byte
		code uint16
	}{
		{name: "mask", wire: []byte{129, 0}, code: 1002},
		{name: "fragmented ping", wire: []byte{9, 128}, code: 1002},
		{
			name: "oversize",
			wire: binary.BigEndian.AppendUint64([]byte{129, 255}, MaxMessage+1),
			code: 1009,
		},
		{name: "continuation", wire: []byte{128, 128, 0, 0, 0, 0}, code: 1002},
		{name: "invalid text", wire: []byte{129, 129, 0, 0, 0, 0, 255}, code: 1007},
		{name: "bad close", wire: []byte{136, 129, 0, 0, 0, 0, 1}, code: 1002},
	} {
		t.Run(tc.name, func(t *testing.T) {
			checkCloseFrame(t, tc.wire, tc.code)
		})
	}
}

// checkCloseFrame verifies the server's response to a malformed frame.
func checkCloseFrame(t *testing.T, wire []byte, code uint16) {
	t.Helper()

	conn, peer := pair(t)
	go func() { _, _ = conn.Read() }()

	if _, err := peer.Write(wire); err != nil {
		t.Fatal(err)
	}

	var reply [4]byte
	if _, err := io.ReadFull(peer, reply[:]); err != nil || reply[0] != 136 ||
		binary.BigEndian.Uint16(reply[2:]) != code {
		t.Fatalf("close %v: %v", reply, err)
	}
}

func TestFragmentPing(t *testing.T) {
	conn, peer := pair(t)
	got := make(chan string, 1)
	go func() {
		msg, _ := conn.Read()
		got <- string(msg)
	}()

	for _, op := range []byte{1, 137, 138, 128} {
		if _, err := peer.Write([]byte{op, 129, 1, 2, 3, 4, 'x' ^ 1}); err != nil {
			t.Fatal(err)
		}

		if op == 137 {
			var reply [3]byte
			if _, err := io.ReadFull(peer, reply[:]); err != nil || reply != [3]byte{138, 1, 'x'} {
				t.Fatal(reply, err)
			}
		}
	}

	select {
	case msg := <-got:
		if msg != "xx" {
			t.Error(msg)
		}
	case <-time.After(time.Second):
		t.Fatal("blocked")
	}
}

func TestSlowReader(t *testing.T) {
	conn, _ := pair(t)
	for range cap(conn.queue) + 2 {
		if !conn.Send([]byte("message")) {
			select {
			case <-conn.Done():
				return
			case <-time.After(2 * time.Second):
				t.Fatal("still connected")
			}
		}
	}
	t.Fatal("unbounded queue")
}
