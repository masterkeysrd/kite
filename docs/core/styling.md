---
title: Styling
description: Compose sparse styles and respond to interaction and terminal size.
---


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

## Preferred color scheme

`ColorScheme` is the host’s background preference, not a palette. Supply a base style that works when the preference is unknown. A dark or light rule matches only that preference, and every constraint in a chained query must match:

```go
panel := style.S().
    Media(style.Query().ColorScheme(style.ColorSchemeDark), darkPanel).
    Media(style.Query().ColorScheme(style.ColorSchemeLight).MinWidth(80), wideLightPanel)
```

The terminal backend reads `COLORFGBG` as an initial hint (`15;0` means dark; `0;15` means light). On interactive terminals it also queries the background with OSC 11 at startup and on resume. A reply can update the hint. In a browser, Kite uses `matchMedia("(prefers-color-scheme: dark)")` and listens for changes. If detection is unavailable, the scheme stays `style.ColorSchemeUnknown`; Kite does not guess a theme. `NO_COLOR` affects terminal color output, independently of this preference.

Media styles update automatically. For component logic, `kitex.UseColorScheme()` returns the current scheme and re-renders on changes. Imperative code can read `doc.Terminal().Window().ColorScheme()` and listen for `event.EventColorSchemeChange` on the document. In headless tests, use `env.SetColorScheme(...)` followed by `env.Flush()`.
