# 📝 Form

Form provides a high-level form state and validation engine for Kitex applications. It is inspired by React Hook Form and provides strongly-typed form management, automatic mapping from raw DOM map data to Go structs, and asynchronous submission handling. Form is port-neutral: the state, validation and submission logic are identical on the Terminal and GFX ports. Terminal can submit a `term.Form`; GFX drives controlled `gfx.TextInput` fields.

```go
type UserForm struct {
	Name string `form:"name"`
	Age  int    `form:"age"`
}

func validate(values UserForm) map[string]string {
	errors := make(map[string]string)
	if len(values.Name) < 3 {
		errors["name"] = "Name must be at least 3 characters"
	}
	return errors
}

// Inside a kitex.FC: api := form.Use(form.Options[UserForm]{Validate: validate})
```

## ✨ Features

- 🔒 **Strongly typed**: manage form state with Go structs; `form`, `json` tags or field names map UI fields, and text values convert to numbers and booleans.
- ⚡ **Reactive state** built on `kitex.UseState`.
- 🛡️ **Validation engine** with synchronous rules; the validation mode controls when errors appear.
- 🚦 **Submission state**: `IsSubmitting` is tracked automatically, with `SubmitAsync` for cancellable async saves.
- 🧩 **Manual errors** with `SetError`.

## 🛠 API Reference

### `form.Use(Options[T]) API[T]`

Initializes the form hook with configuration options and returns the API interface.

### `Options[T]`

- **`InitialValues T`**: The starting values of the form struct.
- **`Validate func(T) map[string]string`**: A callback executed before submission. Should return a map of field names to error messages. Return an empty map or `nil` if there are no errors.

### `API[T]`

- **`State() State[T]`**: Returns the current snapshot of the form.
- **`HandleSubmit(onSubmit func(T) error) func(map[string]any)`**: Wraps a submit handler and returns a DOM event handler that parses raw form values into struct `T`, validates them, and invokes `onSubmit`. Use it with `term.Form`.
- **`SetField(name string, value any)`** and **`SetValue(values T)`**: Controlled fields (GFX): update one field or replace the typed value.
- **`Touch(name string)`**: Marks a field as touched when focus leaves it.
- **`Submit()`**, **`SubmitValues(values T)`** and **`SubmitAsync(func(ctx, T) error)`**: Validate and submit the current or an explicit value, with duplicate-submit guard and cancellation on reset or unmount.
- **`SetError(key string, message string)`**: Manually set an error for a given field key. An empty message clears it.

### `State[T]`

- **`Values T`**: The current fully parsed values.
- **`Errors map[string]string`**: Current validation or manual errors.
- **`IsSubmitting bool`**: `true` while the `onSubmit` function is executing.
- **`IsValid bool`**: `true` if `Errors` map is empty.

## Examples

- [`examples/term/form`](../examples/term/form/): `term.Form` with `HandleSubmit` (`go run ./examples/term/form`).
- [`examples/gfx/form_demo`](../examples/gfx/form_demo/): profile editor with controlled `gfx.TextInput` fields (`go run ./examples/gfx/form_demo`).

## Learn more

- [Form guide](../docs/ecosystem/form.md)
- [Ecosystem overview](../docs/ecosystem/index.md)
- [Kitex hooks](../docs/kitex/hooks.md)
