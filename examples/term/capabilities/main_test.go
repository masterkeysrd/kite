package main

import (
	"strings"
	"testing"

	"github.com/masterkeysrd/kite/core/key"
	"github.com/masterkeysrd/kite/term/backend"
	"github.com/masterkeysrd/kite/term/backend/headless"
	"github.com/masterkeysrd/kite/term/termtest"
	"github.com/masterkeysrd/kite/term/ui/uitest"
)

func mountCapabilities(t *testing.T, w, h int) (*uitest.Harness, *headless.Backend) {
	t.Helper()
	caps := backend.Caps{
		TrueColor:   true,
		Bell:        true,
		ProgressBar: true,
		Title:       true,
		Mouse:       backend.MouseSupportTrack,
	}
	harness := uitest.Render(t, AppWithBar(), termtest.Config{Width: w, Height: h, Caps: caps})
	return harness, harness.Env.Backend
}

func TestCapabilitiesShowcase_AllTabs(t *testing.T) {
	h, b := mountCapabilities(t, 100, 42)

	// 1. Bell & Progress tab
	h.ExpectScreen().
		ToContainText("Terminal Protocol & Host Capabilities").
		ToContainText("KITE / CAPABILITIES").
		ToContainText("[F12] devtools").
		ToContainText("[Ctrl+D] x-ray").
		ToContainText("[Ctrl+Shift+C] pick").
		ToContainText("Terminal Bell (BEL)").
		ToContainText("Rings: 0").
		ToContainText("Native Progress Bar (OSC 9;4)").
		ToContainText("State: Hide | Progress: 40%")

	// Ring Bell and check BEL output + state update
	b.Output.Reset()
	h.User().Click(h.Screen().GetByID("cap-bell-btn"))
	h.Flush()
	h.ExpectScreen().ToContainText("Rings: 1")
	if !strings.Contains(b.Output.String(), "\x07") {
		t.Fatalf("expected BEL (0x07) in backend output, got %q", b.Output.String())
	}

	// Test ProgressBar states and percentage controls
	b.Output.Reset()
	h.User().Click(h.Screen().GetByID("cap-prog-50"))
	h.Flush()
	h.ExpectScreen().ToContainText("State: Normal | Progress: 50%")
	if !strings.Contains(b.Output.String(), "\x1b]9;4;1;50") {
		t.Fatalf("expected OSC 9;4 normal 50%% in backend output, got %q", b.Output.String())
	}

	h.User().Click(h.Screen().GetByID("cap-prog-inc"))
	h.Flush()
	h.ExpectScreen().ToContainText("State: Normal | Progress: 70%")

	h.User().Click(h.Screen().GetByID("cap-prog-dec"))
	h.Flush()
	h.ExpectScreen().ToContainText("State: Normal | Progress: 50%")

	h.User().Click(h.Screen().GetByID("cap-prog-100"))
	h.Flush()
	h.ExpectScreen().ToContainText("State: Normal | Progress: 100%")

	b.Output.Reset()
	h.User().Click(h.Screen().GetByID("cap-prog-indeterminate"))
	h.Flush()
	h.ExpectScreen().ToContainText("State: Indeterminate | Progress: 100%")
	if !strings.Contains(b.Output.String(), "\x1b]9;4;3") {
		t.Fatalf("expected OSC 9;4 indeterminate in backend output, got %q", b.Output.String())
	}

	b.Output.Reset()
	h.User().Click(h.Screen().GetByID("cap-prog-error"))
	h.Flush()
	h.ExpectScreen().ToContainText("State: Error | Progress: 100%")
	if !strings.Contains(b.Output.String(), "\x1b]9;4;2;100") {
		t.Fatalf("expected OSC 9;4 error in backend output, got %q", b.Output.String())
	}

	b.Output.Reset()
	h.User().Click(h.Screen().GetByID("cap-prog-paused"))
	h.Flush()
	h.ExpectScreen().ToContainText("State: Paused | Progress: 100%")
	if !strings.Contains(b.Output.String(), "\x1b]9;4;4;100") {
		t.Fatalf("expected OSC 9;4 paused in backend output, got %q", b.Output.String())
	}

	b.Output.Reset()
	h.User().Click(h.Screen().GetByID("cap-prog-hide"))
	h.Flush()
	h.ExpectScreen().ToContainText("State: Hide | Progress: 100%")
	if !strings.Contains(b.Output.String(), "\x1b]9;4;0") {
		t.Fatalf("expected OSC 9;4 hide in backend output, got %q", b.Output.String())
	}

	// 2. Title & Viewport tab
	h.KeyPress("2")
	h.Flush()
	h.ExpectScreen().
		ToContainText("Window Title (OSC 2) & Viewport").
		ToContainText("Active Title: Kite Capabilities").
		ToContainText("Viewport: 100 x 42 cells").
		ToContainText("Kite Terminal Backend Capabilities").
		ToContainText("BEL Audio/Visual Bell")

	if got := b.Title(); got != "Kite Capabilities" {
		t.Fatalf("backend title = %q, want %q", got, "Kite Capabilities")
	}

	h.User().Click(h.Screen().GetByID("cap-title-build"))
	h.Flush()
	h.ExpectScreen().ToContainText("Active Title: Build Running…")
	if got := b.Title(); got != "Build Running…" {
		t.Fatalf("backend title = %q, want %q", got, "Build Running…")
	}

	h.User().Click(h.Screen().GetByID("cap-title-done"))
	h.Flush()
	h.ExpectScreen().ToContainText("Active Title: All Checks Passed")
	if got := b.Title(); got != "All Checks Passed" {
		t.Fatalf("backend title = %q, want %q", got, "All Checks Passed")
	}

	h.User().Click(h.Screen().GetByID("cap-title-input"))
	h.Play("<End>", "!")
	h.Flush()
	h.ExpectScreen().ToContainText("Active Title: All Checks Passed!")
	if got := b.Title(); got != "All Checks Passed!" {
		t.Fatalf("backend title after input edit = %q, want %q", got, "All Checks Passed!")
	}

	// 3. Input & Mouse tab
	h.User().Click(h.Screen().GetByID("tab-input-mouse"))
	h.Flush()
	h.ExpectScreen().
		ToContainText("Keyboard & Mouse Event Monitor").
		ToContainText("Interactive Mouse Target").
		ToContainText("Target Clicks: 0")

	h.KeyPress("k", key.ModCtrl)
	h.Flush()
	h.ExpectScreen().
		ToContainText("Key: k").
		ToContainText("Mods: Ctrl")

	h.User().Click(h.Screen().GetByID("cap-mouse-target"))
	h.Flush()
	h.ExpectScreen().
		ToContainText("Target Clicks: 1").
		ToContainText("Event: click").
		ToContainText("Button: Left")
}
