package demoutil

import "github.com/masterkeysrd/kite/gfx/style"

// Unified Kite GFX Slate & Sky palette tokens.
var (
	White = style.Hex("#ffffff")
	Black = style.Hex("#000000")

	// Light mode surfaces & ink
	PageBg         = style.Hex("#f1f5f9")
	SurfaceBg      = style.Hex("#ffffff")
	SubtleBg       = style.Hex("#f8fafc")
	ControlBg      = style.Hex("#f1f5f9")
	ControlHoverBg = style.Hex("#cbd5e1")
	HoverBg        = style.Hex("#e2e8f0")
	Ink            = style.Hex("#0f172a")
	Muted          = style.Hex("#64748b")
	Line           = style.RGBA(15, 23, 42, 24)
	Border         = style.Hex("#cbd5e1")

	// Dark mode surfaces & ink
	DarkPageBg    = style.Hex("#0f172a")
	DarkSurfaceBg = style.Hex("#181f2e")
	DarkSubtleBg  = style.Hex("#111622")
	DarkPanelBg   = style.Hex("#161d2b")
	DarkTileBg    = style.Hex("#1e2738")
	DarkControlBg = style.Hex("#222b3d")
	DarkHoverBg   = style.Hex("#334155")
	DarkInk       = style.Hex("#f1f5f9")
	DarkText      = style.Hex("#e2e8f0")
	DarkMuted     = style.Hex("#94a3b8")
	DarkLine      = style.RGBA(148, 163, 184, 34)
	DarkDivider   = style.RGBA(148, 163, 184, 22)

	// Sidebar & ribbon chrome
	SidebarBg                 = style.Hex("#111622")
	TranslucentLightSidebarBg = style.RGBA(255, 255, 255, 52)
	TranslucentDarkSidebarBg  = style.RGBA(15, 23, 42, 58)
	SidebarBorder             = style.Hex("#1e293b")
	SidebarText               = style.Hex("#94a3b8")
	SidebarMuted              = style.Hex("#64748b")
	NavHoverBg                = style.RGBA(255, 255, 255, 36)
	NavLightHoverBg           = style.RGBA(15, 23, 42, 36)
	NavDarkGlassHoverBg       = style.RGBA(255, 255, 255, 44)
	NavActiveBg               = style.RGBA(56, 189, 248, 36)
	NavLightActiveBg          = style.RGBA(2, 132, 199, 34)

	// Glass rims & backdrop shadows
	LightGlassCardBg     = style.RGBA(255, 255, 255, 122)
	DarkGlassCardBg      = style.RGBA(20, 27, 42, 92)
	LightGlassBorder     = style.RGBA(255, 255, 255, 180)
	DarkGlassBorder      = style.RGBA(255, 255, 255, 40)
	LightGlassCardShadow = style.BoxShadow{OffsetY: 6, Blur: 18, Color: style.RGBA(15, 23, 42, 26)}
	DarkGlassCardShadow  = style.BoxShadow{OffsetY: 8, Blur: 22, Color: style.RGBA(0, 0, 0, 96)}

	// Brand & semantic accents
	Accent      = style.Hex("#0284c7")
	AccentHover = style.Hex("#0369a1")
	AccentSoft  = style.Hex("#e0f2fe")
	Sky         = style.Hex("#38bdf8")
	SkyFill     = style.Hex("#0ea5e9")
	SkyInk      = style.Hex("#082f49")
	SkySoft     = style.RGBA(56, 189, 248, 32)
	Ocean       = style.Hex("#2563eb")
	Indigo      = style.Hex("#4f46e5")
	Emerald     = style.Hex("#059669")
	Success     = style.Hex("#10b981")
	DarkSuccess = style.Hex("#34d399")
	Amber       = style.Hex("#d97706")
	Warning     = style.Hex("#f59e0b")
	Coral       = style.Hex("#e11d48")
	Danger      = style.Hex("#ef4444")
	DarkDanger  = style.Hex("#f87171")
	Slate       = style.Hex("#334155")

	// Elevation & focus
	CardShadow     = style.BoxShadow{OffsetY: 2, Blur: 10, Color: style.RGBA(15, 23, 42, 16)}
	DarkCardShadow = style.BoxShadow{OffsetY: 4, Blur: 14, Color: style.RGBA(0, 0, 0, 80)}
	FocusRingColor = style.RGBA(56, 189, 248, 220)
	DarkQuery      = style.Q().Dark()
)

// Shared adaptive GFX styles.
var (
	FocusRing = style.S().Outline(style.Outline{Width: 2, Offset: 2, Color: FocusRingColor})
	Disabled  = style.S().Opacity(0.5)

	AccentHoverStyle = style.S().Background(AccentHover)
	QuietHoverStyle  = style.S().
				Background(HoverBg).
				Media(DarkQuery, style.S().Background(DarkHoverBg))
	ControlHoverStyle = style.S().
				Background(ControlHoverBg).
				Media(DarkQuery, style.S().
					Background(DarkHoverBg).
					Color(DarkInk))
	SkyHoverStyle = style.S().Background(Sky).Border(style.BorderRounded(1, Sky, 6))
	NavHoverStyle = style.S().Background(NavHoverBg).Color(White)

	PageStyle = style.S().
			Width(style.Pct(100)).
			Height(style.Pct(100)).
			Padding(28).
			Background(PageBg).
			Color(Ink).
			Media(DarkQuery, style.S().
				Background(DarkPageBg).
				Color(DarkInk))

	ShellPageStyle = style.S().
			Display(style.DisplayFlex).
			Width(style.Pct(100)).
			Height(style.Pct(100)).
			Background(PageBg).
			Color(Ink).
			Media(DarkQuery, style.S().
				Background(DarkPageBg).
				Color(DarkInk)).
			Media(style.Q().Backdrop(), style.S().
				Background(style.Transparent))

	CardStyle = style.S().
			Display(style.DisplayFlex).
			FlexDirection(style.FlexColumn).
			Width(style.Pct(100)).
			MinWidth(style.Px(0)).
			RowGap(10).
			Padding(16).
			Background(SurfaceBg).
			Border(style.BorderRounded(1, Line, 12)).
			BoxShadow(CardShadow).
			Media(DarkQuery, style.S().
				Background(DarkSurfaceBg).
				Border(style.BorderRounded(1, DarkLine, 12)).
				BoxShadow(DarkCardShadow)).
			Media(style.Q().Backdrop(style.BackdropWindow, style.BackdropPanel), style.S().
				Background(LightGlassCardBg).
				Border(style.BorderRounded(1, LightGlassBorder, 12)).
				BoxShadow(LightGlassCardShadow)).
			Media(style.Q().Dark().Backdrop(style.BackdropWindow, style.BackdropPanel), style.S().
				Background(DarkGlassCardBg).
				Border(style.BorderRounded(1, DarkGlassBorder, 12)).
				BoxShadow(DarkGlassCardShadow))

	PanelCardStyle = style.S().
			Padding(22).
			Background(SurfaceBg).
			Border(style.BorderRounded(1, Line, 12)).
			BoxShadow(CardShadow).
			Media(DarkQuery, style.S().
				Background(DarkSurfaceBg).
				Border(style.BorderRounded(1, DarkLine, 12)).
				BoxShadow(DarkCardShadow))

	StageStyle = style.S().
			Padding(12).
			Background(SubtleBg).
			Border(style.BorderRounded(1, Line, 8)).
			Media(DarkQuery, style.S().
				Background(DarkSubtleBg).
				Border(style.BorderRounded(1, DarkLine, 8)))

	TileStyle = style.S().
			Padding(12).
			Background(SurfaceBg).
			Color(Ink).
			Border(style.BorderRounded(1, Line, 8)).
			Media(DarkQuery, style.S().
				Background(DarkTileBg).
				Color(DarkInk).
				Border(style.BorderRounded(1, DarkLine, 8)))

	EyebrowStyle = style.S().
			FontSize(11).
			FontWeight(style.FontWeightBold).
			Color(Accent).
			Media(DarkQuery, style.S().Color(Sky))

	TitleStyle    = style.S().FontSize(28).FontWeight(style.FontWeightBold)
	HeadingStyle  = style.S().FontSize(24).FontWeight(style.FontWeightBold)
	SubtitleStyle = style.S().
			FontSize(13).
			Color(Muted).
			Media(DarkQuery, style.S().Color(DarkMuted)).
			Media(style.Q().Backdrop(style.BackdropWindow, style.BackdropPanel), style.S().
				Color(Slate)).
			Media(style.Q().Dark().Backdrop(style.BackdropWindow, style.BackdropPanel), style.S().
				Color(DarkText))
	MutedStyle = style.S().Color(Muted).Media(DarkQuery, style.S().Color(DarkMuted))
	HintStyle  = style.S().FontSize(12).Color(Muted).Media(DarkQuery, style.S().Color(DarkMuted))

	CardHeaderStyle = style.S().
			Display(style.DisplayFlex).
			FlexWrap(style.FlexWrapOn).
			JustifyContent(style.JustifyBetween).
			AlignItems(style.AlignCenter).
			Gap(8)
	CardTitleStyle = style.S().FontSize(16).FontWeight(style.FontWeightBold)
	CardNoteStyle  = style.S().
			FontSize(12).
			Color(Muted).
			Media(DarkQuery, style.S().Color(DarkMuted))

	TagStyle = style.S().
			FontFamily("monospace").
			FontSize(11).
			Color(Accent).
			Background(AccentSoft).
			Padding(2, 6).
			Border(style.BorderRounded(0, style.Transparent, 6)).
			Media(DarkQuery, style.S().
				Background(SkySoft).
				Color(Sky))

	ControlsStyle = style.S().
			Display(style.DisplayFlex).
			FlexWrap(style.FlexWrapOn).
			AlignItems(style.AlignCenter).
			Gap(8)
	RowStyle    = style.S().Display(style.DisplayFlex).AlignItems(style.AlignCenter).ColumnGap(8)
	ColumnStyle = style.S().Display(style.DisplayFlex).FlexDirection(style.FlexColumn).RowGap(8)

	PrimaryButtonStyle = style.S().
				Background(Accent).
				Color(White).
				Border(style.BorderRounded(1, Accent, 7)).
				Padding(8, 14).
				FocusVisible(&FocusRing).
				Hover(&AccentHoverStyle).
				Disabled(&Disabled)

	QuietButtonStyle = style.S().
				Border(style.BorderRounded(1, Border, 7)).
				Padding(7, 12).
				FocusVisible(&FocusRing).
				Hover(&QuietHoverStyle).
				Disabled(&Disabled).
				Media(DarkQuery, style.S().
					Border(style.BorderRounded(1, DarkLine, 7)).
					Color(DarkText))

	ChipStyle = style.S().
			Padding(6, 12).
			FontSize(12).
			FontWeight(style.FontWeightMedium).
			Background(ControlBg).
			Color(Ink).
			Border(style.BorderRounded(1, Line, 6)).
			FocusVisible(&FocusRing).
			Hover(&ControlHoverStyle).
			Media(DarkQuery, style.S().
				Background(DarkControlBg).
				Color(DarkText).
				Border(style.BorderRounded(1, DarkLine, 6)))

	ChipActiveStyle = ChipStyle.
			Background(Accent).
			Color(White).
			Border(style.BorderRounded(1, Accent, 6)).
			Hover(&AccentHoverStyle).
			Media(DarkQuery, style.S().
				Background(SkyFill).
				Color(SkyInk).
				Border(style.BorderRounded(1, SkyFill, 6)).
				Hover(&SkyHoverStyle))

	ChipLabelStyle = style.S().
			FontSize(12).
			FontWeight(style.FontWeightBold).
			Color(Muted).
			Media(DarkQuery, style.S().Color(DarkMuted))

	CellStyle = style.S().
			Padding(5, 8).
			FontSize(13).
			Border(style.BorderAll(1, Line)).
			Media(DarkQuery, style.S().Border(style.BorderAll(1, DarkLine)))
	HeadCellStyle = CellStyle.
			Background(ControlBg).
			Media(DarkQuery, style.S().Background(DarkTileBg))
	FootCellStyle = CellStyle.
			Background(SubtleBg).
			Color(Muted).
			Media(DarkQuery, style.S().Background(DarkSurfaceBg).Color(DarkMuted))
)
