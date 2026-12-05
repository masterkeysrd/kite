package main

import (
	"fmt"
	"time"

	"github.com/masterkeysrd/kite/core/animation"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/examples/gfx/internal/preview"
	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/element"
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/kitex"
)

const maxToasts = 4

// toastLifetime is how long a toast stays on screen before dismissing itself.
var toastLifetime = 4 * time.Second

type Styles struct {
	Page, Card, Header, Marker, Eyebrow, Title style.Style
	Hint, Actions, Action, Quiet               style.Style
	Stack, Toast, Accent, Body, ToastTitle     style.Style
	ToastMessage, Close                        style.Style
}

var (
	teal       = style.Hex("#116f73")
	actionHov  = style.S().Background(style.Hex("#0a5559"))
	quietHov   = style.S().Background(style.Hex("#edf3f5"))
	focusRing  = style.S().Outline(style.Outline{Width: 2, Offset: 1, Color: style.Hex("#f1ae58")})
	closeHover = style.S().Color(style.Hex("#111827"))
)

var styles = Styles{
	Page: style.S().
		Width(style.Percent(100)).
		Height(style.Percent(100)).
		Padding(style.EdgesAll(28)).
		Background(style.Hex("#edf3f5")),

	Card: style.S().
		Height(style.Percent(100)).
		Padding(style.EdgesAll(20)).
		Background(style.Hex("#ffffff")).
		Border(style.BorderRounded(1, style.Hex("#c9d9df"), 14)).
		BoxShadow(style.BoxShadow{OffsetY: 5, Blur: 14, Color: style.RGBA(23, 52, 64, 36)}),

	Header: style.S().
		Display(style.DisplayFlex).
		JustifyContent(style.JustifyBetween).
		AlignItems(style.AlignStart),

	Marker:  style.S().Width(style.Px(1)).Height(style.Px(1)),
	Eyebrow: style.S().FontSize(12).FontWeight(style.FontWeightBold),
	Title:   style.S().FontSize(28).FontWeight(style.FontWeightBold),
	Hint:    style.S().Color(style.Hex("#486670")).Width(style.Px(230)).Margin(style.EdgesTRBL(4, 0, 16, 0)),

	Actions: style.S().
		Display(style.DisplayFlex).
		FlexDirection(style.FlexColumn).
		Gap(style.Gap{Row: 8}).
		Width(style.Px(170)),

	Action: style.S().
		Display(style.DisplayBlock).
		Width(style.Percent(100)).
		Background(teal).
		Color(style.Hex("#ffffff")).
		Border(style.BorderRounded(1, teal, 7)).
		Padding(style.EdgesXY(14, 8)).
		FocusVisible(&focusRing).
		Hover(&actionHov),

	Quiet: style.S().
		Display(style.DisplayBlock).
		Width(style.Percent(100)).
		Border(style.BorderRounded(1, style.Hex("#aaaaaa"), 7)).
		Padding(style.EdgesXY(14, 8)).
		FocusVisible(&focusRing).
		Hover(&quietHov),

	Stack: style.S().
		Display(style.DisplayFlex).
		FlexDirection(style.FlexColumn).
		Gap(style.Gap{Row: 8}).
		Width(style.Px(280)),

	Toast: style.S().
		Display(style.DisplayFlex).
		AlignItems(style.AlignStretch).
		OverflowX(style.OverflowHidden).
		OverflowY(style.OverflowHidden).
		Background(style.Hex("#ffffff")).
		Border(style.BorderRounded(1, style.Hex("#c9d9df"), 10)).
		BoxShadow(style.BoxShadow{OffsetY: 6, Blur: 18, Color: style.RGBA(23, 52, 64, 64)}),

	Accent:       style.S().Width(style.Px(5)).Border(style.BorderRounded(0, style.Transparent, 0)),
	Body:         style.S().Flex(style.FlexItem{Grow: 1, Shrink: 1, Basis: style.Auto()}).Padding(style.EdgesXY(12, 10)),
	ToastTitle:   style.S().FontWeight(style.FontWeightBold),
	ToastMessage: style.S().FontSize(13).Color(style.Hex("#486670")),

	Close: style.S().
		Padding(style.EdgesXY(10, 6)).
		Color(style.Hex("#7c9099")).
		FontSize(18).
		Border(style.BorderRounded(0, style.Transparent, 8)).
		FocusVisible(&focusRing).
		Hover(&closeHover),
}

type toast struct {
	ID      int
	Kind    string
	Title   string
	Message string
}

type state struct {
	Next   int
	Toasts []toast
}

type action struct {
	Add     *toast
	Dismiss int
	Clear   bool
}

func reduce(s state, a action) state {
	switch {
	case a.Clear:
		return state{Next: s.Next}
	case a.Add != nil:
		t := *a.Add
		t.ID = s.Next
		toasts := append(append([]toast{}, s.Toasts...), t)
		if len(toasts) > maxToasts {
			toasts = toasts[len(toasts)-maxToasts:]
		}
		return state{Next: s.Next + 1, Toasts: toasts}
	default:
		kept := make([]toast, 0, len(s.Toasts))
		for _, t := range s.Toasts {
			if t.ID != a.Dismiss {
				kept = append(kept, t)
			}
		}
		return state{Next: s.Next, Toasts: kept}
	}
}

var kindColors = map[string]style.Color{
	"success": style.Hex("#1b8a5a"),
	"warning": style.Hex("#c77d0a"),
	"error":   style.Hex("#c0392b"),
}

type ToastProps struct {
	Toast     toast
	OnDismiss func(id int)
}

var Toast = kitex.FC("Toast", func(p ToastProps) kitex.Node {
	root := kitex.UseRef[*element.ViewElement](nil)
	id := p.Toast.ID

	kitex.UseLayoutEffect(func() {
		el := root.Current
		if el == nil {
			return
		}
		hidden := style.S().Opacity(0)
		el.Style(el.RawStyle().Merge(hidden))
		el.Animate(hidden, style.S().Opacity(1), animation.Options{Duration: 180 * time.Millisecond})
	}, id)
	kitex.UseTimeout(func() { p.OnDismiss(id) }, toastLifetime, id)

	return gfx.View(gfx.ViewProps{
		ID:    fmt.Sprintf("toast-%d", id),
		Role:  "status",
		Ref:   root,
		Style: styles.Toast,
	},
		gfx.View(gfx.ViewProps{Style: styles.Accent.Background(kindColors[p.Toast.Kind])}),
		gfx.View(gfx.ViewProps{Style: styles.Body},
			gfx.View(gfx.ViewProps{Style: styles.ToastTitle}, kitex.Text(p.Toast.Title)),
			gfx.View(gfx.ViewProps{Style: styles.ToastMessage}, kitex.Text(p.Toast.Message)),
		),
		gfx.Button(gfx.ButtonProps{
			ID:              fmt.Sprintf("toast-%d-close", id),
			AccessibleLabel: "Dismiss notification",
			Style:           styles.Close,
			OnPress:         func() { p.OnDismiss(id) },
		}, kitex.Text("×")),
	)
})

type ToastHostProps struct {
	Anchor    *element.ViewElement
	Toasts    []toast
	OnDismiss func(id int)
}

var ToastHost = kitex.FC("ToastHost", func(p ToastHostProps) kitex.Node {
	if len(p.Toasts) == 0 || p.Anchor == nil {
		return nil
	}
	cards := make([]kitex.Node, len(p.Toasts))
	for i, t := range p.Toasts {
		cards[i] = Toast.Props(ToastProps{Toast: t, OnDismiss: p.OnDismiss})
	}
	return gfx.Overlay(gfx.OverlayProps{
		ID:   "toasts",
		Role: "region",
		Config: element.OverlayConfig{
			Anchor:    p.Anchor,
			Placement: geom.PlacementLeft,
			ZIndex:    100,
		},
	}, gfx.View(gfx.ViewProps{Style: styles.Stack}, cards...))
})

var App = kitex.FC("NotificationsApp", func(kitex.NoProps) kitex.Node {
	current, dispatch := kitex.UseReducer(reduce, state{})
	marker := kitex.UseRef[*element.ViewElement](nil)
	toasts := current().Toasts

	notify := func(kind, title, message string) func() {
		return func() { dispatch(action{Add: &toast{Kind: kind, Title: title, Message: message}}) }
	}
	dismiss := func(id int) { dispatch(action{Dismiss: id}) }

	return gfx.View(gfx.ViewProps{Style: styles.Page},
		gfx.View(gfx.ViewProps{Style: styles.Card},
			gfx.View(gfx.ViewProps{Style: styles.Header},
				gfx.View(gfx.ViewProps{},
					gfx.View(gfx.ViewProps{Style: styles.Eyebrow}, kitex.Text("INBOX   /   ALERTS")),
					gfx.View(gfx.ViewProps{Style: styles.Title}, kitex.Text("Notifications")),
				),
				gfx.View(gfx.ViewProps{ID: "toast-anchor", Ref: marker, Style: styles.Marker}),
			),
			gfx.View(gfx.ViewProps{ID: "count", Style: styles.Hint},
				kitex.Textf("%d on screen. Each one closes itself after %s.", len(toasts), toastLifetime),
			),
			gfx.View(gfx.ViewProps{Style: styles.Actions},
				gfx.Button(gfx.ButtonProps{ID: "notify-success", Style: styles.Action,
					OnPress: notify("success", "Changes saved", "Your profile is up to date."),
				}, kitex.Text("Save changes")),
				gfx.Button(gfx.ButtonProps{ID: "notify-warning", Style: styles.Action,
					OnPress: notify("warning", "Storage almost full", "You have used 92% of your space."),
				}, kitex.Text("Low storage")),
				gfx.Button(gfx.ButtonProps{ID: "notify-error", Style: styles.Action,
					OnPress: notify("error", "Upload failed", "The connection was reset. Try again."),
				}, kitex.Text("Fail an upload")),
				gfx.Button(gfx.ButtonProps{ID: "clear", Style: styles.Quiet,
					OnPress: func() { dispatch(action{Clear: true}) },
				}, kitex.Text("Clear all")),
			),
		),
		ToastHost.Props(ToastHostProps{Anchor: marker.Current, Toasts: toasts, OnDismiss: dismiss}),
	)
})

func main() {
	preview.Run("Notifications", 600, 380, App())
}
