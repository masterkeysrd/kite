package svg

import (
	"bytes"
	"encoding/xml"
	"strings"
	"testing"
)

var red = RGB(255, 0, 0)

func render(build func(w *Writer)) string {
	w := NewWriter(Options{Width: 10, Height: 20})
	build(w)
	return w.String()
}

func TestElements(t *testing.T) {
	tests := []struct {
		name  string
		build func(w *Writer)
		want  string
	}{
		{
			"rect",
			func(w *Writer) { w.Rect(1, 2, 3, 4, Attrs{Fill: red, FillOpacity: 0.5}) },
			`<rect x="1" y="2" width="3" height="4" fill="#ff0000" fill-opacity="0.5"/>`,
		},
		{
			"rect crisp",
			func(w *Writer) { w.Rect(0, 0, 1, 1, Attrs{CrispEdges: true}) },
			`<rect x="0" y="0" width="1" height="1" shape-rendering="crispEdges"/>`,
		},
		{
			"line",
			func(w *Writer) {
				w.Line(0, 1, 2, 3, Attrs{Stroke: red, StrokeWidth: 1.2, StrokeDash: []float64{4, 3}})
			},
			`<line x1="0" x2="2" y1="1" y2="3" stroke="#ff0000" stroke-width="1.2"` +
				` stroke-dasharray="4 3"/>`,
		},
		{
			"line title",
			func(w *Writer) { w.Line(0, 0, 0, 1, Attrs{Title: "a<b"}) },
			`<line x1="0" x2="0" y1="0" y2="1"><title>a&lt;b</title></line>`,
		},
		{
			"path",
			func(w *Writer) {
				var d PathData
				d.MoveTo(0, 0)
				d.HLine(5)
				d.VLine(5)
				d.QuadTo(1, 2, 3, 4)
				d.Close()
				w.Path(d, Attrs{Fill: red, EvenOdd: true})
			},
			`<path d="M0 0 H5 V5 Q1 2 3 4 Z" fill="#ff0000" fill-rule="evenodd"/>`,
		},
		{
			"stroked path",
			func(w *Writer) {
				var d PathData
				d.MoveTo(0, 0)
				d.LineTo(9, -0.0001)
				w.Path(d, Attrs{NoFill: true, Fill: red, Stroke: red, StrokeWidth: 1})
			},
			`<path d="M0 0 L9 0" fill="none" stroke="#ff0000" stroke-width="1"/>`,
		},
		{
			"text",
			func(w *Writer) {
				w.Text(1, 2, "a<&b", Attrs{
					Fill: red, FontSize: 10, Bold: true, Anchor: AnchorEnd, Preserve: true,
				})
			},
			`<text x="1" y="2" fill="#ff0000" font-size="10" font-weight="bold"` +
				` text-anchor="end" xml:space="preserve">a&lt;&amp;b</text>`,
		},
		{
			"text run",
			func(w *Writer) {
				w.TextRun([]float64{0, 9}, 13, "ab", Attrs{Underline: true, Strikethrough: true})
			},
			`<text x="0 9" y="13" text-decoration="underline line-through">ab</text>`,
		},
		{
			"image",
			func(w *Writer) { w.Image(1, 2, 3, 4, []byte("png"), Attrs{Opacity: 0.5}) },
			`<image x="1" y="2" width="3" height="4" preserveAspectRatio="none" opacity="0.5"` +
				` xlink:href="data:image/png;base64,cG5n"/>`,
		},
		{
			"image at origin",
			func(w *Writer) { w.Image(0, 0, 1, 1, []byte("png"), Attrs{ID: "t"}) },
			`<image width="1" height="1" preserveAspectRatio="none" id="t"` +
				` xlink:href="data:image/png;base64,cG5n"/>`,
		},
		{
			"use",
			func(w *Writer) {
				w.Use("t0", Attrs{Transform: Transform{X: 1, Y: 2, ScaleX: 3, ScaleY: 4, Scaled: true}})
			},
			`<use xlink:href="#t0" transform="translate(1 2) scale(3 4)"/>`,
		},
		{
			"group clip",
			func(w *Writer) {
				w.Group(Attrs{ClipPath: "c0"})
				w.End()
			},
			`<g clip-path="url(#c0)"></g>`,
		},
		{
			"defs clip",
			func(w *Writer) {
				w.Defs()
				w.ClipPath("c0")
				w.End()
				w.End()
			},
			`<defs><clipPath id="c0"></clipPath></defs>`,
		},
		{
			"filter",
			func(w *Writer) {
				w.Filter("b0", 1, 2, 3, 4)
				w.Blur(2.5)
			},
			`<filter id="b0" filterUnits="userSpaceOnUse" x="1" y="2" width="3" height="4">` +
				`<feGaussianBlur stdDeviation="2.5"/></filter>`,
		},
		{
			"attribute escaping",
			func(w *Writer) { w.Rect(0, 0, 1, 1, Attrs{ID: `a"<b`}) },
			`<rect x="0" y="0" width="1" height="1" id="a&quot;&lt;b"/>`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := render(tt.build)
			want := `<svg viewBox="0 0 10 20">` + tt.want + `</svg>`
			if got != want {
				t.Errorf("got  %s\nwant %s", got, want)
			}
		})
	}
}

func TestRoundRect(t *testing.T) {
	tests := []struct {
		name string
		r    Radii
		want string
	}{
		{"square", Radii{}, "M0 0 H10 V20 H0 Z"},
		{
			"uniform clamped",
			Radii{4, 4, 4, 4},
			"M4 0 H6 Q10 0 10 4 V16 Q10 20 6 20 H4 Q0 20 0 16 V4 Q0 0 4 0 Z",
		},
		{
			"over-large and negative",
			Radii{100, -1, 0, 0},
			"M5 0 H10 Q10 0 10 0 V20 Q10 20 10 20 H0 Q0 20 0 20 V5 Q0 0 5 0 Z",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var d PathData
			d.RoundRect(0, 0, 10, 20, tt.r)
			if got := string(d); got != tt.want {
				t.Errorf("got  %s\nwant %s", got, tt.want)
			}
		})
	}
}

func TestStandaloneRoot(t *testing.T) {
	w := NewWriter(Options{Width: 90, Height: 36, Standalone: true, Role: "img", Label: "x&y"})
	want := `<svg xmlns="http://www.w3.org/2000/svg" xmlns:xlink="http://www.w3.org/1999/xlink"` +
		` width="90" height="36" viewBox="0 0 90 36" role="img" aria-label="x&amp;y"></svg>`
	if got := w.String(); got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

func TestEndKeepsRoot(t *testing.T) {
	w := NewWriter(Options{Width: 1, Height: 1})
	w.End()
	w.Group(Attrs{})
	w.End()
	w.End()
	if got, want := w.String(), `<svg viewBox="0 0 1 1"><g></g></svg>`; got != want {
		t.Errorf("got %s want %s", got, want)
	}
}

func TestBytesClosesOpenElementsOnce(t *testing.T) {
	w := NewWriter(Options{Width: 1, Height: 1})
	w.Group(Attrs{})
	w.Group(Attrs{})
	first := w.String()
	if second := w.String(); first != second {
		t.Errorf("second Bytes differs: %s vs %s", first, second)
	}
	if want := `<svg viewBox="0 0 1 1"><g><g></g></g></svg>`; first != want {
		t.Errorf("got %s want %s", first, want)
	}
}

func TestWriteTo(t *testing.T) {
	w := NewWriter(Options{Width: 1, Height: 1})
	var buf bytes.Buffer
	n, err := w.WriteTo(&buf)
	if err != nil || int(n) != buf.Len() || buf.String() != w.String() {
		t.Errorf("WriteTo = %d, %v, %q", n, err, buf.String())
	}
}

func TestGolden(t *testing.T) {
	w := NewWriter(Options{Width: 100, Height: 50, Standalone: true})
	w.Rect(0, 0, 100, 50, Attrs{Fill: RGB(15, 23, 42)})
	w.Defs()
	w.ClipPath("clip0")
	var d PathData
	d.RoundRect(10, 10, 80, 30, Radii{4, 4, 4, 4})
	w.Path(d, Attrs{})
	w.End()
	w.End()
	w.Group(Attrs{ClipPath: "clip0"})
	w.Rect(10, 10, 80, 30, Attrs{Fill: red, FillOpacity: 0.5, CrispEdges: true})
	w.Text(12, 30, "Hi <3", Attrs{Fill: RGB(255, 255, 255), FontSize: 12})
	w.End()

	const want = `<svg xmlns="http://www.w3.org/2000/svg"` +
		` xmlns:xlink="http://www.w3.org/1999/xlink" width="100" height="50"` +
		` viewBox="0 0 100 50">` +
		`<rect x="0" y="0" width="100" height="50" fill="#0f172a"/>` +
		`<defs><clipPath id="clip0">` +
		`<path d="M14 10 H86 Q90 10 90 14 V36 Q90 40 86 40 H14 Q10 40 10 36 V14 Q10 10 14 10 Z"/>` +
		`</clipPath></defs>` +
		`<g clip-path="url(#clip0)">` +
		`<rect x="10" y="10" width="80" height="30" fill="#ff0000" fill-opacity="0.5"` +
		` shape-rendering="crispEdges"/>` +
		`<text x="12" y="30" fill="#ffffff" font-size="12">Hi &lt;3</text>` +
		`</g></svg>`
	got := w.String()
	if got != want {
		t.Fatalf("golden mismatch\ngot  %s\nwant %s", got, want)
	}
	if err := xml.NewDecoder(strings.NewReader(got)).Decode(new(struct{ XMLName xml.Name })); err != nil {
		t.Errorf("output is not well-formed XML: %v", err)
	}
}
