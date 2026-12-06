package demoutil

import (
	"image/color"
	"strconv"
	"strings"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	kx "github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/term"
	el "github.com/masterkeysrd/kite/term/element"
	st "github.com/masterkeysrd/kite/term/style"
)

// Unified Kite terminal showcase color palette.
var (
	White        = color.White
	Black        = color.Black
	InkDark      = st.RGB(18, 20, 28)
	PageBg       = st.RGB(16, 18, 26)
	HeaderBg     = st.RGB(24, 28, 40)
	PanelBg      = st.RGB(24, 26, 36)
	CardBg       = st.RGB(28, 32, 44)
	StageBg      = st.RGB(20, 23, 33)
	InputBg      = st.RGB(34, 40, 56)
	ControlBg    = st.RGB(44, 50, 70)
	ControlHover = st.RGB(62, 72, 100)
	ControlFocus = st.RGB(76, 90, 126)
	Line         = st.RGB(70, 80, 104)
	Muted        = st.RGB(158, 170, 190)
	Accent       = st.RGB(90, 145, 255)
	Cyan         = st.RGB(115, 215, 240)
	Mint         = st.RGB(105, 215, 160)
	Amber        = st.RGB(245, 185, 90)
	Rose         = st.RGB(240, 115, 135)
)

// Shared showcase styles used across examples/term/* so every demo shares
// a cohesive header, tab bar, card/stage surface, button, and input chrome.
var (
	ShellStyle = st.S().
			Display(st.DisplayFlex).
			FlexDirection(st.FlexColumn).
			Width(st.Percent(100)).
			Height(st.Percent(100)).
			Background(PageBg).
			Foreground(White)

	HeaderStyle = st.S().
			Display(st.DisplayFlex).
			FlexDirection(st.FlexColumn).
			Gap(1, 0).
			Padding(1, 2).
			Background(HeaderBg).
			Flex(0, 0)

	HeaderTopStyle = st.S().
			Display(st.DisplayFlex).
			FlexDirection(st.FlexRow).
			FlexWrap(st.FlexWrapOn).
			JustifyContent(st.JustifyBetween).
			AlignItems(st.AlignCenter).
			Gap(0, 2)

	ColumnStyle = st.S().
			Display(st.DisplayFlex).
			FlexDirection(st.FlexColumn)

	TitleStyle    = st.S().Foreground(White).Bold(true)
	SubtitleStyle = st.S().Foreground(Muted)
	BadgeStyle    = st.S().
			Foreground(InkDark).
			Background(Amber).
			Bold(true).
			Padding(0, 1).
			Flex(0, 0)

	TabBarStyle = st.S().
			Display(st.DisplayFlex).
			FlexDirection(st.FlexRow).
			FlexWrap(st.FlexWrapOn).
			Gap(0, 1)

	TabBtnStyle = st.S().
			Border(st.EmptyBorder()).
			Padding(0, 1).
			Background(ControlBg).
			Foreground(White).
			Hover(st.S().Background(ControlHover)).
			Focus(st.S().Background(ControlFocus).Bold(true).Underline(true))

	TabBtnActiveStyle = TabBtnStyle.
				Background(Accent).
				Foreground(InkDark).
				Bold(true).
				Hover(st.S().Background(st.RGB(120, 168, 255)).Foreground(InkDark)).
				Focus(st.S().Background(st.RGB(140, 182, 255)).Foreground(InkDark).Bold(true).Underline(true))

	FlexBodyStyle = st.S().
			Display(st.DisplayFlex).
			FlexDirection(st.FlexColumn).
			Flex(1).
			MinHeight(st.Cells(0)).
			Width(st.Percent(100))

	ScrollBodyStyle = FlexBodyStyle.
			OverflowY(st.OverflowAuto).
			OverflowX(st.OverflowHidden).
			ScrollbarY(true)

	PanelStyle = st.S().
			Display(st.DisplayFlex).
			FlexDirection(st.FlexColumn).
			Width(st.Percent(100)).
			Padding(1, 2)

	CardStyle = st.S().
			Display(st.DisplayFlex).
			FlexDirection(st.FlexColumn).
			Gap(1, 0).
			Width(st.Percent(100)).
			Padding(1, 2).
			Border(st.RoundedBorder(), Line).
			Background(CardBg)

	CardHeadStyle = st.S().
			Display(st.DisplayFlex).
			FlexDirection(st.FlexRow).
			FlexWrap(st.FlexWrapOn).
			JustifyContent(st.JustifyBetween).
			AlignItems(st.AlignCenter).
			Gap(0, 1)

	CardTitleStyle = st.S().Foreground(White).Bold(true)
	CardTagStyle   = st.S().Foreground(Cyan)

	StageStyle = st.S().
			Display(st.DisplayFlex).
			FlexDirection(st.FlexColumn).
			Gap(1, 0).
			Width(st.Percent(100)).
			Padding(1, 1).
			Background(StageBg)

	SectionTitleStyle = st.S().
				Margin(0, 0, 1, 0).
				Foreground(Cyan).
				Bold(true)

	HintStyle  = st.S().Foreground(Muted).Margin(0, 0, 1, 0)
	LabelStyle = st.S().Foreground(Amber).Bold(true)

	RowStyle = st.S().
			Display(st.DisplayFlex).
			FlexDirection(st.FlexRow).
			FlexWrap(st.FlexWrapOn).
			AlignItems(st.AlignCenter).
			Gap(0, 1)

	ToolbarStyle = RowStyle.Margin(0, 0, 1, 0)

	BtnStyle = st.S().
			Border(st.EmptyBorder()).
			Padding(0, 1).
			Background(ControlBg).
			Foreground(White).
			Hover(st.S().Background(ControlHover)).
			Focus(st.S().Background(ControlFocus).Bold(true).Underline(true))

	BtnActiveStyle = BtnStyle.
			Background(Mint).
			Foreground(InkDark).
			Bold(true).
			Hover(st.S().Background(st.RGB(130, 232, 180)).Foreground(InkDark)).
			Focus(st.S().Background(st.RGB(150, 240, 195)).Foreground(InkDark).Bold(true).Underline(true))

	BtnPrimaryStyle = BtnStyle.
			Background(Accent).
			Foreground(InkDark).
			Bold(true).
			Hover(st.S().Background(st.RGB(120, 168, 255)).Foreground(InkDark)).
			Focus(st.S().Background(st.RGB(140, 182, 255)).Foreground(InkDark).Bold(true).Underline(true))

	BtnDangerStyle = BtnStyle.
			Background(st.RGB(185, 58, 72)).
			Foreground(White).
			Hover(st.S().Background(st.RGB(215, 76, 92))).
			Focus(st.S().Background(st.RGB(230, 92, 108)).Bold(true).Underline(true))

	InputStyle = st.S().
			Width(st.Percent(100)).
			Padding(0, 1).
			Border(st.RoundedBorder(), Line).
			Background(InputBg).
			Foreground(White).
			Selection(st.S().Foreground(InkDark).Background(Amber)).
			Focus(st.S().Border(st.RoundedBorder(), Accent).Background(st.RGB(42, 50, 70)))
)

// TabSpec describes one selectable showcase tab.
type TabSpec struct {
	ID    string
	Label string
}

// ShowcaseProps configures the shared Kitex Showcase wrapper.
type ShowcaseProps struct {
	IDPrefix  string
	Title     string
	Subtitle  string
	Badge     string
	Tabs      []TabSpec
	ActiveTab int
	OnTab     func(int)
	NoScroll  bool
}

// Showcase renders the consistent Kite terminal showcase frame: header (title,
// subtitle, badge, optional tab bar) and main content body.
func Showcase(props ShowcaseProps, body ...kx.Node) kx.Node {
	prefix := props.IDPrefix
	if prefix == "" {
		prefix = "showcase"
	}

	headerChildren := []kx.Node{
		term.Box.Style(HeaderTopStyle,
			term.Box.Style(ColumnStyle.Flex(1),
				term.Span.Style(TitleStyle, kx.Text(props.Title)),
				kx.If(props.Subtitle != "", func() kx.Node {
					return term.Span.Style(SubtitleStyle, kx.Text(props.Subtitle))
				}),
			),
			kx.If(props.Badge != "", func() kx.Node {
				return term.Span.Style(BadgeStyle, kx.Text(props.Badge))
			}),
		),
	}

	if len(props.Tabs) > 0 {
		tabNodes := make([]kx.Node, len(props.Tabs))
		for i, t := range props.Tabs {
			idx := i
			s := TabBtnStyle
			if idx == props.ActiveTab {
				s = TabBtnActiveStyle
			}
			tabNodes[i] = term.Button(term.ButtonProps{
				Key:   t.ID,
				ID:    "tab-" + t.ID,
				Style: s,
				OnPress: func() {
					if props.OnTab != nil {
						props.OnTab(idx)
					}
				},
			}, kx.Text(t.Label))
		}
		headerChildren = append(headerChildren,
			term.Box(term.BoxProps{ID: prefix + "-tabs", Style: TabBarStyle}, tabNodes...),
		)
	}

	bodyStyle := ScrollBodyStyle
	if props.NoScroll {
		bodyStyle = FlexBodyStyle
	}

	return term.Box(term.BoxProps{ID: prefix + "-shell", Style: ShellStyle},
		term.Box(term.BoxProps{ID: prefix + "-header", Style: HeaderStyle}, headerChildren...),
		term.Box(term.BoxProps{ID: prefix + "-body", Style: bodyStyle}, body...),
	)
}

// SectionCard wraps a titled showcase section in the shared rounded card.
func SectionCard(id, title, tag string, body ...kx.Node) kx.Node {
	head := []kx.Node{term.Span.Style(CardTitleStyle, kx.Text(title))}
	if tag != "" {
		head = append(head, term.Span.Style(CardTagStyle, kx.Text(tag)))
	}
	children := make([]kx.Node, 0, len(body)+1)
	children = append(children, term.Box.Style(CardHeadStyle, head...))
	children = append(children, body...)
	return term.Box(term.BoxProps{ID: id, Style: CardStyle}, children...)
}

// UseTabKeys binds number keys 1..count to setActive, ignoring events while an
// input or textarea holds focus or when DefaultPrevented is set.
func UseTabKeys(count int, setActive func(int)) {
	getDoc := term.UseDocument()
	term.UseKeyboard(func(e event.KeyEvent) {
		if e.DefaultPrevented() || setActive == nil {
			return
		}
		if doc := getDoc(); doc != nil {
			if focused, ok := doc.CurrentFocus().(dom.Element); ok {
				tag := focused.TagName()
				if strings.EqualFold(tag, "input") || strings.EqualFold(tag, "textarea") {
					return
				}
			}
		}
		for i := range count {
			if e.MatchString(strconv.Itoa(i + 1)) {
				setActive(i)
				return
			}
		}
	})
}

// DOMShowcase builds the matching showcase shell for imperative dom.Element
// programs, returning the root box, the body host, and a tab-updater callback.
func DOMShowcase(prefix, title, subtitle, badge string, tabs []TabSpec, onTab func(int), noScroll bool) (root, body *el.BoxElement, setActiveTab func(int)) {
	if prefix == "" {
		prefix = "showcase"
	}

	var topItems []any
	titleCol := el.Box(ColumnStyle.Flex(1), el.Span(TitleStyle, title))
	if subtitle != "" {
		titleCol.AddChild(el.Span(SubtitleStyle, subtitle))
	}
	topItems = append(topItems, titleCol)
	if badge != "" {
		topItems = append(topItems, el.Span(BadgeStyle, badge))
	}

	header := el.Box(HeaderStyle, el.Box(HeaderTopStyle, topItems)).WithID(prefix + "-header")

	tabBtns := make([]*el.ButtonElement, len(tabs))
	if len(tabs) > 0 {
		tabItems := make([]any, len(tabs))
		for i, t := range tabs {
			idx := i
			s := TabBtnStyle
			if idx == 0 {
				s = TabBtnActiveStyle
			}
			btn := el.Button(s, t.Label).WithID("tab-" + t.ID)
			btn.OnPress(func() {
				if onTab != nil {
					onTab(idx)
				}
			})
			tabBtns[i] = btn
			tabItems[i] = btn
		}
		header.AddChild(el.Box(TabBarStyle, tabItems).WithID(prefix + "-tabs"))
	}

	bStyle := ScrollBodyStyle
	if noScroll {
		bStyle = FlexBodyStyle
	}
	body = el.Box(bStyle).WithID(prefix + "-body")
	root = el.Box(ShellStyle, header, body).WithID(prefix + "-shell")

	setActiveTab = func(active int) {
		for i, btn := range tabBtns {
			if i == active {
				btn.Style(TabBtnActiveStyle)
			} else {
				btn.Style(TabBtnStyle)
			}
		}
	}
	return root, body, setActiveTab
}
