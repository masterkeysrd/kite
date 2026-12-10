package main

import (
	"github.com/masterkeysrd/kite/examples/gfx/demoutil"
	"github.com/masterkeysrd/kite/examples/gfx/internal/preview"
	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/kites"
	"github.com/masterkeysrd/kite/kitex"
)

// App hosts the session counter on a shared store.
var App = kitex.FC("App", func(kitex.NoProps) kitex.Node {
	store := kitex.UseMemo(func() *kites.Store[session] {
		return kites.Create(session{Count: 3})
	})

	return SessionCounter.Props(store)
})

// SessionCounterStyle holds the styles of SessionCounter.
type SessionCounterStyle struct {
	Page style.Style
}

var sessionCounterStyle = SessionCounterStyle{
	Page: demoutil.PageStyle,
}

// SessionCounter renders a session card driven by a store.
var SessionCounter = kitex.FC("SessionCounter", func(store *kites.Store[session]) kitex.Node {
	s := sessionCounterStyle
	state := store.Use()

	increment := func() {
		store.Set(func(cur session) session {
			cur.Count++
			return cur
		})
	}

	toggle := func() {
		store.Set(func(cur session) session {
			cur.Dark = !cur.Dark
			return cur
		})
	}

	return gfx.View.Style(s.Page,
		SessionCard.Props(state,
			ActionButton.Props(ActionButtonProps{
				ID:      "increment",
				Label:   "Log session",
				OnPress: increment,
			}),
			ActionButton.Props(ActionButtonProps{
				ID:      "theme",
				Label:   "Switch theme",
				OnPress: toggle,
			}),
		),
	)
})

// SessionCardStyle holds the styles of SessionCard.
type SessionCardStyle struct {
	Card, Dark, Eyebrow, Title, Count, Actions style.Style
}

var sessionCardStyle = SessionCardStyle{
	Card: demoutil.PanelCardStyle,

	Dark: demoutil.PanelCardStyle.
		Background(demoutil.DarkSubtleBg).
		Border(style.BorderRounded(1, demoutil.SidebarBorder, 12)).
		Color(demoutil.DarkInk).
		BoxShadow(style.BoxShadow{OffsetY: 4, Blur: 16, Color: style.RGBA(0, 0, 0, 90)}),

	Eyebrow: demoutil.EyebrowStyle,
	Title:   demoutil.TitleStyle,

	Count: style.S().
		FontFamily("monospace").
		FontSize(50),

	Actions: style.S().
		Display(style.DisplayFlex).
		ColumnGap(10),
}

// SessionCard shows the session count with the given action buttons.
var SessionCard = kitex.FCC("SessionCard", func(p session, actions ...kitex.Node) kitex.Node {
	s := sessionCardStyle
	card := s.Card
	if p.Dark {
		card = s.Dark
	}

	return gfx.View.Style(card,
		gfx.View.Style(s.Eyebrow,
			kitex.Text("FIELD NOTES   /   STUDIO 01"),
		),
		gfx.View.Style(s.Title,
			kitex.Text("Focus sessions"),
		),
		gfx.View(gfx.ViewProps{ID: "count", Style: s.Count},
			kitex.Textf("%02d", p.Count),
		),
		gfx.View.Style(s.Actions,
			kitex.Fragment(actions...),
		),
	)
})

// ActionButtonStyle holds the styles of ActionButton.
type ActionButtonStyle struct {
	Button style.Style
}

var actionButtonStyle = ActionButtonStyle{
	Button: demoutil.PrimaryButtonStyle,
}

// ActionButtonProps configures an ActionButton.
type ActionButtonProps struct {
	ID      string
	Label   string
	OnPress func()
}

// ActionButton is the primary button used for session actions.
var ActionButton = kitex.FC("ActionButton", func(p ActionButtonProps) kitex.Node {
	s := actionButtonStyle

	return gfx.Button(gfx.ButtonProps{
		ID:      p.ID,
		Style:   s.Button,
		OnPress: p.OnPress,
	},
		kitex.Text(p.Label),
	)
})

type session struct {
	Count int
	Dark  bool
}

func main() {
	preview.Run("Focus sessions", 460, 260, App())
}
