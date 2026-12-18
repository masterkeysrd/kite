package devtools

import (
	"bufio"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/masterkeysrd/kite/devtools/kdp"
)

const (
	textFrame = 0x81
	masked    = 0x80
	maxShort  = 125
)

type upgrade struct {
	*httptest.ResponseRecorder
	conn net.Conn
}

var _ http.Hijacker = (*upgrade)(nil)

// Hijack gives the handler the server side of the in-memory socket.
func (u *upgrade) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	rw := bufio.NewReadWriter(bufio.NewReader(u.conn), bufio.NewWriter(u.conn))

	return u.conn, rw, nil
}

// Command sends one short masked text frame inside a synctest bubble.
func Command(t *testing.T, mux http.Handler, path, message string) <-chan error {
	t.Helper()

	server, peer := net.Pipe()
	t.Cleanup(func() { peer.Close() })
	r := httptest.NewRequest(http.MethodGet, "http://localhost"+path+"kdp", nil)
	r.RemoteAddr = "127.0.0.1:12345"
	r.Header.Set("Connection", "Upgrade")
	r.Header.Set("Upgrade", "websocket")
	r.Header.Set("Sec-WebSocket-Version", "13")
	r.Header.Set("Sec-WebSocket-Key", "dGhlIHNhbXBsZSBub25jZQ==")
	go mux.ServeHTTP(&upgrade{ResponseRecorder: httptest.NewRecorder(), conn: server}, r)

	reader := bufio.NewReader(peer)
	resp, err := http.ReadResponse(reader, r)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusSwitchingProtocols || len(message) > maxShort {
		t.Fatal(resp.Status, message)
	}

	header := []byte{textFrame, masked | byte(len(message)), 0, 0, 0, 0}
	if _, err := peer.Write(append(header, message...)); err != nil {
		t.Fatal(err)
	}

	done := make(chan error, 1)
	go func() {
		defer peer.Close()
		done <- readResult(reader)
	}()

	return done
}

func readResult(reader *bufio.Reader) error {
	var header [2]byte
	if _, err := io.ReadFull(reader, header[:]); err != nil {
		return err
	}
	if header[0] != textFrame || header[1] > maxShort {
		return io.ErrUnexpectedEOF
	}

	var reply struct {
		ID     int             `json:"id"`
		Error  *kdp.Error      `json:"error"`
		Result json.RawMessage `json:"result"`
	}
	limited := io.LimitReader(reader, int64(header[1]))
	if err := json.NewDecoder(limited).Decode(&reply); err != nil {
		return err
	}
	if reply.ID != 1 {
		return io.ErrUnexpectedEOF
	}
	if reply.Error != nil {
		return reply.Error
	}
	if string(reply.Result) != "{}" {
		return io.ErrUnexpectedEOF
	}

	return nil
}
