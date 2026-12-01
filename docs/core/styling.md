---
title: Styling
description: Compose sparse styles and respond to interaction and terminal size.
---

# Compose a style

Start with `style.S()`. Builders return a **new value**; assign the result or pass it directly to an element. Properties use `Optional[T]` internally: missing and explicitly set to zero are different. Setting `Bold(false)` can override inherited boldness; omitting `Bold` does not.

```go
base := style.S().
    Padding(0, 1).
    Foreground(style.RGB(220, 230, 240)).
    Border(style.RoundedBorder())

save := element.Button("Save").Style(base.
    Hover(style.S().Bold(true)).
    Focus(style.S().Border(style.DoubleBorder())).
    Active(style.S().Reverse(true)).
    Disabled(style.S().Foreground(style.Hex("#777777"))))
```

## Which value wins?

The resolver starts with **inherited** properties, then applies **element defaults**, **author styles**, and finally **UA intrinsic styles**. Intrinsic means required for the control to function: author styles can change how an input looks but cannot override its required clipping behavior.

Use `When(condition, otherStyle)` to merge a rule based on application data. Use pseudo-states for interaction so a hover does not require rebuilding the button. Hover requires a backend reporting mouse motion.

## Colors, borders, and breakpoints

`RGB` and `RGBA` accept byte channels; `Hex` takes a string and `HexInt` takes an integer. Choose `SingleBorder()`, `RoundedBorder()`, or `DoubleBorder()` for visible outlines; `EmptyBorder()` gives you a starting point without visible edges.

Use media rules when the condition is terminal size rather than application state. This column becomes a row when at least 80 cells are available across the viewport:

```go
wide := style.MediaQuery{}.MinWidth(80)
layout := style.S().
    Display(style.DisplayFlex).
    FlexDirection(style.FlexColumn).
    Media(wide, style.S().FlexDirection(style.FlexRow))
```
