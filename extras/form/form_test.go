package form_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/element"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/extras/form"
	"github.com/masterkeysrd/kite/extras/kitex"
	"github.com/masterkeysrd/kite/extras/kitex/kitextest"
	"github.com/masterkeysrd/kite/testenv"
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
			return kitex.Form(
				kitex.FormProps{Ref: api.Ref},
				kitex.Input(kitex.InputProps{Name: "name", Value: "initial"}),
			)
		})
		h := kitextest.Render(t, comp())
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

type profile struct {
	Name string `form:"name"`
	Age  int    `form:"age"`
}

func validateProfile(v profile) map[string]string {
	errs := map[string]string{}
	if v.Name == "" {
		errs["name"] = "required"
	}
	if v.Age < 18 {
		errs["age"] = "too young"
	}
	return errs
}

func TestControlledValidationModes(t *testing.T) {
	for _, tc := range []struct {
		name                     string
		mode                     form.ValidationMode
		changeErrors, blurErrors int
	}{
		{"submit", form.ValidateOnSubmit, 0, 0},
		{"blur", form.ValidateOnBlur, 0, 1},
		{"change", form.ValidateOnChange, 2, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var api form.API[profile]
			initial := profile{Name: "initial", Age: 12}
			component := kitex.FC("Profile", func(kitex.NoProps) kitex.Node {
				api = form.Use(form.Options[profile]{
					InitialValues: initial,
					Mode:          tc.mode,
					Validate:      validateProfile,
				})
				return kitex.Empty()
			})
			h := kitextest.RenderWithHost(t, component())
			if err := api.SetField("name", ""); err != nil {
				t.Fatal(err)
			}
			h.Flush()
			s := api.State()
			if len(s.Errors) != tc.changeErrors || !s.IsDirty || s.Values.Age != 12 {
				t.Fatalf("after change: %+v", s)
			}
			api.Touch("name")
			h.Flush()
			s = api.State()
			if len(s.Errors) != tc.blurErrors || !s.Touched["name"] {
				t.Fatalf("after blur: %+v", s)
			}
			api.Submit()
			s = api.State()
			if s.SubmitCount != 1 || s.IsValid || len(s.Errors) != 2 {
				t.Fatalf("after invalid submit: %+v", s)
			}
			valid := profile{Name: "ready", Age: 18}
			api.SubmitValues(valid)
			s = api.State()
			if s.Values != valid || !s.IsValid || s.SubmitCount != 2 {
				t.Fatalf("after valid submit: %+v", s)
			}
			api.Reset()
			h.Flush()
			s = api.State()
			if s.Values != initial || s.IsDirty || !s.IsValid {
				t.Fatalf("after reset: %+v", s)
			}
			if s.SubmitCount != 0 || len(s.Touched) != 0 {
				t.Fatalf("after reset: %+v", s)
			}
		})
	}
}

func TestControlledAsyncSubmission(t *testing.T) {
	var api form.API[profile]
	c := kitex.FC("Profile", func(kitex.NoProps) kitex.Node {
		api = form.Use(form.Options[profile]{})
		return kitex.Empty()
	})
	h := kitextest.RenderWithHost(t, c())
	value := profile{Name: "Ada", Age: 30}
	api.SetValue(value)
	started := make(chan profile, 1)
	release := make(chan struct{})
	api.SubmitAsync(func(ctx context.Context, v profile) error {
		started <- v
		select {
		case <-release:
			return errors.New("save failed")
		case <-ctx.Done():
			return ctx.Err()
		}
	})
	if v := <-started; v != value || !api.State().IsSubmitting {
		t.Fatalf("pending submission: values=%+v, state=%+v", v, api.State())
	}
	close(release)
	testenv.Eventually(t, func() bool {
		return !api.State().IsSubmitting
	}, time.Second)
	h.Flush()
	if s := api.State(); s.IsValid || s.Errors["root"] != "save failed" {
		t.Fatalf("failed submission: %+v", s)
	}
}

func TestAsyncSubmitLifecycle(t *testing.T) {
	var api form.API[TestData]
	comp := kitex.FC("async", func(kitex.NoProps) kitex.Node {
		api = form.Use(form.Options[TestData]{})
		return kitex.Box(kitex.BoxProps{})
	})
	h := kitextest.Render(t, comp())
	started := make(chan context.Context, 2)
	release := make(chan struct{})
	submit := api.HandleSubmitAsync(func(ctx context.Context, _ TestData) error {
		started <- ctx
		select {
		case <-release:
		case <-ctx.Done():
		}
		return errors.New("failed")
	})
	submit(nil)
	<-started
	submit(nil)
	h.Flush()
	if s := api.State(); !s.IsSubmitting || s.SubmitCount != 1 {
		t.Fatal(s)
	}
	close(release)
	testenv.Eventually(t, func() bool {
		return !api.State().IsSubmitting
	}, time.Second)
	if api.State().Errors["root"] != "failed" {
		t.Fatal(api.State())
	}
	submit = api.HandleSubmitAsync(func(ctx context.Context, _ TestData) error {
		started <- ctx
		<-ctx.Done()
		return ctx.Err()
	})
	submit(nil)
	ctx := <-started
	api.Reset()
	if ctx.Err() == nil || api.State().IsSubmitting {
		t.Fatal("reset did not cancel")
	}
	submit(nil)
	ctx = <-started
	h.Unmount()
	select {
	case <-ctx.Done():
	case <-time.After(time.Second):
		t.Fatal("unmount did not cancel")
	}
}

func TestAsyncSubmitReset_MainThreadSafe(t *testing.T) {
	var api form.API[TestData]
	done := make(chan struct{})

	comp := kitex.FC("asyncReset", func(kitex.NoProps) kitex.Node {
		f := form.Use(form.Options[TestData]{InitialValues: TestData{Name: ""}})
		api = f
		return kitex.Form(
			kitex.FormProps{
				Ref: f.Ref,
				OnSubmit: f.HandleSubmitAsync(func(_ context.Context, _ TestData) error {
					f.Reset()
					close(done)
					return nil
				}),
			},
			kitex.Input(kitex.InputProps{Name: "name"}),
		)
	})

	h := kitextest.Render(t, comp())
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

	testenv.Eventually(t, func() bool {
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
		return kitex.Form(
			kitex.FormProps{Ref: api.Ref},
			kitex.RadioGroup(
				kitex.RadioGroupProps{},
				kitex.Radio(kitex.RadioProps{Name: "plan", Value: "free"}),
				kitex.Radio(kitex.RadioProps{Name: "plan", Value: "pro"}),
			),
			kitex.Checkbox(kitex.CheckboxProps{Name: "notify", Checked: true}),
		)
	})

	h := kitextest.Render(t, comp())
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

func TestFormHook(t *testing.T) {
	doc := dom.NewDocument()

	var formAPI form.API[TestData]
	var onSubmitCalled bool
	var submittedValues TestData

	onSubmit := func(d TestData) error {
		onSubmitCalled = true
		submittedValues = d
		return nil
	}

	myComp := kitex.FC("TestComp", func(_ kitex.NoProps) kitex.Node {
		formAPI = form.Use(form.Options[TestData]{
			InitialValues: TestData{Name: "Default", Age: 18},
			Validate: func(d TestData) map[string]string {
				errs := make(map[string]string)
				if len(d.Name) < 3 {
					errs["name"] = "Too short"
				}
				return errs
			},
		})
		return kitex.Box(kitex.BoxProps{})
	})

	// Initial render
	node := myComp()
	realNode := node.Instantiate(doc)

	// Verify initial state
	state := formAPI.State()
	if state.Values.Name != "Default" || state.Values.Age != 18 {
		t.Errorf("expected initial values, got %+v", state.Values)
	}
	if !state.IsValid {
		t.Errorf("expected initial state to be valid")
	}

	// 1. Test Validation Failure
	formAPI.HandleSubmit(onSubmit)(map[string]any{
		"name":      "Jo",
		"age":       25,
		"is_active": true,
	})
	// Trigger update to see changes
	node.Update(realNode, node)

	state = formAPI.State()
	if state.IsValid {
		t.Errorf("expected state to be invalid due to short name")
	}
	if state.Errors["name"] != "Too short" {
		t.Errorf("expected 'Too short' error, got %s", state.Errors["name"])
	}
	if onSubmitCalled {
		t.Errorf("OnSubmit should not be called when validation fails")
	}

	// 2. Test Successful Submission (Sync)
	onSubmitCalled = false
	formAPI.HandleSubmit(onSubmit)(map[string]any{
		"name":      "John",
		"age":       30,
		"is_active": true,
	})
	node.Update(realNode, node)

	state = formAPI.State()
	if state.IsSubmitting {
		t.Errorf("expected IsSubmitting to be false after sync completion")
	}
	if !onSubmitCalled {
		t.Errorf("expected OnSubmit to be called")
	}
	if submittedValues.Name != "John" || submittedValues.Age != 30 || !submittedValues.IsActive {
		t.Errorf("submitted values do not match: %+v", submittedValues)
	}

	// 3. Test SetError
	formAPI.SetError("manual", "Something went wrong")
	node.Update(realNode, node)
	state = formAPI.State()
	if state.IsValid {
		t.Errorf("expected IsValid false after SetError")
	}
	if state.Errors["manual"] != "Something went wrong" {
		t.Errorf("expected manual error")
	}

	formAPI.SetError("manual", "")
	node.Update(realNode, node)
	state = formAPI.State()
	if !state.IsValid {
		t.Errorf("expected IsValid true after clearing manual error")
	}
}

func TestFormSubmitError(t *testing.T) {
	doc := dom.NewDocument()
	var formAPI form.API[TestData]

	myComp := kitex.FC("TestComp", func(_ kitex.NoProps) kitex.Node {
		formAPI = form.Use(form.Options[TestData]{})
		return kitex.Box(kitex.BoxProps{})
	})

	node := myComp()
	_ = node.Instantiate(doc)

	onSubmit := func(d TestData) error {
		return errors.New("submission failed")
	}
	formAPI.HandleSubmit(onSubmit)(map[string]any{"name": "test"})

	state := formAPI.State()
	if state.Errors["root"] != "submission failed" {
		t.Errorf("expected root error, got %v", state.Errors["root"])
	}
	if state.IsValid {
		t.Errorf("expected IsValid false after submit error")
	}
}

func renderForm[T any](t *testing.T) form.API[T] {
	t.Helper()
	var api form.API[T]
	component := kitex.FC("Form", func(kitex.NoProps) kitex.Node {
		api = form.Use(form.Options[T]{})
		return kitex.Empty()
	})
	kitextest.Render(t, component())
	return api
}

func TestDecodeFormData_TagsAndConversions(t *testing.T) {
	type payload struct {
		FormTagged string `form:"user_handle,omitempty" json:"ignored_json"`
		JSONTagged string `json:"display_name,omitempty"`
		Ignored    string `form:"-"`
		JSONSkip   string `json:"-"`
		Untagged   string
		CaseFold   string
		Flag       bool    `form:"flag"`
		Count      int     `form:"count"`
		SmallInt   int8    `form:"small_int"`
		Unsigned   uint64  `form:"unsigned"`
		Score      float32 `form:"score"`
		Precise    float64 `form:"precise"`
		unexported string
	}

	api := renderForm[payload](t)
	api.HandleSubmit(nil)(map[string]any{
		"user_handle":  "alice",
		"display_name": "Alice",
		"Ignored":      "should-not-bind",
		"JSONSkip":     "should-not-bind",
		"Untagged":     "exact",
		"casefold":     "folded",
		"flag":         "true",
		"count":        "-42",
		"small_int":    "127",
		"unsigned":     "9001",
		"score":        "3.5",
		"precise":      "99.25",
		"unexported":   "secret",
	})
	state := api.State()
	if !state.IsValid {
		t.Fatalf("unexpected submission errors: %v", state.Errors)
	}
	out := state.Values

	if out.FormTagged != "alice" {
		t.Errorf("FormTagged = %q, want 'alice'", out.FormTagged)
	}
	if out.JSONTagged != "Alice" {
		t.Errorf("JSONTagged = %q, want 'Alice'", out.JSONTagged)
	}
	if out.Ignored != "" || out.JSONSkip != "" {
		t.Errorf("ignored fields were set: Ignored=%q JSONSkip=%q", out.Ignored, out.JSONSkip)
	}
	if out.Untagged != "exact" || out.CaseFold != "folded" {
		t.Errorf("untagged/casefold mismatch: Untagged=%q CaseFold=%q", out.Untagged, out.CaseFold)
	}
	if !out.Flag || out.Count != -42 || out.SmallInt != 127 || out.Unsigned != 9001 {
		t.Errorf("primitive conversion mismatch: %+v", out)
	}
	if out.Score != 3.5 || out.Precise != 99.25 {
		t.Errorf("float conversion mismatch: Score=%v Precise=%v", out.Score, out.Precise)
	}
	if out.unexported != "" {
		t.Errorf("expected unexported field to remain empty, got %q", out.unexported)
	}
}

func TestDecodeFormData_DirectAssignableValues(t *testing.T) {
	type direct struct {
		Count   int     `form:"count"`
		Enabled bool    `form:"enabled"`
		Tags    []int   `form:"tags"`
		Ratio   float64 `form:"ratio"`
	}

	api := renderForm[direct](t)
	api.HandleSubmit(nil)(map[string]any{
		"count":   7,
		"enabled": true,
		"tags":    []int{1, 2, 3},
		"ratio":   42,
	})
	state := api.State()
	if !state.IsValid {
		t.Fatalf("unexpected submission errors: %v", state.Errors)
	}
	out := state.Values
	if out.Count != 7 || !out.Enabled || len(out.Tags) != 3 || out.Ratio != 42 {
		t.Errorf("unexpected decoded values: %+v", out)
	}
}

func TestDecodeFormData_ErrorsAndHandleSubmit(t *testing.T) {
	type nums struct {
		Age      int     `form:"age"`
		Unsigned uint    `form:"unsigned"`
		Active   bool    `form:"active"`
		Score    float64 `form:"score"`
	}

	cases := []struct {
		name  string
		input map[string]any
		want  string
	}{
		{"invalid int", map[string]any{"age": "abc"}, "age"},
		{"invalid uint", map[string]any{"unsigned": "-5"}, "unsigned"},
		{"invalid bool", map[string]any{"active": "maybe"}, "active"},
		{"invalid float", map[string]any{"score": "nan-ish"}, "score"},
		{"incompatible type", map[string]any{"active": 123}, "active"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			api := renderForm[nums](t)
			api.HandleSubmit(func(nums) error {
				t.Fatal("submit callback ran after a conversion error")
				return nil
			})(tc.input)
			state := api.State()
			if state.IsValid || !strings.Contains(state.Errors["root"], tc.want) {
				t.Errorf("expected root error mentioning %q, got %+v", tc.want, state)
			}
		})
	}
}
