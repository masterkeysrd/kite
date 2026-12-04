package desktop

import (
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/internal/desktop/vdom"
	"github.com/masterkeysrd/kite/kitex"
)

type documentHost interface {
	Document() dom.Document
}

func registerContainer[P, V any](
	tag string,
	create func(dom.Document, *V) dom.Node,
	apply func(dom.Node, *V, *V),
	props func(*P) *V,
) func(P, ...kitex.Node) kitex.Node {
	return kitex.NewHostContainer(
		tag,
		func(host kitex.Host, p *P) kitex.HostNode {
			return create(host.(documentHost).Document(), props(p))
		},
		func(node kitex.HostNode, old, next *P) {
			apply(node.(dom.Node), props(old), props(next))
		},
	)
}

// View creates a general-purpose container for child nodes.
var View = registerContainer("view", vdom.NewView, vdom.ApplyView,
	func(p *ViewProps) *vdom.ViewProps {
		return (*vdom.ViewProps)(p)
	},
)

// Text creates an inline container for styled text.
var Text = registerContainer("text", vdom.NewText, vdom.ApplyText,
	func(p *TextProps) *vdom.TextProps {
		return (*vdom.TextProps)(p)
	},
)

// Button creates a control that can be activated by mouse or keyboard.
var Button = registerContainer("button", vdom.NewButton, vdom.ApplyButton,
	func(p *ButtonProps) *vdom.ButtonProps {
		return (*vdom.ButtonProps)(p)
	},
)

// ScrollView creates a container that scrolls vertically when its content overflows.
var ScrollView = registerContainer("scrollview", vdom.NewScrollView, vdom.ApplyScrollView,
	func(p *ScrollViewProps) *vdom.ScrollViewProps {
		return (*vdom.ScrollViewProps)(p)
	},
)

// TextInput creates an editable text field configured by [TextInputProps].
var TextInput = registerContainer("textinput", vdom.NewTextInput, vdom.ApplyTextInput,
	func(p *TextInputProps) *vdom.TextInputProps {
		return (*vdom.TextInputProps)(p)
	},
)

// Overlay creates a container that can be positioned relative to an anchor element.
var Overlay = registerContainer("overlay", vdom.NewOverlay, vdom.ApplyOverlay,
	func(p *OverlayProps) *vdom.OverlayProps {
		return (*vdom.OverlayProps)(p)
	},
)

// Image displays the source supplied in [ImageProps].
var Image = registerContainer("image", vdom.NewImage, vdom.ApplyImage,
	func(p *ImageProps) *vdom.ImageProps {
		return (*vdom.ImageProps)(p)
	},
)

// Div is an alternative name for [View].
var Div = View

// Span is an alternative name for [Text].
var Span = Text
