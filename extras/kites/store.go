package kites

import (
	"reflect"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// Store holds the state of type T and manages subscribers to changes.
// It is fully thread-safe and can be used both inside and outside the kitex VDOM tree.
type Store[T any] struct {
	mu                  sync.RWMutex
	state               T
	initial             T
	needsClone          bool
	subscribers         map[uint64]func(newVal T, oldVal T)
	actionListeners     map[uint64]func(action string, newVal T, oldVal T)
	actionListenerCount atomic.Int32
	nextSubID           uint64
}

// Create initializes a new Store with the given initial state.
func Create[T any](initial T) *Store[T] {
	needsClone := typeNeedsClone(reflect.TypeFor[T]())
	initVal := initial
	stateVal := initial
	if needsClone {
		initVal = cloneValue(initial)
		stateVal = cloneValue(initial)
	}
	return &Store[T]{
		state:           stateVal,
		initial:         initVal,
		needsClone:      needsClone,
		subscribers:     make(map[uint64]func(T, T)),
		actionListeners: make(map[uint64]func(string, T, T)),
	}
}

// Use subscribes the current functional component to the entire state of s and returns the current snapshot.
func (s *Store[T]) Use() T {
	return Use(s, identity[T])
}

// Initial returns a snapshot of the store's initial state.
func (s *Store[T]) Initial() T {
	if s.needsClone {
		return cloneValue(s.initial)
	}
	return s.initial
}

// Get returns the current state snapshot.
func (s *Store[T]) Get() T {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.state
}

// Set updates the state using the provided updater function.
// It passes an isolated copy-on-write draft of the current state to updater under
// a write lock so that in-place mutations to slices, maps, or data pointers inside
// updater never race with concurrent readers (such as the UI drawing thread) or
// corrupt previous snapshots. Subscribers are notified after unlocking.
func (s *Store[T]) Set(updater func(T) T) {
	if updater == nil {
		return
	}
	var action string
	if s.actionListenerCount.Load() > 0 {
		action = extractSetActionName(updater)
	}

	s.mu.Lock()
	oldState := s.state
	draft := oldState
	if s.needsClone {
		draft = cloneValue(oldState)
	}
	newState := updater(draft)
	s.state = newState
	s.unlockAndNotify(action, newState, oldState)
}

// Update mutates the state in place using one or more pointer mutators applied
// sequentially to a single isolated copy-on-write draft under a single lock,
// commits the result, and notifies subscribers once.
//
// Action names are automatically extracted from the passed method expressions,
// bound mutators (via Bind), or named helper functions for DevTools tracking.
func (s *Store[T]) Update(mutators ...func(*T)) {
	hasMutator := false
	for _, m := range mutators {
		if m != nil {
			hasMutator = true
			break
		}
	}
	if !hasMutator {
		return
	}

	var action string
	if s.actionListenerCount.Load() > 0 {
		action = extractMutatorsActionName(mutators)
	}

	s.mu.Lock()
	oldState := s.state
	draft := oldState
	if s.needsClone {
		draft = cloneValue(oldState)
	}
	for _, m := range mutators {
		if m != nil {
			m(&draft)
		}
	}
	s.state = draft
	s.unlockAndNotify(action, draft, oldState)
}

// Action returns a zero-argument callback that invokes s.Update(mutators...).
// This enables passing Go method expressions on *T directly to UI event handlers:
//
//	OnPress: store.Action((*AppState).Increment)
//	OnPress: store.Action(kites.Bind((*AppState).AddCount, 10))
func (s *Store[T]) Action(mutators ...func(*T)) func() {
	return func() {
		s.Update(mutators...)
	}
}

var (
	boundProbeMu   sync.Mutex
	boundProbeName string
)

// Bind curries a 1-argument state method func(*T, A) (or helper function) with arg
// into a func(*T) mutator while preserving the original method name for DevTools tracking.
func Bind[T any, A any](method func(*T, A), arg A) func(*T) {
	if method == nil {
		return nil
	}
	name := extractCallableName(method)
	return func(s *T) {
		if s == nil {
			boundProbeName = name
			return
		}
		method(s, arg)
	}
}

// Action curries a 1-argument state method func(*T, A) against store s, returning
// a callable func(A) that calls s.Update(Bind(method, arg)) and preserves the method
// name in DevTools.
func Action[T any, A any](s *Store[T], method func(*T, A)) func(A) {
	return func(arg A) {
		s.Update(Bind(method, arg))
	}
}

// SetState replaces the store's state with next and notifies subscribers.
func (s *Store[T]) SetState(next T) {
	s.mu.Lock()
	oldState := s.state
	if s.needsClone {
		next = cloneValue(next)
	}
	s.state = next
	s.unlockAndNotify("SetState", next, oldState)
}

// Reset restores the store's state to a fresh copy of its initial state and notifies subscribers.
func (s *Store[T]) Reset() {
	s.mu.Lock()
	oldState := s.state
	newState := s.initial
	if s.needsClone {
		newState = cloneValue(s.initial)
	}
	s.state = newState
	s.unlockAndNotify("Reset", newState, oldState)
}

func (s *Store[T]) unlockAndNotify(action string, newState, oldState T) {
	if len(s.subscribers) == 0 && len(s.actionListeners) == 0 {
		s.mu.Unlock()
		return
	}

	// Copy subscribers under the lock to prevent modification during iteration.
	var listeners []func(T, T)
	if len(s.subscribers) > 0 {
		listeners = make([]func(T, T), 0, len(s.subscribers))
		for _, l := range s.subscribers {
			listeners = append(listeners, l)
		}
	}

	var actionHooks []func(string, T, T)
	if len(s.actionListeners) > 0 {
		actionHooks = make([]func(string, T, T), 0, len(s.actionListeners))
		for _, l := range s.actionListeners {
			actionHooks = append(actionHooks, l)
		}
	}
	s.mu.Unlock()

	// Notify subscribers outside the lock.
	for _, l := range listeners {
		l(newState, oldState)
	}
	for _, l := range actionHooks {
		l(action, newState, oldState)
	}
}

// Subscribe registers a listener callback to be invoked when the state changes.
// It returns an unsubscribe function that removes the listener.
func (s *Store[T]) Subscribe(listener func(newVal T, oldVal T)) func() {
	s.mu.Lock()
	defer s.mu.Unlock()

	id := s.nextSubID
	s.nextSubID++
	s.subscribers[id] = listener

	return func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		delete(s.subscribers, id)
	}
}

// SubscribeAction registers a listener callback invoked with the resolved action name
// and state transition snapshots whenever the store mutates.
func (s *Store[T]) SubscribeAction(listener func(action string, newVal T, oldVal T)) func() {
	if listener == nil {
		return func() {}
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	id := s.nextSubID
	s.nextSubID++
	s.actionListeners[id] = listener
	s.actionListenerCount.Store(int32(len(s.actionListeners)))

	return func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		delete(s.actionListeners, id)
		s.actionListenerCount.Store(int32(len(s.actionListeners)))
	}
}

func isBoundMutatorFunc(fn any) bool {
	rv := reflect.ValueOf(fn)
	if !rv.IsValid() || rv.Kind() != reflect.Func || rv.IsNil() {
		return false
	}
	rf := runtime.FuncForPC(rv.Pointer())
	if rf == nil {
		return false
	}
	return strings.Contains(rf.Name(), "/extras/kites.Bind[")
}

func extractSetActionName[T any](updater func(T) T) string {
	if name := extractCallableName(updater); name != "" {
		return name
	}
	return "Set"
}

func extractMutatorsActionName[T any](mutators []func(*T)) string {
	var names []string
	for _, m := range mutators {
		if m == nil {
			continue
		}
		if isBoundMutatorFunc(m) {
			boundProbeMu.Lock()
			boundProbeName = ""
			m(nil)
			name := boundProbeName
			boundProbeMu.Unlock()
			if name != "" {
				names = append(names, name)
			}
			continue
		}
		if name := extractCallableName(m); name != "" {
			names = append(names, name)
		}
	}
	if len(names) > 0 {
		return strings.Join(names, " + ")
	}
	if callerName := extractCallerActionName(); callerName != "" {
		return callerName
	}
	return "Update"
}

func extractCallableName(fn any) string {
	rv := reflect.ValueOf(fn)
	if !rv.IsValid() || rv.Kind() != reflect.Func || rv.IsNil() {
		return ""
	}
	rf := runtime.FuncForPC(rv.Pointer())
	if rf == nil {
		return ""
	}
	name, isAnon := cleanFuncName(rf.Name())
	if name == "" {
		return ""
	}
	if isAnon && !isUsableEnclosingName(name) {
		return ""
	}
	return name
}

func extractCallerActionName() string {
	var pcs [6]uintptr
	n := runtime.Callers(3, pcs[:])
	if n == 0 {
		return ""
	}
	frames := runtime.CallersFrames(pcs[:n])
	for range 4 {
		frame, more := frames.Next()
		if frame.Function == "" {
			if !more {
				break
			}
			continue
		}
		if strings.Contains(frame.Function, "/extras/kites.") ||
			strings.HasPrefix(frame.Function, "runtime.") ||
			strings.HasPrefix(frame.Function, "testing.") {
			if !more {
				break
			}
			continue
		}
		name, isAnon := cleanFuncName(frame.Function)
		if !isAnon && isUsableEnclosingName(name) {
			return name
		}
		if isAnon && isUsableEnclosingName(name) {
			return name
		}
		if !more {
			break
		}
	}
	return ""
}

func cleanFuncName(full string) (name string, isAnon bool) {
	if full == "" {
		return "", false
	}
	full = strings.TrimSuffix(full, "-fm")
	full = stripGenericBrackets(full)

	if idx := strings.LastIndexByte(full, '/'); idx >= 0 {
		full = full[idx+1:]
	}
	// Drop package prefix (everything up to the first '.').
	if idx := strings.IndexByte(full, '.'); idx >= 0 {
		full = full[idx+1:]
	}

	parts := strings.Split(full, ".")
	lastNamed := ""
	for _, part := range parts {
		if part == "" {
			continue
		}
		if isCompilerGeneratedSegment(part) {
			isAnon = true
			break
		}
		lastNamed = part
	}
	return lastNamed, isAnon
}

func stripGenericBrackets(s string) string {
	if !strings.ContainsRune(s, '[') {
		return s
	}
	var b strings.Builder
	b.Grow(len(s))
	depth := 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '[':
			depth++
		case ']':
			if depth > 0 {
				depth--
			}
		default:
			if depth == 0 {
				b.WriteByte(s[i])
			}
		}
	}
	return b.String()
}

func isCompilerGeneratedSegment(seg string) bool {
	if strings.HasPrefix(seg, "func") && len(seg) > 4 && isDigitsOrSuffix(seg[4:]) {
		return true
	}
	if strings.HasPrefix(seg, "range") && len(seg) > 5 && isDigitsOrSuffix(seg[5:]) {
		return true
	}
	if isDigitsOrSuffix(seg) {
		return true
	}
	return seg == "glob"
}

func isDigitsOrSuffix(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= '0' && c <= '9' {
			continue
		}
		if (c == '-' || c == '.') && i > 0 {
			return true
		}
		return false
	}
	return true
}

func isUsableEnclosingName(name string) bool {
	if name == "" {
		return false
	}
	switch name {
	case "main", "init", "glob", "Set", "Update", "Action", "Bind", "apply":
		return false
	}
	if strings.HasPrefix(name, "Test") ||
		strings.HasPrefix(name, "Benchmark") ||
		strings.HasPrefix(name, "Example") ||
		strings.HasPrefix(name, "Fuzz") {
		return false
	}
	return true
}

var (
	needsCloneCache sync.Map // map[reflect.Type]bool
	timeType        = reflect.TypeFor[time.Time]()
)

func typeNeedsClone(t reflect.Type) bool {
	if t == nil {
		return false
	}
	if cached, ok := needsCloneCache.Load(t); ok {
		return cached.(bool)
	}
	res := computeNeedsClone(t, make(map[reflect.Type]bool))
	needsCloneCache.Store(t, res)
	return res
}

func computeNeedsClone(t reflect.Type, visited map[reflect.Type]bool) bool {
	if t == nil || t == timeType || isSyncOrAtomicType(t) {
		return false
	}
	if visited[t] {
		return false
	}
	visited[t] = true

	switch t.Kind() {
	case reflect.Slice, reflect.Map, reflect.Interface:
		return true
	case reflect.Pointer:
		elem := t.Elem()
		if isOpaqueTarget(elem) {
			return false
		}
		return true
	case reflect.Array:
		return computeNeedsClone(t.Elem(), visited)
	case reflect.Struct:
		for f := range t.Fields() {
			if !f.IsExported() {
				continue
			}
			if computeNeedsClone(f.Type, visited) {
				return true
			}
		}
		return false
	default:
		return false
	}
}

func isSyncOrAtomicType(t reflect.Type) bool {
	if t == nil {
		return false
	}
	pkg := t.PkgPath()
	return pkg == "sync" || pkg == "sync/atomic"
}

// isOpaqueTarget reports whether a pointer target type represents an opaque handle
// or synchronization primitive (such as *sync.Mutex, *http.Client, *os.File) that
// must be shared by reference rather than duplicated.
func isOpaqueTarget(t reflect.Type) bool {
	if t == nil || t == timeType || isSyncOrAtomicType(t) {
		return true
	}
	if t.Kind() != reflect.Struct {
		return false
	}
	for f := range t.Fields() {
		if isSyncOrAtomicType(f.Type) {
			return true
		}
		if !f.IsExported() && f.Type != timeType {
			return true
		}
		if f.Type.Kind() == reflect.Struct && f.Type != timeType && isOpaqueTarget(f.Type) {
			return true
		}
	}
	return false
}

func cloneValue[T any](v T) T {
	rv := reflect.ValueOf(v)
	if !rv.IsValid() {
		return v
	}
	cloned := cloneReflectValue(rv, nil)
	return cloned.Interface().(T)
}

func cloneReflectValue(v reflect.Value, seen map[uintptr]reflect.Value) reflect.Value {
	if !v.IsValid() {
		return v
	}
	t := v.Type()
	if !typeNeedsClone(t) {
		return v
	}

	switch t.Kind() {
	case reflect.Slice:
		if v.IsNil() {
			return v
		}
		n := v.Len()
		cp := reflect.MakeSlice(t, n, n)
		if !typeNeedsClone(t.Elem()) {
			reflect.Copy(cp, v)
			return cp
		}
		for i := range n {
			cp.Index(i).Set(cloneReflectValue(v.Index(i), seen))
		}
		return cp

	case reflect.Map:
		if v.IsNil() {
			return v
		}
		cp := reflect.MakeMapWithSize(t, v.Len())
		cloneKey := typeNeedsClone(t.Key())
		cloneElem := typeNeedsClone(t.Elem())
		iter := v.MapRange()
		for iter.Next() {
			k := iter.Key()
			val := iter.Value()
			if cloneKey {
				k = cloneReflectValue(k, seen)
			}
			if cloneElem {
				val = cloneReflectValue(val, seen)
			}
			cp.SetMapIndex(k, val)
		}
		return cp

	case reflect.Struct:
		cp := reflect.New(t).Elem()
		cp.Set(v)
		for i := range t.NumField() {
			f := t.Field(i)
			if f.IsExported() && typeNeedsClone(f.Type) {
				cp.Field(i).Set(cloneReflectValue(v.Field(i), seen))
			}
		}
		return cp

	case reflect.Pointer:
		if v.IsNil() || isOpaqueTarget(t.Elem()) {
			return v
		}
		ptr := v.Pointer()
		if seen == nil {
			seen = make(map[uintptr]reflect.Value)
		} else if existing, ok := seen[ptr]; ok {
			return existing
		}
		cp := reflect.New(t.Elem())
		seen[ptr] = cp
		cp.Elem().Set(cloneReflectValue(v.Elem(), seen))
		return cp

	case reflect.Array:
		cp := reflect.New(t).Elem()
		for i := range t.Len() {
			cp.Index(i).Set(cloneReflectValue(v.Index(i), seen))
		}
		return cp

	case reflect.Interface:
		if v.IsNil() {
			return v
		}
		inner := cloneReflectValue(v.Elem(), seen)
		cp := reflect.New(t).Elem()
		cp.Set(inner)
		return cp

	default:
		return v
	}
}
