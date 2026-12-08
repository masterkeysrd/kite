package main

import (
	"github.com/masterkeysrd/kite/examples/gfx/demoutil"
	"github.com/masterkeysrd/kite/examples/gfx/internal/preview"
	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/kites"
	"github.com/masterkeysrd/kite/kitex"
)

type Styles struct {
	Page      style.Style
	Card      style.Style
	DarkCard  style.Style
	Eyebrow   style.Style
	Title     style.Style
	Count     style.Style
	ActionRow style.Style
	Action    style.Style
}

var styles = Styles{
	Page: demoutil.PageStyle,

	Card: demoutil.PanelCardStyle,

	DarkCard: demoutil.PanelCardStyle.
		Background(demoutil.DarkSubtleBg).
		Border(style.BorderRounded(1, demoutil.SidebarBorder, 12)).
		Color(demoutil.DarkInk).
		BoxShadow(style.BoxShadow{OffsetY: 4, Blur: 16, Color: style.RGBA(0, 0, 0, 90)}),

	Eyebrow: demoutil.EyebrowStyle,

	Title: demoutil.TitleStyle,

	Count: style.S().
		FontFamily("monospace").
		FontSize(50),

	ActionRow: style.S().
		Display(style.DisplayFlex).
		ColumnGap(10),

	Action: demoutil.PrimaryButtonStyle,
}

type session struct {
	Count int
	Dark  bool
}

type ActionButtonProps struct {
	ID      string
	Label   string
	OnPress func()
}

var ActionButton = kitex.FC("ActionButton", func(p ActionButtonProps) kitex.Node {
	return gfx.Button(gfx.ButtonProps{
		ID:      p.ID,
		Style:   styles.Action,
		OnPress: p.OnPress,
	}, kitex.Text(p.Label))
})

var SessionCard = kitex.FCC("SessionCard", func(s session, actions ...kitex.Node) kitex.Node {
	cardStyle := styles.Card
	if s.Dark {
		cardStyle = styles.DarkCard
	}
	return gfx.View(gfx.ViewProps{Style: cardStyle},
		gfx.View(gfx.ViewProps{Style: styles.Eyebrow},
			kitex.Text("FIELD NOTES   /   STUDIO 01"),
		),
		gfx.View(gfx.ViewProps{Style: styles.Title},
			kitex.Text("Focus sessions"),
		),
		gfx.View(gfx.ViewProps{ID: "count", Style: styles.Count},
			kitex.Textf("%02d", s.Count),
		),
		gfx.View(gfx.ViewProps{Style: styles.ActionRow}, actions...),
	)
})

var SessionCounter = kitex.FC("SessionCounter", func(store *kites.Store[session]) kitex.Node {
	state := store.Use()

	increment := func() {
		store.Set(func(s session) session {
			s.Count++
			return s
		})
	}
	toggle := func() {
		store.Set(func(s session) session {
			s.Dark = !s.Dark
			return s
		})
	}

	return gfx.View(gfx.ViewProps{Style: styles.Page},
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

var App = kitex.FC("App", func(kitex.NoProps) kitex.Node {
	store := kitex.UseMemo(func() *kites.Store[session] {
		return kites.Create(session{Count: 3})
	})
	return SessionCounter.Props(store)
})

func main() {
	preview.Run("Focus sessions", 460, 260, App())
}
