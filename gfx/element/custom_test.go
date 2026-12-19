package element_test

import (
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/gfx/element"
	"github.com/masterkeysrd/kite/gfx/gfxtest"
	"github.com/masterkeysrd/kite/gfx/style"
)

type card struct {
	element.Custom[card]
	connected, disconnected int
}

var _ element.Element = (*card)(nil)
var _ dom.Lifecycle = (*card)(nil)

func (c *card) OnConnected()    { c.connected++ }
func (c *card) OnDisconnected() { c.disconnected++ }

func (*card) DefaultStyle() style.Style {
	return style.S().Width(style.Px(120)).Height(style.Px(30)).OverflowY(style.OverflowScroll)
}

func (*card) IntrinsicStyle() style.Style {
	return style.S().Width(style.Px(1))
}

func TestCustom(t *testing.T) {
	env := gfxtest.New(t, gfxtest.Config{})
	doc := env.Window.Body().OwnerDocument()
	c := &card{}
	c.Init(c, "x-card")
	if c.IsConnected() || c.OwnerDocument() == doc || c.WithID("card") != c {
		t.Fatal("expected a detached card with a typed builder")
	}

	doc.Body().AppendChild(c)
	env.Flush()
	if c.connected != 1 || c.OwnerDocument() != doc || doc.GetElementByID("card") != c {
		t.Fatal("card not adopted and connected once")
	}
	if doc.QuerySelector("x-card") != c || doc.Body().QuerySelector("x-card") != c {
		t.Error("query did not return the card")
	}
	if r, ok := c.GetBoundingClientRect(); !ok || r.Size.Width != 120 {
		t.Errorf("default width: %v, %v", r, ok)
	}

	clicked := false
	c.OnClick(func(e *event.MouseEvent) {
		clicked = e.Target() == c && e.CurrentTarget() == c
	})
	env.User().Click(c)
	if !clicked {
		t.Error("click did not target the card")
	}

	c.Style(style.S().Width(style.Px(160)))
	c.AppendChild(element.Box().Style(style.S().Height(style.Px(100))))
	env.Flush()
	if r, ok := c.GetBoundingClientRect(); !ok || r.Size.Width != 160 {
		t.Errorf("author width: %v, %v", r, ok)
	}
	scrolled := false
	c.AddEventListener(event.EventScroll, func(e event.Event) {
		scrolled = e.Target() == c && e.CurrentTarget() == c
	})
	c.ScrollTo(0, 1)
	env.Flush()
	if !scrolled {
		t.Error("scroll did not target the card")
	}

	if c.ReplaceWith() != c || c.disconnected != 1 || c.ReplaceWith() != c {
		t.Error("removal changed identity or disconnected incorrectly")
	}
}

func TestCustomInitTwice(t *testing.T) {
	c := &card{}
	c.Init(c, "x-card")
	defer func() {
		if recover() == nil || c.TagName() != "x-card" {
			t.Error("second Init must panic without changing the card")
		}
	}()
	c.Init(c, "other")
}

func TestCustomInitIn(t *testing.T) {
	doc := gfxtest.New(t, gfxtest.Config{}).Window.Body().OwnerDocument()
	c := &card{}
	c.InitIn(doc, c, "x-card")
	if c.OwnerDocument() != doc || c.IsConnected() || c.Parent() != nil {
		t.Fatal("InitIn must bind the document without attaching the card")
	}

	doc.Body().AppendChild(c)
	if !c.IsConnected() || c.OwnerDocument() != doc || c.Parent() != doc.Body() {
		t.Fatal("appending the card changed its document or lost its parent")
	}
}

func TestCustomInitInValidation(t *testing.T) {
	doc := gfxtest.New(t, gfxtest.Config{}).Window.Body().OwnerDocument()
	for _, tc := range []struct {
		name string
		want string
	}{
		{name: "Init then InitIn", want: "element.Custom: Init called twice"},
		{name: "InitIn then Init", want: "element.Custom: Init called twice"},
		{name: "InitIn twice", want: "element.Custom: Init called twice"},
		{name: "nil document", want: "element.Custom.InitIn: nil document"},
		{name: "wrong owner", want: "element.Custom: Init requires the embedding element"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := &card{}
			defer func() {
				if got := recover(); got != tc.want {
					t.Errorf("panic = %v, want %q", got, tc.want)
				}
			}()

			switch tc.name {
			case "Init then InitIn":
				c.Init(c, "x-card")
				c.InitIn(doc, c, "other")
			case "InitIn then Init":
				c.InitIn(doc, c, "x-card")
				c.Init(c, "other")
			case "InitIn twice":
				c.InitIn(doc, c, "x-card")
				c.InitIn(doc, c, "other")
			case "nil document":
				c.InitIn(nil, c, "x-card")
			case "wrong owner":
				c.InitIn(doc, &card{}, "x-card")
			}
		})
	}
}

func TestParentIdentity(t *testing.T) {
	doc := gfxtest.New(t, gfxtest.Config{}).Window.Body().OwnerDocument()
	c := &card{}
	c.Init(c, "x-card")
	parents := []dom.Element{doc.CreateElement("plain"), element.Box(), c, element.Button()}
	for _, parent := range parents {
		doc.Body().AppendChild(parent)
		child := doc.CreateTextNode("text")
		parent.AppendChild(child)
		if child.Parent() != parent || child.ParentElement() != parent {
			t.Errorf("wrong parent for %T", parent)
		}
		called := false
		parent.AddEventListener("check", func(e event.Event) {
			called = e.Target() == parent && e.CurrentTarget() == parent
		})
		parent.DispatchEvent(event.New("check", event.Init{}))
		if !called {
			t.Errorf("wrong listener target for %T", parent)
		}
	}
}
