package engine

import (
	"strings"
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
)

// testBreak is a <br> element for the serializer.
type testBreak struct {
	internaldom.ElementStorage
}

var _ dom.Element = (*testBreak)(nil)

func (*testBreak) IsBr() bool { return true }

// htmlFixture builds a document whose element styles come from a map.
type htmlFixture struct {
	t      testing.TB
	doc    *internaldom.Document
	styles map[dom.Node]CopyStyle
}

func newHTMLFixture(t testing.TB) *htmlFixture {
	t.Helper()

	return &htmlFixture{
		t:      t,
		doc:    internaldom.NewDocument(),
		styles: make(map[dom.Node]CopyStyle),
	}
}

// el appends a styled element with children to the body.
func (f *htmlFixture) el(style CopyStyle, children []dom.Node) dom.Element {
	element := f.doc.CreateElement("span")
	for _, child := range children {
		element.AppendChild(child)
	}

	f.styles[element] = style
	f.doc.Body().AppendChild(element)

	return element
}

func (f *htmlFixture) text(data string) dom.TextNode {
	return f.doc.CreateTextNode(data)
}

func (f *htmlFixture) lineBreak() dom.Element {
	br := &testBreak{}
	br.ElementStorage = internaldom.NewElement(f.doc, "br", br)
	f.doc.Body().AppendChild(br)

	return br
}

func (f *htmlFixture) selectRange(start dom.Node, from int, end dom.Node, to int) {
	f.t.Helper()

	if err := f.doc.Selection().SetBaseAndExtent(start, from, end, to); err != nil {
		f.t.Fatal(err)
	}
}

func (f *htmlFixture) selectBody() {
	f.t.Helper()

	if err := f.doc.Selection().SelectAllChildren(f.doc.Body()); err != nil {
		f.t.Fatal(err)
	}
}

func (f *htmlFixture) serialize(selectable func(dom.Node) bool) string {
	return SerializeSelectionHTML(
		f.doc,
		func(n dom.Node) CopyStyle { return f.styles[n] },
		selectable,
	)
}

func TestSerializeSelectionHTMLPlainText(t *testing.T) {
	f := newHTMLFixture(t)
	hello := f.text("Hello")
	f.el(CopyStyle{}, []dom.Node{hello})
	f.selectRange(hello, 0, hello, 5)

	if got := f.serialize(nil); got != "" {
		t.Errorf("plain text html = %q, want empty", got)
	}
}

func TestSerializeSelectionHTMLGuards(t *testing.T) {
	f := newHTMLFixture(t)
	hello := f.text("Hello")
	f.el(CopyStyle{Bold: true}, []dom.Node{hello})

	styleOf := func(dom.Node) CopyStyle { return CopyStyle{Bold: true} }
	f.selectRange(hello, 2, hello, 2)

	for _, tc := range []struct {
		name    string
		doc     dom.Document
		styleOf func(dom.Node) CopyStyle
	}{
		{name: "nil document", styleOf: styleOf},
		{name: "nil style callback", doc: f.doc},
		{name: "collapsed selection", doc: f.doc, styleOf: styleOf},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := SerializeSelectionHTML(tc.doc, tc.styleOf, nil); got != "" {
				t.Errorf("html = %q, want empty", got)
			}
		})
	}
}

func TestSerializeSelectionHTMLDeclarations(t *testing.T) {
	for _, tc := range []struct {
		name  string
		style CopyStyle
		want  string
	}{
		{
			name:  "bold and italic",
			style: CopyStyle{Bold: true, Italic: true},
			want:  `<span style="font-weight:700;font-style:italic">Hello</span>`,
		},
		{
			name:  "numeric weight",
			style: CopyStyle{FontWeight: 600},
			want:  `<span style="font-weight:600">Hello</span>`,
		},
		{
			name:  "normal weight alone",
			style: CopyStyle{FontWeight: 400},
		},
		{
			name:  "underline",
			style: CopyStyle{Underline: true},
			want:  `<span style="text-decoration:underline">Hello</span>`,
		},
		{
			name:  "strikethrough",
			style: CopyStyle{Strikethrough: true},
			want:  `<span style="text-decoration:line-through">Hello</span>`,
		},
		{
			name: "everything",
			style: CopyStyle{
				FontWeight:    600,
				Italic:        true,
				Underline:     true,
				Strikethrough: true,
			},
			want: `<span style="font-weight:600;font-style:italic;` +
				`text-decoration:underline line-through">Hello</span>`,
		},
		{
			name:  "custom weight alone",
			style: CopyStyle{FontWeight: 900},
			want:  `<span style="font-weight:900">Hello</span>`,
		},
		{
			name: "bold with every flag",
			style: CopyStyle{
				Bold:          true,
				Italic:        true,
				Underline:     true,
				Strikethrough: true,
			},
			want: `<span style="font-weight:700;font-style:italic;` +
				`text-decoration:underline line-through">Hello</span>`,
		},
		{
			name:  "bold strikethrough",
			style: CopyStyle{Bold: true, Strikethrough: true},
			want:  `<span style="font-weight:700;text-decoration:line-through">Hello</span>`,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newHTMLFixture(t)
			hello := f.text("Hello")
			f.el(tc.style, []dom.Node{hello})
			f.selectRange(hello, 0, hello, 5)

			if got := f.serialize(nil); got != tc.want {
				t.Errorf("html = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestSerializeSelectionHTMLPartialRange(t *testing.T) {
	f := newHTMLFixture(t)
	first := f.text("Hello World")
	second := f.text(" Kite")
	f.el(CopyStyle{Bold: true}, []dom.Node{first})
	f.el(CopyStyle{Italic: true}, []dom.Node{second})
	f.selectRange(first, 6, second, 3)

	want := `<span style="font-weight:700">World</span>` +
		`<span style="font-style:italic"> Ki</span>`
	if got := f.serialize(nil); got != want {
		t.Errorf("html = %q, want %q", got, want)
	}
}

func TestSerializeSelectionHTMLMergesRuns(t *testing.T) {
	f := newHTMLFixture(t)
	f.el(CopyStyle{Bold: true}, []dom.Node{f.text("a")})
	f.el(CopyStyle{Bold: true}, []dom.Node{f.text("b")})
	f.el(CopyStyle{}, []dom.Node{f.text("c")})
	f.el(CopyStyle{Bold: true}, []dom.Node{f.text("d")})
	f.selectBody()

	want := `<span style="font-weight:700">ab</span>c` +
		`<span style="font-weight:700">d</span>`
	if got := f.serialize(nil); got != want {
		t.Errorf("html = %q, want %q", got, want)
	}
}

func TestSerializeSelectionHTMLSkipsUnselectable(t *testing.T) {
	f := newHTMLFixture(t)
	secret := f.text("secret")
	kept := f.text("kept")
	f.el(CopyStyle{Bold: true}, []dom.Node{secret})
	f.el(CopyStyle{Bold: true}, []dom.Node{kept})
	f.selectBody()

	got := f.serialize(func(n dom.Node) bool { return n != secret })

	want := `<span style="font-weight:700">kept</span>`
	if got != want {
		t.Errorf("html = %q, want %q", got, want)
	}
}

func TestSerializeSelectionHTMLEscapes(t *testing.T) {
	f := newHTMLFixture(t)
	hostile := f.text(`<script>&"'`)
	f.el(CopyStyle{Bold: true}, []dom.Node{hostile})
	f.selectRange(hostile, 0, hostile, 11)

	got := f.serialize(nil)

	if strings.Contains(got, "<script>") {
		t.Errorf("html = %q, markup escaped its context", got)
	}
	if !strings.Contains(got, "&lt;script&gt;&amp;&#34;&#39;") {
		t.Errorf("html = %q, want the text escaped", got)
	}
	if quotes := strings.Count(got, `"`); quotes != 2 {
		t.Errorf("html = %q has %d raw quotes, want only the attribute pair", got, quotes)
	}
}

func TestSerializeSelectionHTMLBlocks(t *testing.T) {
	block := CopyStyle{Block: true}

	for _, tc := range []struct {
		name  string
		build func(f *htmlFixture)
		want  string
	}{
		{
			name: "single plain block",
			build: func(f *htmlFixture) {
				f.el(block, []dom.Node{f.text("one")})
			},
		},
		{
			name: "two blocks",
			build: func(f *htmlFixture) {
				f.el(block, []dom.Node{f.text("one")})
				f.el(block, []dom.Node{f.text("two")})
			},
			want: "<div>one</div><div>two</div>",
		},
		{
			name: "styled blocks",
			build: func(f *htmlFixture) {
				f.el(CopyStyle{Block: true, Bold: true}, []dom.Node{f.text("one")})
				f.el(block, []dom.Node{f.text("two")})
			},
			want: `<div><span style="font-weight:700">one</span></div><div>two</div>`,
		},
		{
			name: "line break",
			build: func(f *htmlFixture) {
				f.el(CopyStyle{}, []dom.Node{f.text("a")})
				f.lineBreak()
				f.el(CopyStyle{}, []dom.Node{f.text("b")})
			},
			want: "a<br>b",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newHTMLFixture(t)
			tc.build(f)
			f.selectBody()

			if got := f.serialize(nil); got != tc.want {
				t.Errorf("html = %q, want %q", got, tc.want)
			}
		})
	}
}

// benchStyles are the formats the styled benchmarks cycle through.
var benchStyles = []CopyStyle{
	{Bold: true},
	{Italic: true},
	{Underline: true},
	{Bold: true, Italic: true, Underline: true},
	{FontWeight: 600, Strikethrough: true},
}

// buildBenchDocument appends blocks block elements holding nodesPerBlock
// text nodes each, styled when styled is set, and selects the whole body.
func buildBenchDocument(f *htmlFixture, blocks, nodesPerBlock int, styled bool) {
	for b := range blocks {
		children := make([]dom.Node, 0, nodesPerBlock)

		for i := range nodesPerBlock {
			text := f.text("lorem ipsum <dolor> & sit amet ")
			child := f.doc.CreateElement("span")
			child.AppendChild(text)

			if styled {
				f.styles[child] = benchStyles[(b+i)%len(benchStyles)]
			}

			children = append(children, child)
		}

		block := f.el(CopyStyle{Block: true}, children)
		f.styles[block] = CopyStyle{Block: true}
	}

	f.selectBody()
}

func BenchmarkSerializeSelectionHTML(b *testing.B) {
	const unicodeText = "héllo wörld 日本語のテキスト 🎉🚀 emoji ✨ done"

	for _, tc := range []struct {
		name   string
		blocks int
		nodes  int
		styled bool
	}{
		{name: "plain_500", blocks: 1, nodes: 500},
		{name: "styled_50", blocks: 5, nodes: 10, styled: true},
		{name: "styled_500", blocks: 50, nodes: 10, styled: true},
		{name: "styled_5000", blocks: 250, nodes: 20, styled: true},
	} {
		b.Run(tc.name, func(b *testing.B) {
			f := newHTMLFixture(b)
			buildBenchDocument(f, tc.blocks, tc.nodes, tc.styled)
			b.ReportAllocs()
			b.ResetTimer()

			for range b.N {
				f.serialize(nil)
			}
		})
	}

	b.Run("partial_unicode", func(b *testing.B) {
		f := newHTMLFixture(b)
		first := f.text(unicodeText)
		middle := f.text(unicodeText)
		last := f.text(unicodeText)
		f.el(CopyStyle{Bold: true}, []dom.Node{first})
		f.el(CopyStyle{Italic: true}, []dom.Node{middle})
		f.el(CopyStyle{Underline: true}, []dom.Node{last})
		f.selectRange(first, 7, last, 20)
		b.ReportAllocs()
		b.ResetTimer()

		for range b.N {
			f.serialize(nil)
		}
	})
}
