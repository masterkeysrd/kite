package demoutil

import (
	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/kitex"
)

// NavItem describes one entry in the Showcase sidebar navigation.
type NavItem struct {
	ID      string
	Label   string
	Title   string
	Summary string
}

// ShowcaseProps configures the shared sidebar-and-content Showcase component.
type ShowcaseProps struct {
	Brand        string
	Eyebrow      string
	Hint         string
	SidebarWidth float32
	Items        []NavItem
	ActiveID     string
	OnSelect     func(string)
	Title        string
	Summary      string
	HeaderExtra  kitex.Node
	// TransparentBg clears the shell's opaque page background (light and dark)
	// so the parent's tinted or transparent background shows through, and makes
	// the sidebar semi-translucent so the desktop softly shows through.
	TransparentBg bool
}

var (
	navLightHoverStyle = style.S().Background(NavLightHoverBg).Color(Ink)
	navDarkGlassHover  = style.S().Background(style.RGBA(255, 255, 255, 26)).Color(White)

	sidebarStyle = style.S().
			Display(style.DisplayFlex).
			FlexDirection(style.FlexColumn).
			Width(style.Px(200)).
			Height(style.Pct(100)).
			Padding(18, 16).
			Background(SidebarBg).
			Border(style.Border{Widths: style.Edges{Right: 1}, Color: SidebarBorder}).
			Color(SidebarText).
			Media(style.Q().Backdrop(), style.S().
				Background(TranslucentLightSidebarBg).
				Border(style.Border{Widths: style.Edges{Right: 1}, Color: style.RGBA(15, 23, 42, 26)}).
				Color(Slate)).
			Media(style.Q().Dark().Backdrop(), style.S().
				Background(TranslucentDarkSidebarBg).
				Border(style.Border{Widths: style.Edges{Right: 1}, Color: style.RGBA(255, 255, 255, 30)}).
				Color(DarkText)).
			Media(style.Q().Backdrop(style.BackdropSidebar), style.S().
				Background(style.Transparent)).
			Media(style.Q().Dark().Backdrop(style.BackdropSidebar), style.S().
				Background(style.Transparent))

	sideEyebrowStyle = style.S().
				FontSize(11).
				FontWeight(style.FontWeightBold).
				Color(Sky).
				Media(style.Q().Backdrop(), style.S().Color(Accent)).
				Media(style.Q().Dark().Backdrop(), style.S().Color(Sky))
	sideBrandStyle = style.S().
			FontSize(22).
			FontWeight(style.FontWeightBold).
			Color(White).
			MarginTop(2).
			Media(style.Q().Backdrop(), style.S().Color(Ink)).
			Media(style.Q().Dark().Backdrop(), style.S().Color(White))
	sideNavListStyle = style.S().
				MarginTop(20).
				Display(style.DisplayFlex).
				FlexDirection(style.FlexColumn).
				RowGap(4)
	sideNavBtn = style.S().
			Display(style.DisplayBlock).
			Width(style.Pct(100)).
			TextAlign(style.TextAlignLeft).
			Padding(9, 12).
			Border(style.BorderRounded(0, style.Transparent, 8)).
			FocusVisible(&FocusRing).
			Hover(&NavHoverStyle).
			Media(style.Q().Backdrop(), style.S().
				Color(Slate).
				Hover(&navLightHoverStyle)).
			Media(style.Q().Dark().Backdrop(), style.S().
				Color(DarkText).
				Hover(&navDarkGlassHover))
	sideNavActive = sideNavBtn.
			Background(NavActiveBg).
			Color(Sky).
			FontWeight(style.FontWeightSemiBold).
			Media(style.Q().Backdrop(), style.S().
				Background(NavLightActiveBg).
				Color(Accent)).
			Media(style.Q().Dark().Backdrop(), style.S().
				Background(style.RGBA(56, 189, 248, 46)).
				Color(style.Hex("#7dd3fc")))
	sideHintStyle = style.S().
			FontSize(12).
			Color(SidebarMuted).
			MarginTop(20).
			Media(style.Q().Backdrop(), style.S().Color(Slate)).
			Media(style.Q().Dark().Backdrop(), style.S().Color(DarkMuted))

	mainPaneStyle = style.S().
			Display(style.DisplayFlex).
			FlexDirection(style.FlexColumn).
			Flex(1, 1, style.Px(0)).
			MinWidth(style.Px(0)).
			Height(style.Pct(100)).
			Media(style.Q().Backdrop(style.BackdropSidebar), style.S().
				Background(PageBg)).
			Media(style.Q().Dark().Backdrop(style.BackdropSidebar), style.S().
				Background(DarkPageBg))

	topBarStyle = style.S().
			Display(style.DisplayFlex).
			JustifyContent(style.JustifyBetween).
			AlignItems(style.AlignCenter).
			Padding(20, 24, 14, 24)

	bodyAreaStyle = style.S().
			Display(style.DisplayFlex).
			FlexDirection(style.FlexColumn).
			RowGap(16).
			Flex(1, 1, style.Px(0)).
			Width(style.Pct(100)).
			MinWidth(style.Px(0)).
			Padding(0, 24, 20, 24).
			OverflowY(style.OverflowAuto).
			OverflowX(style.OverflowHidden)
)

// Showcase is the shared Kitex container component providing the sidebar
// navigation shell, top bar, and scrollable body area.
var Showcase = kitex.FCC("Showcase", func(p ShowcaseProps, body ...kitex.Node) kitex.Node {
	sbStyle := sidebarStyle
	if p.SidebarWidth > 0 {
		sbStyle = sbStyle.Width(style.Px(p.SidebarWidth))
	}
	pageStyle := ShellPageStyle
	if p.TransparentBg {
		pageStyle = pageStyle.
			Background(style.Transparent).
			Media(DarkQuery, style.S().Background(style.Transparent).Color(DarkInk))
		sbStyle = sbStyle.Background(style.RGBA(SidebarBg.R, SidebarBg.G, SidebarBg.B, 190))
	}
	eyebrow := p.Eyebrow
	if eyebrow == "" {
		eyebrow = "KITE  /  GFX"
	}

	navNodes := make([]kitex.Node, len(p.Items))
	for i, item := range p.Items {
		id := item.ID
		btnStyle := sideNavBtn
		if id == p.ActiveID {
			btnStyle = sideNavActive
		}
		navNodes[i] = gfx.Button(gfx.ButtonProps{
			Key:   id,
			ID:    "nav-" + id,
			Style: btnStyle,
			OnPress: func() {
				if p.OnSelect != nil {
					p.OnSelect(id)
				}
			},
		}, kitex.Text(item.Label))
	}

	return gfx.View(gfx.ViewProps{Style: pageStyle},
		gfx.View(gfx.ViewProps{Style: sbStyle},
			gfx.View(gfx.ViewProps{Style: sideEyebrowStyle}, kitex.Text(eyebrow)),
			gfx.View(gfx.ViewProps{Style: sideBrandStyle}, kitex.Text(p.Brand)),
			gfx.View(gfx.ViewProps{Style: sideNavListStyle}, navNodes...),
			kitex.If(p.Hint != "", func() kitex.Node {
				return gfx.View(gfx.ViewProps{Style: sideHintStyle}, kitex.Text(p.Hint))
			}),
		),
		gfx.View(gfx.ViewProps{Style: mainPaneStyle},
			gfx.View(gfx.ViewProps{Style: topBarStyle},
				gfx.View(gfx.ViewProps{},
					gfx.View(gfx.ViewProps{ID: "section-title", Style: HeadingStyle}, kitex.Text(p.Title)),
					kitex.If(p.Summary != "", func() kitex.Node {
						return gfx.View(gfx.ViewProps{Style: SubtitleStyle.MarginTop(2)}, kitex.Text(p.Summary))
					}),
				),
				p.HeaderExtra,
			),
			gfx.View(gfx.ViewProps{Style: bodyAreaStyle}, body...),
		),
	)
})

// SectionCardProps configures a SectionCard container component.
type SectionCardProps struct {
	Key      string
	ID       string
	Title    string
	Note     string
	Tag      string
	Controls kitex.Node
	Style    style.Style
}

// SectionCard renders a titled content card with an optional note, tag, or
// header control strip using CardStyle.
var SectionCard = kitex.FCC("SectionCard", func(p SectionCardProps, body ...kitex.Node) kitex.Node {
	cardS := CardStyle.Merge(p.Style)
	headerItems := []kitex.Node{
		gfx.View(gfx.ViewProps{Style: CardTitleStyle}, kitex.Text(p.Title)),
	}
	if p.Tag != "" {
		headerItems = append(headerItems, gfx.View(gfx.ViewProps{Style: TagStyle}, kitex.Text(p.Tag)))
	}
	if p.Note != "" {
		headerItems = append(headerItems, gfx.View(gfx.ViewProps{Style: CardNoteStyle}, kitex.Text(p.Note)))
	}
	if p.Controls != nil {
		headerItems = append(headerItems, p.Controls)
	}

	children := make([]kitex.Node, 0, len(body)+1)
	children = append(children, gfx.View(gfx.ViewProps{Style: CardHeaderStyle}, headerItems...))
	children = append(children, body...)
	return gfx.View(gfx.ViewProps{ID: p.ID, Style: cardS}, children...)
})

// ChipProps configures a toggleable pill button component.
type ChipProps struct {
	Key     string
	ID      string
	Label   string
	Active  bool
	OnPress func()
}

// Chip renders a selectable pill button using ChipStyle / ChipActiveStyle.
var Chip = kitex.FC("Chip", func(p ChipProps) kitex.Node {
	s := ChipStyle
	if p.Active {
		s = ChipActiveStyle
	}
	return gfx.Button(gfx.ButtonProps{
		ID:      p.ID,
		Style:   s,
		OnPress: p.OnPress,
	}, kitex.Text(p.Label))
})
