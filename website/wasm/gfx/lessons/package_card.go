package lessons

import (
	_ "embed"

	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/gfx/ui"
	"github.com/masterkeysrd/kite/kitex"
)

const packageSymbolFamily = "Guide Symbols"

//go:embed fonts/GuideSymbols.ttf
var packageSymbols []byte

func registerPackageSymbols(registry *gfx.FontRegistry) error {
	_, err := registry.RegisterTTF(packageSymbolFamily, style.FontWeightNormal, false, packageSymbols)
	return err
}

func packageSymbol(symbol string) kitex.Node {
	return ui.Text.Style(
		style.S().FontFamily(packageSymbolFamily).FontWeight(style.FontWeightNormal),
		kitex.Text(symbol),
	)
}

//snippet:start gfx-components
type packageCardStarProps struct {
	ID string
}

var StarButton = kitex.FC("StarButton", func(props packageCardStarProps) kitex.Node {
	starred, setStarred := kitex.UseState(false)

	count, label := 128, "Star package"
	buttonStyle := packageCardButton
	if starred() {
		count, label = 129, "Unstar package"
		buttonStyle = packageCardStarredButton
	}

	return ui.Button(ui.ButtonProps{
		ID:              props.ID,
		AccessibleLabel: label,
		Style:           buttonStyle,
		OnPress:         func() { setStarred(!starred()) },
	}, packageSymbol("★"), kitex.Textf(" %d", count))
})

//snippet:end

var PackageCard = kitex.FC("PackageCard", func(_ kitex.NoProps) kitex.Node {
	installed, setInstalled := kitex.UseState(false)

	installLabel := kitex.Text("Install")
	installStyle := packageCardInstallButton
	if installed() {
		installLabel = kitex.Fragment(packageSymbol("✓"), kitex.Text(" Installed"))
		installStyle = packageCardInstalledButton
	}

	return ui.Box.Style(packageCardPage,
		ui.Box(ui.BoxProps{ID: "package-card", Style: packageCardSurface},
			ui.Box.Style(packageCardHeader,
				ui.Text.Style(packageCardEyebrow, kitex.Text("REGISTRY / PACKAGE")),
				ui.Text.Style(packageCardBadge, kitex.Text("Go module")),
			),
			ui.Box.Style(packageCardTitle, kitex.Text("masterkeysrd / kite")),
			ui.Box.Style(packageCardDescription,
				kitex.Text("Build GFX and terminal interfaces in Go."),
			),
			ui.Box.Style(packageCardActions,
				StarButton.Props(packageCardStarProps{ID: "package-star"}),
				ui.Button(ui.ButtonProps{
					ID:      "package-install",
					Style:   installStyle,
					OnPress: func() { setInstalled(!installed()) },
				}, installLabel),
			),
		),
	)
})

func packageCard() kitex.Node {
	return PackageCard()
}

var (
	packageCardPage = style.S().
			Display(style.DisplayFlex).
			FlexDirection(style.FlexColumn).
			JustifyContent(style.JustifyCenter).
			Height(style.Pct(100)).
			Padding(28).
			Background(style.Hex("#101820")).
			Color(style.Hex("#edf5f7"))
	packageCardSurface = style.S().
				Display(style.DisplayFlex).
				FlexDirection(style.FlexColumn).
				RowGap(10).
				Padding(22).
				Background(style.Hex("#172530")).
				Border(style.BorderRounded(1, style.Hex("#304b5a"), 12))
	packageCardHeader = style.S().
				Display(style.DisplayFlex).
				JustifyContent(style.JustifyBetween).
				AlignItems(style.AlignCenter)
	packageCardEyebrow = style.S().
				FontSize(12).
				FontWeight(style.FontWeightBold).
				Color(style.Hex("#9cbbc8"))
	packageCardBadge = style.S().
				Display(style.DisplayInlineBlock).
				Padding(3, 9).
				Border(style.BorderRounded(1, style.Hex("#32605d"), 7)).
				Background(style.Hex("#1a3639")).
				Color(style.Hex("#91e8ce")).
				FontSize(12)
	packageCardTitle       = style.S().FontSize(28).FontWeight(style.FontWeightBold)
	packageCardDescription = style.S().FontSize(15).Color(style.Hex("#b4c7d0"))
	packageCardActions     = style.S().
				Display(style.DisplayFlex).
				ColumnGap(10).
				Margin(7, 0, 0, 0)
	packageCardButton = style.S().
				Padding(8, 14).
				FontSize(14).
				FontWeight(style.FontWeightBold).
				Cursor(style.CursorPointer).
				FocusVisible(&packageCardButtonFocus).
				Hover(&packageCardButtonHover).
				Background(style.Hex("#253946")).
				Border(style.BorderRounded(1, style.Hex("#466475"), 7))
	packageCardButtonFocus   = style.S().Border(style.BorderRounded(1, style.Hex("#fae3a1"), 7))
	packageCardButtonHover   = style.S().Color(style.Hex("#ffffff"))
	packageCardStarredButton = packageCardButton.
					Background(style.Hex("#483b26")).Color(style.Hex("#ffd980"))
	packageCardInstallButton = packageCardButton.
					MinWidth(style.Px(112)).Background(style.Hex("#1a5465"))
	packageCardInstalledButton = packageCardInstallButton.
					Background(style.Hex("#1d4039")).Color(style.Hex("#91e8ce"))
)
