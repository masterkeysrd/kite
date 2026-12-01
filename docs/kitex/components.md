---
title: Components
description: Define Kitex components, reconcile keyed children, and manage root lifetime.
---

# Render from props

`kitex.FC` declares a component that receives props. Use `kitex.FCC` for a container whose render function also takes `children ...kitex.Node`. Pass `kitex.NoProps` as the props type for a component that needs none. Call `comp()` for zero-value props or `comp.Props(p)` to provide them; containers additionally accept child nodes.

```go
type RowProps struct {
    Key   string
    Label string
}

var row = kitex.FC("Row", func(p RowProps) kitex.Node {
    return kitex.Textf("• %s", p.Label)
})

func taskList(tasks []RowProps) kitex.Node {
    return kitex.Map(tasks, func(task RowProps, _ int) kitex.Node {
        return row.Props(task)
    })
}
```

Give each row a stable, unique `Key` tied to the data, not its current index. This lets a row keep its local state when siblings move. Kitex automatically skips eligible renders when props compare equal. A component's own state or context can still trigger a render; non-empty passed children bypass props-only memoization.

## Root ownership

`kitex.CreateRoot(eng)` mounts a container and registers cleanup on engine stop. Call `root.Render(node)` to reconcile and `root.Container()` to access the DOM container. `root.Render(nil)` clears the tree but permits a later render. `root.Unmount()` permanently closes this `*kitex.Root` without removing its container.

To render inside an existing element, use `kitex.CreateRootIn(container)` and unmount it yourself. The lower-level pair is `kitex.Render(node, container)` and `kitex.Unmount(container)`.

## Refs versus state

`kitex.UseRef(initial)` retains a `Current` value across component renders; writing it does not schedule a render. Use refs to hold a DOM handle or the latest callback. `kitex.CreateRef[T]()` creates a ref outside the hook lifecycle; keep the same ref rather than recreating it every render. For values that determine visible output, use [state](./hooks.md).
