//go:build !js

package preview

import (
	"log"

	"github.com/masterkeysrd/kite/devtools"
	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/kitex/kitexdt"
)

const ribbonHeight float32 = 36

func devToolsRibbonHeight() float32 { return ribbonHeight }

func installDevTools(app *gfx.Engine) (string, bool) {
	insp, err := devtools.Install(app, devtools.Options{})
	if err != nil {
		log.Printf("devtools: %v", err)
		return "", false
	}
	kitexdt.Register(insp)
	return insp.ServerAddr(), true
}

type ribbonShellProps struct {
	ServerAddr string
}

var ribbonShell = kitex.FCC("DevToolsRibbonShell", func(p ribbonShellProps, children ...kitex.Node) kitex.Node {
	dark := gfx.UseColorScheme() == gfx.ColorSchemeDark

	barBg := style.Hex("#e7eff2")
	barBorder := style.Hex("#c7d6dc")
	labelColor := style.Hex("#425c66")
	kbdBg := style.Hex("#ffffff")
	kbdBorder := style.Hex("#bfd0d7")
	kbdColor := style.Hex("#0f2a31")
	addrColor := style.Hex("#58737d")
	if dark {
		barBg = style.Hex("#0d1c22")
		barBorder = style.Hex("#1f3a44")
		labelColor = style.Hex("#9db7c0")
		kbdBg = style.Hex("#17303a")
		kbdBorder = style.Hex("#284c59")
		kbdColor = style.Hex("#e3f0f4")
		addrColor = style.Hex("#7898a3")
	}

	rootStyle := style.S().
		Display(style.DisplayFlex).
		FlexDirection(style.FlexColumn).
		Width(style.Percent(100)).
		Height(style.Percent(100))

	contentStyle := style.S().
		Display(style.DisplayFlex).
		FlexDirection(style.FlexColumn).
		Flex(style.FlexItem{Grow: 1, Shrink: 1, Basis: style.Px(0)}).
		Width(style.Percent(100)).
		OverflowX(style.OverflowHidden).
		OverflowY(style.OverflowHidden)

	barStyle := style.S().
		Display(style.DisplayFlex).
		AlignItems(style.AlignCenter).
		JustifyContent(style.JustifyBetween).
		Flex(style.FlexItem{Shrink: 0, Basis: style.Px(ribbonHeight)}).
		Width(style.Percent(100)).
		Height(style.Px(ribbonHeight)).
		Padding(style.EdgesXY(14, 0)).
		Background(barBg).
		Border(style.Border{
			Widths: style.EdgesTRBL(1, 0, 0, 0),
			Color:  barBorder,
		}).
		FontSize(12).
		Color(labelColor)

	groupStyle := style.S().
		Display(style.DisplayFlex).
		AlignItems(style.AlignCenter).
		Gap(style.Gap{Column: 16})

	itemStyle := style.S().
		Display(style.DisplayFlex).
		AlignItems(style.AlignCenter).
		Gap(style.Gap{Column: 6})

	kbdStyle := style.S().
		FontFamily("monospace").
		FontSize(11).
		Color(kbdColor).
		Background(kbdBg).
		Padding(style.EdgesXY(6, 2)).
		Border(style.BorderRounded(1, kbdBorder, 5))

	hint := func(keys, label string) kitex.Node {
		return gfx.View(gfx.ViewProps{Style: itemStyle},
			gfx.View(gfx.ViewProps{Style: kbdStyle}, kitex.Text(keys)),
			gfx.Text(gfx.TextProps{}, kitex.Text(label)),
		)
	}

	barChildren := []kitex.Node{
		gfx.View(gfx.ViewProps{Style: groupStyle},
			hint("F12", "DevTools"),
			hint("Ctrl+D", "X-Ray"),
			hint("Ctrl+G", "Grid"),
			hint("Ctrl+Shift+C", "Pick"),
		),
	}
	if p.ServerAddr != "" {
		barChildren = append(barChildren, gfx.Text(gfx.TextProps{
			Style: style.S().FontFamily("monospace").FontSize(11).Color(addrColor),
		}, kitex.Text("http://"+p.ServerAddr)))
	}

	return gfx.View(gfx.ViewProps{Style: rootStyle},
		gfx.View(gfx.ViewProps{Style: contentStyle}, children...),
		gfx.View(gfx.ViewProps{ID: "kite-devtools-ribbon", Style: barStyle}, barChildren...),
	)
})

func wrapWithRibbon(component kitex.Node, serverAddr string) kitex.Node {
	return ribbonShell.Props(ribbonShellProps{ServerAddr: serverAddr}, component)
}
