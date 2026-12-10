package demoutil

import (
	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/kitex"
)

// ShowcaseStyle holds the styles for the Showcase shell.
type ShowcaseStyle struct {
	Page     style.Style
	MainPane style.Style
	Body     style.Style
}

var showcaseStyle = ShowcaseStyle{
	Page: ShellPageStyle,
	MainPane: style.S().
		Display(style.DisplayFlex).
		FlexDirection(style.FlexColumn).
		Flex(1, 1, style.Px(0)).
		MinWidth(style.Px(0)).
		Height(style.Pct(100)).
		Media(style.Q().Backdrop(style.BackdropSidebar), style.S().
			Background(PageBg)).
		Media(style.Q().Dark().Backdrop(style.BackdropSidebar), style.S().
			Background(DarkPageBg)),
	Body: style.S().
		Display(style.DisplayFlex).
		FlexDirection(style.FlexColumn).
		RowGap(16).
		Flex(1, 1, style.Px(0)).
		Width(style.Pct(100)).
		MinWidth(style.Px(0)).
		Padding(0, 24, 20, 24).
		OverflowY(style.OverflowAuto).
		OverflowX(style.OverflowHidden),
}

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

// Showcase is the shared Kitex container component providing the sidebar
// navigation shell, top bar, and scrollable body area.
var Showcase = kitex.FCC("Showcase", func(p ShowcaseProps, body ...kitex.Node) kitex.Node {
	s := showcaseStyle

	page := s.Page
	if p.TransparentBg {
		page = page.
			Background(style.Transparent).
			Media(DarkQuery, style.S().Background(style.Transparent).Color(DarkInk))
	}

	return gfx.View.Style(page,
		Sidebar.Props(SidebarProps{
			Brand:       p.Brand,
			Eyebrow:     p.Eyebrow,
			Hint:        p.Hint,
			Width:       p.SidebarWidth,
			Translucent: p.TransparentBg,
			Items:       p.Items,
			ActiveID:    p.ActiveID,
			OnSelect:    p.OnSelect,
		}),
		gfx.View.Style(s.MainPane,
			TopBar.Props(TopBarProps{
				Title:   p.Title,
				Summary: p.Summary,
				Extra:   p.HeaderExtra,
			}),
			gfx.View.Style(s.Body,
				kitex.Fragment(body...),
			),
		),
	)
})

// SidebarStyle holds the styles for Sidebar.
type SidebarStyle struct {
	Sidebar style.Style
	Eyebrow style.Style
	Brand   style.Style
	NavList style.Style
	Hint    style.Style
}

var sidebarStyle = SidebarStyle{
	Sidebar: style.S().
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
			Border(style.Border{
				Widths: style.Edges{Right: 1},
				Color:  style.RGBA(15, 23, 42, 26),
			}).
			Color(Slate)).
		Media(style.Q().Dark().Backdrop(), style.S().
			Background(TranslucentDarkSidebarBg).
			Border(style.Border{
				Widths: style.Edges{Right: 1},
				Color:  style.RGBA(255, 255, 255, 30),
			}).
			Color(DarkText)).
		Media(style.Q().Backdrop(style.BackdropSidebar), style.S().
			Background(style.Transparent)).
		Media(style.Q().Dark().Backdrop(style.BackdropSidebar), style.S().
			Background(style.Transparent)),
	Eyebrow: style.S().
		FontSize(11).
		FontWeight(style.FontWeightBold).
		Color(Sky).
		Media(style.Q().Backdrop(), style.S().Color(Accent)).
		Media(style.Q().Dark().Backdrop(), style.S().Color(Sky)),
	Brand: style.S().
		FontSize(22).
		FontWeight(style.FontWeightBold).
		Color(White).
		MarginTop(2).
		Media(style.Q().Backdrop(), style.S().Color(Ink)).
		Media(style.Q().Dark().Backdrop(), style.S().Color(White)),
	NavList: style.S().
		MarginTop(20).
		Display(style.DisplayFlex).
		FlexDirection(style.FlexColumn).
		RowGap(4),
	Hint: style.S().
		FontSize(12).
		Color(SidebarMuted).
		MarginTop(20).
		Media(style.Q().Backdrop(), style.S().Color(Slate)).
		Media(style.Q().Dark().Backdrop(), style.S().Color(DarkMuted)),
}

// SidebarProps configures a Sidebar.
type SidebarProps struct {
	Brand       string
	Eyebrow     string
	Hint        string
	Width       float32
	Translucent bool
	Items       []NavItem
	ActiveID    string
	OnSelect    func(string)
}

// Sidebar shows the brand, the navigation list and an optional hint.
var Sidebar = kitex.FC("Sidebar", func(p SidebarProps) kitex.Node {
	s := sidebarStyle

	sidebar := s.Sidebar
	if p.Width > 0 {
		sidebar = sidebar.Width(style.Px(p.Width))
	}
	if p.Translucent {
		sidebar = sidebar.Background(style.RGBA(SidebarBg.R, SidebarBg.G, SidebarBg.B, 190))
	}

	eyebrow := p.Eyebrow
	if eyebrow == "" {
		eyebrow = "KITE  /  GFX"
	}

	return gfx.View.Style(sidebar,
		gfx.View.Style(s.Eyebrow,
			kitex.Text(eyebrow),
		),
		gfx.View.Style(s.Brand,
			kitex.Text(p.Brand),
		),
		gfx.View.Style(s.NavList,
			kitex.Map(p.Items, func(item NavItem, _ int) kitex.Node {
				return NavButton.Props(NavButtonProps{
					Key:      item.ID,
					Item:     item,
					Active:   item.ID == p.ActiveID,
					OnSelect: p.OnSelect,
				})
			}),
		),
		kitex.If(p.Hint != "", func() kitex.Node {
			return gfx.View.Style(s.Hint,
				kitex.Text(p.Hint),
			)
		}),
	)
})

// NavButtonStyle holds the styles for NavButton.
type NavButtonStyle struct {
	Button style.Style
	Active style.Style
}

var navButtonStyle = newNavButtonStyle()

func newNavButtonStyle() NavButtonStyle {
	lightHover := style.S().Background(NavLightHoverBg).Color(Ink)
	darkGlassHover := style.S().
		Background(style.RGBA(255, 255, 255, 26)).
		Color(White)

	button := style.S().
		Display(style.DisplayBlock).
		Width(style.Pct(100)).
		TextAlign(style.TextAlignLeft).
		Padding(9, 12).
		Border(style.BorderRounded(0, style.Transparent, 8)).
		FocusVisible(&FocusRing).
		Hover(&NavHoverStyle).
		Media(style.Q().Backdrop(), style.S().
			Color(Slate).
			Hover(&lightHover)).
		Media(style.Q().Dark().Backdrop(), style.S().
			Color(DarkText).
			Hover(&darkGlassHover))

	return NavButtonStyle{
		Button: button,
		Active: button.
			Background(NavActiveBg).
			Color(Sky).
			FontWeight(style.FontWeightSemiBold).
			Media(style.Q().Backdrop(), style.S().
				Background(NavLightActiveBg).
				Color(Accent)).
			Media(style.Q().Dark().Backdrop(), style.S().
				Background(style.RGBA(56, 189, 248, 46)).
				Color(style.Hex("#7dd3fc"))),
	}
}

// NavButtonProps configures a NavButton.
type NavButtonProps struct {
	Key      string
	Item     NavItem
	Active   bool
	OnSelect func(string)
}

// NavButton is one entry of the sidebar navigation.
var NavButton = kitex.FC("NavButton", func(p NavButtonProps) kitex.Node {
	s := navButtonStyle

	look := s.Button
	if p.Active {
		look = s.Active
	}

	choose := func() {
		if p.OnSelect != nil {
			p.OnSelect(p.Item.ID)
		}
	}

	return gfx.Button(gfx.ButtonProps{
		ID:      "nav-" + p.Item.ID,
		Style:   look,
		OnPress: choose,
	},
		kitex.Text(p.Item.Label),
	)
})

// TopBarStyle holds the styles for TopBar.
type TopBarStyle struct {
	Bar      style.Style
	Heading  style.Style
	Subtitle style.Style
}

var topBarStyle = TopBarStyle{
	Bar: style.S().
		Display(style.DisplayFlex).
		JustifyContent(style.JustifyBetween).
		AlignItems(style.AlignCenter).
		Padding(20, 24, 14, 24),
	Heading:  HeadingStyle,
	Subtitle: SubtitleStyle.MarginTop(2),
}

// TopBarProps configures a TopBar.
type TopBarProps struct {
	Title   string
	Summary string
	Extra   kitex.Node
}

// TopBar shows the section title, its summary and extra header content.
var TopBar = kitex.FC("TopBar", func(p TopBarProps) kitex.Node {
	s := topBarStyle

	return gfx.View.Style(s.Bar,
		gfx.View(gfx.ViewProps{},
			gfx.View(gfx.ViewProps{ID: "section-title", Style: s.Heading},
				kitex.Text(p.Title),
			),
			kitex.If(p.Summary != "", func() kitex.Node {
				return gfx.View.Style(s.Subtitle,
					kitex.Text(p.Summary),
				)
			}),
		),
		p.Extra,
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
var SectionCard = kitex.FCC("SectionCard", func(
	p SectionCardProps,
	body ...kitex.Node,
) kitex.Node {
	return gfx.View(gfx.ViewProps{ID: p.ID, Style: CardStyle.Merge(p.Style)},
		gfx.View.Style(CardHeaderStyle,
			gfx.View.Style(CardTitleStyle,
				kitex.Text(p.Title),
			),
			kitex.If(p.Tag != "", func() kitex.Node {
				return gfx.View.Style(TagStyle,
					kitex.Text(p.Tag),
				)
			}),
			kitex.If(p.Note != "", func() kitex.Node {
				return gfx.View.Style(CardNoteStyle,
					kitex.Text(p.Note),
				)
			}),
			p.Controls,
		),
		kitex.Fragment(body...),
	)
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

	return gfx.Button(gfx.ButtonProps{ID: p.ID, Style: s, OnPress: p.OnPress},
		kitex.Text(p.Label),
	)
})
