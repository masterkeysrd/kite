package kitex

import (
	"context"
	"reflect"
	"runtime"
	"sync"
	"time"
	"unsafe"
	"weak"

	"github.com/masterkeysrd/kite/dom"
	"github.com/masterkeysrd/kite/event"
	"github.com/masterkeysrd/kite/geom"
	"github.com/masterkeysrd/kite/promise"
	"github.com/masterkeysrd/kite/style"
	"github.com/masterkeysrd/kite/terminal"
)

// StateSetter updates a state slot created by [UseState]. Call it directly as
// setState(next) to replace the value, or call setState.Update(fn) to perform
// an atomic read-modify-write under the hook's mutex.
type StateSetter[T any] func(T)

// setterRegistry maps the 1-word closure pointer of each active StateSetter[T]
// to a weak pointer to its hookState[T], allowing StateSetter[T].Update to
// perform atomic read-modify-write updates without allocating an extra closure.
var setterRegistry sync.Map

type hookCleaner interface {
	cleanHook()
}

type setterCleanupArg[T any] struct {
	key uintptr
	wp  weak.Pointer[hookState[T]]
}

// Update atomically transforms the current state value via fn under the hook's
// mutex and marks the component dirty. Safe to call from any goroutine.
func (s StateSetter[T]) Update(fn func(T) T) {
	if s == nil || fn == nil {
		return
	}
	key := *(*uintptr)(unsafe.Pointer(&s))
	val, ok := setterRegistry.Load(key)
	if !ok {
		return
	}
	wp, ok := val.(weak.Pointer[hookState[T]])
	if !ok {
		return
	}
	hs := wp.Value()
	if hs == nil {
		return
	}
	hs.update(fn)
}

// hookState holds one UseState slot. The mutex is required because state is
// written from subscriber callbacks (promise resolution, stream events) that
// run on arbitrary goroutines, so two notifications can land concurrently on
// the same component.
type hookState[T any] struct {
	mu        sync.Mutex
	value     T
	ref       *componentRef
	get       func() T
	set       StateSetter[T]
	setterKey uintptr
	cleanup   runtime.Cleanup
}

func (h *hookState[T]) load() T {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.value
}

func (h *hookState[T]) store(v T) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.value = v
}

func (h *hookState[T]) update(fn func(T) T) {
	h.ref.mu.Lock()
	activeNode := h.ref.node
	h.ref.mu.Unlock()

	if activeNode == nil {
		return
	}

	h.mu.Lock()
	h.value = fn(h.value)
	h.mu.Unlock()
	activeNode.MarkDirty()
}

func (h *hookState[T]) cleanHook() {
	h.cleanup.Stop()
	setterRegistry.Delete(h.setterKey)
}

type hookValuer interface {
	getValue() any
}

func (h *hookState[T]) getValue() any {
	return h.load()
}

func (h *hookState[T]) hookKind() string { return "State" }
func (h *hookState[T]) hookValue() any   { return h.load() }

// UseState initializes a state variable on first render, persists it across render cycles,
// and returns a getter and a [StateSetter]. Calling set(val) replaces the state, while
// set.Update(fn) performs an atomic read-modify-write under the hook's mutex.
// If called outside of a component render cycle, it panics.
func UseState[T any](initial T) (func() T, StateSetter[T]) {
	compVal := getCurrentComponent()
	if compVal == nil {
		panic("UseState must be called inside a functional component render phase")
	}
	comp := compVal.(componentInstance)
	idx := comp.incrementHookIndex()

	stateVal, exists := comp.getHookState(idx)
	if exists {
		hs := stateVal.(*hookState[T])
		return hs.get, hs.set
	}
	return initHookState(comp, idx, initial)
}

func UseStateFunc[T any](init func() T) (func() T, StateSetter[T]) {
	compVal := getCurrentComponent()
	if compVal == nil {
		panic("UseStateFunc must be called inside a functional component render phase")
	}
	if init == nil {
		panic("UseStateFunc requires a non-nil initializer")
	}
	comp := compVal.(componentInstance)
	idx := comp.incrementHookIndex()
	if stateVal, exists := comp.getHookState(idx); exists {
		hs := stateVal.(*hookState[T])
		return hs.get, hs.set
	}
	return initHookState(comp, idx, init())
}

func initHookState[T any](comp componentInstance, idx int, initial T) (func() T, StateSetter[T]) {
	ref := comp.getRef()
	if ref == nil {
		panic("ComponentNode ref is not initialized. Ensure component is rendered via Instantiate/Update.")
	}

	hs := &hookState[T]{
		value: initial,
		ref:   ref,
	}

	get := func() T {
		return hs.load()
	}

	set := StateSetter[T](func(newVal T) {
		ref.mu.Lock()
		activeNode := ref.node
		ref.mu.Unlock()

		if activeNode == nil {
			return
		}

		hs.store(newVal)
		activeNode.MarkDirty()
	})

	setterKey := *(*uintptr)(unsafe.Pointer(&set))
	wp := weak.Make(hs)
	setterRegistry.Store(setterKey, wp)

	hs.get = get
	hs.set = set
	hs.setterKey = setterKey
	hs.cleanup = runtime.AddCleanup(hs, func(arg setterCleanupArg[T]) {
		setterRegistry.CompareAndDelete(arg.key, arg.wp)
	}, setterCleanupArg[T]{key: setterKey, wp: wp})

	comp.setHookState(idx, hs)
	return get, set
}

// refSetter is an unexported interface implemented by Ref[T] where T is a DOM Node.
type refSetter interface {
	set(dom.Node)
}

// RefObject is the container that holds the mutable Current value.
type RefObject[T any] struct {
	Current T
}

func (r *RefObject[T]) getValue() any {
	return r.Current
}

func (r *RefObject[T]) hookKind() string { return "Ref" }
func (r *RefObject[T]) hookValue() any   { return r.Current }

func (r *RefObject[T]) set(node dom.Node) {
	if val, ok := any(node).(T); ok {
		r.Current = val
	}
}

// Ref is a type alias for *RefObject[T].
type Ref[T any] = *RefObject[T]

// CreateRef creates a Ref outside of the render cycle.
func CreateRef[T any]() Ref[T] {
	return &RefObject[T]{}
}

// UseRef returns a persistent Ref using the component hook state mechanism.
// Modifying the Ref does not trigger component dirty/re-render.
func UseRef[T any](initial T) Ref[T] {
	compVal := getCurrentComponent()
	if compVal == nil {
		panic("UseRef must be called inside a functional component render phase")
	}
	comp := compVal.(componentInstance)
	idx := comp.incrementHookIndex()

	stateVal, exists := comp.getHookState(idx)
	if !exists {
		r := &RefObject[T]{Current: initial}
		comp.setHookState(idx, r)
		return r
	}
	return stateVal.(*RefObject[T])
}

// memoHookState holds the cached result and dependency slice for UseMemo.
type memoHookState[T any] struct {
	value T
	deps  []any
}

func (m *memoHookState[T]) getValue() any { return m.value }

func (m *memoHookState[T]) hookKind() string {
	if reflect.TypeFor[T]().Kind() == reflect.Func {
		return "Callback"
	}
	return "Memo"
}

func (m *memoHookState[T]) hookName() string {
	if reflect.TypeFor[T]().Kind() == reflect.Func {
		return extractFuncName(reflect.ValueOf(m.value))
	}
	return ""
}

func (m *memoHookState[T]) hookValue() any {
	if reflect.TypeFor[T]().Kind() == reflect.Func {
		return "ƒ () {}"
	}
	return m.value
}

// UseMemo memoizes the result of factory and re-evaluates it only when the
// deps change between renders. Dependency comparison uses == for safely
// comparable types (comparing pointers by identity) and structural comparison
// (still comparing pointers by identity) otherwise. When called with no deps,
// factory runs once on mount.
//
// Example:
//
//	expensive := kitex.UseMemo(func() []Row { return buildRows(data) }, data)
func UseMemo[T any](factory func() T, deps ...any) T {
	compVal := getCurrentComponent()
	if compVal == nil {
		panic("UseMemo must be called inside a functional component render phase")
	}
	comp := compVal.(componentInstance)
	idx := comp.incrementHookIndex()

	stateVal, exists := comp.getHookState(idx)
	if !exists {
		// First render: evaluate and cache.
		val := factory()
		comp.setHookState(idx, &memoHookState[T]{value: val, deps: deps})
		return val
	}

	hs := stateVal.(*memoHookState[T])
	if !depsEqual(hs.deps, deps) {
		// Deps changed: re-evaluate and update the cached entry.
		hs.value = factory()
		hs.deps = deps
	}
	return hs.value
}

type depVisit struct {
	a, b   uintptr
	typ    reflect.Type
	length int
}

// depsEqual compares two dependency slices element by element. Lengths must
// match and order matters. Pointers are compared by identity rather than
// dereferenced so stateful or mutex-guarded references (e.g. stores, cache
// entries, DOM nodes) are never read unsynchronized.
func depsEqual(a, b []any) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if !depEqual(a[i], b[i]) {
			return false
		}
	}
	return true
}

func depEqual(a, b any) bool {
	if a == nil || b == nil {
		return a == b
	}
	switch av := a.(type) {
	case int:
		bv, ok := b.(int)
		return ok && av == bv
	case string:
		bv, ok := b.(string)
		return ok && av == bv
	case bool:
		bv, ok := b.(bool)
		return ok && av == bv
	case int64:
		bv, ok := b.(int64)
		return ok && av == bv
	case uint64:
		bv, ok := b.(uint64)
		return ok && av == bv
	case float64:
		bv, ok := b.(float64)
		return ok && av == bv
	case time.Duration:
		bv, ok := b.(time.Duration)
		return ok && av == bv
	}
	ta, tb := reflect.TypeOf(a), reflect.TypeOf(b)
	if ta != tb {
		return false
	}
	if isSafelyComparable(ta) {
		return a == b
	}
	return depValueEqual(reflect.ValueOf(a), reflect.ValueOf(b), nil)
}

func depValueEqual(a, b reflect.Value, visited map[depVisit]bool) bool {
	if !a.IsValid() || !b.IsValid() {
		return a.IsValid() == b.IsValid()
	}
	if a.Type() != b.Type() {
		return false
	}
	switch a.Kind() {
	case reflect.Pointer, reflect.Interface, reflect.Map, reflect.Slice, reflect.Func, reflect.Chan:
		if a.IsNil() || b.IsNil() {
			return a.IsNil() == b.IsNil()
		}
	}
	if a.Kind() == reflect.Interface {
		return depValueEqual(a.Elem(), b.Elem(), visited)
	}
	if a.CanInterface() && b.CanInterface() {
		switch v := a.Interface().(type) {
		case EquatableProps:
			if a.Kind() != reflect.Pointer || !a.Type().Elem().Implements(equatablePropsType) {
				return v.Equal(b.Interface())
			}
		case style.Style:
			return v.Equal(b.Interface().(style.Style))
		}
	}
	switch a.Kind() {
	case reflect.Pointer, reflect.UnsafePointer, reflect.Chan:
		return a.Pointer() == b.Pointer()
	case reflect.Func:
		return false
	case reflect.Struct:
		for i := range a.NumField() {
			if !depValueEqual(a.Field(i), b.Field(i), visited) {
				return false
			}
		}
		return true
	case reflect.Array:
		for i := range a.Len() {
			if !depValueEqual(a.Index(i), b.Index(i), visited) {
				return false
			}
		}
		return true
	case reflect.Slice:
		if a.Len() != b.Len() {
			return false
		}
		if a.Pointer() == b.Pointer() {
			return true
		}
		v := depVisit{a: a.Pointer(), b: b.Pointer(), typ: a.Type(), length: a.Len()}
		if visited[v] {
			return true
		}
		if visited == nil {
			visited = make(map[depVisit]bool)
		}
		visited[v] = true
		for i := range a.Len() {
			if !depValueEqual(a.Index(i), b.Index(i), visited) {
				return false
			}
		}
		return true
	case reflect.Map:
		if a.Pointer() == b.Pointer() {
			return true
		}
		if a.Len() != b.Len() {
			return false
		}
		v := depVisit{a: a.Pointer(), b: b.Pointer(), typ: a.Type(), length: a.Len()}
		if visited[v] {
			return true
		}
		if visited == nil {
			visited = make(map[depVisit]bool)
		}
		visited[v] = true
		for it := a.MapRange(); it.Next(); {
			bv := b.MapIndex(it.Key())
			if !bv.IsValid() || !depValueEqual(it.Value(), bv, visited) {
				return false
			}
		}
		return true
	case reflect.Bool:
		return a.Bool() == b.Bool()
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return a.Int() == b.Int()
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		return a.Uint() == b.Uint()
	case reflect.Float32, reflect.Float64:
		return a.Float() == b.Float()
	case reflect.Complex64, reflect.Complex128:
		return a.Complex() == b.Complex()
	case reflect.String:
		return a.String() == b.String()
	default:
		return a.Equal(b)
	}
}

// UseReducer initializes a state variable with a reducer function, returning
// a getter function and a dispatch function. Setting the state via dispatch flags
// the component dirty and schedules a re-render.
func UseReducer[S, A any](reducer func(S, A) S, initial S) (func() S, func(A)) {
	getState, setState := UseState(initial)
	dispatch := func(action A) {
		setState(reducer(getState(), action))
	}
	return getState, dispatch
}

// UseCallback memoizes a function callback reference across renders, re-evaluating
// it only when deps change. When called with no deps, the callback is memoized
// across the component lifetime.
func UseCallback[T any](callback T, deps ...any) T {
	return UseMemo(func() T { return callback }, deps...)
}

type effectHookState struct {
	mu        sync.Mutex
	deps      []any
	alwaysRun bool
	cleanup   func()
	isLayout  bool
	pending   bool
	destroyed bool
	simpleFn  func()
	cleanupFn func() func()
}

func (e *effectHookState) hookKind() string {
	if e.isLayout {
		return "LayoutEffect"
	}
	return "Effect"
}

func (e *effectHookState) hookName() string {
	if e.simpleFn != nil {
		return extractFuncName(reflect.ValueOf(e.simpleFn))
	}
	if e.cleanupFn != nil {
		return extractFuncName(reflect.ValueOf(e.cleanupFn))
	}
	return ""
}

func (e *effectHookState) hookValue() any {
	if len(e.deps) == 0 {
		return "ƒ () {}"
	}
	return e.deps
}

var (
	pendingLayoutEffects []*effectHookState
	pendingEffects       []*effectHookState
	effectsMutex         sync.Mutex

	// schedulerMu guards the internal scheduler and bound-terminal tracking,
	// which Render assigns from the host document while effect scheduling reads
	// it from any goroutine.
	schedulerMu    sync.Mutex
	scheduler      terminal.Scheduler
	boundTerminals = make(map[terminal.Terminal]struct{})
)

func setInternalScheduler(s terminal.Scheduler) {
	schedulerMu.Lock()
	defer schedulerMu.Unlock()
	scheduler = s
}

func bindTerminalScheduler(term terminal.Terminal) {
	if term == nil || term.IsClosed() {
		return
	}

	sched := term.Scheduler()
	promise.SetScheduler(sched)

	schedulerMu.Lock()
	scheduler = sched
	_, alreadyBound := boundTerminals[term]
	if !alreadyBound {
		boundTerminals[term] = struct{}{}
	}
	schedulerMu.Unlock()

	if !alreadyBound {
		term.OnClose(func() {
			unbindTerminalScheduler(term, sched)
		})
	}
}

func unbindTerminalScheduler(term terminal.Terminal, sched terminal.Scheduler) {
	schedulerMu.Lock()
	delete(boundTerminals, term)
	if sched != nil && scheduler == sched {
		scheduler = nil
	}
	schedulerMu.Unlock()
}

func clearInternalSchedulerIf(s terminal.Scheduler) bool {
	if s == nil {
		return false
	}
	schedulerMu.Lock()
	defer schedulerMu.Unlock()
	if scheduler == s {
		scheduler = nil
		return true
	}
	return false
}

func getInternalScheduler() terminal.Scheduler {
	schedulerMu.Lock()
	defer schedulerMu.Unlock()
	return scheduler
}

// PostMacro schedules a function to run as a macrotask on the main thread.
func PostMacro(fn func()) {
	if sched := getInternalScheduler(); sched != nil {
		sched.QueueMacrotask(fn)
	} else {
		// Fallback or run directly if not registered (e.g. in tests)
		go fn()
	}
}

func scheduleEffectFlush() {
	if sched := getInternalScheduler(); sched != nil {
		sched.QueueMacrotask(flushPendingEffects)
	}
}

func resolveComponentDocument(comp componentInstance) dom.Document {
	if comp == nil {
		return nil
	}

	node := comp
	if ref := comp.getRef(); ref != nil {
		ref.mu.Lock()
		activeNode := ref.node
		ref.mu.Unlock()
		if activeNode != nil {
			node = activeNode
		}
	}

	for _, realNode := range node.realNodes() {
		if realNode != nil {
			if doc := realNode.OwnerDocument(); doc != nil {
				return doc
			}
		}
	}

	if parent := node.getDOMParent(); parent != nil {
		if doc := parent.OwnerDocument(); doc != nil {
			return doc
		}
	}

	type domParentGetter interface {
		getDOMParent() dom.Element
	}

	for vparent := node.getVDOMParent(); vparent != nil; {
		if pg, ok := vparent.(domParentGetter); ok {
			if parent := pg.getDOMParent(); parent != nil {
				if doc := parent.OwnerDocument(); doc != nil {
					return doc
				}
			}
		}
		if ni, ok := vparent.(nodeInternal); ok {
			for _, realNode := range ni.realNodes() {
				if realNode != nil {
					if doc := realNode.OwnerDocument(); doc != nil {
						return doc
					}
				}
			}
		}
		if pn, ok := vparent.(passthroughNode); ok {
			vparent = pn.getVDOMParent()
		} else {
			break
		}
	}

	return nil
}

// UseDocument returns a function that retrieves the logical document root associated with the current component.
// It resolves the OwnerDocument from the component's real DOM nodes, DOM parent, or VDOM parent chain when called.
func UseDocument() func() dom.Document {
	compVal := getCurrentComponent()
	if compVal == nil {
		panic("UseDocument must be called inside a functional component render phase")
	}
	comp := compVal.(componentInstance)

	ref := comp.getRef()

	return func() dom.Document {
		if ref != nil {
			ref.mu.Lock()
			activeNode := ref.node
			ref.mu.Unlock()
			if activeNode == nil {
				return nil
			}
			return resolveComponentDocument(activeNode)
		}
		return resolveComponentDocument(comp)
	}
}

// UseElement returns a function that retrieves the underlying DOM node associated with the current component.
func UseElement() func() dom.Node {
	compVal := getCurrentComponent()
	if compVal == nil {
		panic("UseElement must be called inside a functional component render phase")
	}
	comp := compVal.(componentInstance)

	ref := comp.getRef()

	return func() dom.Node {
		if ref == nil {
			return nil
		}

		ref.mu.Lock()
		activeNode := ref.node
		ref.mu.Unlock()

		if activeNode == nil {
			return nil
		}

		reals := activeNode.realNodes()
		if len(reals) > 0 {
			return reals[0]
		}
		return nil
	}
}

// UseTerminal returns a function that retrieves the terminal object associated with the current component.
func UseTerminal() func() terminal.Terminal {
	getDoc := UseDocument()
	return func() terminal.Terminal {
		doc := getDoc()
		if doc == nil {
			return nil
		}
		return doc.Terminal()
	}
}

func runEffectHook(comp componentInstance, isLayout bool, alwaysRun bool, simpleFn func(), cleanupFn func() func(), deps []any) {
	idx := comp.incrementHookIndex()

	stateVal, exists := comp.getHookState(idx)
	if !exists {
		hs := &effectHookState{
			deps:      deps,
			alwaysRun: alwaysRun,
			pending:   true,
			isLayout:  isLayout,
			simpleFn:  simpleFn,
			cleanupFn: cleanupFn,
		}
		comp.setHookState(idx, hs)
		effectsMutex.Lock()
		if isLayout {
			pendingLayoutEffects = append(pendingLayoutEffects, hs)
		} else {
			pendingEffects = append(pendingEffects, hs)
		}
		effectsMutex.Unlock()
		if !isLayout {
			scheduleEffectFlush()
		}
		return
	}

	hs := stateVal.(*effectHookState)

	hs.mu.Lock()
	changed := hs.alwaysRun || alwaysRun || !depsEqual(hs.deps, deps)
	hs.simpleFn = simpleFn
	hs.cleanupFn = cleanupFn
	if changed {
		hs.deps = deps
		hs.pending = true
	}
	hs.mu.Unlock()

	if changed {
		effectsMutex.Lock()
		if isLayout {
			pendingLayoutEffects = append(pendingLayoutEffects, hs)
		} else {
			pendingEffects = append(pendingEffects, hs)
		}
		effectsMutex.Unlock()
		if !isLayout {
			scheduleEffectFlush()
		}
	}
}

// UseEffect schedules a post-commit side effect. When called with no deps,
// it runs once on mount.
func UseEffect(effect func(), deps ...any) {
	compVal := getCurrentComponent()
	if compVal == nil {
		panic("UseEffect must be called inside a functional component render phase")
	}
	runEffectHook(compVal.(componentInstance), false, false, effect, nil, deps)
}

// UseEffectCleanup schedules a post-commit side effect with a cleanup function.
// When called with no deps, it runs once on mount and cleans up on unmount.
func UseEffectCleanup(effect func() func(), deps ...any) {
	compVal := getCurrentComponent()
	if compVal == nil {
		panic("UseEffectCleanup must be called inside a functional component render phase")
	}
	runEffectHook(compVal.(componentInstance), false, false, nil, effect, deps)
}

// UseEffectEveryRender schedules a post-commit side effect to run after every render.
func UseEffectEveryRender(effect func()) {
	compVal := getCurrentComponent()
	if compVal == nil {
		panic("UseEffectEveryRender must be called inside a functional component render phase")
	}
	runEffectHook(compVal.(componentInstance), false, true, effect, nil, nil)
}

// UseEffectEveryRenderCleanup schedules a post-commit side effect with cleanup to run after every render.
func UseEffectEveryRenderCleanup(effect func() func()) {
	compVal := getCurrentComponent()
	if compVal == nil {
		panic("UseEffectEveryRenderCleanup must be called inside a functional component render phase")
	}
	runEffectHook(compVal.(componentInstance), false, true, nil, effect, nil)
}

// UseAsyncEffect schedules a post-commit asynchronous side effect using the
// active scheduler's Spawn method (or promise.Spawn when no host scheduler is
// attached). The context passed to effect is cancelled before re-running when
// deps change, when the component unmounts, and when the scheduler stops.
func UseAsyncEffect(effect func(ctx context.Context), deps ...any) {
	UseEffectCleanup(func() func() {
		if effect == nil {
			return nil
		}
		ctx, cancel := context.WithCancel(context.Background())
		task := func(schedCtx context.Context) {
			stopLink := context.AfterFunc(schedCtx, cancel)
			defer stopLink()
			if schedCtx.Err() != nil {
				cancel()
			}
			if ctx.Err() != nil {
				return
			}
			effect(ctx)
		}

		if sched := getInternalScheduler(); sched != nil {
			if ts, ok := sched.(interface {
				TrySpawn(func(context.Context)) bool
			}); ok {
				if !ts.TrySpawn(task) {
					cancel()
					return nil
				}
			} else {
				sched.Spawn(task)
			}
		} else if !promise.Spawn(task) {
			cancel()
			return nil
		}

		return cancel
	}, deps...)
}

// UseLayoutEffect schedules a layout side effect that runs synchronously after reconciliation.
// When called with no deps, it runs once on mount.
func UseLayoutEffect(effect func(), deps ...any) {
	compVal := getCurrentComponent()
	if compVal == nil {
		panic("UseLayoutEffect must be called inside a functional component render phase")
	}
	runEffectHook(compVal.(componentInstance), true, false, effect, nil, deps)
}

// UseLayoutEffectCleanup schedules a layout side effect with a cleanup function.
// When called with no deps, it runs once on mount and cleans up on unmount.
func UseLayoutEffectCleanup(effect func() func(), deps ...any) {
	compVal := getCurrentComponent()
	if compVal == nil {
		panic("UseLayoutEffectCleanup must be called inside a functional component render phase")
	}
	runEffectHook(compVal.(componentInstance), true, false, nil, effect, deps)
}

// UseLayoutEffectEveryRender schedules a layout side effect to run synchronously after every render.
func UseLayoutEffectEveryRender(effect func()) {
	compVal := getCurrentComponent()
	if compVal == nil {
		panic("UseLayoutEffectEveryRender must be called inside a functional component render phase")
	}
	runEffectHook(compVal.(componentInstance), true, true, effect, nil, nil)
}

// UseLayoutEffectEveryRenderCleanup schedules a layout side effect with cleanup to run synchronously after every render.
func UseLayoutEffectEveryRenderCleanup(effect func() func()) {
	compVal := getCurrentComponent()
	if compVal == nil {
		panic("UseLayoutEffectEveryRenderCleanup must be called inside a functional component render phase")
	}
	runEffectHook(compVal.(componentInstance), true, true, nil, effect, nil)
}

func runEffectState(state *effectHookState) {
	state.mu.Lock()
	if !state.pending || state.destroyed {
		state.mu.Unlock()
		return
	}

	prevCleanup := state.cleanup
	state.cleanup = nil
	simpleFn := state.simpleFn
	cleanupFn := state.cleanupFn
	state.pending = false
	state.mu.Unlock()

	if prevCleanup != nil {
		prevCleanup()
	}

	if simpleFn != nil {
		simpleFn()
		return
	}

	if cleanupFn == nil {
		return
	}

	newCleanup := cleanupFn()
	if newCleanup == nil {
		return
	}

	state.mu.Lock()
	if state.destroyed {
		state.mu.Unlock()
		newCleanup()
		return
	}
	state.cleanup = newCleanup
	state.mu.Unlock()
}

// flushPendingEffects runs all pending post-commit effect functions and registers their cleanups.
func flushPendingEffects() {
	effectsMutex.Lock()
	queue := pendingEffects
	pendingEffects = nil
	effectsMutex.Unlock()

	for _, state := range queue {
		runEffectState(state)
	}
}

// drainLayoutEffects runs all pending layout effect functions synchronously and registers their cleanups.
func drainLayoutEffects() {
	effectsMutex.Lock()
	queue := pendingLayoutEffects
	pendingLayoutEffects = nil
	effectsMutex.Unlock()

	for _, state := range queue {
		runEffectState(state)
	}
}

// UseFocus returns whether the referenced DOM element currently has focus.
func UseFocus(ref Ref[dom.Element]) bool {
	focused, setFocused := UseState(false)

	UseEffectCleanup(func() func() {
		el := ref.Current
		if el == nil {
			return nil
		}

		onFocus := func(e event.Event) {
			setFocused(true)
		}
		onBlur := func(e event.Event) {
			setFocused(false)
		}

		s1 := el.AddEventListener(event.EventFocus, onFocus)
		s2 := el.AddEventListener(event.EventBlur, onBlur)

		return func() {
			s1.Cancel()
			s2.Cancel()
		}
	}, ref.Current)

	return focused()
}

// UseKeyboard registers a scoped keyboard handler that listens for event.EventKeyPress
// on the document. The handler is invoked with the typed event.KeyEvent.
func UseKeyboard(handler func(event.KeyEvent), deps ...any) {
	getDoc := UseDocument()

	UseEffectCleanup(func() func() {
		doc := getDoc()
		if doc == nil {
			return nil
		}

		onKeyDown := func(e event.Event) {
			if ke, ok := e.(*event.KeyEvent); ok {
				handler(*ke)
			}
		}

		s := doc.AddEventListener(event.EventKeyDown, onKeyDown)

		return func() {
			s.Cancel()
		}
	}, deps...)
}

func UseKey(combo string, handler func(), deps ...any) {
	if getCurrentComponent() == nil {
		panic("UseKey must be called inside a functional component render phase")
	}
	getDoc := UseDocument()
	UseEffectCleanup(func() func() {
		doc := getDoc()
		if doc == nil || combo == "" || handler == nil {
			return nil
		}
		sub := doc.AddEventListener(event.EventKeyDown, func(e event.Event) {
			if ke, ok := e.(*event.KeyEvent); ok && !ke.DefaultPrevented() && ke.MatchString(combo) {
				handler()
			}
		})
		return sub.Cancel
	}, append([]any{combo, handler == nil}, deps...)...)
}

// UseTimeout schedules a callback to run after the specified delay.
// The timer is automatically cancelled if the component is unmounted
// or if the delay/dependencies change before the timeout elapses.
func UseTimeout(handler func(), delay time.Duration, deps ...any) {
	getDoc := UseDocument()

	UseEffectCleanup(func() func() {
		doc := getDoc()
		if doc == nil {
			return nil
		}
		var sched terminal.Scheduler
		if doc.Terminal() != nil {
			sched = doc.Terminal().Scheduler()
		} else {
			sched = getInternalScheduler()
		}
		if sched == nil {
			return nil
		}

		t := time.AfterFunc(delay, func() {
			sched.QueueMacrotask(handler)
		})

		return func() {
			t.Stop()
		}
	}, append([]any{delay}, deps...)...)
}

// UseInterval schedules a callback to run repeatedly at the specified interval.
// The interval timer is automatically cancelled when the component is unmounted
// or if the interval/dependencies change.
func UseInterval(handler func(), interval time.Duration, deps ...any) {
	getDoc := UseDocument()

	UseEffectCleanup(func() func() {
		doc := getDoc()
		if doc == nil {
			return nil
		}
		var sched terminal.Scheduler
		if doc.Terminal() != nil {
			sched = doc.Terminal().Scheduler()
		} else {
			sched = getInternalScheduler()
		}
		if sched == nil {
			return nil
		}

		ticker := time.NewTicker(interval)
		done := make(chan struct{})

		go func() {
			for {
				select {
				case <-ticker.C:
					sched.QueueMacrotask(handler)
				case <-done:
					return
				}
			}
		}()

		return func() {
			ticker.Stop()
			close(done)
		}
	}, append([]any{interval}, deps...)...)
}

// UseColorScheme returns the host's preferred color scheme and re-renders the
// component whenever the terminal or browser switches between dark and light mode.
func UseColorScheme() style.ColorScheme {
	comp := getCurrentComponent().(componentInstance)
	doc := resolveComponentDocument(comp)
	current := func(d dom.Document) style.ColorScheme {
		if d != nil && d.Terminal() != nil {
			if w := d.Terminal().Window(); w != nil {
				return w.ColorScheme()
			}
		}
		return style.ColorSchemeUnknown
	}
	scheme, setScheme := UseState(current(doc))
	UseEffectCleanup(func() func() {
		target := resolveComponentDocument(comp)
		if target == nil {
			return nil
		}
		sub := target.AddEventListener(event.EventColorSchemeChange, func(ev event.Event) {
			if change, ok := ev.(*event.ColorSchemeEvent); ok {
				setScheme(change.Scheme)
			}
		})
		if s := current(target); s != scheme() {
			setScheme(s)
		}
		return sub.Cancel
	}, doc)
	return scheme()
}

// UseViewportSize returns the current viewport size (terminal dimensions)
// and registers a listener to trigger a re-render when the terminal is resized.
func UseViewportSize() geom.Size {
	compVal := getCurrentComponent()
	if compVal == nil {
		panic("UseViewportSize must be called inside a functional component render phase")
	}
	comp := compVal.(componentInstance)

	doc := resolveComponentDocument(comp)

	var initialSize geom.Size
	if doc != nil {
		if view := doc.DefaultView(); view != nil {
			initialSize = view.ViewportSize()
		}
	}

	size, setSize := UseState(initialSize)

	UseEffectCleanup(func() func() {
		targetDoc := doc
		if targetDoc == nil {
			targetDoc = resolveComponentDocument(comp)
		}
		if targetDoc == nil {
			return nil
		}

		// Initial sync
		if view := targetDoc.DefaultView(); view != nil {
			currSize := view.ViewportSize()
			if currSize != size() {
				setSize(currSize)
			}
		}

		// Listen to resize events on the document
		sub := targetDoc.AddEventListener(event.EventResize, func(ev event.Event) {
			if view := targetDoc.DefaultView(); view != nil {
				setSize(view.ViewportSize())
			}
		})

		// Return the cleanup function
		return func() {
			sub.Cancel()
		}
	}, doc)

	return size()
}

// UseTitle initializes and manages the terminal window title.
// It returns a getter and a setter. Setting a new title automatically
// updates the terminal window title.
func UseTitle(initialTitle string) (func() string, func(string)) {
	title, setTitle := UseState(initialTitle)
	getTerm := UseTerminal()
	UseEffect(func() {
		if term := getTerm(); term != nil {
			term.SetTitle(title())
		}
	}, title())
	return title, setTitle
}

// UseBell returns a memoized callback function to trigger the terminal hardware bell.
func UseBell() func() {
	getTerm := UseTerminal()
	return UseCallback(func() {
		if term := getTerm(); term != nil {
			term.Bell()
		}
	})
}

// UseWindowFocus returns a reactive boolean indicating whether the terminal window currently has focus.
func UseWindowFocus() bool {
	compVal := getCurrentComponent()
	if compVal == nil {
		panic("UseWindowFocus must be called inside a functional component render phase")
	}
	comp := compVal.(componentInstance)

	doc := resolveComponentDocument(comp)

	isFocused, setFocused := UseState(true)

	UseEffectCleanup(func() func() {
		targetDoc := doc
		if targetDoc == nil {
			targetDoc = resolveComponentDocument(comp)
		}
		if targetDoc == nil {
			return nil
		}

		subFocus := targetDoc.AddEventListener(event.EventWindowFocus, func(ev event.Event) {
			setFocused(true)
		})

		subBlur := targetDoc.AddEventListener(event.EventWindowBlur, func(ev event.Event) {
			setFocused(false)
		})

		return func() {
			subFocus.Cancel()
			subBlur.Cancel()
		}
	}, doc)

	return isFocused()
}

// UseProgressBar returns a memoized callback function to update the terminal window's native progress bar.
func UseProgressBar() func(state terminal.ProgressBarState, percentage int) {
	getTerm := UseTerminal()
	return UseCallback(func(state terminal.ProgressBarState, percentage int) {
		if term := getTerm(); term != nil {
			term.SetProgressBar(state, percentage)
		}
	})
}

// UseProgramResume returns a memoized callback function to register or clear
// the command used by a supporting terminal to resume the process (OSC 7577).
func UseProgramResume() func(resume *terminal.ProgramResume) {
	getTerm := UseTerminal()
	return UseCallback(func(resume *terminal.ProgramResume) {
		if term := getTerm(); term != nil {
			term.SetProgramResume(resume)
		}
	})
}
