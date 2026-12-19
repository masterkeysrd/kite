package devtools

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/masterkeysrd/kite/devtools/kdp"
	"github.com/masterkeysrd/kite/devtools/protocol"
	"github.com/masterkeysrd/kite/gfx/gfxtest"
	"github.com/masterkeysrd/kite/internal/kdpws"
)

// Bound reads when a target never replies.
const replyTimeout = 2 * time.Second

func TestKDPDiscovery(t *testing.T) {
	parent := gfxtest.New(t, gfxtest.Config{})
	child := gfxtest.New(t, gfxtest.Config{})

	root, err := windowEngine(parent.Window)
	if err != nil {
		t.Fatal(err)
	}

	popup, err := windowEngine(child.Window)
	if err != nil {
		t.Fatal(err)
	}

	hub := &targetHub{ctx: t.Context()}
	hub.attach("main", root)
	srv := httptest.NewServer(hub)
	defer srv.Close()

	for _, tc := range []struct {
		path string
		want []byte
	}{
		{path: "/json/version", want: []byte(`"protocolVersion":"0.1"`)},
		{path: "/json/protocol", want: schema},
	} {
		r := httptest.NewRequest(http.MethodGet, srv.URL+tc.path, nil)
		r.RemoteAddr = "127.0.0.1:8000"
		w := httptest.NewRecorder()
		hub.ServeHTTP(w, r)
		if w.Code != http.StatusOK || !bytes.Contains(w.Body.Bytes(), tc.want) {
			t.Fatal(tc.path, w.Code)
		}

		r.Host = "foreign.invalid"
		w = httptest.NewRecorder()
		hub.ServeHTTP(w, r)
		if w.Code != http.StatusForbidden {
			t.Fatal(tc.path, w.Code)
		}
	}

	root.InspectPopup(popup)
	list, err := kdp.List(t.Context(), srv.URL)
	if err != nil || len(list) != 2 || list[1].Type != "popup" || list[1].ID == list[0].ID {
		t.Fatal(list, err)
	}

	conn, err := kdpws.Dial(t.Context(), list[1].URL)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()

	for _, tc := range []struct {
		msg  string
		code int
	}{
		{msg: `{`, code: protocol.ParseError},
		{msg: `{}`, code: protocol.InvalidRequest},
		{msg: `{"id":1,"method":"Other.call"}`, code: protocol.UnknownMethod},
		{
			msg:  `{"id":2,"method":"Document.waitIdle","params":{"timeoutMs":5}}`,
			code: protocol.NotResponding,
		},
	} {
		if !conn.Send([]byte(tc.msg)) {
			t.Fatal("closed")
		}

		data := readReply(t, conn)
		var r struct {
			Error kdp.Error `json:"error"`
		}
		if json.Unmarshal(data, &r) != nil || r.Error.Code != tc.code {
			t.Fatalf("%s: %s", tc.msg, data)
		}
	}

	child.Window.Close()
	list, err = kdp.List(t.Context(), srv.URL)
	if err != nil || len(list) != 1 || list[0].Type != "window" {
		t.Fatal(list, err)
	}

	if data := readReply(t, conn); data != nil {
		t.Fatalf("expected closure, got %s", data)
	}
}

// readReply fails the test rather than waiting indefinitely for a frame.
func readReply(t *testing.T, c *kdpws.Conn) []byte {
	t.Helper()

	reply := make(chan []byte, 1)
	go func() {
		data, _ := c.Read()
		reply <- data
	}()

	select {
	case b := <-reply:
		return b
	case <-time.After(replyTimeout):
		t.Fatal("blocked socket")
	}

	return nil
}
