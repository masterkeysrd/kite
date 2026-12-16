package main

import (
	"testing"

	"github.com/masterkeysrd/kite/core/dom/domtest"
	"github.com/masterkeysrd/kite/gfx/gfxtest"
	"github.com/masterkeysrd/kite/gfx/offscreen"
	"github.com/masterkeysrd/kite/gfx/ui/uitest"
)

func click(t *testing.T, env *gfxtest.Environment, id string) {
	t.Helper()
	el := env.GetNodeByID(id)
	if el == nil {
		t.Fatalf("missing element %q", id)
	}
	r, ok := el.GetBoundingClientRect()
	if !ok {
		t.Fatalf("missing bounds for %q", id)
	}
	env.Click(r.Origin.X+r.Size.Width/2, r.Origin.Y+r.Size.Height/2)
}

func mount(t *testing.T) *gfxtest.Environment {
	t.Helper()
	env := gfxtest.New(t, gfxtest.Config{
		Offscreen: offscreen.Config{Width: 460, Height: 540},
	})
	uitest.Mount(t, env, App())
	return env
}

func present(env *gfxtest.Environment, ids ...string) bool {
	for _, id := range ids {
		if env.GetNodeByID(id) == nil {
			return false
		}
	}
	return true
}

func TestStartsWithSampleTasks(t *testing.T) {
	env := mount(t)
	if !present(env, "task-1-row", "task-2-row", "task-3-row") {
		t.Fatal("sample tasks missing")
	}
	domtest.Expect(t, env.GetNodeByID("left")).ToHaveTextContent("2 items left")
	domtest.Expect(t, env.GetNodeByID("task-2-label")).ToHaveTextContent("Review the pull request")
}

func TestAddWithEnterAndButton(t *testing.T) {
	env := mount(t)
	click(t, env, "new-task")
	env.Play("Buy milk", "<Enter>")
	domtest.Expect(t, env.GetNodeByID("task-4-label")).ToHaveTextContent("Buy milk")
	domtest.Expect(t, env.GetNodeByID("new-task")).ToHaveValue("")
	domtest.Expect(t, env.GetNodeByID("new-task")).ToBeFocused()
	domtest.Expect(t, env.GetNodeByID("left")).ToHaveTextContent("3 items left")

	env.Play("Walk the dog")
	click(t, env, "add")
	domtest.Expect(t, env.GetNodeByID("task-5-label")).ToHaveTextContent("Walk the dog")

	click(t, env, "add")
	if present(env, "task-6-row") {
		t.Fatal("an empty draft must not add a task")
	}
	env.Play("   ")
	click(t, env, "new-task")
	env.Play("   ", "<Enter>")
	if present(env, "task-6-row") {
		t.Fatal("a whitespace-only draft must not add a task")
	}
}

func TestToggleFilterAndClearCompleted(t *testing.T) {
	env := mount(t)
	click(t, env, "task-1-toggle")
	domtest.Expect(t, env.GetNodeByID("left")).ToHaveTextContent("1 item left")

	click(t, env, "filter-done")
	if !present(env, "task-1-row", "task-3-row") || present(env, "task-2-row") {
		t.Fatal("the Done filter should show only completed tasks")
	}
	click(t, env, "filter-active")
	if !present(env, "task-2-row") || present(env, "task-1-row", "task-3-row") {
		t.Fatal("the Active filter should hide completed tasks")
	}
	click(t, env, "filter-all")

	click(t, env, "clear-done")
	if present(env, "task-1-row") || present(env, "task-3-row") || !present(env, "task-2-row") {
		t.Fatal("Clear completed should remove only completed tasks")
	}
	if present(env, "clear-done") {
		t.Fatal("Clear completed should hide when nothing is completed")
	}

	click(t, env, "task-2-toggle")
	click(t, env, "filter-active")
	if !present(env, "empty") {
		t.Fatal("an empty filter should show the placeholder")
	}
}

func TestEditSaveCancelAndDelete(t *testing.T) {
	env := mount(t)
	click(t, env, "task-1-edit")
	domtest.Expect(t, env.GetNodeByID("task-1-input")).ToBeFocused()
	domtest.Expect(t, env.GetNodeByID("task-1-input")).ToHaveValue("Water the plants")
	env.Play("Feed the cat", "<Enter>")
	domtest.Expect(t, env.GetNodeByID("task-1-label")).ToHaveTextContent("Feed the cat")

	click(t, env, "task-1-edit")
	env.Play("Discarded", "<Esc>")
	domtest.Expect(t, env.GetNodeByID("task-1-label")).ToHaveTextContent("Feed the cat")

	click(t, env, "task-1-edit")
	click(t, env, "new-task")
	domtest.Expect(t, env.GetNodeByID("task-1-label")).ToHaveTextContent("Feed the cat")

	click(t, env, "task-1-edit")
	env.Play("<Cmd+a>", "<Backspace>", "<Enter>")
	if present(env, "task-1-row") {
		t.Fatal("saving an empty edit should delete the task")
	}

	click(t, env, "task-2-delete")
	if present(env, "task-2-row") || !present(env, "task-3-row") {
		t.Fatal("Delete should remove only its own task")
	}
}

func TestKeyboardOnlyFlow(t *testing.T) {
	env := mount(t)
	env.GetNodeByID("task-2-toggle").Focus()
	env.Play("<Enter>")
	domtest.Expect(t, env.GetNodeByID("left")).ToHaveTextContent("1 item left")
	env.Play("<Tab>", "<Enter>")
	domtest.Expect(t, env.GetNodeByID("task-2-input")).ToBeFocused()
}
