//go:build !js

package preview

import (
	"log"

	"github.com/masterkeysrd/kite/devtools"
	"github.com/masterkeysrd/kite/examples/gfx/demoutil"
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

	barBg := demoutil.SubtleBg
	barBorder := demoutil.Line
	labelColor := demoutil.Muted
	kbdBg := demoutil.White
	kbdBorder := demoutil.Border
	kbdColor := demoutil.Ink
	addrColor := demoutil.Muted
	if dark {
		barBg = demoutil.DarkSubtleBg
		barBorder = demoutil.SidebarBorder
		labelColor = demoutil.DarkMuted
		kbdBg = demoutil.DarkSurfaceBg
		kbdBorder = demoutil.DarkLine
		kbdColor = demoutil.DarkInk
		addrColor = demoutil.SidebarMuted
	}

	rootStyle := style.S().
		Display(style.DisplayFlex).
		FlexDirection(style.FlexColumn).
		Width(style.Pct(100)).
		Height(style.Pct(100))

	contentStyle := style.S().
		Display(style.DisplayFlex).
		FlexDirection(style.FlexColumn).
		Flex(1, 1, style.Px(0)).
		Width(style.Pct(100)).
		OverflowX(style.OverflowHidden).
		OverflowY(style.OverflowHidden)

	barStyle := style.S().
		Display(style.DisplayFlex).
		AlignItems(style.AlignCenter).
		JustifyContent(style.JustifyBetween).
		Flex(0, 0, style.Px(ribbonHeight)).
		Width(style.Pct(100)).
		Height(style.Px(ribbonHeight)).
		Padding(0, 14).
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
		ColumnGap(16)

	itemStyle := style.S().
		Display(style.DisplayFlex).
		AlignItems(style.AlignCenter).
		ColumnGap(6)

	kbdStyle := style.S().
		FontFamily("monospace").
		FontSize(11).
		Color(kbdColor).
		Background(kbdBg).
		Padding(2, 6).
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
