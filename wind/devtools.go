package wind

import (
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"time"
)

// ErrQueryNotFound is returned by PerformDevToolsAction when no cache entry
// matches the requested key ID.
var ErrQueryNotFound = errors.New("wind: query not found")

// ErrClientClosed is returned by PerformDevToolsAction when the target client
// has already been closed.
var ErrClientClosed = errors.New("wind: client is closed")

func formatQueryKeyID(k any) string {
	if s, ok := k.(string); ok {
		return s
	}
	return fmt.Sprintf("%T:%v", k, k)
}

// QuerySnapshot is a JSON-serializable snapshot of a cached query or stream entry.
type QuerySnapshot struct {
	ID          string `json:"id"`
	Key         string `json:"key"`
	Status      string `json:"status"` // "loading", "success", "error"
	IsFetching  bool   `json:"isFetching"`
	HasData     bool   `json:"hasData"`
	Data        any    `json:"data,omitempty"`
	Error       string `json:"error,omitempty"`
	Subscribers int    `json:"subscribers"`
	Version     uint64 `json:"version"`
	UpdatedAt   string `json:"updatedAt,omitempty"`
}

// SnapshotQueries returns a deterministic, thread-safe snapshot of all active
// cache entries sorted by Key.
func (c *Client) SnapshotQueries() []QuerySnapshot {
	if c == nil {
		return nil
	}

	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return []QuerySnapshot{}
	}
	entries := make([]*queryEntry, 0, len(c.cache))
	for _, entry := range c.cache {
		if entry != nil {
			entries = append(entries, entry)
		}
	}
	c.mu.Unlock()

	out := make([]QuerySnapshot, 0, len(entries))
	for _, entry := range entries {
		entry.mu.Lock()
		if entry.closed {
			entry.mu.Unlock()
			continue
		}
		keyStr := fmt.Sprintf("%v", entry.key)
		snap := QuerySnapshot{
			ID:          formatQueryKeyID(entry.key),
			Key:         keyStr,
			Status:      entry.state.status,
			IsFetching:  entry.state.isFetching,
			HasData:     entry.state.hasData,
			Subscribers: len(entry.subscribers),
			Version:     entry.version,
		}
		if entry.state.hasData {
			snap.Data = cleanSnapshotValue(entry.state.data)
		}
		if entry.state.err != nil {
			snap.Error = entry.state.err.Error()
		}
		if !entry.state.updatedAt.IsZero() {
			snap.UpdatedAt = entry.state.updatedAt.Format("15:04:05.000")
		}
		entry.mu.Unlock()

		out = append(out, snap)
	}

	slices.SortFunc(out, func(a, b QuerySnapshot) int {
		if c := strings.Compare(a.Key, b.Key); c != 0 {
			return c
		}
		return strings.Compare(a.ID, b.ID)
	})

	return out
}

// PerformDevToolsAction executes a DevTools control action ("invalidate",
// "refetch", "cancel", or "remove") against the cache entry whose formatted
// key ID matches keyID.
func (c *Client) PerformDevToolsAction(action string, keyID string) error {
	if c == nil {
		return errors.New("wind: client is nil")
	}

	switch action {
	case "invalidate", "refetch", "cancel", "remove":
	default:
		return fmt.Errorf("wind: unknown devtools action %q", action)
	}

	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return ErrClientClosed
	}

	var matchedKey any
	var matchedEntry *queryEntry
	for k, entry := range c.cache {
		if entry == nil {
			continue
		}
		if formatQueryKeyID(k) == keyID {
			matchedKey = k
			matchedEntry = entry
			break
		}
		if matchedEntry == nil && fmt.Sprintf("%v", k) == keyID {
			matchedKey = k
			matchedEntry = entry
		}
	}
	if matchedEntry == nil {
		c.mu.Unlock()
		return fmt.Errorf("%w: %s", ErrQueryNotFound, keyID)
	}

	if action == "remove" {
		delete(c.cache, matchedKey)
		c.mu.Unlock()

		matchedEntry.mu.Lock()
		matchedEntry.closed = true
		if matchedEntry.cancel != nil {
			matchedEntry.cancel()
			matchedEntry.cancel = nil
		}
		if matchedEntry.gcTimer != nil {
			matchedEntry.gcTimer.Stop()
			matchedEntry.gcTimer = nil
		}
		if matchedEntry.throttleTimer != nil {
			matchedEntry.throttleTimer.Stop()
			matchedEntry.throttleTimer = nil
		}
		matchedEntry.updatePending = false
		matchedEntry.manualNotifyPending = false
		matchedEntry.refetchPending = false
		matchedEntry.invalidatedDuringFetch = false
		matchedEntry.state.isFetching = false
		matchedEntry.state.data = nil
		matchedEntry.state.hasData = false
		matchedEntry.state.err = nil
		matchedEntry.state.status = "loading"
		matchedEntry.state.updatedAt = time.Time{}
		matchedEntry.version++
		subs := make([]func(), 0, len(matchedEntry.subscribers))
		for _, sub := range matchedEntry.subscribers {
			subs = append(subs, sub)
		}
		clear(matchedEntry.subscribers)
		clear(matchedEntry.enabledSubs)
		matchedEntry.refetch = nil
		matchedEntry.mu.Unlock()

		for _, sub := range subs {
			sub()
		}
		return nil
	}

	c.mu.Unlock()

	switch action {
	case "invalidate":
		c.InvalidateQueries(matchedKey)
		return nil
	case "refetch":
		matchedEntry.mu.Lock()
		if matchedEntry.closed {
			matchedEntry.mu.Unlock()
			return errors.New("wind: query entry is closed")
		}
		refetch := matchedEntry.refetch
		matchedEntry.mu.Unlock()

		if refetch != nil {
			refetch()
		} else {
			c.InvalidateQueries(matchedKey)
		}
		return nil
	case "cancel":
		c.CancelQueries(matchedKey)
		return nil
	}

	return nil
}

const maxSnapshotDepth = 32

type ptrVisitKey struct {
	ptr uintptr
	typ reflect.Type
}

func cleanSnapshotValue(val any) any {
	if val == nil {
		return nil
	}
	visited := make(map[ptrVisitKey]bool)
	return cleanSnapshotReflect(reflect.ValueOf(val), 0, visited)
}

func cleanSnapshotReflect(v reflect.Value, depth int, visited map[ptrVisitKey]bool) any {
	if !v.IsValid() || depth > maxSnapshotDepth {
		return nil
	}

	switch v.Kind() {
	case reflect.Func, reflect.Chan, reflect.UnsafePointer:
		return nil
	case reflect.Pointer:
		if v.IsNil() {
			return nil
		}
		key := ptrVisitKey{ptr: v.Pointer(), typ: v.Type()}
		if visited[key] {
			return "[Circular]"
		}
		visited[key] = true
		defer delete(visited, key)
		return cleanSnapshotReflect(v.Elem(), depth+1, visited)
	case reflect.Interface:
		if v.IsNil() {
			return nil
		}
		return cleanSnapshotReflect(v.Elem(), depth+1, visited)
	case reflect.Struct:
		if v.CanInterface() {
			if t, ok := reflect.TypeAssert[time.Time](v); ok {
				return t
			}
		}
		m := make(map[string]any)
		t := v.Type()
		for i := 0; i < v.NumField(); i++ {
			f := t.Field(i)
			if f.PkgPath != "" {
				continue
			}
			cleaned := cleanSnapshotReflect(v.Field(i), depth+1, visited)
			if cleaned != nil {
				m[f.Name] = cleaned
			}
		}
		return m
	case reflect.Map:
		if v.IsNil() {
			return nil
		}
		m := make(map[string]any, v.Len())
		for _, k := range v.MapKeys() {
			cleaned := cleanSnapshotReflect(v.MapIndex(k), depth+1, visited)
			if cleaned != nil {
				m[fmt.Sprint(k.Interface())] = cleaned
			}
		}
		return m
	case reflect.Slice, reflect.Array:
		if v.Kind() == reflect.Slice && v.IsNil() {
			return nil
		}
		list := make([]any, 0, v.Len())
		for i := 0; i < v.Len(); i++ {
			cleaned := cleanSnapshotReflect(v.Index(i), depth+1, visited)
			if cleaned != nil {
				list = append(list, cleaned)
			}
		}
		return list
	case reflect.Complex64, reflect.Complex128:
		if v.CanInterface() {
			return fmt.Sprint(v.Interface())
		}
		return nil
	default:
		if v.CanInterface() {
			return v.Interface()
		}
		return nil
	}
}
