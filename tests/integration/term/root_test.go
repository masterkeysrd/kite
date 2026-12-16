package term_test

import (
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/term"
	"github.com/masterkeysrd/kite/term/backend/mock"
	"github.com/masterkeysrd/kite/term/element"
	"github.com/masterkeysrd/kite/term/style"
	"github.com/masterkeysrd/kite/term/termtest"
	"github.com/masterkeysrd/kite/term/ui"
)

func TestCreateRootLifecycle(t *testing.T) {
	b := mock.New(80, 24)
	app := term.New(b)
	env := termtest.New(t, 80, 24, termtest.WithEngine(app), termtest.WithBackend(b))
	root := ui.CreateRoot(app.Document().Body())

	initial := kitex.FC("Initial", func(_ kitex.NoProps) kitex.Node {
		return kitex.Text("initial tree")
	})
	root.Render(initial())
	env.Flush()

	termtest.ExpectScreen(t, env).ToContainText("initial tree")
	rect, ok := root.Container().(dom.Element).GetBoundingClientRect()
	if !ok {
		t.Fatal("root container has no layout rectangle")
	}
	if rect.Size != (geom.Size{Width: 80, Height: 24}) {
		t.Fatalf("default container size = %v, want 80 × 24", rect.Size)
	}

	var effectCleanups, layoutCleanups int
	updated := kitex.FC("Updated", func(_ kitex.NoProps) kitex.Node {
		kitex.UseEffectCleanup(func() func() {
			return func() {
				effectCleanups++
			}
		})

		kitex.UseLayoutEffectCleanup(func() func() {
			return func() {
				layoutCleanups++
			}
		})

		return kitex.Text("updated tree")
	})
	root.Render(updated())
	env.Flush()

	termtest.ExpectScreen(t, env).ToContainText("updated tree").ToNotContainText("initial tree")
	app.Stop()
	if root.Container().(dom.Element).FirstChild() != nil {
		t.Fatal("stopping the engine left the tree mounted")
	}

	root.Unmount()
	if effectCleanups != 1 {
		t.Errorf("effect cleanups = %d, want 1", effectCleanups)
	}
	if layoutCleanups != 1 {
		t.Errorf("layout cleanups = %d, want 1", layoutCleanups)
	}
}

func TestCreateRootContainerStyle(t *testing.T) {
	env := termtest.New(t, 80, 24)
	s := style.S().Width(style.Cells(32)).Height(style.Cells(6))
	container := element.Box().Style(s)
	env.Document().Body().AppendChild(container)
	root := ui.CreateRoot(container)
	defer root.Unmount()
	env.Flush()

	rect, ok := root.Container().(dom.Element).GetBoundingClientRect()
	if !ok {
		t.Fatal("styled root container has no layout rectangle")
	}
	if rect.Size != (geom.Size{Width: 32, Height: 6}) {
		t.Errorf("styled container size = %v, want 32 × 6", rect.Size)
	}
}
