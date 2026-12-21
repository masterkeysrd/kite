package main

import (
	"strings"
	"testing"

	"github.com/masterkeysrd/kite/core/dom/domtest"
	"github.com/masterkeysrd/kite/gfx/element"
	"github.com/masterkeysrd/kite/gfx/gfxtest"

	"github.com/masterkeysrd/kite/gfx/ui/uitest"
)

func TestProfileInputWidthsAndGlyphs(t *testing.T) {
	env := gfxtest.New(t, gfxtest.Config{
		Headless: gfxtest.WindowConfig{Width: 440, Height: 390},
	})
	uitest.Mount(t, env, App())
	frame := env.LastScene()
	for _, id := range []string{"name", "passphrase"} {
		t.Run(id, func(t *testing.T) {
			el := env.GetNodeByID(id)
			if el == nil {
				t.Fatal("missing input")
			}
			r, ok := el.GetBoundingClientRect()
			if !ok || r.Size.Width <= 300 {
				t.Errorf("input bounds = %+v, want full card content width (>300 px)", r)
			}
			for _, g := range frame.Glyphs {
				b := g.Bounds
				if b.Size.Width > 0 && b.Size.Height > 0 && b.Intersect(r) == b {
					return
				}
			}
			t.Error("no glyph painted inside input bounds")
		})
	}
}

func TestProfileValidation(t *testing.T) {
	env := gfxtest.New(t, gfxtest.Config{
		Headless: gfxtest.WindowConfig{Width: 440, Height: 390},
	})
	uitest.Mount(t, env, App())
	env.Play("Grace", "<Tab>", "<Tab>", "<Enter>")
	domtest.Expect(t, env.GetNodeByID("name")).ToHaveValue("Grace")
	domtest.Expect(t, env.GetNodeByID("feedback")).
		ToHaveExactTextContent("Use at least eight characters.")
	env.Play("<Shift+Tab>")
	domtest.Expect(t, env.GetNodeByID("passphrase")).ToBeFocused()
	env.Play("a test phrase")
	domtest.Expect(t, env.GetNodeByID("passphrase")).ToHaveValue("a test phrase")
	env.Play("<Tab>")
	domtest.Expect(t, env.GetNodeByID("save")).ToBeFocused()
	env.Play("<Enter>")
	domtest.Expect(t, env.GetNodeByID("feedback")).
		ToHaveExactTextContent("Profile saved for Grace.")
}

const accountWindowHeight = 800

func accountEnv(t *testing.T) *gfxtest.Environment {
	t.Helper()

	env := gfxtest.New(t, gfxtest.Config{
		Headless: gfxtest.WindowConfig{Width: formWindowWidth, Height: accountWindowHeight},
	})
	uitest.Mount(t, env, App())

	return env
}

func textOf(t *testing.T, env *gfxtest.Environment, id string) string {
	t.Helper()

	el := env.GetNodeByID(id)
	if el == nil {
		t.Fatalf("missing element %q", id)
	}

	return el.TextContent()
}

func wantContains(t *testing.T, env *gfxtest.Environment, id, part string) {
	t.Helper()

	if got := textOf(t, env, id); !strings.Contains(got, part) {
		t.Errorf("%s = %q, want it to contain %q", id, got, part)
	}
}

func press(env *gfxtest.Environment, id string) {
	env.User().Click(env.GetNodeByID(id))
	env.Flush()
}

func TestAccountUsernameValidityTransitions(t *testing.T) {
	env := accountEnv(t)

	wantContains(t, env, "account-state", "valueMissing=true")
	wantContains(t, env, "account-state", "valid=false")

	if got := textOf(t, env, "account-pseudo"); got != "Pseudo-state: :invalid" {
		t.Errorf("account-pseudo = %q, want :invalid before interaction", got)
	}

	if got := textOf(t, env, "account-message"); got == `ValidationMessage: ""` {
		t.Error("the empty required field has no validation message")
	}

	press(env, "account-check")

	want := "Last check: CheckValidity() = false (invalid events: 1)"
	if got := textOf(t, env, "account-last"); got != want {
		t.Errorf("account-last = %q, want %q", got, want)
	}

	field := domtest.ByID[*element.TextInputElement](t, env, "account-username")

	env.User().Type(field, "ab")
	env.Flush()
	wantContains(t, env, "account-state", "tooShort=true")

	env.User().Type(field, "c")
	env.Flush()
	wantContains(t, env, "account-state", "valid=true")

	if got := textOf(t, env, "account-pseudo"); got != "Pseudo-state: :valid" {
		t.Errorf("account-pseudo = %q, want :valid", got)
	}
}

func TestAccountEmailTypeMismatch(t *testing.T) {
	env := accountEnv(t)
	email := domtest.ByID[*element.TextInputElement](t, env, "account-email")

	if !email.Validity().ValueMissing {
		t.Error("the empty required e-mail field is not valueMissing")
	}

	env.User().Type(email, "not-an-email")
	env.Flush()

	if !email.Validity().TypeMismatch {
		t.Error("a value without @ is not a typeMismatch for type=email")
	}

	env.User().Type(email, "@example.com")
	env.Flush()

	if email.Validity().TypeMismatch {
		t.Error("an address was reported as a typeMismatch")
	}
}

func TestAccountReportValidityFocusesAndUserInvalid(t *testing.T) {
	env := accountEnv(t)
	field := domtest.ByID[*element.TextInputElement](t, env, "account-username")

	press(env, "account-report")

	if got := textOf(t, env, "account-pseudo"); got != "Pseudo-state: :invalid :user-invalid" {
		t.Errorf("account-pseudo = %q, want :invalid :user-invalid", got)
	}

	wantContains(t, env, "account-last", "ReportValidity() = false")

	if !env.Window.Document().IsElementFocused(field) {
		t.Error("ReportValidity did not focus the invalid field")
	}
}

func TestAccountCustomValidity(t *testing.T) {
	env := accountEnv(t)
	field := domtest.ByID[*element.TextInputElement](t, env, "account-username")

	env.User().Type(field, "abcd")
	env.Flush()
	wantContains(t, env, "account-state", "valid=true")

	press(env, "account-reserved")
	wantContains(t, env, "account-state", "customError=true")

	want := `ValidationMessage: "` + reservedNameMessage + `"`
	if got := textOf(t, env, "account-message"); got != want {
		t.Errorf("account-message = %q, want %q", got, want)
	}

	press(env, "account-reserved")
	wantContains(t, env, "account-state", "customError=false")

	if got := textOf(t, env, "account-pseudo"); got != "Pseudo-state: :valid" {
		t.Errorf("account-pseudo = %q, want :valid", got)
	}
}
