package term

import (
	"strings"
	"testing"

	"github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/term/termtest"
	"github.com/masterkeysrd/kite/term/ui/uitest"
	"github.com/masterkeysrd/kite/x/stage"
)

func TestRoot(t *testing.T) {
	populated := stage.New()
	populated.Register("Sample", []stage.Scene{{
		Name: "First",
		Render: func(*stage.Context) kitex.Node {
			return kitex.Text("Mounted scene")
		},
	}})
	for _, tc := range []struct {
		name string
		app  *stage.Stage
		want string
	}{
		{"empty", stage.New(), "Select a scene to start"},
		{"populated", populated, "Mounted scene"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := uitest.Render(t, Root(tc.app), termtest.Config{Width: 140, Height: 45})
			if !strings.Contains(h.DumpText(), tc.want) {
				t.Fatalf("Root did not render %q", tc.want)
			}
		})
	}
}
