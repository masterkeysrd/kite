# 📝 Form

Form provides a high-level form state and validation engine for Kitex applications. It is inspired by React Hook Form and provides strongly-typed form management, automatic mapping from raw DOM map data to Go structs, and asynchronous submission handling. Form is port-neutral: the state, validation and submission logic are identical on the Terminal and GFX ports. Terminal can submit a `term.Form`; GFX drives controlled `gfx.TextInput` fields (see the next sections).

## ✨ Features

- 🔒 **Strongly Typed**: Manage form state using strongly-typed Go structs.
- ⚡ **Reactive State**: Integrates seamlessly with Kitex's VDOM using `kitex.UseState`.
- 🛡️ **Validation Engine**: Built-in support for synchronous validation rules.
- 🚦 **Submission State**: Automatically tracks `IsSubmitting` state during async operations.
- 🧩 **Manual Error Handling**: Set or clear arbitrary errors manually with `SetError`.

## Controlled fields (no form ref)

Read each control's value from `api.State().Values`. On change, call `api.SetField("name", value)` to update one field (using the same tags and conversions as DOM form data), or `api.SetValue(values)` to replace the typed value. Call `api.Touch("name")` when focus leaves that field. The configured validation mode controls when errors appear; blur validation shows errors only for touched fields and `root`.

`api.Submit()` validates the current state, and `api.SubmitValues(values)` validates an explicit typed value. To save asynchronously, call `api.SubmitAsync(func(ctx context.Context, values UserForm) error { ... })`. It uses the same validation, duplicate-submit guard, error reporting and cancellation on reset/unmount as `HandleSubmitAsync`. The existing `Ref`, `HandleSubmit` and `HandleSubmitAsync` APIs still accept DOM form data.

## 🚀 Getting Started

### 1. Define your form structure

Create a Go struct that represents your form data. You can use `form` tags (or fall back to `json` tags or field names) to map field names from the UI; string values from text inputs are automatically converted for numeric and boolean fields:

```go
type UserForm struct {
	Name     string `form:"name"`
	Age      int    `form:"age"`
	IsActive bool   `form:"is_active"`
}
```

Validation only sees the typed values, so it is the same on every port:

```go
// validate returns a map of field names to error messages.
func validate(values UserForm) map[string]string {
	errors := make(map[string]string)
	if len(values.Name) < 3 {
		errors["name"] = "Name must be at least 3 characters"
	}
	return errors
}
```

### 2. Initialize the hook and connect it to the UI

Inside a Kitex functional component, initialize the form with `form.Use` and render each port's controls from `api.State()`.

**Terminal.** Use `term.Form`, or manually wire form elements to the `HandleSubmit` function:

```go
package main

import (
	"fmt"

	"github.com/masterkeysrd/kite/form"
	"github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/term"
	"github.com/masterkeysrd/kite/term/style"
)

// MyFormStyle holds the styles of MyForm.
type MyFormStyle struct {
	Row, Error style.Style
}

var myFormStyle = MyFormStyle{
	Row:   style.S().Margin(0, 0, 1, 0),
	Error: style.S().Foreground(style.Hex("#f87171")),
}

// MyForm wires form elements to the HandleSubmit function.
var MyForm = kitex.FC("MyForm", func(_ kitex.NoProps) kitex.Node {
	s := myFormStyle
	api := form.Use(form.Options[UserForm]{
		InitialValues: UserForm{Name: "Default User", Age: 18},
		Validate:      validate,
	})
	state := api.State()

	save := func(values UserForm) error {
		// Handle API request or state update here
		fmt.Printf("Submitting: %+v\n", values)
		return nil // returning an error populates the "root" error
	}

	return term.Form(term.FormProps{OnSubmit: api.HandleSubmit(save)},
		term.Box.Style(s.Row,
			term.Input(term.InputProps{
				Name:  "name",
				Value: state.Values.Name,
			}),
			kitex.If(state.Errors["name"] != "", func() kitex.Node {
				return term.Span.Style(s.Error,
					kitex.Text(state.Errors["name"]),
				)
			}),
		),
		term.Box.Style(s.Row,
			term.Checkbox(term.CheckboxProps{
				Name:    "is_active",
				Checked: state.Values.IsActive,
			}),
		),
		term.Button(term.ButtonProps{
			Type:     "submit",
			Disabled: state.IsSubmitting,
		},
			kitex.IfElse(state.IsSubmitting, kitex.Text("Saving..."), kitex.Text("Save")),
		),
		kitex.If(state.Errors["root"] != "", func() kitex.Node {
			return kitex.Text(state.Errors["root"])
		}),
	)
})
```

**GFX.** There is no `<form>` wrapper: read each control from `state.Values`, update it with `SetField` and report blur with `Touch`. This sample reuses `UserForm` and `validate` from above:

```go
package main

import (
	"context"
	"fmt"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/form"
	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/kitex"
)

// MyFormStyle holds the styles of MyForm.
type MyFormStyle struct {
	Form, Error style.Style
}

var myFormStyle = MyFormStyle{
	Form:  style.S().Padding(16),
	Error: style.S().Color(style.Hex("#f87171")),
}

// MyForm drives controlled fields through the form API.
var MyForm = kitex.FC("MyForm", func(_ kitex.NoProps) kitex.Node {
	s := myFormStyle
	api := form.Use(form.Options[UserForm]{
		InitialValues: UserForm{Name: "Default User", Age: 18},
		Validate:      validate,
	})
	state := api.State()

	setName := func(value string) {
		api.SetField("name", value)
	}

	touchName := func(*event.FocusEvent) {
		api.Touch("name")
	}

	save := func() {
		api.SubmitAsync(func(ctx context.Context, values UserForm) error {
			fmt.Printf("Submitting: %+v\n", values)
			return nil
		})
	}

	label := "Save"
	if state.IsSubmitting {
		label = "Saving..."
	}

	return gfx.View.Style(s.Form,
		gfx.TextInput(gfx.TextInputProps{
			ID:              "name",
			Value:           state.Values.Name,
			AccessibleLabel: "Name",
			OnChange:        setName,
			OnBlur:          touchName,
		}),
		kitex.If(state.Errors["name"] != "", func() kitex.Node {
			return gfx.View.Style(s.Error,
				kitex.Text(state.Errors["name"]),
			)
		}),
		gfx.Button(gfx.ButtonProps{
			Disabled: state.IsSubmitting,
			OnPress:  save,
		},
			kitex.Text(label),
		),
		kitex.If(state.Errors["root"] != "", func() kitex.Node {
			return kitex.Text(state.Errors["root"])
		}),
	)
})
```

See the [profile editor example](../examples/gfx/form_demo/) for a complete GFX window.

## 🛠 API Reference

### `form.Use(Options[T]) API[T]`

Initializes the form hook with configuration options and returns the API interface.

### `Options[T]`

- **`InitialValues T`**: The starting values of the form struct.
- **`Validate func(T) map[string]string`**: A callback executed before submission. Should return a map of field names to error messages. Return an empty map or `nil` if there are no errors.

### `API[T]`

- **`State() State[T]`**: Returns the current snapshot of the form.
- **`HandleSubmit(onSubmit func(T) error) func(map[string]any)`**: Wraps a submit handler function and returns a DOM event handler that parses raw form values into struct `T`, validates them, and invokes `onSubmit`.
- **`SetError(key string, message string)`**: Manually set an error for a given field key. Passing an empty message `""` clears the error for that key.

### `State[T]`

- **`Values T`**: The current fully parsed values.
- **`Errors map[string]string`**: Current validation or manual errors.
- **`IsSubmitting bool`**: `true` while the `onSubmit` function is executing.
- **`IsValid bool`**: `true` if `Errors` map is empty.
