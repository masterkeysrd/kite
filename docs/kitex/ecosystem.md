---
title: Kitex ecosystem
description: Choose a store, query cache, router, form hook, or component playground.
---

# Add only what your component needs

## Kites: shared application state

Use a store when unrelated components need the same value. Create it outside render, subscribe by calling `Use` inside the component, and update it from a handler:

```go
var visits = kites.Create(0)

var badge = kitex.FC("Visits", func(_ kitex.NoProps) kitex.Node {
    count := visits.Use()
    return kitex.Button(kitex.ButtonProps{
        OnPress: func() {
            visits.Set(func(previous int) int { return previous + 1 })
        },
    }, kitex.Textf("Visits: %d", count))
})
```

## Wind: data with a lifecycle

Create one `wind.NewClient()` for the desired cache lifetime and close it at shutdown. Wrap consumers with `wind.Provider(wind.ProviderProps{Client: client}, child)`. In a component, adapt a loader with signature `func(context.Context, string) (string, error)`:

```go
result := wind.Use("build-status", promise.WrapWithProps(loadStatus))
switch {
case result.IsError:
    return kitex.Textf("Could not load status: %v", result.Error)
case result.IsLoading:
    return kitex.Text("Loading status…")
default:
    return kitex.Text(result.Data)
}
```

Use `wind.UseStream` instead for a continuing source. A `wind.Stream[E, S]` combines initial state, a `Source` iterator, and a reducer; `wind.Latest` keeps just the newest event. Use `wind.UseMutation` for a write initiated by a user. Call the result's `Mutate(value)` from the handler and use `IsPending` to prevent duplicate submissions.

## Flight: a stack of screens

```go
screens := flight.Stack(flight.StackProps{
    InitialRoute: "inbox",
    RenderRoute: func(route flight.Route) kitex.Node {
        return kitex.Textf("Screen: %v", route)
    },
})
```

Inside a screen, get the navigator with `flight.UseNavigation()`. Call `Push` to open a detail screen and `Pop` to go back; use `Replace` when the current screen should not remain in history.

## Form: validate typed values

In a component, describe validation in terms of your Go type. An empty error map means validation succeeded:

```go
type Profile struct {
    Name string `form:"name"`
}

profile := form.Use(form.Options[Profile]{
    Validate: func(p Profile) map[string]string {
        if p.Name == "" {
            return map[string]string{"name": "Enter a name"}
        }
        return nil
    },
})
```

Bind `profile.HandleSubmit(save)` to form submission, where `save` accepts a `Profile` and returns an error. Read `profile.State().Errors` to show feedback next to the named control.

## Stage: try a component in isolation

A scene renders a component with a chosen set of inputs. Controls let you change those inputs without modifying the application that normally owns them:

```go
playground := stage.New()
playground.Register("Status", []stage.Scene{
    {
        Name: "Editable label",
        Render: func(c *stage.Context) kitex.Node {
            return kitex.Text(c.Text("Label", "Ready"))
        },
    },
})
playground.Run()
```
