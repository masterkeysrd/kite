---
title: "Form: validate named controls as a Go struct"
---

`kitex.Form` collects named controls and sends `map[string]any` to its `OnSubmit` handler. Add `extras/form` when you want the rest of your program to accept a typed value instead. No per-keystroke state setter is required.

## Match controls to fields

```go
type Draft struct {
    Title string `form:"title"`
}

func check(d Draft) map[string]string {
    if strings.TrimSpace(d.Title) == "" {
        return map[string]string{"title": "Enter a title"}
    }
    return nil
}
```

Use exported fields and match control `Name` to the form tag. Validation returns field-keyed messages; an empty map or `nil` accepts the submission. A checkbox can populate a `bool` and a select can populate its option value.

## Wire decoding and submission once

In a component with an application callback `save func(Draft) error`:

```go
f := form.Use(form.Options[Draft]{
    InitialValues: Draft{Title: "Review notes"},
    Validate:      check,
})
s := f.State()
return kitex.Form(kitex.FormProps{Ref: f.Ref, OnSubmit: f.HandleSubmit(save)},
    kitex.Input(kitex.InputProps{Name: "title", Value: s.Values.Title}),
    kitex.Text(s.Errors["title"]),
    kitex.Button(kitex.ButtonProps{
        Type: "submit", Disabled: s.IsSubmitting,
    }, kitex.Text("Save")),
    kitex.Text(s.Errors["root"]),
)
```

`Options[T].InitialValues` seeds hook state; supply the matching props if the controls should show those defaults. `HandleSubmit` decodes the submitted data into a new value, runs validation, and calls `save` only if decoding and validation succeed. It doesn't merge absent controls into the initial struct.

## Show the right kind of error

`State[T]` holds `Values`, `Errors`, `IsValid`, and `IsSubmitting`. Use a field key for something the user can fix in a control. Decoding failures and errors returned by `save` appear under `"root"`. Set a manual error with `f.SetError("title", "Already taken")`; pass an empty message to clear that key.

Attach `Ref: f.Ref` to `kitex.FormProps` to track edits (`IsDirty`) and fields that have lost focus (`Touched`, keyed by control name). Set `Options.Mode` to `form.ValidateOnChange` to validate while editing or `form.ValidateOnBlur` to show errors for touched fields. The default, `form.ValidateOnSubmit`, validates only on submission. `SubmitCount` includes invalid attempts.

`f.ClearErrors("title")` clears one field; `f.ClearErrors()` clears all errors. `f.Reset()` restores `InitialValues`; `f.Reset(draft)` uses the supplied draft instead. Both clear errors, touched fields, dirty state, and the submission counter. With the ref attached, reset also updates the existing controls without remounting them. Without the ref, submission, error handling, and state reset still work.

For remote writes, pass `f.HandleSubmitAsync(func(ctx context.Context, d Draft) error { return save(ctx, d) })` as `OnSubmit`. Decoding and validation happen before the worker starts. `IsSubmitting` stays true while the callback runs; duplicate submissions are ignored. A returned error appears under `"root"`. Resetting or unmounting cancels `ctx`; pass it to the underlying operation.

[Build the validated Add Task form →](../../website/src/content/docs/learn/tutorial-task-manager.mdx#step-3-add-tasks-with-a-validated-form)
