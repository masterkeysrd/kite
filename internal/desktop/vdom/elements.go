package vdom

import (
	"image"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/desktop/element"
	"github.com/masterkeysrd/kite/desktop/style"
	"github.com/masterkeysrd/kite/kitex"
)

type ElementProps struct {
	Key, ID, Class, Role, AccessibleLabel string
	Style                                 style.Style
	Hidden, Disabled                      bool
	Ref                                   kitex.RefSetter
	OnClick                               func(*event.MouseEvent)
	OnKeyDown                             func(*event.KeyEvent)
	OnMouseDown                           func(*event.MouseEvent)
	OnMouseUp                             func(*event.MouseEvent)
	OnWheel                               func(*event.WheelEvent)
	OnFocus                               func(*event.FocusEvent)
	OnBlur                                func(*event.FocusEvent)
	OnInput                               func(*event.InputEvent)
	OnScroll                              func(*event.ScrollEvent)
}

func apply(el element.Element, p ElementProps) {
	el.SetID(p.ID)
	el.SetClass(p.Class)
	el.SetStyle(p.Style)
	el.SetHidden(p.Hidden)
	el.SetRole(p.Role)
	el.SetAccessibleLabel(p.AccessibleLabel)
	if d, ok := el.(dom.Disableable); ok {
		d.SetDisabled(p.Disabled)
	}
	listen(el, event.EventClick, p.OnClick)
	listen(el, event.EventKeyDown, p.OnKeyDown)
	listen(el, event.EventMouseDown, p.OnMouseDown)
	listen(el, event.EventMouseUp, p.OnMouseUp)
	listen(el, event.EventWheel, p.OnWheel)
	listen(el, event.EventFocus, p.OnFocus)
	listen(el, event.EventBlur, p.OnBlur)
	listen(el, event.EventInput, p.OnInput)
	listen(el, event.EventScroll, p.OnScroll)
}

type ViewProps ElementProps

func NewView(doc dom.Document, p *ViewProps) dom.Node {
	return element.NewView(doc)
}

func ApplyView(n dom.Node, old, p *ViewProps) {
	el := n.(*element.ViewElement)
	apply(el, ElementProps(*p))
}

type TextProps ElementProps

func NewText(doc dom.Document, p *TextProps) dom.Node {
	return element.NewText(doc)
}

func ApplyText(n dom.Node, old, p *TextProps) {
	el := n.(*element.TextElement)
	apply(el, ElementProps(*p))
}

type ButtonProps struct {
	Key, ID, Class, Role, AccessibleLabel string
	Style                                 style.Style
	Hidden, Disabled                      bool
	Ref                                   kitex.RefSetter
	OnClick                               func(*event.MouseEvent)
	OnKeyDown                             func(*event.KeyEvent)
	OnMouseDown                           func(*event.MouseEvent)
	OnMouseUp                             func(*event.MouseEvent)
	OnWheel                               func(*event.WheelEvent)
	OnFocus                               func(*event.FocusEvent)
	OnBlur                                func(*event.FocusEvent)
	OnInput                               func(*event.InputEvent)
	OnScroll                              func(*event.ScrollEvent)
	OnPress                               func()
}

func NewButton(doc dom.Document, p *ButtonProps) dom.Node {
	return element.NewButton(doc)
}

func ApplyButton(n dom.Node, old, p *ButtonProps) {
	el := n.(*element.ButtonElement)
	apply(el, ElementProps{
		Key:             p.Key,
		ID:              p.ID,
		Class:           p.Class,
		Role:            p.Role,
		AccessibleLabel: p.AccessibleLabel,
		Style:           p.Style,
		Hidden:          p.Hidden,
		Disabled:        p.Disabled,
		Ref:             p.Ref,
		OnClick:         p.OnClick,
		OnKeyDown:       p.OnKeyDown,
		OnMouseDown:     p.OnMouseDown,
		OnMouseUp:       p.OnMouseUp,
		OnWheel:         p.OnWheel,
		OnFocus:         p.OnFocus,
		OnBlur:          p.OnBlur,
		OnInput:         p.OnInput,
		OnScroll:        p.OnScroll,
	})
	listenPress(el, p.OnPress)
}

type ScrollViewProps ElementProps

func NewScrollView(doc dom.Document, p *ScrollViewProps) dom.Node {
	return element.NewScrollView(doc)
}

func ApplyScrollView(n dom.Node, old, p *ScrollViewProps) {
	el := n.(*element.ScrollViewElement)
	apply(el, ElementProps(*p))
}

type TextInputProps struct {
	Key, ID, Class, Role, AccessibleLabel string
	Style                                 style.Style
	Hidden, Disabled                      bool
	Ref                                   kitex.RefSetter
	OnClick                               func(*event.MouseEvent)
	OnKeyDown                             func(*event.KeyEvent)
	OnMouseDown                           func(*event.MouseEvent)
	OnMouseUp                             func(*event.MouseEvent)
	OnWheel                               func(*event.WheelEvent)
	OnFocus                               func(*event.FocusEvent)
	OnBlur                                func(*event.FocusEvent)
	OnInput                               func(*event.InputEvent)
	OnScroll                              func(*event.ScrollEvent)
	Value, Placeholder, Name              string
	Password                              bool
	OnChange                              func(string)
}

func NewTextInput(doc dom.Document, p *TextInputProps) dom.Node {
	return element.NewTextInput(doc, p.Value)
}

func ApplyTextInput(n dom.Node, old, p *TextInputProps) {
	el := n.(*element.TextInputElement)
	apply(el, ElementProps{
		Key:             p.Key,
		ID:              p.ID,
		Class:           p.Class,
		Role:            p.Role,
		AccessibleLabel: p.AccessibleLabel,
		Style:           p.Style,
		Hidden:          p.Hidden,
		Disabled:        p.Disabled,
		Ref:             p.Ref,
		OnClick:         p.OnClick,
		OnKeyDown:       p.OnKeyDown,
		OnMouseDown:     p.OnMouseDown,
		OnMouseUp:       p.OnMouseUp,
		OnWheel:         p.OnWheel,
		OnFocus:         p.OnFocus,
		OnBlur:          p.OnBlur,
		OnInput:         p.OnInput,
		OnScroll:        p.OnScroll,
	})
	if old != nil && p.Value != old.Value && el.Value() != p.Value {
		el.SetValue(p.Value)
	}
	if old == nil || old.Placeholder != p.Placeholder {
		el.Placeholder(p.Placeholder)
	}
	if old == nil || old.Password != p.Password {
		el.Password(p.Password)
	}
	el.WithName(p.Name).OnChange(p.OnChange)
}

type OverlayProps struct {
	Key, ID, Class, Role, AccessibleLabel string
	Style                                 style.Style
	Hidden, Disabled                      bool
	Ref                                   kitex.RefSetter
	OnClick                               func(*event.MouseEvent)
	OnKeyDown                             func(*event.KeyEvent)
	OnMouseDown                           func(*event.MouseEvent)
	OnMouseUp                             func(*event.MouseEvent)
	OnWheel                               func(*event.WheelEvent)
	OnFocus                               func(*event.FocusEvent)
	OnBlur                                func(*event.FocusEvent)
	OnInput                               func(*event.InputEvent)
	OnScroll                              func(*event.ScrollEvent)
	Config                                element.OverlayConfig
}

func NewOverlay(doc dom.Document, p *OverlayProps) dom.Node {
	return element.NewOverlay(doc)
}

func ApplyOverlay(n dom.Node, old, p *OverlayProps) {
	el := n.(*element.OverlayElement)
	apply(el, ElementProps{
		Key:             p.Key,
		ID:              p.ID,
		Class:           p.Class,
		Role:            p.Role,
		AccessibleLabel: p.AccessibleLabel,
		Style:           p.Style,
		Hidden:          p.Hidden,
		Disabled:        p.Disabled,
		Ref:             p.Ref,
		OnClick:         p.OnClick,
		OnKeyDown:       p.OnKeyDown,
		OnMouseDown:     p.OnMouseDown,
		OnMouseUp:       p.OnMouseUp,
		OnWheel:         p.OnWheel,
		OnFocus:         p.OnFocus,
		OnBlur:          p.OnBlur,
		OnInput:         p.OnInput,
		OnScroll:        p.OnScroll,
	})
	el.SetConfig(p.Config)
}

type ImageProps struct {
	Key, ID, Class, Role, AccessibleLabel string
	Style                                 style.Style
	Hidden, Disabled                      bool
	Ref                                   kitex.RefSetter
	OnClick                               func(*event.MouseEvent)
	OnKeyDown                             func(*event.KeyEvent)
	OnMouseDown                           func(*event.MouseEvent)
	OnMouseUp                             func(*event.MouseEvent)
	OnWheel                               func(*event.WheelEvent)
	OnFocus                               func(*event.FocusEvent)
	OnBlur                                func(*event.FocusEvent)
	OnInput                               func(*event.InputEvent)
	OnScroll                              func(*event.ScrollEvent)
	Source                                image.Image
}

func NewImage(doc dom.Document, p *ImageProps) dom.Node {
	return element.NewImage(doc, p.Source)
}

func ApplyImage(n dom.Node, old, p *ImageProps) {
	el := n.(*element.ImageElement)
	apply(el, ElementProps{
		Key:             p.Key,
		ID:              p.ID,
		Class:           p.Class,
		Role:            p.Role,
		AccessibleLabel: p.AccessibleLabel,
		Style:           p.Style,
		Hidden:          p.Hidden,
		Disabled:        p.Disabled,
		Ref:             p.Ref,
		OnClick:         p.OnClick,
		OnKeyDown:       p.OnKeyDown,
		OnMouseDown:     p.OnMouseDown,
		OnMouseUp:       p.OnMouseUp,
		OnWheel:         p.OnWheel,
		OnFocus:         p.OnFocus,
		OnBlur:          p.OnBlur,
		OnInput:         p.OnInput,
		OnScroll:        p.OnScroll,
	})
	if old != nil && !sameImage(old.Source, p.Source) {
		el.SetImage(p.Source)
	}
}

func sameImage(a, b image.Image) bool {
	switch a := a.(type) {
	case nil:
		return b == nil
	case *image.RGBA:
		other, ok := b.(*image.RGBA)
		return ok && a == other
	case *image.NRGBA:
		other, ok := b.(*image.NRGBA)
		return ok && a == other
	case *image.RGBA64:
		other, ok := b.(*image.RGBA64)
		return ok && a == other
	case *image.NRGBA64:
		other, ok := b.(*image.NRGBA64)
		return ok && a == other
	case *image.Gray:
		other, ok := b.(*image.Gray)
		return ok && a == other
	case *image.Gray16:
		other, ok := b.(*image.Gray16)
		return ok && a == other
	case *image.Alpha:
		other, ok := b.(*image.Alpha)
		return ok && a == other
	case *image.Alpha16:
		other, ok := b.(*image.Alpha16)
		return ok && a == other
	case *image.CMYK:
		other, ok := b.(*image.CMYK)
		return ok && a == other
	case *image.Paletted:
		other, ok := b.(*image.Paletted)
		return ok && a == other
	case *image.YCbCr:
		other, ok := b.(*image.YCbCr)
		return ok && a == other
	case *image.NYCbCrA:
		other, ok := b.(*image.NYCbCrA)
		return ok && a == other
	case *image.Uniform:
		other, ok := b.(*image.Uniform)
		return ok && a == other
	default:
		return false
	}
}
