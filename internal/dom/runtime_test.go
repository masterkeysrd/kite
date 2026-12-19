package dom

import (
	"time"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/geom"
)

type testHost struct {
	Target
	doc      dom.Document
	geometry dom.Layout
	focus    FocusHandle
	scratch  DispatchScratch
}

var _ Runtime = (*testHost)(nil)
var _ dom.Host = (*testHost)(nil)

func (h *testHost) Host() dom.Host                             { return h }
func (h *testHost) Document() dom.Document                     { return h.doc }
func (h *testHost) Layout() dom.Layout                         { return h.geometry }
func (h *testHost) FocusHandle() FocusHandle                   { return h.focus }
func (*testHost) Loop() Loop                                   { return nil }
func (*testHost) AssertInTask()                                {}
func (*testHost) Scrolled(dom.Node, geom.Point, geom.Point)    {}
func (*testHost) SelectionChanged(dom.Document)                {}
func (*testHost) RequestAnimationFrame(func(time.Time)) func() { return func() {} }

func (h *testHost) DispatchState() DispatchState {
	return DispatchState{DispatchScratch: &h.scratch}
}

func resetHostForTest(doc *Document) { doc.runtime = nil }
