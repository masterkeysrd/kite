package element

import (
	"testing"

	"github.com/masterkeysrd/kite/gfx/style"
)

func TestTextAreaLineHeightInheritance(t *testing.T) {
	resolve := func(el *TextAreaElement) (host, content style.Computed) {
		host = el.DefaultStyle().Apply(style.DefaultStyle())
		host = el.RawStyle().Apply(host)
		host = el.IntrinsicStyle().Apply(host)

		inherited := style.DefaultStyle()
		inherited.LineHeight = host.LineHeight
		content = el.content.DefaultStyle().Apply(inherited)
		content = el.content.RawStyle().Apply(content)
		content = el.content.IntrinsicStyle().Apply(content)
		return host, content
	}

	unstyled := TextArea("a\nb")
	if got := unstyled.DefaultStyle().LineHeightOpt(); !got.IsSet() || got.Value() != 20 {
		t.Fatalf("textarea DefaultStyle LineHeight = (%v, %v), want (20, true)", got.Value(), got.IsSet())
	}
	if got := unstyled.content.DefaultStyle().LineHeightOpt(); got.IsSet() {
		t.Fatalf("ua-textarea-div DefaultStyle LineHeight = %v, want unset so host LineHeight inherits", got.Value())
	}
	hostComputed, contentComputed := resolve(unstyled)
	if hostComputed.LineHeight != 20 || contentComputed.LineHeight != 20 {
		t.Fatalf("unstyled computed LineHeight = (host=%g, content=%g), want (20, 20)",
			hostComputed.LineHeight, contentComputed.LineHeight)
	}

	styled := TextArea("a\nb").Style(style.S().LineHeight(22))
	hostComputed, contentComputed = resolve(styled)
	if hostComputed.LineHeight != 22 || contentComputed.LineHeight != 22 {
		t.Fatalf("author-styled computed LineHeight = (host=%g, content=%g), want (22, 22)",
			hostComputed.LineHeight, contentComputed.LineHeight)
	}
}
