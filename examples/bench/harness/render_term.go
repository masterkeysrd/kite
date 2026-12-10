package main

import (
	"fmt"
	"html/template"
	"slices"
	"strconv"

	"github.com/masterkeysrd/kite/internal/svg"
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
	w := newChart(chartW, chartH, "Bytes per frame")
	axisY := chartTop + plotH
	w.Line(chartLeft, axisY, chartW-14, axisY, svg.Attrs{Stroke: colAxis})
	for i, v := range perFrame {
		x := float64(chartLeft) + plotW*(float64(i)+0.5)/n
		color := colBytes
		if v > ceil {
			color = colBad
		}
		w.Line(x, y(v), x, axisY, svg.Attrs{
			Stroke:      color,
			StrokeWidth: chartBarStroke,
			Title:       fmt.Sprintf("frame %d: %d B", i+1, v),
		})
	}
	muted := chartLabel(colMuted, svg.AnchorEnd)
	w.Text(chartLeft-6, y(ceil)+3, strconv.FormatInt(ceil, 10)+" B", muted)
	w.Text(chartLeft-6, axisY+3, "0", muted)
	w.Text(chartLeft, chartH-6,
		fmt.Sprintf("bytes per frame, p50 %d B, p99 %d B, by frame index", med, top),
		chartLabel(colMuted, svg.AnchorAuto))
	return chartHTML(w)
}
