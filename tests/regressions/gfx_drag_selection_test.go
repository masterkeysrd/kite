// Regression tests for GFX text selection — covers a drag immediately after pointer arrival.
package regressions

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/mouse"
	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/gfx/element"
	"github.com/masterkeysrd/kite/gfx/gfxtest"
)

func TestGFXDragImmediatelyAfterMove(t *testing.T) {
	const width, height = 480, 160
	driver := gfxtest.NewDriver()
	app := gfxtest.NewApp(t, gfx.AppConfig{}, driver)
	win := app.CreateWindow(gfx.WindowConfig{Width: width, Height: height})
	field := element.TextInput("watermelon pear orange")
	win.Body().AppendChild(field)

	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()

	app.OnStart(func(ctx context.Context) error {
		_, err := win.Open().Await(ctx)
		if err != nil {
			return err
		}

		windows := driver.Windows()
		if len(windows) != 1 {
			return fmt.Errorf("opened %d windows, want one", len(windows))
		}

		const start, end, y = 24, 52, 12
		send := func(x float32, action mouse.Action, button mouse.Button) {
			windows[0].Inject(&backend.RawMouseEvent{X: x, Y: y, Action: action, Button: button})
		}
		release := func(time.Time) {
			send(end, mouse.ActionUp, mouse.ButtonLeft)
		}
		drag := func(time.Time) {
			send(end, mouse.ActionMove, mouse.ButtonLeft)
			win.RequestAnimationFrame(release)
		}
		press := func(time.Time) {
			send(start, mouse.ActionMove, mouse.ButtonNone)
			send(start, mouse.ActionDown, mouse.ButtonLeft)
			win.RequestAnimationFrame(drag)
		}
		win.Post(func() {
			win.RequestAnimationFrame(press)
		})

		return nil
	})

	var start, end int
	field.AddEventListener(event.EventMouseUp, func(event.Event) {
		start, end = field.SelectionRange()
		app.Quit()
	})

	if err := app.Run(ctx); err != nil {
		t.Fatal(err)
	}
	if start <= 0 || end <= start || end >= len("watermelon") {
		t.Fatalf("selection = [%d %d], want part of the first word", start, end)
	}
}
