package term

import (
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/internal/term/vdom"
	"github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/term/element"
	"github.com/masterkeysrd/kite/term/style"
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
		panic("term.CreateRoot: nil engine")
	}

	cfg := rootConfig{containerStyle: style.S().Width(style.Percent(100)).Height(style.Percent(100))}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}

	container := element.Box().Style(cfg.containerStyle)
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

func Render(n kitex.Node, container dom.Element) {
	kitex.RenderWithHost(n, vdom.NewHost(container), container)
}
func Unmount(container dom.Element) { Render(nil, container) }

func Instantiate(n kitex.Node, doc dom.Document) []dom.Node { return vdom.Instantiate(n, doc) }
func Update(n kitex.Node, els []dom.Node, old kitex.Node)   { vdom.Update(n, els, old) }
func ClearAllSubscriptions(n dom.Node)                      { vdom.ClearAllSubscriptions(n) }
