package main

import (
	"testing"

	"github.com/masterkeysrd/kite/core/dom/domtest"
	"github.com/masterkeysrd/kite/gfx/gfxtest"
	"github.com/masterkeysrd/kite/gfx/offscreen"
	"github.com/masterkeysrd/kite/gfx/ui/uitest"
)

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
	domtest.Expect(t, env.GetNodeByID("left")).ToHaveExactTextContent("2 items left")
	domtest.Expect(t, env.GetNodeByID("task-2-label")).
		ToHaveExactTextContent("Review the pull request")
}

func TestAddWithEnterAndButton(t *testing.T) {
	env := mount(t)
	env.User().Click(env.Screen().GetByID("new-task"))
	env.Play("Buy milk", "<Enter>")
	domtest.Expect(t, env.GetNodeByID("task-4-label")).ToHaveExactTextContent("Buy milk")
	domtest.Expect(t, env.GetNodeByID("new-task")).ToHaveValue("")
	domtest.Expect(t, env.GetNodeByID("new-task")).ToBeFocused()
	domtest.Expect(t, env.GetNodeByID("left")).ToHaveExactTextContent("3 items left")

	env.Play("Walk the dog")
	env.User().Click(env.Screen().GetByID("add"))
	domtest.Expect(t, env.GetNodeByID("task-5-label")).ToHaveExactTextContent("Walk the dog")

	env.User().Click(env.Screen().GetByID("add"))
	if present(env, "task-6-row") {
		t.Fatal("an empty draft must not add a task")
	}
	env.Play("   ")
	env.User().Click(env.Screen().GetByID("new-task"))
	env.Play("   ", "<Enter>")
	if present(env, "task-6-row") {
		t.Fatal("a whitespace-only draft must not add a task")
	}
}

func TestToggleFilterAndClearCompleted(t *testing.T) {
	env := mount(t)
	env.User().Click(env.Screen().GetByID("task-1-toggle"))
	domtest.Expect(t, env.GetNodeByID("left")).ToHaveExactTextContent("1 item left")

	env.User().Click(env.Screen().GetByID("filter-done"))
	if !present(env, "task-1-row", "task-3-row") || present(env, "task-2-row") {
		t.Fatal("the Done filter should show only completed tasks")
	}
	env.User().Click(env.Screen().GetByID("filter-active"))
	if !present(env, "task-2-row") || present(env, "task-1-row", "task-3-row") {
		t.Fatal("the Active filter should hide completed tasks")
	}
	env.User().Click(env.Screen().GetByID("filter-all"))

	env.User().Click(env.Screen().GetByID("clear-done"))
	if present(env, "task-1-row") || present(env, "task-3-row") || !present(env, "task-2-row") {
		t.Fatal("Clear completed should remove only completed tasks")
	}
	if present(env, "clear-done") {
		t.Fatal("Clear completed should hide when nothing is completed")
	}

	env.User().Click(env.Screen().GetByID("task-2-toggle"))
	env.User().Click(env.Screen().GetByID("filter-active"))
	if !present(env, "empty") {
		t.Fatal("an empty filter should show the placeholder")
	}
}

func TestEditSaveCancelAndDelete(t *testing.T) {
	env := mount(t)
	env.User().Click(env.Screen().GetByID("task-1-edit"))
	domtest.Expect(t, env.GetNodeByID("task-1-input")).ToBeFocused()
	domtest.Expect(t, env.GetNodeByID("task-1-input")).ToHaveValue("Water the plants")
	env.Play("Feed the cat", "<Enter>")
	domtest.Expect(t, env.GetNodeByID("task-1-label")).ToHaveExactTextContent("Feed the cat")

	env.User().Click(env.Screen().GetByID("task-1-edit"))
	env.Play("Discarded", "<Esc>")
	domtest.Expect(t, env.GetNodeByID("task-1-label")).ToHaveExactTextContent("Feed the cat")

	env.User().Click(env.Screen().GetByID("task-1-edit"))
	env.User().Click(env.Screen().GetByID("new-task"))
	domtest.Expect(t, env.GetNodeByID("task-1-label")).ToHaveExactTextContent("Feed the cat")

	env.User().Click(env.Screen().GetByID("task-1-edit"))
	env.Play("<Cmd+a>", "<Backspace>", "<Enter>")
	if present(env, "task-1-row") {
		t.Fatal("saving an empty edit should delete the task")
	}

	env.User().Click(env.Screen().GetByID("task-2-delete"))
	if present(env, "task-2-row") || !present(env, "task-3-row") {
		t.Fatal("Delete should remove only its own task")
	}
}

func TestKeyboardOnlyFlow(t *testing.T) {
	env := mount(t)
	env.GetNodeByID("task-2-toggle").Focus()
	env.Play("<Enter>")
	domtest.Expect(t, env.GetNodeByID("left")).ToHaveExactTextContent("1 item left")
	env.Play("<Tab>", "<Enter>")
	domtest.Expect(t, env.GetNodeByID("task-2-input")).ToBeFocused()
}
