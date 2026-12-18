package devtools

import (
	"bytes"
	"context"
	"encoding/json"
	"time"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/devtools/inspector"
	"github.com/masterkeysrd/kite/devtools/kdp"
	"github.com/masterkeysrd/kite/devtools/protocol"
	"github.com/masterkeysrd/kite/internal/kdpws"
)

// Bound pipelined requests while an earlier command waits for the loop.
const requestQueueSize = 16

// rpcSession owns one connection and its loop-local subscriptions and sequence.
type rpcSession struct {
	server *DevToolsServer
	eng    inspector.Target
	conn   *kdpws.Conn
	idle   *frameWaits
	subs   []event.Subscription
	seq    uint64
}

// received timestamps a message before it waits in the dispatch queue.
type received struct {
	data []byte
	at   time.Time
}

// request keeps params untyped until the generated table selects a handler.
type request struct {
	ID     *uint64         `json:"id"`
	Method string          `json:"method"`
	Params json.RawMessage `json:"params"`
}

// rpcCall lets the document loop answer without waiting for the socket writer.
type rpcCall struct {
	*rpcSession
	ctx   context.Context
	id    *uint64
	reply chan []byte
}

// command dispatches raw parameters through a typed binding.
type command func(*rpcCall, json.RawMessage)

var (
	_ domHandler      = (*rpcCall)(nil)
	_ documentHandler = (*rpcCall)(nil)
	_ windowHandler   = (*rpcCall)(nil)
	_ eventsHandler   = (*rpcCall)(nil)
	_ inputHandler    = (*rpcCall)(nil)
)

// run serializes commands while the reader handles control frames.
func (session *rpcSession) run(ctx context.Context, removed <-chan struct{}) {
	ctx, cancel := context.WithCancel(ctx)
	defer session.conn.Close()
	defer session.leaveInspector()
	defer session.eng.PostMacro(session.unsubscribe)
	defer cancel()

	incoming := make(chan received, requestQueueSize)
	go session.readRequests(ctx, cancel, incoming)

	for {
		select {
		case <-ctx.Done():
			return
		case <-removed:
			return
		case message := <-incoming:
			session.dispatch(ctx, message, removed)
		}
	}
}

// readRequests cancels the session rather than blocking on a full queue.
func (session *rpcSession) readRequests(
	ctx context.Context,
	cancel context.CancelFunc,
	incoming chan<- received,
) {
	for {
		data, err := session.conn.Read()
		if err != nil {
			cancel()

			return
		}

		select {
		case incoming <- received{data: data, at: time.Now()}:
		case <-ctx.Done():
			return
		default:
			cancel()

			return
		}
	}
}

// dispatch counts queue time against the request deadline.
func (session *rpcSession) dispatch(
	ctx context.Context,
	message received,
	removed <-chan struct{},
) {
	var req request
	err := json.Unmarshal(message.data, &req)

	ctx, cancel := context.WithDeadline(ctx, message.at.Add(req.timeout()))
	defer cancel()

	call := &rpcCall{
		rpcSession: session,
		ctx:        ctx,
		id:         req.ID,
		reply:      make(chan []byte, 1),
	}

	handler := commands[req.Method]
	switch {
	case !json.Valid(message.data):
		call.fail(protocol.ParseError, "parse error")
	case err != nil || req.ID == nil || req.Method == "":
		call.fail(protocol.InvalidRequest, "invalid request")
	case handler == nil:
		call.fail(protocol.UnknownMethod, "unknown method")
	case req.Method == "Inspector.enable" || req.Method == "Inspector.disable":
		handler(call, req.Params)
	default:
		call.post(handler, req.Params, removed)
	}

	select {
	case <-removed:
		call.fail(protocol.TargetGone, "target gone")
	case <-ctx.Done():
		call.fail(protocol.NotResponding, "not responding")
	case response := <-call.reply:
		session.conn.Send(response)

		return
	}

	session.conn.Send(<-call.reply)
}

// timeout caps idle waits at the inspection deadline.
func (req request) timeout() time.Duration {
	if req.Method != "Document.waitIdle" {
		return inspectionTimeout
	}

	var params kdp.DocumentWaitIdleParams
	if json.Unmarshal(req.Params, &params) != nil || params.TimeoutMs <= 0 {
		return inspectionTimeout
	}
	if int64(params.TimeoutMs) >= inspectionTimeout.Milliseconds() {
		return inspectionTimeout
	}

	return time.Duration(params.TimeoutMs) * time.Millisecond
}

// post skips work that expired while the document was paused or closed.
func (call *rpcCall) post(handler command, params json.RawMessage, removed <-chan struct{}) {
	call.eng.PostMacro(func() {
		select {
		case <-removed:
			return
		case <-call.ctx.Done():
			return
		default:
			handler(call, params)
		}
	})
}

// answer leaves a late document reply nonblocking if the deadline won the race.
func (call *rpcCall) answer(field string, value any) {
	data, err := json.Marshal(map[string]any{"id": call.id, field: value})
	if err != nil {
		call.fail(protocol.InternalError, "encoding failed")

		return
	}

	if len(data) > kdpws.MaxMessage {
		call.fail(protocol.InternalError, "response exceeds 16 MiB KDP message limit")

		return
	}

	select {
	case call.reply <- data:
	default:
	}
}

func (call *rpcCall) fail(code int, message string) {
	call.answer("error", kdp.Error{Code: code, Message: message})
}

func (call *rpcCall) invalid() { call.fail(protocol.InvalidParams, "invalid params") }

func (call *rpcCall) unsupported() {
	call.fail(protocol.UnsupportedPort, "unsupported on this target")
}

// bind adapts a typed handler to the generated command table.
func bind[P, R any](handler func(*rpcCall, P, func(R))) command {
	return func(call *rpcCall, raw json.RawMessage) {
		var params P
		if !decodeParams(raw, &params) {
			call.invalid()

			return
		}
		if call.ctx.Err() != nil {
			return
		}

		handler(call, params, func(result R) { call.answer("result", result) })
	}
}

// decodeParams accepts omitted parameters or an object with known fields.
func decodeParams(raw json.RawMessage, params any) bool {
	if len(raw) == 0 {
		return true
	}

	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()

	return raw[0] == '{' && decoder.Decode(params) == nil
}
