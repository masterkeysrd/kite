package kitex

import (
	"reflect"
	"runtime"
	"sync"
	"sync/atomic"
	"unsafe"
	"weak"

	kitelog "github.com/masterkeysrd/kite/core/log"
)

type componentRef struct {
	mu         sync.Mutex
	node       componentInstance
	descriptor Node
	host       HostNode
}

func (r *componentRef) notifyChange() {
	r.mu.Lock()

	c, n := r.node, r.descriptor
	if c != nil {
		c.dirty.Store(true)
	}
	r.mu.Unlock()

	if c != nil {
		if OnComponentDirty != nil {
			OnComponentDirty(n)
		}
		c.owner.enqueue(c)
	}
}

// OnComponentDirty observes the descriptor of an occurrence marked dirty.
var OnComponentDirty func(Node)

type componentInstance = *componentState
type componentState struct {
	owner           *Root
	mount           *instance
	ref             componentRef
	hooks           []any
	hookIndex       int
	dirty           atomic.Bool
	contexts        contextSnapshot
	complexityScore int
}

func (c *componentState) getRoot() *Root {
	return c.owner
}

func (c *componentState) getRef() *componentRef {
	return &c.ref
}

func (c *componentState) incrementHookIndex() int {
	idx := c.hookIndex
	c.hookIndex++
	return idx
}

func (c *componentState) getHookState(idx int) (any, bool) {
	if idx >= len(c.hooks) {
		return nil, false
	}
	return c.hooks[idx], true
}

func (c *componentState) setHookState(idx int, val any) {
	for idx >= len(c.hooks) {
		c.hooks = append(c.hooks, nil)
	}
	c.hooks[idx] = val
}

func (c *componentState) destroy() {
	c.ref.mu.Lock()
	c.ref.node, c.ref.descriptor, c.ref.host = nil, nil, nil
	c.ref.mu.Unlock()
	c.mount = nil

	for _, h := range c.hooks {
		if eff, ok := h.(*effectHookState); ok {
			eff.mu.Lock()
			eff.destroyed = true
			eff.pending = false
			cleanup := eff.cleanup
			eff.cleanup = nil
			eff.mu.Unlock()

			if cleanup != nil {
				c.owner.cleanups = append(c.owner.cleanups, cleanup)
			}
		}

		if sub, ok := h.(contextUnsubscriber); ok {
			sub.unsubscribe(c)
		}

		if cleaner, ok := h.(hookCleaner); ok {
			cleaner.cleanHook()
		}
	}

	c.hooks = nil
	c.contexts = contextSnapshot{}
}

type componentDefinition interface {
	nodeInternal
	invokeRender() Node
	equalProps(Node) bool
}

// ComponentNode describes a function invocation, independent of any root.
type ComponentNode[P any] struct {
	source
	Name             string
	PropsVal         P
	PassedChildren   []Node
	render           func(P) Node
	renderContainer  func(P, ...Node) Node
	key              string
	safelyComparable bool
}

var (
	_ Node                = (*ComponentNode[NoProps])(nil)
	_ componentDefinition = (*ComponentNode[NoProps])(nil)
)

// TagName returns the component name.
func (c *ComponentNode[P]) TagName() string {
	return c.Name
}

// Props returns the declared props.
func (c *ComponentNode[P]) Props() any {
	return c.PropsVal
}

// Key returns the declared key.
func (c *ComponentNode[P]) Key() string {
	return c.key
}

// Children returns the supplied children, not rendered output.
func (c *ComponentNode[P]) Children() []Node {
	return c.PassedChildren
}

func (c *ComponentNode[P]) containsProvider() bool {
	return false
}

func (c *ComponentNode[P]) isProvider() bool {
	return false
}

func (c *ComponentNode[P]) complexity() int {
	return 0
}

func (c *ComponentNode[P]) sameType(n Node) bool {
	old, ok := n.(*ComponentNode[P])
	return ok && old.Name == c.Name && (old.render == nil) == (c.render == nil)
}
func (c *ComponentNode[P]) invokeRender() Node {
	if c.renderContainer != nil {
		return c.renderContainer(c.PropsVal, c.PassedChildren...)
	}

	if c.render != nil {
		return c.render(c.PropsVal)
	}

	return nil
}
func (c *ComponentNode[P]) equalProps(n Node) bool {
	old := n.(*ComponentNode[P])
	if len(c.PassedChildren)+len(old.PassedChildren) > 0 {
		return false
	}

	if c.safelyComparable {
		return any(old.PropsVal) == any(c.PropsVal)
	}

	return deepEqualProps(old.PropsVal, c.PropsVal, 3)
}
func (c *componentState) render(n componentDefinition) Node {
	pushCurrentComponent(c)
	defer popCurrentComponent()

	c.hookIndex = 0
	child := n.invokeRender()
	if EnableDevMode {
		file, line, _, _ := SourceOf(n)
		checkKeylessList(n.TagName(), child, file, line)
	}
	c.complexityScore = computeComplexity(child)
	return child
}
func (c *componentState) update(n componentDefinition, old Node) {
	c.ref.mu.Lock()
	c.ref.descriptor = n
	c.ref.mu.Unlock()

	dirty := c.dirty.Swap(false)
	if !dirty && old != nil && c.complexityScore > memoComplexityThreshold && n.equalProps(old) {
		return
	}

	child := c.render(n)
	c.mount.reconcileChildren([]Node{child})
}

var (
	renderStackMutex sync.Mutex
	renderStack      = make([]any, 0, 32)
)

func pushCurrentComponent(c any) {
	renderStackMutex.Lock()
	defer renderStackMutex.Unlock()

	renderStack = append(renderStack, c)
}
func popCurrentComponent() {
	renderStackMutex.Lock()
	defer renderStackMutex.Unlock()

	if n := len(renderStack); n > 0 {
		renderStack[n-1] = nil
		renderStack = renderStack[:n-1]
	}
}
func getCurrentComponent() any {
	renderStackMutex.Lock()
	defer renderStackMutex.Unlock()

	if len(renderStack) == 0 {
		return nil
	}

	return renderStack[len(renderStack)-1]
}

// NoProps is the empty props type for components that accept no properties.
type NoProps = struct{}

// Component is a functional component that does not accept children.
type Component[P any] func() Node

// Props describes a component with explicit properties.
func (c Component[P]) Props(props P) Node {
	key := *(*uintptr)(unsafe.Pointer(&c))
	d := lookupComponent[P](key)

	runtime.KeepAlive(c)
	if d == nil {
		return Empty()
	}

	return d.node(props, nil)
}

// Container is a functional component that accepts children.
type Container[P any] func(children ...Node) Node

// Props describes a container with explicit properties and children.
func (c Container[P]) Props(props P, children ...Node) Node {
	key := *(*uintptr)(unsafe.Pointer(&c))
	d := lookupComponent[P](key)

	runtime.KeepAlive(c)
	if d == nil {
		return Empty()
	}

	return d.node(props, children)
}

type componentDescriptor[P any] struct {
	name             string
	render           func(P) Node
	renderContainer  func(P, ...Node) Node
	declFile         string
	declLine         int
	keyFn            func(*P) string
	safelyComparable bool
	registryKey      uintptr
	cleanup          runtime.Cleanup
}

var componentRegistry sync.Map

type componentCleanupArg[P any] struct {
	key uintptr
	wp  weak.Pointer[componentDescriptor[P]]
}

func lookupComponent[P any](key uintptr) *componentDescriptor[P] {
	val, _ := componentRegistry.Load(key)
	wp, _ := val.(weak.Pointer[componentDescriptor[P]])
	return wp.Value()
}

func (d *componentDescriptor[P]) node(props P, children []Node) *ComponentNode[P] {
	c := &ComponentNode[P]{
		Name:             d.name,
		PropsVal:         props,
		PassedChildren:   children,
		render:           d.render,
		renderContainer:  d.renderContainer,
		safelyComparable: d.safelyComparable,
		source: source{
			declFile: d.declFile,
			declLine: d.declLine,
		},
	}

	if EnableDevMode {
		_, c.instFile, c.instLine, _ = runtime.Caller(2)
	}

	if d.keyFn != nil {
		c.key = d.keyFn(&c.PropsVal)
	}

	return c
}

var (
	valueEqualerType   = reflect.TypeFor[valueEqualer]()
	equatablePropsType = reflect.TypeFor[EquatableProps]()
)

func isSafelyComparable(t reflect.Type) bool {
	if t == nil || !t.Comparable() ||
		t.Implements(valueEqualerType) || t.Implements(equatablePropsType) {
		return false
	}

	switch t.Kind() {
	case reflect.Interface:
		return false
	case reflect.Array:
		return isSafelyComparable(t.Elem())
	case reflect.Struct:
		for i := range t.NumField() { //nolint:modernize // t.Fields() escapes return value to heap on every call
			if !isSafelyComparable(t.Field(i).Type) {
				return false
			}
		}
	}

	return true
}
func fieldOffset(t reflect.Type, index []int, kind reflect.Kind) (uintptr, bool) {
	var offset uintptr
	for _, i := range index {
		if t.Kind() != reflect.Struct {
			return 0, false
		}
		f := t.Field(i)
		offset += f.Offset
		t = f.Type
	}

	return offset, t.Kind() == kind
}
func findKeyOffset(t reflect.Type) (uintptr, bool) {
	if f, ok := t.FieldByName("Key"); ok {
		if off, ok := fieldOffset(t, f.Index, reflect.String); ok {
			return off, true
		}
	}

	if ep, ok := t.FieldByName("ElementProps"); ok && ep.Type.Kind() == reflect.Struct {
		if off, ok := fieldOffset(t, ep.Index, reflect.Struct); ok {
			if k, ok := ep.Type.FieldByName("Key"); ok {
				if key, ok := fieldOffset(ep.Type, k.Index, reflect.String); ok {
					return off + key, true
				}
			}
		}
	}
	return 0, false
}

func buildKeyFn[P any]() func(*P) string {
	t := reflect.TypeFor[P]()
	ptr := t.Kind() == reflect.Pointer
	if ptr {
		t = t.Elem()
	}

	if t.Kind() != reflect.Struct {
		return nil
	}

	offset, ok := findKeyOffset(t)
	if !ok {
		return nil
	}

	return func(p *P) string {
		if p == nil {
			return ""
		}
		base := unsafe.Pointer(p)
		if ptr {
			base = *(*unsafe.Pointer)(base)
			if base == nil {
				return ""
			}
		}
		return *(*string)(unsafe.Add(base, offset))
	}
}

func (d *componentDescriptor[P]) register(key uintptr) {
	_, d.declFile, d.declLine, _ = runtime.Caller(2)
	d.keyFn = buildKeyFn[P]()
	d.safelyComparable = isSafelyComparable(reflect.TypeFor[P]())
	d.registryKey = key

	wp := weak.Make(d)
	componentRegistry.Store(key, wp)

	d.cleanup = runtime.AddCleanup(d, func(arg componentCleanupArg[P]) {
		componentRegistry.CompareAndDelete(arg.key, arg.wp)
	}, componentCleanupArg[P]{key: key, wp: wp})
}

// FC creates a leaf functional component that does not accept children.
func FC[P any](name string, render func(P) Node) Component[P] {
	d := &componentDescriptor[P]{name: name, render: render}
	fn := func() Node { var zero P; return d.node(zero, nil) }
	d.register(*(*uintptr)(unsafe.Pointer(&fn)))
	return fn
}

// FCC creates a container functional component.
func FCC[P any](name string, render func(P, ...Node) Node) Container[P] {
	d := &componentDescriptor[P]{
		name:            name,
		renderContainer: render,
	}

	fn := func(children ...Node) Node {
		var zero P
		return d.node(zero, children)
	}

	d.register(*(*uintptr)(unsafe.Pointer(&fn)))
	return fn
}

func checkKeylessList(name string, node Node, file string, line int) {
	if node == nil || node.TagName() != "#fragment" || len(node.Children()) < 2 {
		return
	}

	for _, child := range node.Children() {
		if child != nil && child.Key() == "" && child.TagName() != "#empty" && child.TagName() != "#text" {
			kitelog.Warn("Component returned a fragment containing child nodes without explicit keys",
				"component", name, "file", file, "line", line)
			return
		}
	}
}
