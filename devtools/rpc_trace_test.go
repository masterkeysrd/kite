package devtools

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/masterkeysrd/kite/devtools/kdp"
	"github.com/masterkeysrd/kite/devtools/protocol"
	"github.com/masterkeysrd/kite/internal/kdpws"
)

func TestTraceLimitIncludesEnvelope(t *testing.T) {
	id := ^uint64(0)
	call := &rpcCall{id: &id, reply: make(chan []byte, 1)}
	const prefix, suffix = `[{"name":"`, `"}]`
	trace := bytes.Repeat([]byte("x"), kdpws.MaxMessage)
	copy(trace, prefix)
	copy(trace[len(trace)-len(suffix):], suffix)
	call.answer("result", kdp.TracingStopResult{Trace: trace})

	var reply struct {
		ID    uint64     `json:"id"`
		Error *kdp.Error `json:"error"`
	}
	data := <-call.reply
	if len(data) > kdpws.MaxMessage || json.Unmarshal(data, &reply) != nil {
		t.Fatalf("invalid response of %d bytes", len(data))
	}
	if reply.ID != id || !kdp.IsError(reply.Error, protocol.InternalError) {
		t.Fatalf("wrong response to oversized trace: %+v", reply)
	}
}
