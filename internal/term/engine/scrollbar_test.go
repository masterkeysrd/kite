package engine

import (
	"fmt"
	"image/color"
	"testing"

	"github.com/masterkeysrd/kite/term/backend/mock"
	"github.com/masterkeysrd/kite/term/element"
	"github.com/masterkeysrd/kite/term/style"
)

func BenchmarkHitTestScrollbar_1000Nodes(b *testing.B) {
	mockBackend := mock.New(120, 40)
	e := New(mockBackend, Options{})
	defer e.Stop()

	doc := e.Document()
	content := element.NewBox(doc)
	content.Style(style.S().
		Width(style.Percent(100)).
		Height(style.Percent(100)).
		Display(style.DisplayFlex).
		FlexDirection(style.FlexColumn).
		OverflowY(style.OverflowAuto).
		ScrollbarY(true))

	for i := range 200 {
		row := element.NewBox(doc)
		row.Style(style.S().
			Display(style.DisplayFlex).
			FlexDirection(style.FlexRow).
			Padding(0, 1).
			Border(style.SingleBorder()))

		titleBox := element.NewBox(doc)
		titleBox.Style(style.S().Width(style.Percent(50)))
		titleBox.AppendChild(doc.CreateTextNode(fmt.Sprintf("Item Title #%d", i), nil))

		badge := element.NewBox(doc)
		badge.Style(style.S().
			Background(color.RGBA{R: 100, G: 200, B: 100, A: 255}).
			Padding(0, 1))
		badge.AppendChild(doc.CreateTextNode("ACTIVE", nil))

		row.AppendChild(titleBox)
		row.AppendChild(badge)
		content.AppendChild(row)
	}

	e.Mount(content)
	e.Frame()

	b.Run("MissOverContent", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			_, _ = e.hitTestScrollbar(10, 10)
		}
	})
	b.Run("HitThumb", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			_, _ = e.hitTestScrollbar(119, 0)
		}
	})
}
