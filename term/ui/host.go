package ui

import (
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/internal/vdom"
	"github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/term"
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
func CreateRoot(eng *term.Engine, opts ...RootOption) *kitex.Root {
	if eng == nil {
		panic("ui.CreateRoot: nil engine")
	}

	cfg := rootConfig{containerStyle: style.S().Width(style.Pct(100)).Height(style.Pct(100))}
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
	cfg := vdom.Config{Text: textFactory{}}
	return kitex.CreateRoot(vdom.NewHost(container, cfg), container)
}

// textFactory preserves the concrete node exposed to terminal DOM traversals.
type textFactory struct{}

var _ vdom.TextFactory = textFactory{}

// NewText creates a terminal text wrapper on the document loop.
func (textFactory) NewText(doc dom.Document, data string) dom.TextNode {
	return element.NewText(doc, data)
}

// ClearAllSubscriptions releases Kitex listeners on n and its descendants.
func ClearAllSubscriptions(n dom.Node) { vdom.ClearAllSubscriptions(n) }
