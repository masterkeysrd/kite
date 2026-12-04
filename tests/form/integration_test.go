package form_test

import (
	"context"
	"testing"
	"time"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/ports/tui"
	"github.com/masterkeysrd/kite/ports/tui/element"
	"github.com/masterkeysrd/kite/ports/tui/tuitest"
	"github.com/masterkeysrd/kite/x/form"
)

type TestData struct {
	Name     string `json:"name"`
	Age      int    `json:"age"`
	IsActive bool   `json:"is_active"`
}

func TestFormModesAndReset(t *testing.T) {
	modes := []form.ValidationMode{
		form.ValidateOnSubmit,
		form.ValidateOnChange,
		form.ValidateOnBlur,
	}
	for _, mode := range modes {
		var api form.API[TestData]
		comp := kitex.FC("form", func(kitex.NoProps) kitex.Node {
			api = form.Use(form.Options[TestData]{
				Mode:          mode,
				InitialValues: TestData{Name: "initial"},
				Validate: func(TestData) map[string]string {
					return map[string]string{"name": "invalid"}
				},
			})
			return tui.Form(
				tui.FormProps{Ref: api.Ref},
				tui.Input(tui.InputProps{Name: "name", Value: "initial"}),
			)
		})
		h := tuitest.Render(t, comp())
		f := api.Ref.Current
		inp := f.FirstChild().EventTarget().(*element.InputElement)
		inp.SetValue("edited")
		inp.DispatchEvent(event.NewChange("edited"))
		s := api.State()
		wantValid := mode != form.ValidateOnChange
		if !s.IsDirty || s.Values.Name != "edited" || s.IsValid != wantValid {
			t.Fatalf("mode %d after edit: %+v", mode, s)
		}
		inp.DispatchEvent(event.NewBaseEvent(event.EventFocusOut, inp, true))
		s = api.State()
		if !s.Touched["name"] || s.IsValid != (mode == form.ValidateOnSubmit) {
			t.Fatalf("mode %d after blur: %+v", mode, s)
		}
		api.HandleSubmit(nil)(f.Values())
		if api.State().SubmitCount != 1 {
			t.Fatal("invalid attempt not counted")
		}
		api.SetError("root", "failed")
		api.ClearErrors("name")
		if api.State().IsValid || len(api.State().Errors) != 1 {
			t.Fatal(api.State())
		}
		api.ClearErrors()
		if !api.State().IsValid {
			t.Fatal(api.State())
		}
		api.Reset(TestData{Name: "override"})
		h.Flush()
		if inp.Value() != "override" || api.State().Values.Name != "override" {
			t.Fatal(api.State())
		}
		f.Reset()
		s = api.State()
		if s.IsDirty || s.SubmitCount != 0 || s.IsSubmitting || len(s.Touched) != 0 {
			t.Fatalf("after reset: %+v", s)
		}
		if s.Values.Name != "initial" || inp.Value() != "initial" {
			t.Fatal(s)
		}
		h.Unmount()
	}
}

func TestAsyncSubmitReset_MainThreadSafe(t *testing.T) {
	var api form.API[TestData]
	done := make(chan struct{})

	comp := kitex.FC("asyncReset", func(kitex.NoProps) kitex.Node {
		f := form.Use(form.Options[TestData]{InitialValues: TestData{Name: ""}})
		api = f
		return tui.Form(
			tui.FormProps{
				Ref: f.Ref,
				OnSubmit: f.HandleSubmitAsync(func(_ context.Context, _ TestData) error {
					f.Reset()
					close(done)
					return nil
				}),
			},
			tui.Input(tui.InputProps{Name: "name"}),
		)
	})

	h := tuitest.Render(t, comp())
	defer h.Unmount()

	f := api.Ref.Current
	inp := f.FirstChild().EventTarget().(*element.InputElement)
	inp.SetValue("typed")
	f.Submit()

	// Flush on the main thread while async worker runs and calls api.Reset().
	h.Flush()

	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for async submit")
	}

	tuitest.Eventually(t, func() bool {
		h.Flush()
		return inp.Value() == "" && !api.State().IsSubmitting
	}, 2*time.Second)
}

func TestReset_UnselectedRadioAndNilBoolPointer(t *testing.T) {
	type Prefs struct {
		Plan   string
		Notify *bool
	}

	var api form.API[Prefs]
	comp := kitex.FC("prefs", func(kitex.NoProps) kitex.Node {
		api = form.Use(form.Options[Prefs]{})
		return tui.Form(
			tui.FormProps{Ref: api.Ref},
			tui.RadioGroup(
				tui.RadioGroupProps{},
				tui.Radio(tui.RadioProps{Name: "plan", Value: "free"}),
				tui.Radio(tui.RadioProps{Name: "plan", Value: "pro"}),
			),
			tui.Checkbox(tui.CheckboxProps{Name: "notify", Checked: true}),
		)
	})

	h := tuitest.Render(t, comp())
	defer h.Unmount()

	f := api.Ref.Current
	rg := f.FirstChild().EventTarget().(*element.RadioGroupElement)
	cb := f.LastChild().EventTarget().(*element.CheckboxElement)
	if rg.Value() != "" || !cb.Checked() {
		t.Fatalf("unexpected initial state: rg=%q cb=%v", rg.Value(), cb.Checked())
	}

	api.Reset(Prefs{Plan: "pro", Notify: nil})
	h.Flush()

	if rg.Value() != "pro" {
		t.Fatalf("radio group value after Reset = %q, want %q", rg.Value(), "pro")
	}
	if cb.Checked() {
		t.Fatal("checkbox should be unchecked after Reset with nil *bool")
	}
}
