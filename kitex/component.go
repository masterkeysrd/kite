package kitex

import (
	"reflect"
	"runtime"
	"sync"
	"unsafe"
	"weak"
)

type componentDefinition interface {
	nodeInternal
	// invokeRender runs the component on the host loop with its hook target set.
	invokeRender() Node
	// equalProps checks memo eligibility on the host loop for a matched descriptor.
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
	fn := func() Node {
		var zero P
		return d.node(zero, nil)
	}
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
