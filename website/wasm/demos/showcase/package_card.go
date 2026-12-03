package showcase

import (
	"github.com/masterkeysrd/kite/extras/kitex"
	"github.com/masterkeysrd/kite/style"
	"github.com/masterkeysrd/kite/website/wasm/demo"
)

func init() {
	demo.Register(demo.Spec{
		Name: "components",
		Node: PackageCard,
	})
}

var cardStyles = struct {
	container       style.Style
	card            style.Style
	headerRow       style.Style
	versionBadge    style.Style
	title           style.Style
	desc            style.Style
	starredButton   style.Style
	installedButton style.Style
}{
	container: demo.Default.Container.
		Display(style.DisplayFlex).
		FlexDirection(style.FlexColumn).
		JustifyContent(style.JustifyCenter),
	card: demo.Default.Card.Width(style.Percent(100)),
	headerRow: style.S().
		Display(style.DisplayFlex).
		FlexDirection(style.FlexRow).
		JustifyContent(style.JustifyBetween).
		Margin(0, 0, 1, 0),
	versionBadge: demo.Default.StatusSuccess,
	title: style.S().
		Foreground(style.Hex("#ffffff")).
		Bold(true),
	desc: demo.Default.MutedText.Margin(0, 0, 1, 0),
	starredButton: demo.SelectedButtonStyle(
		demo.Default.Colors.Warn,
		demo.Default.Colors.WarnBg,
		style.Hex("#473717"),
		style.Hex("#544019"),
	),
	installedButton: demo.SelectedButtonStyle(
		demo.Default.Colors.Success,
		demo.Default.Colors.SuccessBg,
		style.Hex("#184539"),
		style.Hex("#1d5445"),
	),
}

var StarButton = kitex.FC("StarButton", func(_ kitex.NoProps) kitex.Node {
	starred, setStarred := kitex.UseState(false)

	count := 128
	btnStyle := demo.Default.Button
	if starred() {
		count = 129
		btnStyle = cardStyles.starredButton
	}

	return kitex.Button(kitex.ButtonProps{
		Style: btnStyle,
		OnPress: func() {
			setStarred(!starred())
		},
	}, kitex.Textf("★ %d", count))
})

var PackageCard = kitex.FC("PackageCard", func(_ kitex.NoProps) kitex.Node {
	installed, setInstalled := kitex.UseState(false)

	installLabel := "Install"
	installStyle := demo.Default.PrimaryButton
	if installed() {
		installLabel = "✓ Installed"
		installStyle = cardStyles.installedButton
	}

	return kitex.Box.Style(
		cardStyles.container,
		kitex.Box.Style(
			cardStyles.card,
			kitex.Box.Style(
				cardStyles.headerRow,
				kitex.Span.Style(
					demo.Default.SectionLabel.Margin(0),
					kitex.Text("● REGISTRY / PACKAGE"),
				),
				kitex.Span.Style(
					cardStyles.versionBadge,
					kitex.Text("v0.0.6"),
				),
			),
			kitex.Box.Style(
				cardStyles.title,
				kitex.Text("masterkeysrd / kite"),
			),
			kitex.Box.Style(
				cardStyles.desc,
				kitex.Text("DOM, Flexbox & Grid toolkit for Go TUIs."),
			),
			kitex.Box.Style(
				demo.Default.ButtonRow,
				StarButton(),
				kitex.Button(kitex.ButtonProps{
					Style: installStyle,
					OnPress: func() {
						setInstalled(!installed())
					},
				}, kitex.Text(installLabel)),
			),
		),
	)
})
