package clipboard

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"sort"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/masterkeysrd/kite/core/dom"
)

// FormatMode controls how much a [Memory] write keeps.
type FormatMode uint8

const (
	// AllFormats keeps every item and representation. It is the default.
	AllFormats FormatMode = iota
	// SingleFormat keeps the first item and one of its representations:
	// text/plain if present, otherwise the first type in lexical order.
	SingleFormat
)

// Operation identifies a [Provider] method in the [Memory] call log.
type Operation uint8

const (
	// OpSnapshot identifies [Memory.Snapshot].
	OpSnapshot Operation = iota
	// OpReadRepresentation identifies [Memory.ReadRepresentation].
	OpReadRepresentation
	// OpWrite identifies [Memory.Write].
	OpWrite
	// OpClear identifies [Memory.Clear].
	OpClear
)

// Call records one [Memory] operation for tests.
type Call struct {
	// Op identifies the method called.
	Op Operation
	// MIME is the type string read by OpReadRepresentation, with the
	// "web " prefix on custom formats, and empty otherwise.
	MIME string
}

// memoryRep is one stored representation.
type memoryRep struct {
	key  formatKey
	data []byte
}

// memoryItem is one stored item.
type memoryItem struct {
	style PresentationStyle
	reps  []memoryRep
}

// Memory is an in-memory [Provider] for tests. Its zero value keeps all
// formats. Every method is safe to call from any goroutine. The change count
// grows on each write, clear and seed.
type Memory struct {
	mu       sync.Mutex
	mode     FormatMode
	items    []memoryItem
	count    atomic.Uint64
	calls    []Call
	failures map[Call]error
}

var _ Provider = (*Memory)(nil)

// NewMemory creates an empty clipboard with the given write policy.
func NewMemory(mode FormatMode) *Memory { return &Memory{mode: mode} }

// ChangeCount returns the current change count without logging a call.
func (m *Memory) ChangeCount() uint64 { return m.count.Load() }

// Snapshot lists the items and their types.
func (m *Memory) Snapshot(ctx context.Context) (uint64, []ProviderItem, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if err := m.begin(ctx, Call{Op: OpSnapshot}); err != nil {
		return 0, nil, err
	}

	items := make([]ProviderItem, len(m.items))
	for i, item := range m.items {
		info := ProviderItem{PresentationStyle: item.style}
		for _, rep := range item.reps {
			info.Types = append(info.Types, Representation{
				MIME:     rep.key.essence,
				IsCustom: rep.key.custom,
			})
		}

		items[i] = info
	}

	return m.count.Load(), items, nil
}

// ReadRepresentation returns a copy of one payload, or [dom.NotFoundError].
func (m *Memory) ReadRepresentation(
	ctx context.Context,
	itemIndex int,
	mime string,
	isCustom bool,
) ([]byte, error) {
	key := formatKey{essence: mime, custom: isCustom}

	m.mu.Lock()
	defer m.mu.Unlock()

	if err := m.begin(ctx, Call{Op: OpReadRepresentation, MIME: key.String()}); err != nil {
		return nil, err
	}

	if itemIndex < 0 || itemIndex >= len(m.items) {
		return nil, fmt.Errorf("%w: no clipboard item %d", dom.NotFoundError, itemIndex)
	}

	for _, rep := range m.items[itemIndex].reps {
		if rep.key == key {
			return slices.Clone(rep.data), nil
		}
	}

	return nil, fmt.Errorf("%w: item %d has no %q", dom.NotFoundError, itemIndex, key.String())
}

// Write replaces the contents with a snapshot of items, applying the write
// policy.
func (m *Memory) Write(ctx context.Context, items []WriteItem) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if err := m.begin(ctx, Call{Op: OpWrite}); err != nil {
		return err
	}

	stored := make([]memoryItem, 0, len(items))
	for _, item := range items {
		stored = append(stored, snapshotItem(item))
	}

	if m.mode == SingleFormat {
		stored = singleFormat(stored)
	}

	m.items = stored
	m.count.Add(1)

	return nil
}

// Clear empties the clipboard.
func (m *Memory) Clear(ctx context.Context) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if err := m.begin(ctx, Call{Op: OpClear}); err != nil {
		return err
	}

	m.items = nil
	m.count.Add(1)

	return nil
}

// Seed simulates an external copy of items for tests. Keys with the "web "
// prefix are custom formats. It applies no write policy, logs no call and
// consults no failure, but it advances the change count.
func (m *Memory) Seed(items ...map[string][]byte) {
	stored := make([]memoryItem, 0, len(items))
	for _, raw := range items {
		stored = append(stored, seededItem(raw))
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	m.items = stored
	m.count.Add(1)
}

// SeedText simulates an external copy of plain text.
func (m *Memory) SeedText(text string) {
	m.Seed(map[string][]byte{mimePlain: []byte(text)})
}

// RawItems returns a deep copy of the stored items for assertions. Custom
// formats carry the "web " prefix.
func (m *Memory) RawItems() []map[string][]byte {
	m.mu.Lock()
	defer m.mu.Unlock()

	items := make([]map[string][]byte, len(m.items))
	for i, item := range m.items {
		raw := make(map[string][]byte, len(item.reps))
		for _, rep := range item.reps {
			raw[rep.key.String()] = slices.Clone(rep.data)
		}

		items[i] = raw
	}

	return items
}

// Calls returns a copy of the ordered test log. Failed calls are included;
// calls with an already canceled context are not.
func (m *Memory) Calls() []Call {
	m.mu.Lock()
	defer m.mu.Unlock()

	return slices.Clone(m.calls)
}

// ResetCalls empties the call log.
func (m *Memory) ResetCalls() {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.calls = nil
}

// Fail makes op return err in tests. For OpReadRepresentation a nonempty
// mime restricts the failure to that type string and takes precedence over a
// general failure; other operations ignore mime. Pass nil to clear it.
func (m *Memory) Fail(op Operation, mime string, err error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	key := Call{Op: op}
	if op == OpReadRepresentation {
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

// begin logs call and returns its injected failure. The caller holds mu.
func (m *Memory) begin(ctx context.Context, call Call) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	m.calls = append(m.calls, call)

	if err := m.failures[call]; err != nil {
		return err
	}

	return m.failures[Call{Op: call.Op}]
}

// snapshotItem copies a write item.
func snapshotItem(item WriteItem) memoryItem {
	style, err := normalizeStyle(item.PresentationStyle)
	if err != nil {
		style = PresentationUnspecified
	}

	stored := memoryItem{style: style}
	for _, rep := range item.Representations {
		stored.reps = append(stored.reps, memoryRep{
			key:  formatKey{essence: rep.MIME, custom: rep.IsCustom},
			data: slices.Clone(rep.Data),
		})
	}

	return stored
}

// seededItem copies a raw seed in lexical type order.
func seededItem(raw map[string][]byte) memoryItem {
	item := memoryItem{style: PresentationUnspecified}

	for _, name := range slices.Sorted(maps.Keys(raw)) {
		essence, custom := name, false
		if rest, ok := strings.CutPrefix(name, CustomPrefix); ok {
			essence, custom = rest, true
		}

		item.reps = append(item.reps, memoryRep{
			key:  formatKey{essence: essence, custom: custom},
			data: slices.Clone(raw[name]),
		})
	}

	return item
}

// singleFormat keeps the first item and one representation of it.
func singleFormat(items []memoryItem) []memoryItem {
	if len(items) == 0 || len(items[0].reps) == 0 {
		return nil
	}

	first := items[0]
	reps := slices.Clone(first.reps)
	sort.SliceStable(reps, func(i, j int) bool {
		return reps[i].key.String() < reps[j].key.String()
	})

	keep := reps[0]
	for _, rep := range reps {
		if rep.key == (formatKey{essence: mimePlain}) {
			keep = rep

			break
		}
	}

	return []memoryItem{{style: first.style, reps: []memoryRep{keep}}}
}
