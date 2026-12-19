package clipboard

import (
	"context"
	"errors"
	"slices"
	"sync"

	"github.com/masterkeysrd/kite/core/promise"
)

// FormatMode controls how many representations a [Memory] write keeps.
type FormatMode uint8

const (
	// AllFormats keeps every representation. It is the default.
	AllFormats FormatMode = iota
	// SingleFormat keeps text/plain if present, otherwise the first MIME type
	// in lexical order.
	SingleFormat
)

// Operation identifies a method in the [Memory] call log.
type Operation uint8

const (
	// OpReadText identifies [Memory.ReadText].
	OpReadText Operation = iota
	// OpWriteText identifies [Memory.WriteText].
	OpWriteText
	// OpListFormats identifies [Memory.ListFormats].
	OpListFormats
	// OpRead identifies [Memory.Read].
	OpRead
	// OpWrite identifies [Memory.Write].
	OpWrite
)

// Call records one clipboard operation for tests.
type Call struct {
	// Op identifies the method called.
	Op Operation
	// MIME is text/plain for ReadText, the requested type for Read, and empty otherwise.
	MIME string
}

// Memory is an in-memory clipboard for tests. Its zero value keeps all
// formats. All methods are safe to call from any goroutine. Promises settle
// immediately and run continuations on the caller's context loop.
type Memory struct {
	mu       sync.Mutex
	mode     FormatMode
	item     Item
	calls    []Call
	failures map[Call]error
}

var _ Clipboard = (*Memory)(nil)

// ErrEmptyItem is returned by [Memory.Write] when there is nothing to keep.
var ErrEmptyItem = errors.New("clipboard: empty item")

const plain = "text/plain"

// NewMemory creates an empty clipboard with the given write policy.
func NewMemory(mode FormatMode) *Memory { return &Memory{mode: mode} }

// ReadText returns the current plain text, or an empty string if absent.
func (m *Memory) ReadText(ctx context.Context) *promise.Promise[string] {
	call := Call{Op: OpReadText, MIME: plain}

	return perform(ctx, m, call, func() (string, error) {
		return string(m.item[plain]), nil
	})
}

// WriteText replaces the item with plain text alone, including empty text.
func (m *Memory) WriteText(ctx context.Context, text string) *promise.Void {
	return perform(ctx, m, Call{Op: OpWriteText}, func() (promise.None, error) {
		m.item = Item{plain: []byte(text)}

		return promise.None{}, nil
	})
}

// ListFormats returns the current MIME types in lexical order.
func (m *Memory) ListFormats(ctx context.Context) *promise.Promise[[]string] {
	return perform(ctx, m, Call{Op: OpListFormats}, func() ([]string, error) {
		return m.item.Formats(), nil
	})
}

// Read returns a copy of the requested data, or nil without error if absent.
func (m *Memory) Read(ctx context.Context, mime string) *promise.Promise[[]byte] {
	return perform(ctx, m, Call{Op: OpRead, MIME: mime}, func() ([]byte, error) {
		return slices.Clone(m.item[mime]), nil
	})
}

// Write replaces the item with a snapshot and returns the sorted formats
// kept. An empty item rejects with [ErrEmptyItem] without changing the store.
func (m *Memory) Write(ctx context.Context, item Item) *promise.Promise[[]string] {
	return perform(ctx, m, Call{Op: OpWrite}, func() ([]string, error) {
		formats := item.Formats()
		if len(formats) == 0 {
			return nil, ErrEmptyItem
		}
		if m.mode == SingleFormat {
			mime := formats[0]
			if _, ok := item[plain]; ok {
				mime = plain
			}
			m.item = Item{mime: slices.Clone(item[mime])}

			return []string{mime}, nil
		}
		m.item = item.Clone()

		return formats, nil
	})
}

// Item returns a deep copy of the current item for test assertions.
func (m *Memory) Item() Item {
	m.mu.Lock()
	defer m.mu.Unlock()

	return m.item.Clone()
}

// Seed simulates an external copy for tests. It snapshots the entire item
// without applying the write policy, logging a call or consulting failures.
func (m *Memory) Seed(item Item) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.item = item.Clone()
}

// Calls returns a copy of the ordered test log. Failed calls are included;
// calls with an already cancelled context are not.
func (m *Memory) Calls() []Call {
	m.mu.Lock()
	defer m.mu.Unlock()

	return slices.Clone(m.calls)
}

// Fail makes op reject with err in tests. A nonempty mime restricts Read
// failures to that format and takes precedence over a general Read failure.
// Other operations ignore mime. Pass nil to clear the matching failure.
func (m *Memory) Fail(op Operation, mime string, err error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	key := Call{Op: op}
	if op == OpRead {
		key.MIME = mime
	}
	if err == nil {
		delete(m.failures, key)

		return
	}
	if m.failures == nil {
		m.failures = make(map[Call]error)
	}
	m.failures[key] = err
}

func perform[T any](
	ctx context.Context,
	m *Memory,
	call Call,
	run func() (T, error),
) *promise.Promise[T] {
	p, complete := promise.Deferred[T](ctx)
	var result T
	err := ctx.Err()
	if err == nil {
		m.mu.Lock()
		m.calls = append(m.calls, call)
		err = m.failures[call]
		if err == nil {
			err = m.failures[Call{Op: call.Op}]
		}
		if err == nil {
			result, err = run()
		}
		m.mu.Unlock()
	}
	complete(result, err)

	return p
}
