package ecosystem_test

import (
	"testing"

	"github.com/masterkeysrd/kite/term/termtest"
	"github.com/masterkeysrd/kite/website/wasm/term/demo"
	_ "github.com/masterkeysrd/kite/website/wasm/term/ecosystem"
)

func mountTrailDemo(t *testing.T) *termtest.Environment {
	t.Helper()
	spec, ok := demo.Lookup("doc-trail")
	if !ok {
		t.Fatal(`demo "doc-trail" not registered`)
	}
	env := termtest.New(t, termtest.Config{Width: spec.Cols, Height: spec.Rows})
	demo.Mount(spec, env.Engine)
	env.Flush()
	return env
}

func TestTrailDemoMountAndInitialRender(t *testing.T) {
	env := mountTrailDemo(t)
	termtest.ExpectScreen(t, env).
		ToContainText("$ kite release v2.4.0").
		ToContainText("Waiting for finished steps or logs…").
		ToContainText("────────").
		ToContainText("LIVE").
		ToContainText("░░░░░░░░ 0/4").
		ToContainText("▸ lint   checking 14 packages…").
		ToContainText("Next step").
		ToContainText("Log note").
		ToContainText("Reset").
		ToNotContainText("✓ lint").
		ToNotContainText("[log]")
}

func TestTrailDemoStepProgressionLogAndReset(t *testing.T) {
	env := mountTrailDemo(t)

	// Step 1: complete lint
	env.User().Click(env.Screen().GetByText("Next step"))
	termtest.ExpectScreen(t, env).
		ToContainText("✓ lint   0.4s  0 warnings").
		ToNotContainText("Waiting for finished steps or logs…").
		ToContainText("LIVE").
		ToContainText("██░░░░░░ 1/4").
		ToContainText("▸ build  compiling darwin/arm64…")

	// Insert intercepted log line between steps
	env.User().Click(env.Screen().GetByText("Log note"))
	termtest.ExpectScreen(t, env).
		ToContainText("✓ lint   0.4s  0 warnings").
		ToContainText("[log] cache hit: go-build").
		ToContainText("██░░░░░░ 1/4").
		ToContainText("▸ build  compiling darwin/arm64…")

	// Step 2: complete build
	env.User().Click(env.Screen().GetByText("Next step"))
	termtest.ExpectScreen(t, env).
		ToContainText("✓ build  1.2s  darwin/arm64").
		ToContainText("████░░░░ 2/4").
		ToContainText("▸ test   running 42 unit tests…")

	// Step 3: complete test
	env.User().Click(env.Screen().GetByText("Next step"))
	termtest.ExpectScreen(t, env).
		ToContainText("✓ test   2.1s  42 passed").
		ToContainText("██████░░ 3/4").
		ToContainText("▸ ship   publishing v2.4.0…")

	// Step 4: complete ship (all 4 steps + 1 log line visible simultaneously)
	env.User().Click(env.Screen().GetByText("Next step"))
	termtest.ExpectScreen(t, env).
		ToContainText("✓ lint   0.4s  0 warnings").
		ToContainText("[log] cache hit: go-build").
		ToContainText("✓ build  1.2s  darwin/arm64").
		ToContainText("✓ test   2.1s  42 passed").
		ToContainText("✓ ship   0.8s  v2.4.0").
		ToContainText("DONE").
		ToContainText("████████ 4/4").
		ToContainText("✓ Release complete (4/4)")

		// Clicking disabled Next step does not change output or panic
	if env.User().TryClick(env.Screen().GetByText("Next step")) == nil {
		t.Fatal("disabled step accepted")
	}
	termtest.ExpectScreen(t, env).
		ToContainText("DONE").
		ToContainText("████████ 4/4").
		ToContainText("✓ Release complete (4/4)")

	// Additional log notes scroll oldest entry off top while keeping controls visible
	env.User().Click(env.Screen().GetByText("Log note"))
	termtest.ExpectScreen(t, env).
		ToNotContainText("✓ lint   0.4s  0 warnings").
		ToContainText("[log] reusing mod download cache").
		ToContainText("Next step").
		ToContainText("Log note").
		ToContainText("Reset")

	// Reset restores clean initial session and log note cycle
	env.User().Click(env.Screen().GetByText("Reset"))
	termtest.ExpectScreen(t, env).
		ToContainText("$ kite release v2.4.0").
		ToContainText("Waiting for finished steps or logs…").
		ToContainText("LIVE").
		ToContainText("░░░░░░░░ 0/4").
		ToContainText("▸ lint   checking 14 packages…").
		ToNotContainText("✓ lint").
		ToNotContainText("[log]").
		ToNotContainText("Release complete")

	// Verify controls work again after reset
	env.User().Click(env.Screen().GetByText("Log note"))
	termtest.ExpectScreen(t, env).
		ToContainText("[log] cache hit: go-build")
}
