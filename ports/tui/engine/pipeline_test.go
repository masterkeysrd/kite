package engine

import (
	"testing"

	internaldom "github.com/masterkeysrd/kite/internal/dom"
	"github.com/masterkeysrd/kite/ports/tui/backend"
	"github.com/masterkeysrd/kite/ports/tui/backend/mock"
)

func (e *Engine) DrainBatchForTest(batch ...backend.RawEvent) {
	e.eventBuffer = append(e.eventBuffer, batch...)
	e.drainEvents()
}

func BenchmarkPipeline_SyncAndLayout_100Nodes(b *testing.B) {
	mockBackend := mock.New(80, 24)
	e := New(mockBackend, Options{})

	// Add 100 child elements to the document
	doc := e.Document()
	for range 100 {
		child := doc.CreateElement("div", nil)
		doc.AppendChild(child)
	}

	b.ReportAllocs()
	for b.Loop() {
		// Mark the document sync-dirty to trigger diffChildren
		if dn := internaldom.AsDirty(doc); dn != nil {
			dn.MarkNeedsSync()
		}
		// Mark children style-dirty
		for child := doc.FirstChild(); child != nil; child = child.NextSibling() {
			if de := internaldom.AsDirtyElement(child); de != nil {
				de.MarkStyleDirty()
			}
		}

		e.pipeline.Sync()
		e.pipeline.Style()
		e.pipeline.Layout(e.Tracer())
	}
}
