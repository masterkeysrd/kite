package element

import (
	"image/color"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/internal/text"
	"github.com/masterkeysrd/kite/term/style"
)

type TextControlBase[T Element] struct {
	text.Controller
	lastSyncedVersion int64
}

func (b *TextControlBase[T]) InitTextControlBase(host T, content dom.Element, buf *text.Buffer, multiline bool, sync func()) {
	b.Controller.Init(host, content, buf, multiline, sync)
	b.lastSyncedVersion = -1
}

// uaPlaceholderElement is a UA-internal element used to display placeholder
// text in InputElement and TextAreaElement.
type uaPlaceholderElement struct {
	elementBase[uaPlaceholderElement]
}

func (p *uaPlaceholderElement) IsPlaceholder() bool { return true }

var (
	DefaultPlaceholderGray = color.RGBA{136, 136, 136, 255} // #888888

	defaultPlaceholderStyle   = style.S().Display(style.DisplayInline)
	intrinsicPlaceholderStyle = style.S().Display(style.DisplayInline)
)

func newPlaceholder(doc dom.Document, text string, s style.Style) *uaPlaceholderElement {
	p := &uaPlaceholderElement{}
	el := doc.CreateElement("ua-placeholder", p)
	p.initBase(
		el,
		p,
		elementStyles{
			Default:   &defaultPlaceholderStyle,
			Intrinsic: &intrinsicPlaceholderStyle,
		},
	)
	p.Style(s)
	el.AppendChild(doc.CreateTextNode(text, nil))
	return p
}
