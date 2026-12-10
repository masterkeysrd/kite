package main

import (
	"fmt"
	"html/template"
	"slices"
	"strconv"
	"strings"
)

const (
	svgOpenFmt = `<svg viewBox="0 0 %d %d" role="img" aria-label="Bytes per frame">`
	svgAxisFmt = `<line x1="%d" x2="%d" y1="%.1f" y2="%.1f" stroke="#30363d"/>`
	svgBarFmt  = `<line x1="%.1f" x2="%.1f" y1="%.1f" y2="%.1f" stroke="%s" stroke-width="1.2">` +
		`<title>frame %d: %d B</title></line>`
	svgLabelFmt = `<text x="%d" y="%.1f" fill="#8b949e" font-size="10" text-anchor="end">%s</text>`
	svgNoteFmt  = `<text x="%d" y="%d" fill="#8b949e" font-size="10">` +
		`bytes per frame, p50 %d B, p99 %d B, by frame index</text>`
)

var termTableHead = []string{
	"run", "bytes", "writes", "cursor", "sgr", "erase", "other", "printable",
}

func termTable(runs []result) [][]string {
	var rows [][]string
	for i := range runs {
		t := runs[i].Term
		if t == nil {
			continue
		}
		e := t.Escapes
		rows = append(rows, []string{
			strconv.Itoa(i + 1),
			strconv.FormatInt(t.BytesTotal, 10),
			strconv.FormatInt(t.WritesTotal, 10),
			strconv.FormatUint(e.Cursor, 10),
			strconv.FormatUint(e.SGR, 10),
			strconv.FormatUint(e.Erase, 10),
			strconv.FormatUint(e.Other, 10),
			strconv.FormatUint(e.Printable, 10),
		})
	}
	return rows
}

func bytesChartSVG(perFrame []int64) template.HTML {
	if len(perFrame) == 0 {
		return ""
	}
	sorted := slices.Clone(perFrame)
	slices.Sort(sorted)
	med := sorted[(len(sorted)-1)/2]
	top := sorted[(99*len(sorted)-1)/100]
	ceil := max(top*3/2, med*4, 1)
	plotW := float64(chartW - chartLeft - 14)
	plotH := float64(chartH - chartTop - 32)
	n := float64(len(perFrame))
	y := func(v int64) float64 {
		return chartTop + plotH*(1-float64(min(v, ceil))/float64(ceil))
	}
	var b strings.Builder
	fmt.Fprintf(&b, svgOpenFmt, chartW, chartH)
	fmt.Fprintf(&b, svgAxisFmt, chartLeft, chartW-14, chartTop+plotH, chartTop+plotH)
	for i, v := range perFrame {
		x := float64(chartLeft) + plotW*(float64(i)+0.5)/n
		color := "#d29922"
		if v > ceil {
			color = "#f85149"
		}
		fmt.Fprintf(&b, svgBarFmt, x, x, y(v), chartTop+plotH, color, i+1, v)
	}
	fmt.Fprintf(&b, svgLabelFmt, chartLeft-6, y(ceil)+3, strconv.FormatInt(ceil, 10)+" B")
	fmt.Fprintf(&b, svgLabelFmt, chartLeft-6, chartTop+plotH+3, "0")
	fmt.Fprintf(&b, svgNoteFmt, chartLeft, chartH-6, med, top)
	b.WriteString(`</svg>`)
	return template.HTML(b.String())
}
