package kdp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/masterkeysrd/kite/internal/kdpws"
)

const (
	// Bound discovery even when a local endpoint stalls or sends excessive data.
	discoveryTimeout  = 5 * time.Second
	maxDiscoveryBytes = 1 << 20

	// Absorb short event bursts without blocking command replies.
	eventQueueSize = 64
)

// Error is a KDP command failure.
type Error struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

var _ error = (*Error)(nil)

// response carries either a command reply or an unsolicited event.
type response struct {
	ID     uint64          `json:"id"`
	Error  *Error          `json:"error"`
	Result json.RawMessage `json:"result"`
	Method string          `json:"method"`
	Params json.RawMessage `json:"params"`
}

// Client multiplexes commands for one target. Use Dial to create it.
type Client struct {
	conn      *kdpws.Conn
	events    chan EventsDispatched
	snapshots chan InspectorSnapshot
	mu        sync.Mutex
	next      uint64
	pending   map[uint64]chan response
}

// Dial connects to the WebSocket URL from List.
func Dial(ctx context.Context, address string) (*Client, error) {
	conn, err := kdpws.Dial(ctx, address)
	if err != nil {
		return nil, err
	}

	client := &Client{
		conn:      conn,
		events:    make(chan EventsDispatched, eventQueueSize),
		snapshots: make(chan InspectorSnapshot, 1),
		pending:   map[uint64]chan response{},
	}
	go client.receive()

	return client, nil
}

// Error includes the numeric protocol code.
func (e *Error) Error() string { return fmt.Sprintf("KDP %d: %s", e.Code, e.Message) }

// Close initiates the WebSocket close handshake.
func (c *Client) Close() { c.conn.Close() }

// Events returns ordered notifications. A full buffer disconnects the client.
func (c *Client) Events() <-chan EventsDispatched { return c.events }

// Snapshots delivers the newest unread Inspector state or stall notification.
func (c *Client) Snapshots() <-chan InspectorSnapshot { return c.snapshots }

// receive routes messages in wire order, ignoring replies to cancelled calls.
func (c *Client) receive() {
	defer close(c.events)
	defer close(c.snapshots)

	for {
		data, err := c.conn.Read()
		if err != nil {
			return
		}

		var reply response
		if json.Unmarshal(data, &reply) != nil {
			c.Close()

			return
		}

		switch reply.Method {
		case "Inspector.snapshot":
			var snapshot InspectorSnapshot
			if json.Unmarshal(reply.Params, &snapshot) != nil {
				c.Close()

				return
			}
			select {
			case <-c.snapshots:
			default:
			}
			c.snapshots <- snapshot

			continue
		case "Events.dispatched":
			var event EventsDispatched
			if json.Unmarshal(reply.Params, &event) != nil {
				c.Close()

				return
			}
			select {
			case c.events <- event:
				continue
			default:
				c.Close()

				return
			}
		}

		if waiter := c.takePending(reply.ID); waiter != nil {
			waiter <- reply
		}
	}
}

// takePending removes a waiter on either delivery or cancellation.
func (c *Client) takePending(id uint64) chan response {
	c.mu.Lock()
	defer c.mu.Unlock()

	waiter := c.pending[id]
	delete(c.pending, id)

	return waiter
}

// call registers the reply channel before the command can reach the server.
func (c *Client) call(ctx context.Context, method string, params, out any) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	waiter := make(chan response, 1)
	c.mu.Lock()
	c.next++
	id := c.next
	c.pending[id] = waiter
	c.mu.Unlock()
	defer c.takePending(id)

	data, err := json.Marshal(map[string]any{"id": id, "method": method, "params": params})
	if err != nil {
		return err
	}
	if !c.conn.Send(data) {
		return net.ErrClosed
	}

	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-c.conn.Done():
		return net.ErrClosed
	case reply := <-waiter:
		if reply.Error != nil {
			return reply.Error
		}

		return json.Unmarshal(reply.Result, out)
	}
}

// IsError reports whether err wraps a KDP failure with the given protocol code.
func IsError(err error, code int) bool {
	var failure *Error

	return errors.As(err, &failure) && failure != nil && failure.Code == code
}

// List discovers targets at a loopback HTTP base URL.
func List(ctx context.Context, base string) ([]Target, error) {
	endpoint, err := url.Parse(strings.TrimRight(base, "/"))
	validHTTP := err == nil && endpoint.Scheme == "http" && endpoint.User == nil
	if !validHTTP || !kdpws.Local(endpoint.Host) {
		return nil, fmt.Errorf("expected loopback HTTP URL")
	}

	address := endpoint.JoinPath("json/list").String()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}

	client := http.Client{
		Timeout: discoveryTimeout,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("KDP discovery: %s", resp.Status)
	}

	var list []Target
	err = json.NewDecoder(io.LimitReader(resp.Body, maxDiscoveryBytes)).Decode(&list)

	return list, err
}
