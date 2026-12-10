package svg

import (
	"encoding/base64"
	"io"
)

const (
	namespace      = "http://www.w3.org/2000/svg"
	xlinkNamespace = "http://www.w3.org/1999/xlink"
	pngDataPrefix  = "data:image/png;base64,"
)

// Options configures the root <svg> element.
type Options struct {
	// Width and Height are the user-space size of the viewBox.
	Width, Height float64
	// Standalone writes the xmlns declarations and the pixel width and height,
	// making the output a complete file. Without it the output is meant to be
	// embedded in HTML, where the page sizes the image.
	Standalone bool
	// Role and Label add role and aria-label for embedded images.
	Role  string
	Label string
}

// Writer appends SVG elements to an in-memory buffer. Elements that contain
// others (Group, Defs, ClipPath, Filter) stay open until End. Bytes, String and
// WriteTo close everything still open, after which the Writer must not be
// extended.
type Writer struct {
	buf    []byte
	open   []string
	closed bool
}

var _ io.WriterTo = (*Writer)(nil)

// NewWriter starts a document with the given root options.
func NewWriter(o Options) *Writer {
	w := &Writer{}
	w.start("svg")
	if o.Standalone {
		w.raw("xmlns", namespace)
		w.raw("xmlns:xlink", xlinkNamespace)
		w.num("width", o.Width)
		w.num("height", o.Height)
	}
	w.buf = append(w.buf, ` viewBox="0 0 `...)
	w.buf = AppendNumber(w.buf, o.Width)
	w.buf = append(w.buf, ' ')
	w.buf = AppendNumber(w.buf, o.Height)
	w.buf = append(w.buf, '"')
	if o.Role != "" {
		w.str("role", o.Role)
	}
	if o.Label != "" {
		w.str("aria-label", o.Label)
	}
	w.push("svg")
	return w
}

// Rect writes a rectangle.
func (w *Writer) Rect(x, y, width, height float64, a Attrs) {
	w.start("rect")
	w.num("x", x)
	w.num("y", y)
	w.num("width", width)
	w.num("height", height)
	w.leaf("rect", &a)
}

// Line writes a straight line, which is stroked rather than filled.
func (w *Writer) Line(x1, y1, x2, y2 float64, a Attrs) {
	w.start("line")
	w.num("x1", x1)
	w.num("x2", x2)
	w.num("y1", y1)
	w.num("y2", y2)
	w.leaf("line", &a)
}

// Path writes a path from d.
func (w *Writer) Path(d PathData, a Attrs) {
	w.start("path")
	w.str("d", string(d))
	w.leaf("path", &a)
}

// Text writes a text run with its baseline start at (x, y).
func (w *Writer) Text(x, y float64, content string, a Attrs) {
	w.TextRun([]float64{x}, y, content, a)
}

// TextRun writes a text run whose i-th character is placed at xs[i].
func (w *Writer) TextRun(xs []float64, y float64, content string, a Attrs) {
	w.start("text")
	w.buf = append(w.buf, ` x="`...)
	for i, x := range xs {
		if i > 0 {
			w.buf = append(w.buf, ' ')
		}
		w.buf = AppendNumber(w.buf, x)
	}
	w.buf = append(w.buf, '"')
	w.num("y", y)
	w.attrs(&a)
	w.buf = append(w.buf, '>')
	w.buf = appendEscaped(w.buf, content)
	w.finish("text")
}

// Image writes a PNG image stretched to the given box. The pixels are embedded
// as a data URI. A zero x or y is left out, as it is the default.
func (w *Writer) Image(x, y, width, height float64, png []byte, a Attrs) {
	w.start("image")
	w.optNum("x", x)
	w.optNum("y", y)
	w.num("width", width)
	w.num("height", height)
	w.raw("preserveAspectRatio", "none")
	w.attrs(&a)
	w.buf = append(w.buf, ` xlink:href="`+pngDataPrefix...)
	w.buf = base64.StdEncoding.AppendEncode(w.buf, png)
	w.buf = append(w.buf, `"/>`...)
}

// Use instantiates the element with the given id.
func (w *Writer) Use(id string, a Attrs) {
	w.start("use")
	w.str("xlink:href", "#"+id)
	w.leaf("use", &a)
}

// Group opens a <g> element.
func (w *Writer) Group(a Attrs) { w.container("g", &a) }

// Defs opens a <defs> element.
func (w *Writer) Defs() { w.container("defs", &Attrs{}) }

// ClipPath opens a <clipPath> element with the given id.
func (w *Writer) ClipPath(id string) { w.container("clipPath", &Attrs{ID: id}) }

// Filter opens a <filter> element with the given id, applied to the region
// (x, y, width, height) in user space.
func (w *Writer) Filter(id string, x, y, width, height float64) {
	w.start("filter")
	w.str("id", id)
	w.raw("filterUnits", "userSpaceOnUse")
	w.num("x", x)
	w.num("y", y)
	w.num("width", width)
	w.num("height", height)
	w.push("filter")
}

// Blur writes a Gaussian blur primitive for use inside Filter.
func (w *Writer) Blur(stdDeviation float64) {
	w.start("feGaussianBlur")
	w.num("stdDeviation", stdDeviation)
	w.buf = append(w.buf, "/>"...)
}

// End closes the innermost open element. It does nothing when only the root
// remains.
func (w *Writer) End() {
	if len(w.open) <= 1 || w.closed {
		return
	}
	w.pop()
}

// Len returns the number of bytes written so far, excluding closing tags that
// Bytes would add.
func (w *Writer) Len() int { return len(w.buf) }

// Bytes closes any open elements and the document, and returns the result.
// The slice is owned by the Writer.
func (w *Writer) Bytes() []byte {
	if !w.closed {
		for len(w.open) > 0 {
			w.pop()
		}
		w.closed = true
	}
	return w.buf
}

// String returns the finished document.
func (w *Writer) String() string { return string(w.Bytes()) }

// WriteTo writes the finished document to dst.
func (w *Writer) WriteTo(dst io.Writer) (int64, error) {
	n, err := dst.Write(w.Bytes())
	return int64(n), err
}

func (w *Writer) container(name string, a *Attrs) {
	w.start(name)
	w.attrs(a)
	w.push(name)
}

func (w *Writer) push(name string) {
	w.buf = append(w.buf, '>')
	w.open = append(w.open, name)
}

func (w *Writer) pop() {
	last := len(w.open) - 1
	w.buf = append(w.buf, "</"...)
	w.buf = append(w.buf, w.open[last]...)
	w.buf = append(w.buf, '>')
	w.open = w.open[:last]
}

func (w *Writer) start(name string) {
	w.buf = append(w.buf, '<')
	w.buf = append(w.buf, name...)
}

func (w *Writer) leaf(name string, a *Attrs) {
	w.attrs(a)
	if a.Title == "" {
		w.buf = append(w.buf, "/>"...)
		return
	}
	w.buf = append(w.buf, "><title>"...)
	w.buf = appendEscaped(w.buf, a.Title)
	w.buf = append(w.buf, "</title>"...)
	w.finish(name)
}

func (w *Writer) finish(name string) {
	w.buf = append(w.buf, "</"...)
	w.buf = append(w.buf, name...)
	w.buf = append(w.buf, '>')
}

func (w *Writer) raw(name, value string) {
	w.buf = append(w.buf, ' ')
	w.buf = append(w.buf, name...)
	w.buf = append(w.buf, `="`...)
	w.buf = append(w.buf, value...)
	w.buf = append(w.buf, '"')
}

func (w *Writer) str(name, value string) {
	w.buf = append(w.buf, ' ')
	w.buf = append(w.buf, name...)
	w.buf = append(w.buf, `="`...)
	w.buf = appendEscaped(w.buf, value)
	w.buf = append(w.buf, '"')
}

func (w *Writer) num(name string, v float64) {
	w.buf = append(w.buf, ' ')
	w.buf = append(w.buf, name...)
	w.buf = append(w.buf, `="`...)
	w.buf = AppendNumber(w.buf, v)
	w.buf = append(w.buf, '"')
}

func (w *Writer) optNum(name string, v float64) {
	if v != 0 {
		w.num(name, v)
	}
}

func (w *Writer) color(name string, c Color) {
	if !c.Set {
		return
	}
	const digits = "0123456789abcdef"
	w.buf = append(w.buf, ' ')
	w.buf = append(w.buf, name...)
	w.buf = append(w.buf, `="#`...)
	for _, b := range [...]uint8{c.R, c.G, c.B} {
		w.buf = append(w.buf, digits[b>>4], digits[b&0xf])
	}
	w.buf = append(w.buf, '"')
}

func (w *Writer) ref(name, id string) {
	if id != "" {
		w.str(name, "url(#"+id+")")
	}
}

func (w *Writer) attrs(a *Attrs) {
	if a.ID != "" {
		w.str("id", a.ID)
	}
	if a.NoFill {
		w.raw("fill", "none")
	} else {
		w.color("fill", a.Fill)
	}
	w.optNum("fill-opacity", a.FillOpacity)
	if a.EvenOdd {
		w.raw("fill-rule", "evenodd")
	}
	w.color("stroke", a.Stroke)
	w.optNum("stroke-width", a.StrokeWidth)
	w.dash(a.StrokeDash)
	w.optNum("opacity", a.Opacity)
	w.ref("clip-path", a.ClipPath)
	w.ref("filter", a.Filter)
	w.transform(a.Transform)
	w.text(a)
	if a.CrispEdges {
		w.raw("shape-rendering", "crispEdges")
	}
	if a.Role != "" {
		w.str("role", a.Role)
	}
	if a.Label != "" {
		w.str("aria-label", a.Label)
	}
}

func (w *Writer) dash(dash []float64) {
	if len(dash) == 0 {
		return
	}
	w.buf = append(w.buf, ` stroke-dasharray="`...)
	for i, v := range dash {
		if i > 0 {
			w.buf = append(w.buf, ' ')
		}
		w.buf = AppendNumber(w.buf, v)
	}
	w.buf = append(w.buf, '"')
}

func (w *Writer) transform(t Transform) {
	if t == (Transform{}) {
		return
	}
	w.buf = append(w.buf, ` transform="translate(`...)
	w.buf = AppendNumber(w.buf, t.X)
	w.buf = append(w.buf, ' ')
	w.buf = AppendNumber(w.buf, t.Y)
	w.buf = append(w.buf, ')')
	if t.Scaled {
		w.buf = append(w.buf, " scale("...)
		w.buf = AppendNumber(w.buf, t.ScaleX)
		w.buf = append(w.buf, ' ')
		w.buf = AppendNumber(w.buf, t.ScaleY)
		w.buf = append(w.buf, ')')
	}
	w.buf = append(w.buf, '"')
}

func (w *Writer) text(a *Attrs) {
	if a.FontFamily != "" {
		w.str("font-family", a.FontFamily)
	}
	w.optNum("font-size", a.FontSize)
	if a.Bold {
		w.raw("font-weight", "bold")
	}
	if a.Italic {
		w.raw("font-style", "italic")
	}
	switch a.Anchor {
	case AnchorStart:
		w.raw("text-anchor", "start")
	case AnchorMiddle:
		w.raw("text-anchor", "middle")
	case AnchorEnd:
		w.raw("text-anchor", "end")
	}
	switch {
	case a.Underline && a.Strikethrough:
		w.raw("text-decoration", "underline line-through")
	case a.Underline:
		w.raw("text-decoration", "underline")
	case a.Strikethrough:
		w.raw("text-decoration", "line-through")
	}
	if a.Preserve {
		w.raw("xml:space", "preserve")
	}
}
