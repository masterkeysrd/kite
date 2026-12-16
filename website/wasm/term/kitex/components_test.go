package kitex_test

import (
	"image/color"
	"strings"
	"testing"

	"github.com/masterkeysrd/kite/term/style"
	"github.com/masterkeysrd/kite/term/termtest"
	"github.com/masterkeysrd/kite/term/ui"
	"github.com/masterkeysrd/kite/website/wasm/term/demo"
	_ "github.com/masterkeysrd/kite/website/wasm/term/kitex"
)

func mountErrorBoundaryDemo(t *testing.T) (*termtest.Environment, demo.Spec) {
	t.Helper()
	spec, ok := demo.Lookup("doc-kitex-error-boundary")
	if !ok {
		t.Fatalf("demo %q not registered", "doc-kitex-error-boundary")
	}

	env := termtest.New(t, termtest.Config{Width: spec.Cols, Height: spec.Rows})
	root := ui.CreateRoot(env.Document().Body())
	root.Render(spec.Node())
	env.Flush()
	return env, spec
}

func findScreenText(t *testing.T, env *termtest.Environment, target string) (int, int) {
	t.Helper()
	lines := termtest.ExpectScreen(t, env).Lines()
	for y, line := range lines {
		before, _, found := strings.Cut(line, target)
		if !found {
			continue
		}
		x := len([]rune(before)) + len([]rune(target))/2
		return x, y
	}
	t.Fatalf("text %q not found on screen:\n%s", target, strings.Join(lines, "\n"))
	return 0, 0
}

func clickScreenText(t *testing.T, env *termtest.Environment, target string) {
	t.Helper()
	x, y := findScreenText(t, env, target)
	env.Click(x, y)
	env.Flush()
	if env.Engine.HasPendingTasks() {
		env.Flush()
	}
}

func assertNotOnScreen(t *testing.T, env *termtest.Environment, unexpected string) {
	t.Helper()
	joined := strings.Join(termtest.ExpectScreen(t, env).Lines(), "\n")
	if strings.Contains(joined, unexpected) {
		t.Fatalf("expected screen not to contain %q, got:\n%s", unexpected, joined)
	}
}

func expectTextBackground(t *testing.T, env *termtest.Environment, target string, want color.Color) {
	t.Helper()
	x, y := findScreenText(t, env, target)
	termtest.ExpectScreen(t, env).Region(x, y, 1, 1).ToHaveBackground(want)
}

func TestErrorBoundaryDemoFlow(t *testing.T) {
	env, spec := mountErrorBoundaryDemo(t)
	if spec.Cols != 38 || spec.Rows != 10 {
		t.Fatalf("doc-kitex-error-boundary dimensions = (%d, %d), want (38, 10)", spec.Cols, spec.Rows)
	}

	activeBg := style.Hex("#163a59")
	activeFocusedBg := style.Hex("#1c486e")
	inactiveBg := style.Hex("#182235")

	screen := termtest.ExpectScreen(t, env)
	screen.ToContainText("Doc A")
	screen.ToContainText("Doc B")
	screen.ToContainText("Preview: Doc A")
	screen.ToContainText("Crash preview")
	screen.ToContainText("Errors caught: 0")
	assertNotOnScreen(t, env, "Crashed:")
	assertNotOnScreen(t, env, "Retry preview")
	expectTextBackground(t, env, "Doc A", activeFocusedBg)
	expectTextBackground(t, env, "Doc B", inactiveBg)

	assertCardBorders := func(label string, lines []string) {
		t.Helper()
		joined := strings.Join(lines, "\n")
		for _, corner := range []string{"╭", "╮", "╰", "╯"} {
			if !strings.Contains(joined, corner) {
				t.Fatalf("%s: expected card border corner %q on screen:\n%s", label, corner, joined)
			}
		}
	}
	assertCardBorders("initial", screen.Lines())

	clickScreenText(t, env, "Crash preview")
	screen = termtest.ExpectScreen(t, env)
	screen.ToContainText("Doc A")
	screen.ToContainText("Doc B")
	screen.ToContainText("Crashed: cannot render Doc A")
	screen.ToContainText("Retry preview")
	screen.ToContainText("Errors caught: 1")
	assertNotOnScreen(t, env, "Preview: Doc A")
	assertNotOnScreen(t, env, "Crash preview")
	assertCardBorders("crashed", screen.Lines())
	expectTextBackground(t, env, "Doc A", activeBg)
	expectTextBackground(t, env, "Doc B", inactiveBg)

	clickScreenText(t, env, "Retry preview")
	screen = termtest.ExpectScreen(t, env)
	screen.ToContainText("Preview: Doc A")
	screen.ToContainText("Crash preview")
	screen.ToContainText("Errors caught: 1")
	assertNotOnScreen(t, env, "Crashed:")
	assertNotOnScreen(t, env, "Retry preview")

	clickScreenText(t, env, "Crash preview")
	screen = termtest.ExpectScreen(t, env)
	screen.ToContainText("Crashed: cannot render Doc A")
	screen.ToContainText("Retry preview")
	screen.ToContainText("Errors caught: 2")

	clickScreenText(t, env, "Doc B")
	screen = termtest.ExpectScreen(t, env)
	screen.ToContainText("Preview: Doc B")
	screen.ToContainText("Crash preview")
	screen.ToContainText("Errors caught: 2")
	assertNotOnScreen(t, env, "Crashed:")
	assertNotOnScreen(t, env, "Retry preview")
	expectTextBackground(t, env, "Doc A", inactiveBg)
	expectTextBackground(t, env, "Doc B", activeFocusedBg)

	clickScreenText(t, env, "Crash preview")
	screen = termtest.ExpectScreen(t, env)
	screen.ToContainText("Crashed: cannot render Doc B")
	screen.ToContainText("Retry preview")
	screen.ToContainText("Errors caught: 3")

	clickScreenText(t, env, "Doc A")
	screen = termtest.ExpectScreen(t, env)
	screen.ToContainText("Preview: Doc A")
	screen.ToContainText("Crash preview")
	screen.ToContainText("Errors caught: 3")
	assertNotOnScreen(t, env, "Crashed:")
	assertNotOnScreen(t, env, "Retry preview")
}
