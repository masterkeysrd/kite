package data

import (
	"fmt"
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
)

func RunTitleEditScaling(b *testing.B, mount func(*testing.B, Dashboard) ([]dom.TextNode, func())) {
	for _, rows := range []int{200, 2_000, 10_000} {
		for _, edit := range []struct {
			name, text string
			wrap       bool
		}{
			{"SameLength", "Item Title #1", false},
			{"Wrap", "Item Title #0 with additional words that wrap across the fixed width title box onto another line", true},
		} {
			b.Run(fmt.Sprintf("rows=%d/%s", rows, edit.name), func(b *testing.B) {
				d := NewDashboardRows(rows)
				titles, frame := mount(b, d)
				frame()
				if len(titles) != rows {
					b.Fatalf("mounted %d titles, want %d", len(titles), rows)
				}
				title := titles[0]
				original := title.Data()
				if original == edit.text || (!edit.wrap && len(original) != len(edit.text)) {
					b.Fatalf("invalid edit: %q -> %q", original, edit.text)
				}
				layout := title.OwnerDocument().Layout()
				before, ok := layout.GetBoundingClientRect(title.Parent())
				if !ok || before.Size.Width <= 0 || before.Size.Height <= 0 {
					b.Fatalf("invalid title bounds: %+v", before)
				}
				title.SetData(edit.text)
				frame()
				after, ok := layout.GetBoundingClientRect(title.Parent())
				if !ok || before.Size.Width != after.Size.Width || (edit.wrap && after.Size.Height <= before.Size.Height) || (!edit.wrap && after.Size.Height != before.Size.Height) {
					b.Fatalf("unexpected title sizes: %+v -> %+v", before.Size, after.Size)
				}
				title.SetData(original)
				frame()
				values := [2]string{edit.text, original}
				b.ReportAllocs()
				for i := 0; b.Loop(); i++ {
					title.SetData(values[i%2])
					frame()
				}
			})
		}
	}
}

func RunDashboard(b *testing.B, mount func(*testing.B, Dashboard) ([]dom.TextNode, func())) {
	setup := func(b *testing.B) ([]dom.TextNode, func()) {
		b.Helper()
		d := NewDashboard()
		titles, frame := mount(b, d)
		frame()
		if len(titles) != len(d.Rows) {
			b.Fatalf("mounted %d titles, want %d", len(titles), len(d.Rows))
		}
		for i, title := range titles {
			if title == nil || !title.IsConnected() || title.Data() != d.Rows[i].Title {
				b.Fatalf("row %d: expected mounted title %q", i, d.Rows[i].Title)
			}
		}
		b.ReportAllocs()
		return titles, frame
	}
	b.Run("Unchanged", func(b *testing.B) {
		_, frame := setup(b)
		for b.Loop() {
			frame()
		}
	})
	b.Run("UpdateOneTitle", func(b *testing.B) {
		titles, frame := setup(b)
		updates := make([]string, b.N)
		for i := range updates {
			updates[i] = fmt.Sprintf("Updated Title #%d (run %d)", i%len(titles), i)
		}
		b.ResetTimer()
		for i, update := range updates {
			titles[i%len(titles)].SetData(update)
			frame()
		}
	})
}
