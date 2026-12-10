package main

import (
	"fmt"
	"slices"
	"time"

	"github.com/masterkeysrd/kite/core/animation"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/examples/gfx/demoutil"
	"github.com/masterkeysrd/kite/examples/gfx/internal/preview"
	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/element"
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/kitex"
)

const maxToasts = 4

// toastLifetime is how long a toast stays on screen before dismissing itself.
var toastLifetime = 4 * time.Second

// NotificationsStyle holds the styles of App.
type NotificationsStyle struct {
	Page, Card, Hint style.Style
}

var notificationsStyle = NotificationsStyle{
	Page: demoutil.PageStyle,
	Card: demoutil.PanelCardStyle.Height(style.Pct(100)),
	Hint: demoutil.MutedStyle.Width(style.Px(230)).Margin(4, 0, 16, 0),
}

// App is a notification demo that stacks self-dismissing toasts.
var App = kitex.FC("NotificationsApp", func(kitex.NoProps) kitex.Node {
	s := notificationsStyle
	current, dispatch := kitex.UseReducer(reduce, state{})
	marker := kitex.UseRef[*element.ViewElement](nil)

	toasts := current().Toasts

	notify := func(kind, title, message string) {
		dispatch(action{Add: &toast{Kind: kind, Title: title, Message: message}})
	}

	dismiss := func(id int) {
		dispatch(action{Dismiss: id})
	}

	clearAll := func() {
		dispatch(action{Clear: true})
	}

	return gfx.View.Style(s.Page,
		gfx.View.Style(s.Card,
			Header.Props(HeaderProps{Marker: marker}),
			gfx.View(gfx.ViewProps{ID: "count", Style: s.Hint},
				kitex.Textf(
					"%d on screen. Each one closes itself after %s.",
					len(toasts), toastLifetime,
				),
			),
			Actions.Props(ActionsProps{OnNotify: notify, OnClear: clearAll}),
		),
		ToastHost.Props(ToastHostProps{
			Anchor:    marker.Current,
			Toasts:    toasts,
			OnDismiss: dismiss,
		}),
	)
})

// HeaderStyle holds the styles of Header.
type HeaderStyle struct {
	Header, Marker, Eyebrow, Title style.Style
}

var headerStyle = HeaderStyle{
	Header: style.S().
		Display(style.DisplayFlex).
		JustifyContent(style.JustifyBetween).
		AlignItems(style.AlignStart),
	Marker:  style.S().Width(style.Px(1)).Height(style.Px(1)),
	Eyebrow: demoutil.EyebrowStyle,
	Title:   demoutil.TitleStyle,
}

// HeaderProps configures a Header.
type HeaderProps struct {
	Marker kitex.Ref[*element.ViewElement]
}

// Header shows the title and the marker the toasts are anchored to.
var Header = kitex.FC("Header", func(p HeaderProps) kitex.Node {
	s := headerStyle

	return gfx.View.Style(s.Header,
		gfx.View(gfx.ViewProps{},
			gfx.View.Style(s.Eyebrow,
				kitex.Text("INBOX   /   ALERTS"),
			),
			gfx.View.Style(s.Title,
				kitex.Text("Notifications"),
			),
		),
		gfx.View(gfx.ViewProps{ID: "toast-anchor", Ref: p.Marker, Style: s.Marker}),
	)
})

// ActionsStyle holds the styles of Actions.
type ActionsStyle struct {
	Actions, Action, Quiet style.Style
}

var actionsStyle = ActionsStyle{
	Actions: style.S().
		Display(style.DisplayFlex).
		FlexDirection(style.FlexColumn).
		RowGap(8).
		Width(style.Px(170)),
	Action: demoutil.PrimaryButtonStyle.
		Display(style.DisplayBlock).
		Width(style.Pct(100)),
	Quiet: demoutil.QuietButtonStyle.
		Display(style.DisplayBlock).
		Width(style.Pct(100)).
		Padding(8, 14),
}

// ActionsProps configures Actions.
type ActionsProps struct {
	OnNotify func(kind, title, message string)
	OnClear  func()
}

// Actions is the column of buttons that raise or clear notifications.
var Actions = kitex.FC("Actions", func(p ActionsProps) kitex.Node {
	s := actionsStyle

	notifySuccess := func() {
		p.OnNotify("success", "Changes saved", "Your profile is up to date.")
	}

	notifyWarning := func() {
		p.OnNotify("warning", "Storage almost full", "You have used 92% of your space.")
	}

	notifyError := func() {
		p.OnNotify("error", "Upload failed", "The connection was reset. Try again.")
	}

	return gfx.View.Style(s.Actions,
		gfx.Button(gfx.ButtonProps{
			ID:      "notify-success",
			Style:   s.Action,
			OnPress: notifySuccess,
		},
			kitex.Text("Save changes"),
		),
		gfx.Button(gfx.ButtonProps{
			ID:      "notify-warning",
			Style:   s.Action,
			OnPress: notifyWarning,
		},
			kitex.Text("Low storage"),
		),
		gfx.Button(gfx.ButtonProps{
			ID:      "notify-error",
			Style:   s.Action,
			OnPress: notifyError,
		},
			kitex.Text("Fail an upload"),
		),
		gfx.Button(gfx.ButtonProps{
			ID:      "clear",
			Style:   s.Quiet,
			OnPress: p.OnClear,
		},
			kitex.Text("Clear all"),
		),
	)
})

// ToastHostStyle holds the styles of ToastHost.
type ToastHostStyle struct {
	Stack style.Style
}

var toastHostStyle = ToastHostStyle{
	Stack: style.S().
		Display(style.DisplayFlex).
		FlexDirection(style.FlexColumn).
		RowGap(8).
		Width(style.Px(280)),
}

// ToastHostProps configures a ToastHost.
type ToastHostProps struct {
	Anchor    *element.ViewElement
	Toasts    []toast
	OnDismiss func(id int)
}

// ToastHost stacks the toasts in an overlay anchored next to the header.
var ToastHost = kitex.FC("ToastHost", func(p ToastHostProps) kitex.Node {
	s := toastHostStyle

	return kitex.If(len(p.Toasts) > 0 && p.Anchor != nil, func() kitex.Node {
		return gfx.Overlay(gfx.OverlayProps{
			ID:   "toasts",
			Role: "region",
			Config: element.OverlayConfig{
				Anchor:    p.Anchor,
				Placement: geom.PlacementLeft,
				ZIndex:    100,
			},
		},
			gfx.View.Style(s.Stack,
				kitex.Map(p.Toasts, func(t toast, _ int) kitex.Node {
					return Toast.Props(ToastProps{Toast: t, OnDismiss: p.OnDismiss})
				}),
			),
		)
	})
})

var closeHover = style.S().
	Color(demoutil.Ink).
	Media(demoutil.DarkQuery, style.S().Color(demoutil.DarkInk))

// ToastStyle holds the styles of Toast.
type ToastStyle struct {
	Toast, Accent, Body, Title, Message, Close style.Style
}

var toastStyle = ToastStyle{
	Toast: style.S().
		Display(style.DisplayFlex).
		AlignItems(style.AlignStretch).
		OverflowX(style.OverflowHidden).
		OverflowY(style.OverflowHidden).
		Background(style.RGBA(255, 255, 255, 240)).
		Border(style.BorderRounded(1, demoutil.Line, 10)).
		BoxShadow(style.BoxShadow{OffsetY: 6, Blur: 18, Color: style.RGBA(15, 23, 42, 32)}).
		BackdropFilter(style.BackdropBlur(10)).
		Media(demoutil.DarkQuery, style.S().
			Background(style.RGBA(24, 31, 46, 235)).
			Color(demoutil.DarkInk).
			Border(style.BorderRounded(1, demoutil.DarkLine, 10)).
			BoxShadow(style.BoxShadow{OffsetY: 8, Blur: 20, Color: style.RGBA(0, 0, 0, 110)})),

	Accent: style.S().
		Width(style.Px(5)).
		Border(style.BorderRounded(0, style.Transparent, 0)),

	Body: style.S().
		Flex(1, 1, style.Auto).
		Padding(10, 12),

	Title:   style.S().FontWeight(style.FontWeightBold),
	Message: demoutil.SubtitleStyle,

	Close: style.S().
		Padding(6, 10).
		Color(demoutil.Muted).
		FontSize(18).
		Border(style.BorderRounded(0, style.Transparent, 8)).
		FocusVisible(&demoutil.FocusRing).
		Hover(&closeHover),
}

// ToastProps configures a Toast.
type ToastProps struct {
	Toast     toast
	OnDismiss func(id int)
}

// Toast is a notification card that fades in and dismisses itself.
var Toast = kitex.FC("Toast", func(p ToastProps) kitex.Node {
	s := toastStyle
	root := kitex.UseRef[*element.ViewElement](nil)
	id := p.Toast.ID

	kitex.UseLayoutEffect(func() {
		el := root.Current
		if el == nil {
			return
		}
		hidden := style.S().Opacity(0)
		el.Style(el.RawStyle().Merge(hidden))
		el.Animate(
			hidden,
			style.S().Opacity(1),
			animation.Options{Duration: 180 * time.Millisecond},
		)
	}, id)
	kitex.UseTimeout(func() {
		p.OnDismiss(id)
	}, toastLifetime, id)

	accent := s.Accent.Background(kindColors[p.Toast.Kind])

	dismiss := func() {
		p.OnDismiss(id)
	}

	return gfx.View(gfx.ViewProps{
		ID:    fmt.Sprintf("toast-%d", id),
		Role:  "status",
		Ref:   root,
		Style: s.Toast,
	},
		gfx.View.Style(accent),
		gfx.View.Style(s.Body,
			gfx.View.Style(s.Title,
				kitex.Text(p.Toast.Title),
			),
			gfx.View.Style(s.Message,
				kitex.Text(p.Toast.Message),
			),
		),
		gfx.Button(gfx.ButtonProps{
			ID:              fmt.Sprintf("toast-%d-close", id),
			AccessibleLabel: "Dismiss notification",
			Style:           s.Close,
			OnPress:         dismiss,
		},
			kitex.Text("×"),
		),
	)
})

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

var kindColors = map[string]style.Color{
	"success": demoutil.Success,
	"warning": demoutil.Warning,
	"error":   demoutil.Danger,
}

func reduce(s state, a action) state {
	switch {
	case a.Clear:
		return state{Next: s.Next}
	case a.Add != nil:
		t := *a.Add
		t.ID = s.Next
		toasts := append(slices.Clone(s.Toasts), t)
		if len(toasts) > maxToasts {
			toasts = toasts[len(toasts)-maxToasts:]
		}
		return state{Next: s.Next + 1, Toasts: toasts}
	default:
		kept := slices.DeleteFunc(slices.Clone(s.Toasts), func(t toast) bool {
			return t.ID == a.Dismiss
		})
		return state{Next: s.Next, Toasts: kept}
	}
}

func main() {
	preview.Run("Notifications", 600, 380, App())
}
