package term_test

import (
	"image/color"
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/internal/render"
	"github.com/masterkeysrd/kite/internal/styler"
	"github.com/masterkeysrd/kite/internal/term"
	"github.com/masterkeysrd/kite/term/style"
)

type benchList struct {
	root  *render.Box
	all   []render.Object
	leaf  *fakeNode
	leafR render.Object
}

func buildBenchList(rows int) benchList {
	var l benchList
	add := func(parent render.Object, n *fakeNode) *render.Box {
		ro := render.NewBox(n, nil)
		if parent != nil {
			parent.InsertChild(ro, nil)
		}
		l.all = append(l.all, ro)
		return ro
	}
	rowStyle := style.S().Display(style.DisplayFlex).Padding(0, 1)
	cellStyle := style.S().Foreground(color.RGBA{R: 200, G: 200, B: 200, A: 255}).Bold(true)
	rootNode := &fakeNode{kind: dom.KindElement, rawStyle: style.S().Display(style.DisplayFlex)}
	l.root = add(nil, rootNode)
	for i := range rows {
		row := add(l.root, &fakeNode{kind: dom.KindElement, rawStyle: rowStyle})
		for j := range 3 {
			cell := &fakeNode{kind: dom.KindElement, rawStyle: cellStyle}
			cro := add(row, cell)
			if i == rows/2 && j == 1 {
				l.leaf, l.leafR = cell, cro
			}
		}
		for range 2 {
			t := &fakeNode{kind: dom.KindText}
			row.InsertChild(render.NewText(t, nil), nil)
		}
	}
	return l
}

func (l benchList) markAll() {
	for _, ro := range l.all {
		ro.MarkDirty(render.DirtyStyle)
	}
}

func BenchmarkResolveTree_1000Rows_Cold(b *testing.B) {
	l := buildBenchList(1000)
	b.ReportAllocs()
	for b.Loop() {
		r := styler.NewResolver(term.StyleSpec())
		l.markAll()
		r.ResolveTree(l.root, nil, true)
	}
}

func BenchmarkResolveTree_1000Rows_AllDirty(b *testing.B) {
	l := buildBenchList(1000)
	r := styler.NewResolver(term.StyleSpec())
	r.ResolveTree(l.root, nil, true)
	b.ReportAllocs()
	for b.Loop() {
		l.markAll()
		r.ResolveTree(l.root, nil, false)
	}
}

func BenchmarkResolveTree_1000Rows_RestyleOne(b *testing.B) {
	l := buildBenchList(1000)
	r := styler.NewResolver(term.StyleSpec())
	r.ResolveTree(l.root, nil, true)
	styles := [2]style.Style{
		style.S().Foreground(color.RGBA{R: 1, G: 2, B: 3, A: 255}),
		style.S().Foreground(color.RGBA{R: 9, G: 8, B: 7, A: 255}),
	}
	b.ReportAllocs()
	i := 0
	for b.Loop() {
		l.leaf.rawStyle = styles[i&1]
		i++
		l.leafR.MarkDirty(render.DirtyStyle)
		r.ResolveTree(l.root, nil, false)
	}
}
