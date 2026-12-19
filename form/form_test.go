package form_test

import (
	"context"
	"errors"
	"maps"
	"strings"
	"testing"
	"time"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	internaldom "github.com/masterkeysrd/kite/internal/dom"

	"github.com/masterkeysrd/kite/form"
	"github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/kitex/kitextest"
)

type TestData struct {
	Name     string `json:"name"`
	Age      int    `json:"age"`
	IsActive bool   `json:"is_active"`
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
			h := kitextest.Render(t, component())
			if err := api.SetField("name", ""); err != nil {
				t.Fatal(err)
			}
			h.Flush()
			state := api.State()
			if len(state.Errors) != tc.changeErrors {
				t.Fatalf("after change: got errors %v, want %d errors", state.Errors, tc.changeErrors)
			}
			if !state.IsDirty {
				t.Fatal("form is not dirty after name change")
			}
			if state.Values.Age != initial.Age {
				t.Fatalf("age after name change = %d, want %d", state.Values.Age, initial.Age)
			}

			api.Touch("name")
			h.Flush()
			state = api.State()
			if len(state.Errors) != tc.blurErrors {
				t.Fatalf("after blur: got errors %v, want %d errors", state.Errors, tc.blurErrors)
			}
			if !state.Touched["name"] {
				t.Fatal("name is not touched after blur")
			}

			api.Submit()
			state = api.State()
			if state.SubmitCount != 1 {
				t.Fatalf("submit count after invalid submit = %d, want 1", state.SubmitCount)
			}
			if state.IsValid {
				t.Fatal("invalid submission marked valid")
			}
			if len(state.Errors) != 2 {
				t.Fatalf("after invalid submit: got errors %v, want 2 errors", state.Errors)
			}

			valid := profile{Name: "ready", Age: 18}
			api.SubmitValues(valid)
			state = api.State()
			if state.Values != valid {
				t.Fatalf("submitted values = %+v, want %+v", state.Values, valid)
			}
			if !state.IsValid {
				t.Fatalf("valid submission rejected: %v", state.Errors)
			}
			if state.SubmitCount != 2 {
				t.Fatalf("submit count after valid submit = %d, want 2", state.SubmitCount)
			}

			api.Reset()
			h.Flush()
			state = api.State()
			if state.Values != initial {
				t.Fatalf("values after reset = %+v, want %+v", state.Values, initial)
			}
			if state.IsDirty {
				t.Fatal("form is dirty after reset")
			}
			if !state.IsValid {
				t.Fatalf("form is invalid after reset: %v", state.Errors)
			}
			if state.SubmitCount != 0 {
				t.Fatalf("submit count after reset = %d, want 0", state.SubmitCount)
			}
			if len(state.Touched) != 0 {
				t.Fatalf("touched fields after reset = %v, want none", state.Touched)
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
	h := kitextest.Render(t, c())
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
	if got := <-started; got != value {
		t.Fatalf("pending submission values = %+v, want %+v", got, value)
	}
	if !api.State().IsSubmitting {
		t.Fatal("form is not submitting while callback waits for release")
	}

	close(release)
	eventually(t, func() bool {
		return !api.State().IsSubmitting
	}, time.Second)
	h.Flush()
	state := api.State()
	if state.IsValid {
		t.Fatal("failed submission marked valid")
	}
	if got := state.Errors["root"]; got != "save failed" {
		t.Fatalf("root error after failed submission = %q, want %q", got, "save failed")
	}
}

func TestAsyncSubmitLifecycle(t *testing.T) {
	var api form.API[TestData]
	comp := kitex.FC("async", func(kitex.NoProps) kitex.Node {
		api = form.Use(form.Options[TestData]{})
		return kitex.Empty()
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
	state := api.State()
	if !state.IsSubmitting {
		t.Fatal("form stopped submitting before release")
	}
	if state.SubmitCount != 1 {
		t.Fatalf("submit count after duplicate submit = %d, want 1", state.SubmitCount)
	}

	close(release)
	eventually(t, func() bool {
		return !api.State().IsSubmitting
	}, time.Second)
	if got := api.State().Errors["root"]; got != "failed" {
		t.Fatalf("root error after release = %q, want %q", got, "failed")
	}

	submit = api.HandleSubmitAsync(func(ctx context.Context, _ TestData) error {
		started <- ctx
		<-ctx.Done()
		return ctx.Err()
	})
	submit(nil)
	ctx := <-started
	api.Reset()
	if ctx.Err() == nil {
		t.Fatal("reset did not cancel the submission context")
	}
	if api.State().IsSubmitting {
		t.Fatal("form is still submitting after reset")
	}

	submit(nil)
	ctx = <-started
	h.Root.Unmount()
	select {
	case <-ctx.Done():
	case <-time.After(time.Second):
		t.Fatal("unmount did not cancel")
	}
}

func TestFormHook(t *testing.T) {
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
		return kitex.Empty()
	})

	// Initial render
	node := myComp()
	h := kitextest.Render(t, node)

	// Verify initial state
	state := formAPI.State()
	checkField(t, "initial name", state.Values.Name, "Default")
	checkField(t, "initial age", state.Values.Age, 18)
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
	h.Flush()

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
	h.Flush()

	state = formAPI.State()
	if state.IsSubmitting {
		t.Errorf("expected IsSubmitting to be false after sync completion")
	}
	if !onSubmitCalled {
		t.Errorf("expected OnSubmit to be called")
	}
	checkField(t, "submitted name", submittedValues.Name, "John")
	checkField(t, "submitted age", submittedValues.Age, 30)
	checkField(t, "submitted is_active", submittedValues.IsActive, true)

	// 3. Test SetError
	formAPI.SetError("manual", "Something went wrong")
	h.Flush()
	state = formAPI.State()
	if state.IsValid {
		t.Errorf("expected IsValid false after SetError")
	}
	if state.Errors["manual"] != "Something went wrong" {
		t.Errorf("expected manual error")
	}

	formAPI.SetError("manual", "")
	h.Flush()
	state = formAPI.State()
	if !state.IsValid {
		t.Errorf("expected IsValid true after clearing manual error")
	}
}

func TestFormSubmitError(t *testing.T) {
	var formAPI form.API[TestData]

	myComp := kitex.FC("TestComp", func(_ kitex.NoProps) kitex.Node {
		formAPI = form.Use(form.Options[TestData]{})
		return kitex.Empty()
	})

	node := myComp()
	_ = kitextest.Render(t, node)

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

func checkField[T comparable](t *testing.T, field string, got, want T) {
	t.Helper()
	if got != want {
		t.Errorf("%s = %#v, want %#v", field, got, want)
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

	checkField(t, "FormTagged", out.FormTagged, "alice")
	checkField(t, "JSONTagged", out.JSONTagged, "Alice")
	checkField(t, "Untagged", out.Untagged, "exact")
	checkField(t, "CaseFold", out.CaseFold, "folded")

	checkField(t, "Ignored", out.Ignored, "")
	checkField(t, "JSONSkip", out.JSONSkip, "")
	checkField(t, "unexported", out.unexported, "")

	checkField(t, "Flag", out.Flag, true)
	checkField(t, "Count", out.Count, -42)
	checkField(t, "SmallInt", out.SmallInt, 127)
	checkField(t, "Unsigned", out.Unsigned, 9001)
	checkField(t, "Score", out.Score, 3.5)
	checkField(t, "Precise", out.Precise, 99.25)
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
	checkField(t, "Count", out.Count, 7)
	checkField(t, "Enabled", out.Enabled, true)
	checkField(t, "tag count", len(out.Tags), 3)
	checkField(t, "Ratio", out.Ratio, 42)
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

func eventually(t *testing.T, check func() bool, timeout time.Duration) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for !check() {
		if time.Now().After(deadline) {
			t.Fatal("timed out waiting for form state")
		}
		time.Sleep(time.Millisecond)
	}
}

type memoryForm struct {
	internaldom.ElementStorage
	values map[string]any
}

var _ dom.FormElement = (*memoryForm)(nil)
var _ internaldom.ElementStorage = (*memoryForm)(nil)

func (f *memoryForm) Values() map[string]any {
	return maps.Clone(f.values)
}

func (f *memoryForm) SetValues(values map[string]any) {
	f.values = maps.Clone(values)
}

func (f *memoryForm) Submit() {
	internaldom.NewDispatcher().Dispatch(
		event.NewSubmitEvent(f.Values()),
		[]event.EventTarget{f},
	)
}

func (f *memoryForm) Reset() {
	e := &formReset{BaseEvent: event.New(event.EventReset, event.Init{Bubbles: true})}
	internaldom.NewDispatcher().Dispatch(e, []event.EventTarget{f})
	if !e.DefaultPrevented() {
		clear(f.values)
		if e.after != nil {
			e.after()
		}
	}
}

type formReset struct {
	*event.BaseEvent
	after func()
}

func (e *formReset) AfterReset(fn func()) { e.after = fn }

type nameControl struct {
	internaldom.ElementStorage
	form *memoryForm
}

var _ dom.FormControl = (*nameControl)(nil)

func (*nameControl) Name() string { return "name" }
func (c *nameControl) Value() any { return c.form.values[c.Name()] }

func TestFormRefChangeBlurAndReset(t *testing.T) {
	doc := internaldom.NewDocument()
	node := &memoryForm{}
	node.ElementStorage = internaldom.NewElement(doc, "form", node)
	input := &nameControl{form: node}
	input.ElementStorage = internaldom.NewElement(doc, "input", input)
	doc.AppendChild(node)
	node.AppendChild(input)
	var api form.API[profile]
	app := kitex.FC("FormEvents", func(kitex.NoProps) kitex.Node {
		api = form.Use(form.Options[profile]{Mode: form.ValidateOnBlur, Validate: validateProfile})
		api.Ref.Current = node
		return kitex.Empty()
	})
	h := kitextest.Render(t, app())
	path := []event.EventTarget{doc, node, input}
	dispatcher := internaldom.NewDispatcher()
	node.SetValues(map[string]any{"name": "Ada", "age": 12})
	dispatcher.Dispatch(event.NewChange("Ada"), path)
	h.Flush()
	if state := api.State(); state.Values != (profile{Name: "Ada", Age: 12}) || !state.IsDirty || len(state.Errors) != 0 || state.Touched["name"] {
		t.Fatalf("after change: %+v", state)
	}
	dispatcher.Dispatch(event.NewFocusEvent(event.EventFocusOut, nil), path)
	h.Flush()
	if state := api.State(); !state.Touched["name"] || state.Errors["name"] != "" {
		t.Fatalf("after blur: %+v", state)
	}
	node.Reset()
	h.Flush()
	if state := api.State(); len(node.Values()) != 0 || state.Values != (profile{}) || state.IsDirty || len(state.Touched) != 0 {
		t.Fatalf("after reset: form=%v state=%+v", node.Values(), state)
	}
}

func TestResetSynchronizesOptionalFormRef(t *testing.T) {
	node := &memoryForm{values: map[string]any{"name": "before"}}
	node.ElementStorage = internaldom.NewElement(internaldom.NewDocument(), "form", node)
	var api form.API[TestData]
	app := kitex.FC("FormRef", func(kitex.NoProps) kitex.Node {
		api = form.Use(form.Options[TestData]{})
		api.Ref.Current = node
		return kitex.Empty()
	})
	h := kitextest.Render(t, app())
	api.Reset(TestData{Name: "after"})
	h.Flush()
	if got := node.Values()["name"]; got != "after" {
		t.Fatalf("form name after reset = %v, want after", got)
	}
}
