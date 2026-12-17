//go:build !js

package preview

import (
	"flag"
	"log"

	"github.com/masterkeysrd/kite/devtools"
	"github.com/masterkeysrd/kite/examples/gfx/demoutil"
	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/gfx/ui"
	"github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/kitex/kitexdt"
)

const ribbonHeight float32 = 36

func devToolsRibbonHeight() float32 { return ribbonHeight }

var devtoolsAddr = flag.String("devtools", "", "require this loopback inspector address")

func installDevTools(win *gfx.WindowHandle) (string, bool) {
	opts := devtools.Options{ServerAddr: *devtoolsAddr, ExactAddress: *devtoolsAddr != ""}
	insp, err := devtools.InstallWindow(win, opts)
	if err != nil {
		if opts.ExactAddress {
			log.Fatal(err)
		}
		log.Printf("devtools: %v", err)
		return "", false
	}
	kitexdt.Register(insp)

	return insp.ServerAddr(), true
}

// RibbonShellStyle holds the styles of the ribbon shell.
type RibbonShellStyle struct {
	Root    style.Style
	Content style.Style
}

var ribbonShellStyle = RibbonShellStyle{
	Root: style.S().
		Display(style.DisplayFlex).
		FlexDirection(style.FlexColumn).
		Width(style.Pct(100)).
		Height(style.Pct(100)),
	Content: style.S().
		Display(style.DisplayFlex).
		FlexDirection(style.FlexColumn).
		Flex(1, 1, style.Px(0)).
		Width(style.Pct(100)).
		OverflowX(style.OverflowHidden).
		OverflowY(style.OverflowHidden),
}

type ribbonShellProps struct {
	ServerAddr string
}

// ribbonShell wraps an example with a strip of DevTools shortcuts.
var ribbonShell = kitex.FCC(
	"DevToolsRibbonShell",
	func(p ribbonShellProps, children ...kitex.Node) kitex.Node {
		s := ribbonShellStyle

		return ui.Box.Style(s.Root,
			ui.Box.Style(s.Content,
				kitex.Fragment(children...),
			),
			ribbonBar.Props(ribbonBarProps(p)),
		)
	},
)

// RibbonBarStyle holds the colors of the ribbon bar for one color scheme.
type RibbonBarStyle struct {
	Bar    style.Style
	Group  style.Style
	Item   style.Style
	Kbd    style.Style
	Server style.Style
}

func newRibbonBarStyle(dark bool) RibbonBarStyle {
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

	return RibbonBarStyle{
		Bar: style.S().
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
			Color(labelColor),
		Group: style.S().
			Display(style.DisplayFlex).
			AlignItems(style.AlignCenter).
			ColumnGap(16),
		Item: style.S().
			Display(style.DisplayFlex).
			AlignItems(style.AlignCenter).
			ColumnGap(6),
		Kbd: style.S().
			FontFamily("monospace").
			FontSize(11).
			Color(kbdColor).
			Background(kbdBg).
			Padding(2, 6).
			Border(style.BorderRounded(1, kbdBorder, 5)),
		Server: style.S().
			FontFamily("monospace").
			FontSize(11).
			Color(addrColor),
	}
}

type ribbonBarProps struct {
	ServerAddr string
}

// ribbonBar lists the DevTools shortcuts and the inspector address.
var ribbonBar = kitex.FC("DevToolsRibbonBar", func(p ribbonBarProps) kitex.Node {
	dark := ui.UseColorScheme() == gfx.ColorSchemeDark
	s := newRibbonBarStyle(dark)

	return ui.Box(ui.BoxProps{ID: "kite-devtools-ribbon", Style: s.Bar},
		ui.Box.Style(s.Group,
			kitex.Map(ribbonHints, func(h ribbonHint, _ int) kitex.Node {
				return keyHint.Props(keyHintProps{Key: h.Keys, Hint: h, Style: s})
			}),
		),
		kitex.If(p.ServerAddr != "", func() kitex.Node {
			return ui.Text.Style(s.Server,
				kitex.Text("http://"+p.ServerAddr),
			)
		}),
	)
})

type keyHintProps struct {
	Key   string
	Hint  ribbonHint
	Style RibbonBarStyle
}

// keyHint shows one keyboard shortcut next to its label.
var keyHint = kitex.FC("DevToolsKeyHint", func(p keyHintProps) kitex.Node {
	s := p.Style

	return ui.Box.Style(s.Item,
		ui.Box.Style(s.Kbd,
			kitex.Text(p.Hint.Keys),
		),
		ui.Text(ui.TextProps{},
			kitex.Text(p.Hint.Label),
		),
	)
})

type ribbonHint struct {
	Keys  string
	Label string
}

var ribbonHints = []ribbonHint{
	{"F12", "DevTools"},
	{"Ctrl+D", "X-Ray"},
	{"Ctrl+G", "Grid"},
	{"Ctrl+Shift+C", "Pick"},
}

func wrapWithRibbon(component kitex.Node, serverAddr string) kitex.Node {
	return ribbonShell.Props(ribbonShellProps{ServerAddr: serverAddr}, component)
}
