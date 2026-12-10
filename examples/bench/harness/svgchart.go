package main

import (
	"html/template"

	"github.com/masterkeysrd/kite/internal/svg"
)

const (
	chartFontSize   = 10
	chartBarStroke  = 1.2
	chartDashLength = 4
	chartDashGap    = 3
)

var (
	colAxis    = svg.RGB(0x30, 0x36, 0x3d)
	colMuted   = svg.RGB(0x8b, 0x94, 0x9e)
	colText    = svg.RGB(0xe6, 0xed, 0xf3)
	colGood    = svg.RGB(0x3f, 0xb9, 0x50)
	colBad     = svg.RGB(0xf8, 0x51, 0x49)
	colSeries  = svg.RGB(0x58, 0xa6, 0xff)
	colBin     = svg.RGB(0x38, 0x8b, 0xfd)
	colBytes   = svg.RGB(0xd2, 0x99, 0x22)
	dashGuides = []float64{chartDashLength, chartDashGap}
)

func newChart(width, height int, label string) *svg.Writer {
	return svg.NewWriter(svg.Options{
		Width:  float64(width),
		Height: float64(height),
		Role:   "img",
		Label:  label,
	})
}

func chartLabel(fill svg.Color, anchor svg.Anchor) svg.Attrs {
	return svg.Attrs{Fill: fill, FontSize: chartFontSize, Anchor: anchor}
}

func chartHTML(w *svg.Writer) template.HTML {
	return template.HTML(w.String())
}
