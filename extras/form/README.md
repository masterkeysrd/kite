# 📝 Form

Form provides a high-level form state and validation engine for Kitex applications. It is inspired by React Hook Form and provides strongly-typed form management, automatic mapping from raw DOM map data to Go structs, and asynchronous submission handling.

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

### 2. Initialize the hook

Inside a Kitex functional component, initialize the form using `form.Use`:

```go
package main

import (
	"fmt"

	"github.com/masterkeysrd/kite/extras/form"
	"github.com/masterkeysrd/kite/extras/kitex"
	"github.com/masterkeysrd/kite/style"
)

var MyForm = kitex.FC("MyForm", func(_ kitex.NoProps) kitex.Node {
	formAPI := form.Use(form.Options[UserForm]{
		InitialValues: UserForm{Name: "Default User", Age: 18},
		Validate: func(values UserForm) map[string]string {
			errors := make(map[string]string)
			if len(values.Name) < 3 {
				errors["name"] = "Name must be at least 3 characters"
			}
			return errors
		},
	})

	onSubmit := func(values UserForm) error {
		// Handle API request or state update here
		fmt.Printf("Submitting: %+v\n", values)
		return nil // returning an error populates the "root" error
	}

	state := formAPI.State()

	// ... Render your UI ...
```

### 3. Connect to the UI

Use `kitex.Form` or manually wire form elements to the `HandleSubmit` function:

```go
	return kitex.Form(kitex.FormProps{
		OnSubmit: formAPI.HandleSubmit(onSubmit),
	},
		kitex.Box.Style(
			style.S().Margin(0, 0, 1, 0),
			kitex.Input(kitex.InputProps{
				Name:  "name",
				Value: state.Values.Name,
			}),
			kitex.If(state.Errors["name"] != "", func() kitex.Node {
				return kitex.Span.Style(style.S().Foreground(style.Hex("#f87171")), kitex.Text(state.Errors["name"]))
			}),
		),
		
		kitex.Box.Style(
			style.S().Margin(0, 0, 1, 0),
			kitex.Checkbox(kitex.CheckboxProps{
				Name:    "is_active",
				Checked: state.Values.IsActive,
			}),
		),

		kitex.Button(kitex.ButtonProps{
			Type:     "submit",
			Disabled: state.IsSubmitting,
		}, kitex.IfElse(state.IsSubmitting, kitex.Text("Saving..."), kitex.Text("Save"))),

		kitex.If(state.Errors["root"] != "", func() kitex.Node {
			return kitex.Text(state.Errors["root"])
		}),
	)
})
```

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
