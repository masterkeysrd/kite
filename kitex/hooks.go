package kitex

import (
	"context"
	"reflect"
	"runtime"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"
	"weak"

	"github.com/masterkeysrd/kite/core/promise"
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
	h.ref.notifyChange()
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
		ref.notifyChange()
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

// RefSetter receives a mounted host node.
type RefSetter interface {
	SetHostRef(HostNode)
}

type hostRefSetter interface {
	RefSetter
	clearHostRef(HostNode)
}

// RefObject holds a mutable Current value. Detaching a host ref resets Current
// to its zero value only if it still points to the detached node.
type RefObject[T any] struct {
	Current T
}

func (r *RefObject[T]) getValue() any {
	return r.Current
}

func (r *RefObject[T]) hookKind() string { return "Ref" }
func (r *RefObject[T]) hookValue() any   { return r.Current }

// SetHostRef stores a compatible host node or resets Current for nil.
func (r *RefObject[T]) SetHostRef(node HostNode) {
	if r == nil {
		return
	}
	if node == nil {
		var zero T
		r.Current = zero
	} else if val, ok := node.(T); ok {
		r.Current = val
	}
}

func (r *RefObject[T]) clearHostRef(node HostNode) {
	if r != nil && any(r.Current) == node {
		r.SetHostRef(nil)
	}
}

// Ref is a type alias for *RefObject[T].
type Ref[T any] = *RefObject[T]

// CreateRef creates a Ref outside of the render cycle.
func CreateRef[T any]() Ref[T] {
	return &RefObject[T]{}
}

// UseRef returns a persistent ref. Changing Current does not schedule a render.
// When a host unmounts or replaces its ref, Current resets to the zero value
// unless it has already been assigned elsewhere.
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
		case valueEqualer:
			return v.EqualValue(b.Interface())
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
	// schedulerMu guards the internal scheduler and bound-terminal tracking,
	// which Render assigns from the host document while effect scheduling reads
	// it from any goroutine.
	schedulerMu sync.Mutex
	scheduler   promise.Scheduler
)

func SetScheduler(s promise.Scheduler) {
	schedulerMu.Lock()
	defer schedulerMu.Unlock()
	scheduler = s
}

func CurrentScheduler() promise.Scheduler {
	schedulerMu.Lock()
	defer schedulerMu.Unlock()
	return scheduler
}

// PostMacro schedules a function to run as a macrotask on the main thread.
func PostMacro(fn func()) {
	if sched := CurrentScheduler(); sched != nil {
		sched.QueueMacrotask(fn)
	} else {
		// Fallback or run directly if not registered (e.g. in tests)
		go fn()
	}
}

func UseHostResolver() func() Host {
	comp := getCurrentComponent().(componentInstance)
	ref := comp.getRef()
	return func() Host {
		current := comp
		if ref != nil {
			ref.mu.Lock()
			current = ref.node
			ref.mu.Unlock()
		}
		if current != nil {
			if r := current.getRoot(); r != nil {
				return r.host
			}
		}
		return nil
	}
}

func UseHost() Host {
	comp, ok := getCurrentComponent().(componentInstance)
	if !ok {
		return nil
	}
	if r := comp.getRoot(); r != nil {
		return r.host
	}
	return nil
}

// UseHostNode returns a function that retrieves the underlying DOM node associated with the current component.
func UseHostNode() func() HostNode {
	compVal := getCurrentComponent()
	if compVal == nil {
		panic("UseHostNode must be called inside a functional component render phase")
	}
	comp := compVal.(componentInstance)

	ref := comp.getRef()

	return func() HostNode {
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
		comp.getRoot().queueEffect(hs, isLayout)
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
		comp.getRoot().queueEffect(hs, isLayout)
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
	root := getCurrentComponent().(componentInstance).getRoot()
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

		h, isDOM := root.host.(schedulerHost)
		if !isDOM {
			go task(ctx)
			return cancel
		}
		sched := h.Scheduler()
		if sched == nil {
			sched = CurrentScheduler()
		}
		if sched != nil {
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

func (r *Root) queueEffect(e *effectHookState, layout bool) {
	r.effectsMu.Lock()
	defer r.effectsMu.Unlock()

	if layout {
		r.layoutEffects = append(r.layoutEffects, e)
	} else {
		r.effects = append(r.effects, e)
	}
}

func (r *Root) afterCommit() {
	r.effectsMu.Lock()
	queue := r.layoutEffects
	r.layoutEffects = nil
	r.effectsMu.Unlock()

	for _, e := range queue {
		runEffectState(e)
	}

	r.effectsMu.Lock()
	schedule := len(r.effects) > 0 && !r.effectsScheduled
	if schedule {
		r.effectsScheduled = true
	}
	r.effectsMu.Unlock()

	if schedule {
		if h, ok := r.host.(schedulerHost); ok && h.Scheduler() == nil {
			if s := CurrentScheduler(); s != nil {
				s.QueueMacrotask(r.flushEffects)
				return
			}
		}

		r.host.Schedule(r.flushEffects)
	}
}

func (r *Root) flushEffects() {
	r.effectsMu.Lock()
	queue := r.effects
	r.effects = nil
	r.effectsScheduled = false
	r.effectsMu.Unlock()

	for _, e := range queue {
		runEffectState(e)
	}
}

// UseTimeout schedules a callback to run after the specified delay.
// The timer is automatically cancelled if the component is unmounted
// or if the delay/dependencies change before the timeout elapses.
func UseTimeout(handler func(), delay time.Duration, deps ...any) {
	host := UseHost()
	UseEffectCleanup(func() func() {
		if host == nil {
			return nil
		}

		t := time.AfterFunc(delay, func() {
			host.Schedule(handler)
		})

		return func() {
			t.Stop()
		}
	}, append([]any{delay}, deps...)...)
}

// UseInterval calls handler every interval, like setInterval wrapped in a
// useInterval hook on the web. Each tick calls the handler from the latest
// render, so re-rendering never restarts the timer; only a change of
// interval does, and the new timer waits a full interval. A zero or
// negative interval pauses: no timer runs until the interval is positive
// again. The timer stops when the component unmounts.
func UseInterval(handler func(), interval time.Duration) {
	host := UseHost()
	latest := UseRef[*atomic.Pointer[func()]](nil)
	if latest.Current == nil {
		latest.Current = new(atomic.Pointer[func()])
	}
	latest.Current.Store(&handler)
	current := latest.Current
	UseEffectCleanup(func() func() {
		if host == nil || interval <= 0 {
			return nil
		}

		ticker := time.NewTicker(interval)
		done := make(chan struct{})
		tick := func() { (*current.Load())() }

		go func() {
			for {
				select {
				case <-ticker.C:
					host.Schedule(tick)
				case <-done:
					return
				}
			}
		}()

		return func() {
			ticker.Stop()
			close(done)
		}
	}, interval)
}

type schedulerHost interface{ Scheduler() promise.Scheduler }

func ClearScheduler(s promise.Scheduler) {
	schedulerMu.Lock()
	defer schedulerMu.Unlock()
	if scheduler == s {
		scheduler = nil
	}
}
