package domtest

import "testing"

func TestSelector(t *testing.T) {
	for _, tc := range []struct {
		q    string
		want selector
	}{
		{`role=textbox name="IME input"`, selector{"role", "textbox", "IME input"}},
		{`role=button`, selector{"role", "button", ""}},
		{`id=ime-input`, selector{"id", "ime-input", ""}},
		{`text="a \"b\""`, selector{"text", `a "b"`, ""}},
		{`label=Name`, selector{"label", "Name", ""}},
		{``, selector{}}, {`role=`, selector{}}, {`text="broken`, selector{}},
		{`id=x name=y`, selector{}}, {`name=x`, selector{}}, {`role=x name=`, selector{}},
	} {
		got, err := parseSelector(tc.q)
		if got != tc.want || (err != nil) != (tc.want == selector{}) {
			t.Errorf("%q: got %+v, %v; want %+v", tc.q, got, err, tc.want)
		}
	}
}
