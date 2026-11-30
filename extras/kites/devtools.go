package kites

import (
	"fmt"
	"reflect"
	"time"
)

// StoreSnapshot is a JSON-serializable snapshot of a tracked kites store and its
// bounded mutation history for DevTools inspection.
type StoreSnapshot struct {
	ID          string                 `json:"id"`
	Name        string                 `json:"name"`
	TypeName    string                 `json:"typeName"`
	State       any                    `json:"state"`
	Initial     any                    `json:"initial"`
	Subscribers int                    `json:"subscribers"`
	UpdatedAt   string                 `json:"updatedAt,omitempty"`
	History     []StoreHistorySnapshot `json:"history,omitempty"`
}

// StoreHistorySnapshot represents a single recorded state transition in a store's timeline.
type StoreHistorySnapshot struct {
	Seq       uint64 `json:"seq"`
	Timestamp string `json:"timestamp"`
	Action    string `json:"action"`
	State     any    `json:"state"`
	PrevState any    `json:"prevState,omitempty"`
}

// InspectableStore is implemented by *Store[T].
// It exposes type-erased inspection, subscription, reset, and time-travel restore hooks
// for DevTools integrations such as kitesdt.
type InspectableStore interface {
	SubscriberCount() int
	Reset()
	InspectTypeName() string
	InspectState() any
	InspectInitial() any
	SetStateAny(state any) error
	SubscribeAny(listener func(newVal, oldVal any)) func()
	SubscribeActionAny(listener func(action string, newVal, oldVal any)) func()
}

var _ InspectableStore = (*Store[int])(nil)

// SubscriberCount returns the number of active subscribers attached to the store.
func (s *Store[T]) SubscriberCount() int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return len(s.subscribers) + len(s.actionListeners)
}

// InspectTypeName returns the Go type name of the store's state type T.
func (s *Store[T]) InspectTypeName() string {
	t := reflect.TypeFor[T]()
	if t == nil {
		return "any"
	}
	return t.String()
}

// InspectState returns a JSON-safe snapshot of the current store state.
func (s *Store[T]) InspectState() any {
	s.mu.RLock()
	st := s.state
	if s.needsClone {
		st = cloneValue(st)
	}
	s.mu.RUnlock()
	return CleanState(st)
}

// InspectInitial returns a JSON-safe snapshot of the store's initial state.
func (s *Store[T]) InspectInitial() any {
	return CleanState(s.Initial())
}

// SetStateAny replaces the store's state with a dynamically typed snapshot of type T.
func (s *Store[T]) SetStateAny(val any) error {
	if val == nil {
		t := reflect.TypeFor[T]()
		if t == nil || t.Kind() == reflect.Interface || t.Kind() == reflect.Pointer ||
			t.Kind() == reflect.Slice || t.Kind() == reflect.Map || t.Kind() == reflect.Func {
			var zero T
			s.SetState(zero)
			return nil
		}
		return fmt.Errorf("kites: cannot assign nil to store state type %s", s.InspectTypeName())
	}

	typed, ok := val.(T)
	if !ok {
		return fmt.Errorf("kites: expected state of type %s, got %T", s.InspectTypeName(), val)
	}
	s.SetState(typed)
	return nil
}

// SubscribeAny registers a type-erased listener notified on state transitions.
// When the state type contains mutable reference types, isolated clones are passed
// to the listener so stored snapshots remain safe for time-travel restoration.
func (s *Store[T]) SubscribeAny(listener func(newVal, oldVal any)) func() {
	if listener == nil {
		return func() {}
	}
	return s.Subscribe(func(newVal, oldVal T) {
		if s.needsClone {
			newVal = cloneValue(newVal)
			oldVal = cloneValue(oldVal)
		}
		listener(newVal, oldVal)
	})
}

// SubscribeActionAny registers a type-erased listener notified with the resolved action
// name and state snapshots on every mutation.
func (s *Store[T]) SubscribeActionAny(listener func(action string, newVal, oldVal any)) func() {
	if listener == nil {
		return func() {}
	}
	return s.SubscribeAction(func(action string, newVal, oldVal T) {
		if s.needsClone {
			newVal = cloneValue(newVal)
			oldVal = cloneValue(oldVal)
		}
		listener(action, newVal, oldVal)
	})
}

// CleanState recursively converts an arbitrary Go value into a JSON-serializable
// representation, stripping non-serializable chan/unsafe.Pointer fields and
// representing non-nil functions as "ƒ () {}".
func CleanState(val any) any {
	if val == nil {
		return nil
	}
	return cleanStateValue(reflect.ValueOf(val), nil)
}

func cleanStateValue(v reflect.Value, visited map[uintptr]bool) any {
	if !v.IsValid() {
		return nil
	}

	switch v.Kind() {
	case reflect.Func:
		if v.IsNil() {
			return nil
		}
		return "ƒ () {}"
	case reflect.Chan, reflect.UnsafePointer:
		return nil
	case reflect.Pointer:
		if v.IsNil() {
			return nil
		}
		if v.CanInterface() {
			if t, ok := v.Interface().(*time.Time); ok && t != nil {
				return t.Format(time.RFC3339Nano)
			}
		}
		ptr := v.Pointer()
		if visited == nil {
			visited = make(map[uintptr]bool)
		}
		if visited[ptr] {
			return "[Circular]"
		}
		visited[ptr] = true
		defer delete(visited, ptr)
		return cleanStateValue(v.Elem(), visited)
	case reflect.Interface:
		if v.IsNil() {
			return nil
		}
		return cleanStateValue(v.Elem(), visited)
	case reflect.Struct:
		if v.CanInterface() {
			if t, ok := v.Interface().(time.Time); ok {
				return t.Format(time.RFC3339Nano)
			}
		}
		m := make(map[string]any)
		t := v.Type()
		for i := 0; i < v.NumField(); i++ {
			f := t.Field(i)
			if !f.IsExported() {
				continue
			}
			fv := v.Field(i)
			if isUnserializableNil(fv) {
				continue
			}
			cleaned := cleanStateValue(fv, visited)
			if cleaned != nil || isNullableKind(fv.Kind()) {
				m[f.Name] = cleaned
			}
		}
		return m
	case reflect.Map:
		if v.IsNil() {
			return nil
		}
		m := make(map[string]any, v.Len())
		iter := v.MapRange()
		for iter.Next() {
			k := iter.Key()
			kv := iter.Value()
			if isUnserializableNil(kv) {
				continue
			}
			cleaned := cleanStateValue(kv, visited)
			if cleaned != nil || isNullableKind(kv.Kind()) {
				m[fmt.Sprint(k.Interface())] = cleaned
			}
		}
		return m
	case reflect.Slice:
		if v.IsNil() {
			return nil
		}
		list := make([]any, 0, v.Len())
		for i := 0; i < v.Len(); i++ {
			iv := v.Index(i)
			if isUnserializableNil(iv) {
				continue
			}
			list = append(list, cleanStateValue(iv, visited))
		}
		return list
	case reflect.Array:
		list := make([]any, 0, v.Len())
		for i := 0; i < v.Len(); i++ {
			iv := v.Index(i)
			if isUnserializableNil(iv) {
				continue
			}
			list = append(list, cleanStateValue(iv, visited))
		}
		return list
	default:
		if v.CanInterface() {
			return v.Interface()
		}
		return nil
	}
}

func isUnserializableNil(v reflect.Value) bool {
	if !v.IsValid() {
		return true
	}
	switch v.Kind() {
	case reflect.Chan, reflect.UnsafePointer:
		return true
	case reflect.Func:
		return v.IsNil()
	default:
		return false
	}
}

func isNullableKind(k reflect.Kind) bool {
	return k == reflect.Pointer || k == reflect.Slice || k == reflect.Map || k == reflect.Interface
}
