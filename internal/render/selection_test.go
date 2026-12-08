package render

import (
	"image/color"
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
	"github.com/masterkeysrd/kite/internal/layout"
)

type stubSelectionComputed struct {
	fg, bg color.Color
}

func (s *stubSelectionComputed) SelectionColors() (color.Color, color.Color) {
	return s.fg, s.bg
}

func makeTextRunFragment(ro *Text, text string) *layout.Fragment {
	clusters := make([]layout.ShapedCluster, 0, len(text))
	for _, r := range text {
		clusters = append(clusters, layout.ShapedCluster{
			Bytes:   []byte(string(r)),
			Advance: 1,
		})
	}
	return &layout.Fragment{
		Node: ro,
		Size: layout.Size{Width: layout.Unit(len(clusters)), Height: 1},
		Text: clusters,
	}
}

func TestResolveSelection_OutOfDOMOrderFragments(t *testing.T) {
	doc := internaldom.NewDocument()
	tbody := doc.CreateElement("tbody", nil)
	tr1 := doc.CreateElement("tr", nil)
	tdRelease := doc.CreateElement("td", nil)
	txtRelease := doc.CreateTextNode("Release", nil)
	tdRelease.AppendChild(txtRelease)

	tdBuild := doc.CreateElement("td", nil)
	txtBuild := doc.CreateTextNode("Build", nil)
	tdBuild.AppendChild(txtBuild)

	tr1.AppendChild(tdRelease)
	tr1.AppendChild(tdBuild)

	tr2 := doc.CreateElement("tr", nil)
	tdPublish := doc.CreateElement("td", nil)
	txtPublish := doc.CreateTextNode("Publish", nil)
	tdPublish.AppendChild(txtPublish)
	tr2.AppendChild(tdPublish)

	tbody.AppendChild(tr1)
	tbody.AppendChild(tr2)
	doc.AppendChild(tbody)

	selColors := &stubSelectionComputed{
		fg: color.RGBA{R: 255, G: 255, B: 255, A: 255},
		bg: color.RGBA{R: 0, G: 100, B: 255, A: 255},
	}

	roTBody := NewBox(tbody, tbody)
	roTBody.SetLayoutStyle(layout.Style{Display: layout.DisplayTableRowGroup})
	roTR1 := NewBox(tr1, tr1)
	roTR1.SetLayoutStyle(layout.Style{Display: layout.DisplayTableRow})
	roTR2 := NewBox(tr2, tr2)
	roTR2.SetLayoutStyle(layout.Style{Display: layout.DisplayTableRow})
	roTDRelease := NewBox(tdRelease, tdRelease)
	roTDBuild := NewBox(tdBuild, tdBuild)
	roTDPublish := NewBox(tdPublish, tdPublish)

	roTxtRelease := NewText(txtRelease, txtRelease)
	roTxtRelease.SetComputed(selColors)
	roTxtBuild := NewText(txtBuild, txtBuild)
	roTxtBuild.SetComputed(selColors)
	roTxtPublish := NewText(txtPublish, txtPublish)
	roTxtPublish.SetComputed(selColors)

	// Mirror TableSectionAlgorithm's fragment tree: TR1 holds only Build, TR2 holds
	// Publish, and RowSpan>1 TD "Release" is appended AFTER TR2 directly under TBody.
	fragRelease := &layout.Fragment{
		Node: roTDRelease,
		Size: layout.Size{Width: 7, Height: 2},
		Children: []layout.FragmentLink{
			{Offset: layout.Pt(0, 0), Fragment: makeTextRunFragment(roTxtRelease, "Release")},
		},
	}
	fragBuild := &layout.Fragment{
		Node: roTDBuild,
		Size: layout.Size{Width: 5, Height: 1},
		Children: []layout.FragmentLink{
			{Offset: layout.Pt(0, 0), Fragment: makeTextRunFragment(roTxtBuild, "Build")},
		},
	}
	fragPublish := &layout.Fragment{
		Node: roTDPublish,
		Size: layout.Size{Width: 7, Height: 1},
		Children: []layout.FragmentLink{
			{Offset: layout.Pt(0, 0), Fragment: makeTextRunFragment(roTxtPublish, "Publish")},
		},
	}
	root := &layout.Fragment{
		Node: roTBody,
		Size: layout.Size{Width: 20, Height: 4},
		Children: []layout.FragmentLink{
			{Offset: layout.Pt(0, 0), Fragment: &layout.Fragment{
				Node: roTR1,
				Size: layout.Size{Width: 20, Height: 1},
				Children: []layout.FragmentLink{
					{Offset: layout.Pt(8, 0), Fragment: fragBuild},
				},
			}},
			{Offset: layout.Pt(0, 1), Fragment: &layout.Fragment{
				Node: roTR2,
				Size: layout.Size{Width: 20, Height: 1},
				Children: []layout.FragmentLink{
					{Offset: layout.Pt(8, 0), Fragment: fragPublish},
				},
			}},
			{Offset: layout.Pt(0, 0), Fragment: fragRelease},
		},
	}

	nodeOrder := doc.PreorderOrders()

	t.Run("select spanned cell Release only", func(t *testing.T) {
		sel := doc.Selection()
		sel.RemoveAllRanges()
		r := doc.CreateRange()
		r.SetStart(txtRelease, 0)
		r.SetEnd(txtRelease, len("Release"))
		sel.AddRange(r)

		rects := ResolveSelection(root, nil, NewSelectionSource(sel, nodeOrder), nodeOrder, 1)
		if len(rects) != 1 || rects[0].Rect != (layout.Rect{Origin: layout.Pt(0, 0), Size: layout.Sz(7, 1)}) {
			t.Fatalf("got rects = %+v, want single rect (0,0,7,1)", rects)
		}
	})

	t.Run("select Release through Build", func(t *testing.T) {
		sel := doc.Selection()
		sel.RemoveAllRanges()
		r := doc.CreateRange()
		r.SetStart(txtRelease, 0)
		r.SetEnd(txtBuild, len("Build"))
		sel.AddRange(r)

		rects := ResolveSelection(root, nil, NewSelectionSource(sel, nodeOrder), nodeOrder, 1)
		if len(rects) != 2 {
			t.Fatalf("got %d rects (%+v), want 2 rects (Release and Build)", len(rects), rects)
		}
	})

	t.Run("select Release through Publish", func(t *testing.T) {
		sel := doc.Selection()
		sel.RemoveAllRanges()
		r := doc.CreateRange()
		r.SetStart(txtRelease, 2)
		r.SetEnd(txtPublish, 3)
		sel.AddRange(r)

		rects := ResolveSelection(root, nil, NewSelectionSource(sel, nodeOrder), nodeOrder, 1)
		if len(rects) != 3 {
			t.Fatalf("got %d rects (%+v), want 3 rects (Release, Build, Publish)", len(rects), rects)
		}
	})
}

func BenchmarkResolveSelection_1000Rows(b *testing.B) {
	doc := internaldom.NewDocument()
	list := doc.CreateElement("div", nil)
	doc.AppendChild(list)

	selColors := &stubSelectionComputed{
		fg: color.RGBA{R: 255, G: 255, B: 255, A: 255},
		bg: color.RGBA{R: 0, G: 100, B: 255, A: 255},
	}

	roList := NewBox(list, list)
	children := make([]layout.FragmentLink, 0, 1000)
	texts := make([]dom.TextNode, 0, 1000)
	for i := range 1000 {
		row := doc.CreateElement("div", nil)
		txt := doc.CreateTextNode("Row text", nil)
		row.AppendChild(txt)
		list.AppendChild(row)
		texts = append(texts, txt)

		roRow := NewBox(row, row)
		roTxt := NewText(txt, txt)
		roTxt.SetComputed(selColors)
		children = append(children, layout.FragmentLink{
			Offset: layout.Pt(0, layout.Unit(i)),
			Fragment: &layout.Fragment{
				Node: roRow,
				Size: layout.Size{Width: 20, Height: 1},
				Children: []layout.FragmentLink{
					{Offset: layout.Pt(0, 0), Fragment: makeTextRunFragment(roTxt, "Row text")},
				},
			},
		})
	}
	root := &layout.Fragment{
		Node:     roList,
		Size:     layout.Size{Width: 20, Height: 1000},
		Children: children,
	}
	nodeOrder := doc.PreorderOrders()

	for _, tc := range []struct {
		name string
		idx  int
	}{
		{"FirstRow", 0},
		{"LastRow", 999},
	} {
		b.Run(tc.name, func(b *testing.B) {
			sel := doc.Selection()
			sel.RemoveAllRanges()
			r := doc.CreateRange()
			r.SetStart(texts[tc.idx], 0)
			r.SetEnd(texts[tc.idx], 8)
			sel.AddRange(r)
			src := NewSelectionSource(sel, nodeOrder)

			b.ReportAllocs()
			for b.Loop() {
				_ = ResolveSelection(root, nil, src, nodeOrder, 1)
			}
		})
	}
}
