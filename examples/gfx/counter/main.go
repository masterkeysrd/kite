package main

import (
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

var lightCard = style.S().
	Padding(style.EdgesAll(20)).
	Background(style.Hex("#ffffff")).
	Border(style.BorderRounded(1, style.Hex("#c9d9df"), 14)).
	BoxShadow(style.BoxShadow{
		OffsetY: 5,
		Blur:    14,
		Color:   style.RGBA(23, 52, 64, 36),
	})

var (
	actionAccent = style.Hex("#116f73")
	actionHover  = style.S().Background(style.Hex("#0a5559"))
	actionFocus  = style.S().Outline(style.Outline{Width: 2, Offset: 1, Color: style.Hex("#f1ae58")})
)

var styles = Styles{
	Page: style.S().
		Width(style.Percent(100)).
		Height(style.Percent(100)).
		Padding(style.EdgesAll(28)).
		Background(style.Hex("#edf3f5")),

	Card: lightCard,

	DarkCard: lightCard.
		Background(style.Hex("#142e37")).
		Color(style.Hex("#ecf5f6")),

	Eyebrow: style.S().
		FontSize(12).
		FontWeight(style.FontWeightBold),

	Title: style.S().
		FontSize(28).
		FontWeight(style.FontWeightBold),

	Count: style.S().
		FontFamily("monospace").
		FontSize(50),

	ActionRow: style.S().
		Display(style.DisplayFlex).
		Gap(style.Gap{Column: 10}),

	Action: style.S().
		Background(actionAccent).
		Color(style.Hex("#ffffff")).
		Border(style.BorderRounded(1, actionAccent, 7)).
		Padding(style.EdgesXY(14, 8)).
		FocusVisible(&actionFocus).
		Hover(&actionHover),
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
