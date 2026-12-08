package gfx

import (
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/gfx/element"
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/internal/gfx/engine"
	"github.com/masterkeysrd/kite/internal/gfx/vdom"
	"github.com/masterkeysrd/kite/kitex"
)

type rootConfig struct {
	containerStyle style.Style
}

// RootOption configures the container mounted by CreateRoot.
type RootOption func(*rootConfig)

// WithContainerStyle replaces the container's default full-viewport style.
func WithContainerStyle(s style.Style) RootOption {
	return func(cfg *rootConfig) {
		cfg.containerStyle = s
	}
}

// CreateRoot mounts a full-viewport container and unmounts its tree when eng stops.
func CreateRoot(eng *Engine, opts ...RootOption) *kitex.Root {
	if eng == nil {
		panic("gfx.CreateRoot: nil engine")
	}

	defaultStyle := style.S().
		Width(style.Percent(100)).
		Height(style.Percent(100))
	if engine.AutoHeight(eng) {
		defaultStyle = style.S().Width(style.Percent(100))
	}
	cfg := rootConfig{
		containerStyle: defaultStyle,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}

	container := element.View().Style(cfg.containerStyle)
	eng.Mount(container)

	root := CreateRootIn(container)
	eng.OnStop(root.Unmount)

	return root
}

// CreateRootIn wraps an existing container without mounting or detaching it.
// The caller owns its lifetime. A nil container yields an inert root.
func CreateRootIn(container dom.Element) *kitex.Root {
	return kitex.CreateRoot(vdom.NewHost(container), container)
}

// Render reconciles n with the Kitex tree in container.
func Render(n kitex.Node, container dom.Element) {
	kitex.RenderWithHost(n, vdom.NewHost(container), container)
}

// Unmount removes the rendered Kitex tree without removing container itself.
func Unmount(container dom.Element) {
	Render(nil, container)
}

// Instantiate creates the DOM nodes for n in doc without attaching them to a container.
func Instantiate(n kitex.Node, doc dom.Document) []dom.Node {
	return vdom.Instantiate(n, doc)
}

// Update applies the changes from old to n to the DOM nodes representing old.
func Update(n kitex.Node, els []dom.Node, old kitex.Node) {
	vdom.Update(n, els, old)
}

// ClearAllSubscriptions removes event listeners installed by GFX props on n and its descendants.
func ClearAllSubscriptions(n dom.Node) {
	vdom.ClearAllSubscriptions(n)
}
