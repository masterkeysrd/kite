package kitesdt

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"sync"
	"time"

	"github.com/masterkeysrd/kite/devtools/inspector"
	"github.com/masterkeysrd/kite/engine"
	"github.com/masterkeysrd/kite/extras/kites"
)

const maxHistoryEntries = 50

//go:embed plugin.js
var pluginJS []byte

// NamedStore pairs a human-readable store label with a store value for DevTools registration.
type NamedStore struct {
	Name  string
	Store any
}

// Named constructs a NamedStore pairing a human-readable label with any StoreAccessor.
func Named[T any, S kites.StoreAccessor[T]](name string, store S) NamedStore {
	return NamedStore{Name: name, Store: store}
}

type historyItem struct {
	seq       uint64
	timestamp string
	clean     any
	raw       any
}

type trackedStore struct {
	id       string
	ptr      uintptr
	name     string
	typeName string
	store    kites.InspectableStore
	setTyped func(raw any) error

	mu        sync.RWMutex
	unsub     func()
	closed    bool
	nextSeq   uint64
	updatedAt string
	history   []historyItem
}

func (e *trackedStore) record(newVal any) {
	now := time.Now().UTC().Format(time.RFC3339Nano)
	cleaned := kites.CleanState(newVal)

	e.mu.Lock()
	defer e.mu.Unlock()
	if e.closed {
		return
	}
	e.nextSeq++
	item := historyItem{
		seq:       e.nextSeq,
		timestamp: now,
		clean:     cleaned,
		raw:       newVal,
	}
	if len(e.history) >= maxHistoryEntries {
		copy(e.history, e.history[1:])
		e.history[len(e.history)-1] = item
	} else {
		e.history = append(e.history, item)
	}
	e.updatedAt = now
}

func (e *trackedStore) clearHistory() {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.history = nil
}

func (e *trackedStore) findRawSnapshot(seq uint64) (any, error) {
	e.mu.RLock()
	defer e.mu.RUnlock()
	for _, h := range e.history {
		if h.seq == seq {
			return h.raw, nil
		}
	}
	return nil, fmt.Errorf("kitesdt: history entry #%d not found for store %q", seq, e.id)
}

func (e *trackedStore) snapshot() kites.StoreSnapshot {
	e.mu.RLock()
	id := e.id
	name := e.name
	typeName := e.typeName
	updatedAt := e.updatedAt
	hist := make([]kites.StoreHistorySnapshot, len(e.history))
	for i, h := range e.history {
		hist[i] = kites.StoreHistorySnapshot{
			Seq:       h.seq,
			Timestamp: h.timestamp,
			State:     h.clean,
		}
	}
	e.mu.RUnlock()

	return kites.StoreSnapshot{
		ID:          id,
		Name:        name,
		TypeName:    typeName,
		State:       e.store.InspectState(),
		Initial:     e.store.InspectInitial(),
		Subscribers: e.store.SubscriberCount(),
		UpdatedAt:   updatedAt,
		History:     hist,
	}
}

func (e *trackedStore) close() {
	e.mu.Lock()
	e.closed = true
	unsub := e.unsub
	e.unsub = nil
	e.mu.Unlock()
	if unsub != nil {
		unsub()
	}
}

type registry struct {
	mu     sync.RWMutex
	nextID uint64
	byPtr  map[uintptr]*trackedStore
	byID   map[string]*trackedStore
	order  []*trackedStore
}

func newRegistry() *registry {
	return &registry{
		byPtr: make(map[uintptr]*trackedStore),
		byID:  make(map[string]*trackedStore),
	}
}

var defaultRegistry = newRegistry()

func (r *registry) snapshotEntries() []*trackedStore {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]*trackedStore, len(r.order))
	copy(out, r.order)
	return out
}

func (r *registry) getByID(id string) (*trackedStore, error) {
	if id == "" {
		return nil, errors.New("kitesdt: storeId is required")
	}
	r.mu.RLock()
	entry := r.byID[id]
	r.mu.RUnlock()
	if entry == nil {
		return nil, fmt.Errorf("kitesdt: store %q not found", id)
	}
	return entry, nil
}

// Track registers store with a human-readable name in the kitesdt DevTools registry
// and subscribes to state transitions to record a bounded time-travel history.
func Track[T any, S kites.StoreAccessor[T]](name string, store S) {
	baseStore := resolveBaseStore(store)
	if baseStore == nil {
		return
	}

	ptr := reflect.ValueOf(baseStore).Pointer()
	typeName := baseStore.InspectTypeName()

	defaultRegistry.mu.Lock()
	if existing, ok := defaultRegistry.byPtr[ptr]; ok {
		if name != "" {
			existing.mu.Lock()
			existing.name = name
			existing.mu.Unlock()
		}
		defaultRegistry.mu.Unlock()
		return
	}

	defaultRegistry.nextID++
	id := fmt.Sprintf("store-%d", defaultRegistry.nextID)
	if name == "" {
		name = typeName
	}

	entry := &trackedStore{
		id:       id,
		ptr:      ptr,
		name:     name,
		typeName: typeName,
		store:    baseStore,
		setTyped: func(raw any) error {
			typed, ok := raw.(T)
			if !ok {
				return fmt.Errorf("kitesdt: expected state of type %s, got %T", typeName, raw)
			}
			baseStore.SetState(typed)
			return nil
		},
	}

	defaultRegistry.byPtr[ptr] = entry
	defaultRegistry.byID[id] = entry
	defaultRegistry.order = append(defaultRegistry.order, entry)
	defaultRegistry.mu.Unlock()

	unsub := baseStore.SubscribeAny(func(newVal, _ any) {
		entry.record(newVal)
	})

	entry.mu.Lock()
	if entry.closed {
		entry.mu.Unlock()
		unsub()
		return
	}
	entry.unsub = unsub
	entry.mu.Unlock()
}

// Untrack removes store from the kitesdt registry and detaches its history subscriber.
func Untrack[T any, S kites.StoreAccessor[T]](store S) {
	baseStore := resolveBaseStore(store)
	if baseStore == nil {
		return
	}
	ptr := reflect.ValueOf(baseStore).Pointer()

	defaultRegistry.mu.Lock()
	entry, ok := defaultRegistry.byPtr[ptr]
	if ok {
		delete(defaultRegistry.byPtr, ptr)
		delete(defaultRegistry.byID, entry.id)
		for i, cur := range defaultRegistry.order {
			if cur == entry {
				defaultRegistry.order = append(defaultRegistry.order[:i], defaultRegistry.order[i+1:]...)
				break
			}
		}
	}
	defaultRegistry.mu.Unlock()

	if entry != nil {
		entry.close()
	}
}

// ResetRegistry clears all tracked stores and detaches their DevTools subscribers.
// Intended for test isolation.
func ResetRegistry() {
	defaultRegistry.mu.Lock()
	entries := defaultRegistry.order
	defaultRegistry.order = nil
	defaultRegistry.byPtr = make(map[uintptr]*trackedStore)
	defaultRegistry.byID = make(map[string]*trackedStore)
	defaultRegistry.nextID = 0
	defaultRegistry.mu.Unlock()

	for _, e := range entries {
		e.close()
	}
}

func resolveBaseStore[T any, S kites.StoreAccessor[T]](store S) *kites.Store[T] {
	rv := reflect.ValueOf(store)
	if !rv.IsValid() || (rv.Kind() == reflect.Pointer && rv.IsNil()) {
		return nil
	}
	return store.BaseStore()
}

type kitesExtension struct{}

var (
	_ inspector.Extension       = (*kitesExtension)(nil)
	_ inspector.ActionExtension = (*kitesExtension)(nil)
)

func (k *kitesExtension) Name() string {
	return "kites"
}

func (k *kitesExtension) Title() string {
	return "Stores"
}

func (k *kitesExtension) GetPayload(_ *engine.Engine) any {
	entries := defaultRegistry.snapshotEntries()
	snapshots := make([]kites.StoreSnapshot, 0, len(entries))
	for _, entry := range entries {
		snapshots = append(snapshots, entry.snapshot())
	}
	return snapshots
}

func (k *kitesExtension) UIScript() []byte {
	return pluginJS
}

func (k *kitesExtension) HandleAction(_ *engine.Engine, action string, params json.RawMessage) (any, error) {
	switch action {
	case "reset":
		var p struct {
			StoreID string `json:"storeId"`
		}
		if err := decodeParams(params, &p); err != nil {
			return nil, err
		}
		entry, err := defaultRegistry.getByID(p.StoreID)
		if err != nil {
			return nil, err
		}
		entry.store.Reset()
		return map[string]any{"storeId": p.StoreID, "action": "reset"}, nil

	case "revert":
		var p struct {
			StoreID string `json:"storeId"`
			Seq     uint64 `json:"seq"`
		}
		if err := decodeParams(params, &p); err != nil {
			return nil, err
		}
		entry, err := defaultRegistry.getByID(p.StoreID)
		if err != nil {
			return nil, err
		}
		raw, err := entry.findRawSnapshot(p.Seq)
		if err != nil {
			return nil, err
		}
		if err := entry.setTyped(raw); err != nil {
			return nil, err
		}
		return map[string]any{"storeId": p.StoreID, "seq": p.Seq, "action": "revert"}, nil

	case "clear_history":
		var p struct {
			StoreID string `json:"storeId"`
		}
		if err := decodeParams(params, &p); err != nil {
			return nil, err
		}
		entry, err := defaultRegistry.getByID(p.StoreID)
		if err != nil {
			return nil, err
		}
		entry.clearHistory()
		return map[string]any{"storeId": p.StoreID, "action": "clear_history"}, nil

	default:
		return nil, fmt.Errorf("kitesdt: unknown action %q", action)
	}
}

func decodeParams(raw json.RawMessage, dst any) error {
	if len(raw) == 0 {
		return errors.New("kitesdt: missing action params")
	}
	return json.Unmarshal(raw, dst)
}

// Register registers the kites DevTools extension onto the given inspector.
func Register(insp *inspector.Inspector) {
	if insp != nil {
		insp.RegisterExtension(&kitesExtension{})
	}
}
