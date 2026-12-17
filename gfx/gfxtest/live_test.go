package gfxtest_test

import (
	"context"
	"sync/atomic"
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/dom/domtest"
	"github.com/masterkeysrd/kite/core/menu"
	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/gfxtest"
)

func TestLiveMenu(t *testing.T) {
	for _, tc := range []struct {
		name string
		mode gfx.Presentation
	}{{"native", gfx.PresentNative}, {"popup", gfx.PresentManaged}} {
		t.Run(tc.name, func(t *testing.T) {
			fp := gfxtest.NewFakePlatform()
			fp.EnablePopupWindows()
			app := gfxtest.NewApp(t, gfx.AppConfig{}, fp)
			win := app.CreateWindow(gfx.WindowConfig{
				Width: 500, Height: 360,
				ContextMenu: gfx.ContextMenuConfig{Presentation: tc.mode},
			})

			app.OnStart(func(ctx context.Context) error {
				_, err := win.Open().Await(ctx)
				return err
			})
			stop := runApp(t, app)
			t.Cleanup(func() {
				if err := stop(); err != nil {
					t.Error(err)
				}
			})
			live := waitOpened(t, fp).Harness()
			var hits atomic.Int32
			m := menu.New(
				menu.Item{
					Label: "Unavailable", Disabled: true, Checked: true,
					OnClick: func() { hits.Add(10) },
				},
				menu.Submenu("More", menu.Item{Label: "Save", OnClick: func() { hits.Add(1) }}),
			)
			at := gfx.Point{X: 40, Y: 50}
			win.Post(func() { win.ShowContextMenu(m, at, gfx.ContextMenuOptions{}) })
			root := live.ContextMenu()
			if root.Origin != at {
				t.Errorf("origin=%v", root.Origin)
			}
			user := live.User()
			disabled := root.GetByRole(dom.RoleMenuItem, "Unavailable")
			if user.TryClick(disabled) == nil {
				t.Fatal("disabled click accepted")
			}
			if tc.mode == gfx.PresentManaged {
				user.Click(root.GetByRole(dom.RoleMenuItem, "More"))
			} else {
				root.GetByRole(dom.RoleMenu, "More")
				domtest.Expect(t, disabled).ToBeDisabled(true).ToBeChecked(true)
			}
			save := live.ContextMenu().GetByRole(dom.RoleMenuItem, "Save")
			user.Click(save)
			if tc.mode == gfx.PresentNative && user.TryClick(save) == nil {
				t.Error("accepted selection after dismissal")
			}
			if hits.Load() != 1 || live.QueryContextMenu() != nil {
				t.Fatalf("hits=%d, expected one selection and dismissal", hits.Load())
			}
		})
	}
}
