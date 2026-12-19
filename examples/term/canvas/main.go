package main

import (
	"context"
	"errors"
	"fmt"
	"image/color"
	"os"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/examples/term/demoutil"
	"github.com/masterkeysrd/kite/term"
	"github.com/masterkeysrd/kite/term/backend/uv"
	el "github.com/masterkeysrd/kite/term/element"
	"github.com/masterkeysrd/kite/term/style"
)

type appStyle struct {
	Page, Heading, Label, Plot, Readout style.Style
}

var (
	mint   = color.NRGBA{R: 85, G: 223, B: 180, A: 255}
	sky    = color.NRGBA{R: 91, G: 174, B: 255, A: 255}
	gold   = color.NRGBA{R: 253, G: 193, B: 93, A: 255}
	charts = appStyle{
		Page:    style.S().Padding(1, 2),
		Heading: style.S().Foreground(mint).Bold(true),
		Label:   style.S().Padding(1, 0, 0, 0).Bold(true),
		Plot:    style.S().Display(style.DisplayBlock),
		Readout: style.S().Padding(1, 0, 0, 0).Foreground(gold),
	}
)

// App displays a day of sample traffic in three terminal resolutions.
func App() dom.Element {
	s := charts
	var (
		spark, line, bars *el.CanvasElement
		readout           *el.BoxElement
		resize            event.Subscription
	)
	root := el.Box(
		el.Box("TRAFFIC   /   24 HOURS").Style(s.Heading),
		el.Box("01   Trend   ·   Block").Style(s.Label),
		el.Canvas(0, 1, el.CanvasBlock).Style(s.Plot).Ref(&spark),
		el.Box("02   Requests per minute   ·   Braille").Style(s.Label),
		el.Canvas(0, 32, el.CanvasBraille).Style(s.Plot).Ref(&line),
		el.Box("03   Hourly volume   ·   HalfBlock").Style(s.Label),
		el.Canvas(0, 14, el.CanvasHalfBlock).Style(s.Plot).Ref(&bars),
		el.Box("Move over a chart for coordinates   /   q to quit").Style(s.Readout).Ref(&readout),
	).Style(s.Page)

	draw := func(width int) {
		cols := max(1, width-4)
		spark.Resize(cols, 1, el.CanvasBlock)
		line.Resize(cols*2, 32, el.CanvasBraille)
		bars.Resize(cols, 14, el.CanvasHalfBlock)
		drawTrend(spark.Context())
		drawLine(line.Context())
		drawBars(bars.Context())
	}

	root.OnConnect(func() {
		doc := root.OwnerDocument()
		if layout := dom.LayoutOf(doc); layout != nil {
			draw(int(layout.ViewportSize().Width))
		}
		host := term.TerminalFrom(doc)
		resize = host.AddEventListener(event.EventResize, func(e event.Event) {
			if size, ok := e.(*event.ResizeEvent); ok {
				draw(int(size.Width))
			}
		})
	})

	root.OnDisconnect(func() {
		if resize != nil {
			resize.Cancel()
		}
	})

	for _, canvas := range []*el.CanvasElement{spark, line, bars} {
		canvas.OnMouseMove(func(e *event.MouseEvent) {
			size := canvas.Context().Size()
			readout.SetTextf("x %.0f   y %.0f   /   %d × %d units   /   q to quit",
				e.Local.X, e.Local.Y, size.Width, size.Height)
		})
	}
	return root
}

var traffic = [...]int{
	3, 2, 3, 1, 2, 4, 7, 9, 8, 12, 11, 9,
	10, 13, 11, 8, 9, 12, 14, 11, 8, 6, 5, 3,
}

func drawTrend(c *el.CanvasContext) {
	levels := [...]string{"▁", "▂", "▃", "▄", "▅", "▆", "▇", "█"}
	c.Color = mint
	for x := range c.Size().Width {
		value := traffic[x*len(traffic)/c.Size().Width]
		c.Text(x, 0, levels[value/2])
	}
}

func drawLine(c *el.CanvasContext) {
	c.Color = sky
	var prev geom.CellPoint
	for i, v := range traffic {
		point := geom.CellPoint{
			X: i * (c.Size().Width - 1) / (len(traffic) - 1),
			Y: c.Size().Height - 1 - v*2,
		}
		if i > 0 {
			c.Line(prev, point)
		}
		prev = point
	}
}

func drawBars(c *el.CanvasContext) {
	for i, v := range traffic {
		left := i * c.Size().Width / len(traffic)
		right := (i + 1) * c.Size().Width / len(traffic)
		c.Color = mint
		if v >= 12 {
			c.Color = gold
		}
		c.FillRect(geom.CellRect{
			Origin: geom.CellPoint{X: left, Y: c.Size().Height - v},
			Size:   geom.CellSize{Width: max(1, right-left-1), Height: v},
		})
	}
}

func main() {
	b, err := uv.New()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return
	}
	app := term.New(b, term.WithMouseMode(term.MouseModeTrack))
	app.Mount(App())
	ctx, cancel := demoutil.ExitContext(context.Background(), app, "q", "ctrl+c")
	defer cancel()
	if err := app.Run(ctx); err != nil && !errors.Is(err, context.Canceled) {
		fmt.Fprintln(os.Stderr, err)
	}
}
