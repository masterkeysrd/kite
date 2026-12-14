package platformtest

import (
	"testing"

	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/internal/gfx/platform"
)

func TestUnsupportedPopupCommands(t *testing.T) {
	for _, tc := range []struct {
		name string
		run  func(platform.Window, func(bool))
	}{
		{"map", func(w platform.Window, done func(bool)) {
			w.MapPoint(geom.Point{}, func(_ geom.Point, ok bool) { done(ok) })
		}},
		{"show", func(w platform.Window, done func(bool)) {
			w.ShowAtScreen(geom.Point{}, done)
		}},
		{"child", func(w platform.Window, done func(bool)) {
			w.PlaceChild(platform.Placement{}, done)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := new(probe)
			q := new(platform.Queue)
			w := platform.Bind(p, q, p, nil)
			var answers []bool
			tc.run(w, func(ok bool) { answers = append(answers, ok) })
			if len(answers) != 0 {
				t.Fatal("answered before dispatch")
			}
			q.Drain()
			if len(answers) != 1 || answers[0] {
				t.Errorf("answers %v, want [false]", answers)
			}
		})
	}
}
