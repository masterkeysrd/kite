//go:build e2e

package e2e_test

import (
	"runtime"
	"testing"

	"github.com/masterkeysrd/kite/tests/e2e"
	"github.com/masterkeysrd/kite/x/osdrive"
)

// commitShown means the committed value must equal the preedit the input
// method showed before Enter. Settings such as Live Conversion change that
// text, so the test checks the commit rather than one spelling.
const commitShown = ""

func typingSource(t *testing.T, kind osdrive.Kind) osdrive.InputSource {
	t.Helper()
	if kind == osdrive.Japanese && runtime.GOOS != "darwin" {
		t.Skip("requires the macOS Hiragana input method")
	}
	if runtime.GOOS == "linux" {
		return osdrive.InputSource{}
	}

	return osdrive.InputSource{Kind: kind}
}

func selectAll() string {
	if runtime.GOOS == "darwin" {
		return "cmd+a"
	}

	return "ctrl+a"
}

func TestTyping(t *testing.T) {
	const field = `role=textbox name="Interactive IME input"`
	for _, tc := range []struct {
		name       string
		kind       osdrive.Kind
		keys, want string
	}{
		{"plain", osdrive.Default, "hello", "hello"},
		{"japanese", osdrive.Japanese, "nihongo", commitShown},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app := e2e.Launch(t, e2e.App{
				Example:     "./examples/gfx/text",
				InputSource: typingSource(t, tc.kind),
			})
			app.Click(t, field)
			app.Press(t, selectAll())
			app.Type(t, tc.keys)
			composing := app.Query(t, field).Preedit
			want := tc.want
			switch {
			case want != commitShown && composing != nil:
				t.Fatalf("plain typing started a composition: %+v", composing)
			case want == commitShown && (composing == nil || composing.Text == ""):
				t.Fatalf("input method showed no preedit: %+v", composing)
			case want == commitShown:
				want = composing.Text
			}
			app.Press(t, "enter")
			got := app.Query(t, field)
			if got.Value != want {
				t.Errorf("value: got %q, want %q", got.Value, want)
			}
			if got.Preedit != nil {
				t.Errorf("expected committed text, still composing %+v", got.Preedit)
			}
		})
	}
}

// TestConvertThenCommit converts with Space and commits with Enter, the way
// native macOS fields behave: Space opens the candidate list, the first Enter
// accepts a candidate and the second commits it. While a clause is selected
// the caret is hidden instead of jumping to the start of the field.
func TestConvertThenCommit(t *testing.T) {
	const field = `role=textbox name="Interactive IME input"`
	app := e2e.Launch(t, e2e.App{
		Example:     "./examples/gfx/text",
		InputSource: typingSource(t, osdrive.Japanese),
	})
	app.Click(t, field)
	app.Press(t, selectAll())
	app.Type(t, "nihongo")
	app.Press(t, "space")
	converted := app.Query(t, field).Preedit
	if converted == nil || converted.Text == "" {
		t.Fatalf("space did not start a conversion: %+v", converted)
	}
	if len(converted.Targets) == 0 || !converted.CaretHidden {
		t.Errorf("selected clause should hide the caret: %+v", converted)
	}
	app.Press(t, "enter")
	accepted := app.Query(t, field).Preedit
	if accepted == nil || accepted.Text != converted.Text {
		t.Fatalf("first enter should accept %q and keep composing: %+v",
			converted.Text, accepted)
	}
	app.Press(t, "enter")
	got := app.Query(t, field)
	if got.Preedit != nil {
		t.Fatalf("enter did not commit the conversion, still composing %+v", got.Preedit)
	}
	if got.Value != converted.Text {
		t.Errorf("value: got %q, want %q", got.Value, converted.Text)
	}
	if want := len(converted.Text); got.Caret != want {
		t.Errorf("caret: got %d, want %d (after the committed text)", got.Caret, want)
	}
}
