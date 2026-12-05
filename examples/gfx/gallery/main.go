package main

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"strings"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/examples/gfx/internal/preview"
	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/element"
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/kitex"
)

const (
	thumbWidth  = 160
	thumbHeight = 107
	fitWidth    = 480
	fitHeight   = 320
)

var zoomLevels = []float32{1, 1.5, 2, 3}

type Styles struct {
	Page, Card, Header, Eyebrow, Title, Count style.Style
	Filter, Grid, Thumb, ThumbImage, Caption  style.Style
	Empty, Backdrop, Stage, Heading, Frame    style.Style
	Controls, Control, Spacer                 style.Style
}

var (
	teal      = style.Hex("#116f73")
	line      = style.Hex("#c9d9df")
	focusRing = style.S().Outline(style.Outline{Width: 2, Offset: 1, Color: style.Hex("#f1ae58")})
	paleHover = style.S().Background(style.Hex("#edf3f5"))
	darkHover = style.S().Background(style.Hex("#2b4750"))
	grow      = style.FlexItem{Grow: 1, Shrink: 1, Basis: style.Px(0)}
)

var styles = Styles{
	Page: style.S().
		Width(style.Percent(100)).
		Height(style.Percent(100)).
		Padding(style.EdgesAll(20)).
		Background(style.Hex("#edf3f5")),

	Card: style.S().
		Height(style.Percent(100)).
		Padding(style.EdgesAll(16)).
		Background(style.Hex("#ffffff")).
		Border(style.BorderRounded(1, line, 14)).
		BoxShadow(style.BoxShadow{OffsetY: 5, Blur: 14, Color: style.RGBA(23, 52, 64, 36)}),

	Header: style.S().
		Display(style.DisplayFlex).
		AlignItems(style.AlignCenter).
		JustifyContent(style.JustifyBetween).
		Margin(style.EdgesTRBL(0, 0, 10, 0)),

	Eyebrow: style.S().FontSize(12).FontWeight(style.FontWeightBold),
	Title:   style.S().FontSize(26).FontWeight(style.FontWeightBold),
	Count:   style.S().FontSize(13).Color(style.Hex("#486670")),
	Filter:  style.S().Width(style.Percent(100)).Margin(style.EdgesTRBL(0, 0, 10, 0)),

	Grid: style.S().
		Height(style.Px(390)).
		OverflowY(style.OverflowAuto).
		OverflowX(style.OverflowHidden).
		ScrollbarY(true),

	Thumb: style.S().
		Display(style.DisplayBlock).
		Width(style.Px(thumbWidth + 12)).
		Margin(style.EdgesTRBL(0, 12, 12, 0)).
		Padding(style.EdgesAll(6)).
		TextAlign(style.TextAlignLeft).
		Border(style.BorderRounded(1, style.Transparent, 12)).
		FocusVisible(&focusRing).
		Hover(&paleHover),

	ThumbImage: style.S().
		Width(style.Px(thumbWidth)).
		Height(style.Px(thumbHeight)).
		Border(style.BorderRounded(1, line, 8)),

	Caption: style.S().FontSize(13).Margin(style.EdgesTRBL(6, 0, 0, 2)),
	Empty:   style.S().Color(style.Hex("#7c9099")).Padding(style.EdgesXY(4, 14)),

	Backdrop: style.S().
		Width(style.Percent(100)).
		Height(style.Percent(100)).
		Background(style.RGBA(7, 16, 20, 235)),

	Stage: style.S().
		Display(style.DisplayFlex).
		FlexDirection(style.FlexColumn).
		AlignItems(style.AlignCenter).
		JustifyContent(style.JustifyCenter).
		Gap(style.Gap{Row: 12}).
		Width(style.Percent(100)).
		Height(style.Percent(100)),

	Heading: style.S().Color(style.Hex("#e8f1f3")).FontSize(14),

	Frame: style.S().
		Width(style.Px(fitWidth + 80)).
		Height(style.Px(fitHeight)).
		OverflowX(style.OverflowAuto).
		OverflowY(style.OverflowAuto).
		Background(style.Hex("#0b1418")).
		Border(style.BorderRounded(1, style.Hex("#2b4750"), 10)),

	Controls: style.S().
		Display(style.DisplayFlex).
		AlignItems(style.AlignCenter).
		Gap(style.Gap{Column: 8}),

	Control: style.S().
		Padding(style.EdgesXY(14, 7)).
		Color(style.Hex("#e8f1f3")).
		Border(style.BorderRounded(1, style.Hex("#3b5a64"), 8)).
		FocusVisible(&focusRing).
		Hover(&darkHover).
		Disabled(&style.Style{}),

	Spacer: style.S().Flex(style.FlexItem{Grow: 1, Shrink: 1, Basis: style.Px(0)}),
}

type refFunc func(kitex.HostNode)

func (f refFunc) SetHostRef(n kitex.HostNode) { f(n) }

func matches(p photo, filter string) bool {
	return strings.Contains(strings.ToLower(p.Name), strings.ToLower(strings.TrimSpace(filter)))
}

type ViewerProps struct {
	Photos  []photo
	Index   int
	Zoom    int
	OnShow  func(index int)
	OnZoom  func(level int)
	OnClose func()
}

var Viewer = kitex.FC("Viewer", func(p ViewerProps) kitex.Node {
	closeButton := kitex.UseRef[*element.ButtonElement](nil)
	backdrop := kitex.UseRef[*element.ViewElement](nil)
	zoomIn := kitex.UseRef[*element.ButtonElement](nil)
	zoomOut := kitex.UseRef[*element.ButtonElement](nil)
	getDoc := gfx.UseDocument()
	kitex.UseLayoutEffect(func() {
		if el := closeButton.Current; el != nil {
			el.Focus()
		}
	})
	// A disabled button keeps focus, and the engine drops key events aimed at
	// it, so the shortcuts would go dead once a zoom limit is reached. Hand
	// focus to Close instead.
	kitex.UseLayoutEffectEveryRender(func() {
		doc, fallback := getDoc(), closeButton.Current
		for _, el := range []*element.ButtonElement{zoomIn.Current, zoomOut.Current} {
			if el != nil && fallback != nil && doc != nil && el.IsDisabled() && doc.IsFocused(el) {
				fallback.Focus()
			}
		}
	})

	n := len(p.Photos)
	current := p.Photos[p.Index]
	show := func(delta int) { p.OnShow((p.Index + delta + n) % n) }
	zoom := func(delta int) {
		p.OnZoom(min(max(p.Zoom+delta, 0), len(zoomLevels)-1))
	}
	scale := zoomLevels[p.Zoom]

	control := func(id, label, accessible string, disabled bool, ref kitex.RefSetter, press func()) kitex.Node {
		return gfx.Button(gfx.ButtonProps{
			ID: id, AccessibleLabel: accessible, Style: styles.Control, Disabled: disabled,
			Ref: ref, OnPress: press,
		}, kitex.Text(label))
	}
	closeNode := gfx.Button(gfx.ButtonProps{
		ID: "viewer-close", AccessibleLabel: "Close viewer", Style: styles.Control,
		Ref: closeButton, OnPress: p.OnClose,
	}, kitex.Text("Close"))

	return gfx.Overlay(gfx.OverlayProps{
		ID:              "viewer",
		Role:            "dialog",
		Style:           styles.Backdrop,
		AccessibleLabel: current.Name,
		Config:          element.OverlayConfig{ZIndex: 50},
		OnKeyDown: func(e *event.KeyEvent) {
			switch {
			case e.MatchString("escape"):
				p.OnClose()
			case e.MatchString("left"):
				show(-1)
			case e.MatchString("right"):
				show(1)
			case e.Text == "+", e.Text == "=":
				zoom(1)
			case e.Text == "-":
				zoom(-1)
			default:
				return
			}
			e.PreventDefault()
		},
	},
		gfx.View(gfx.ViewProps{
			ID: "viewer-stage", Ref: backdrop, Style: styles.Stage,
			OnClick: func(e *event.MouseEvent) {
				if t, ok := e.Target().(dom.Node); ok && backdrop.Current != nil && t == dom.Node(backdrop.Current) {
					p.OnClose()
				}
			},
		},
			gfx.View(gfx.ViewProps{ID: "viewer-caption", Style: styles.Heading},
				kitex.Textf("%s  ·  %d of %d  ·  %d%%", current.Name, p.Index+1, n, int(scale*100)),
			),
			gfx.View(gfx.ViewProps{ID: "viewer-frame", Key: current.Name, Style: styles.Frame},
				gfx.Image(gfx.ImageProps{
					ID:              "viewer-image",
					Source:          current.Image,
					AccessibleLabel: current.Name,
					Style: style.S().
						Width(style.Px(fitWidth * scale)).
						Height(style.Px(fitHeight * scale)),
				}),
			),
			gfx.View(gfx.ViewProps{Style: styles.Controls},
				control("viewer-prev", "Previous", "Previous photo", false, nil, func() { show(-1) }),
				control("viewer-next", "Next", "Next photo", false, nil, func() { show(1) }),
				control("viewer-zoom-out", "Zoom out", "Zoom out", p.Zoom == 0, zoomOut, func() { zoom(-1) }),
				control("viewer-zoom-in", "Zoom in", "Zoom in", p.Zoom == len(zoomLevels)-1, zoomIn, func() { zoom(1) }),
				closeNode,
			),
		),
	)
})

var App = kitex.FC("GalleryApp", func(kitex.NoProps) kitex.Node {
	filter, setFilter := kitex.UseState("")
	opened, setOpened := kitex.UseState("")
	zoom, setZoom := kitex.UseState(0)
	thumbs := kitex.UseRef(map[string]*element.ButtonElement{})

	visible := make([]photo, 0, len(photos))
	for _, p := range photos {
		if matches(p, filter()) {
			visible = append(visible, p)
		}
	}
	index := -1
	for i, p := range visible {
		if p.Name == opened() {
			index = i
		}
	}

	closeViewer := func() {
		name := opened()
		setOpened("")
		setZoom(0)
		if el := thumbs.Current[name]; el != nil {
			el.Focus()
		}
	}

	cards := make([]kitex.Node, len(visible))
	for i, p := range visible {
		cards[i] = gfx.Button(gfx.ButtonProps{
			ID:              "thumb-" + strings.ToLower(p.Name),
			Key:             p.Name,
			AccessibleLabel: "Open " + p.Name,
			Style:           styles.Thumb,
			Ref: refFunc(func(n kitex.HostNode) {
				thumbs.Current[p.Name], _ = n.(*element.ButtonElement)
			}),
			OnPress: func() { setOpened(p.Name); setZoom(0) },
		},
			gfx.Image(gfx.ImageProps{Source: p.Image, Style: styles.ThumbImage}),
			gfx.View(gfx.ViewProps{Style: styles.Caption}, kitex.Text(p.Name)),
		)
	}
	if len(cards) == 0 {
		cards = append(cards, gfx.View(gfx.ViewProps{ID: "empty", Style: styles.Empty},
			kitex.Textf("No photos match “%s”.", strings.TrimSpace(filter()))))
	}

	var viewer kitex.Node
	if index >= 0 {
		viewer = Viewer.Props(ViewerProps{
			Photos:  visible,
			Index:   index,
			Zoom:    zoom(),
			OnShow:  func(i int) { setOpened(visible[i].Name); setZoom(0) },
			OnZoom:  setZoom,
			OnClose: closeViewer,
		})
	}

	return gfx.View(gfx.ViewProps{Style: styles.Page},
		gfx.View(gfx.ViewProps{Style: styles.Card},
			gfx.View(gfx.ViewProps{Style: styles.Header},
				gfx.View(gfx.ViewProps{},
					gfx.View(gfx.ViewProps{Style: styles.Eyebrow}, kitex.Text("LIBRARY   /   PHOTOS")),
					gfx.View(gfx.ViewProps{Style: styles.Title}, kitex.Text("Gallery")),
				),
				gfx.View(gfx.ViewProps{ID: "count", Style: styles.Count},
					kitex.Text(fmt.Sprintf("%d of %d photos", len(visible), len(photos))),
				),
			),
			gfx.TextInput(gfx.TextInputProps{
				ID:              "filter",
				AccessibleLabel: "Filter photos",
				Placeholder:     "Filter by name",
				Value:           filter(),
				Style:           styles.Filter,
				OnChange:        setFilter,
			}),
			gfx.View(gfx.ViewProps{ID: "grid", Style: styles.Grid.
				Display(style.DisplayFlex).FlexWrap(style.FlexWrapOn).AlignContent(style.AlignStart)}, cards...),
		),
		viewer,
	)
})

// The photos are drawn in code, so the example needs no image files.
const (
	photoWidth  = 360
	photoHeight = 240
)

type photo struct {
	Name  string
	Image image.Image
}

// shade maps a position (u and v run from 0 to 1) to a color.
type shade func(u, v float64) (r, g, b float64)

func paint(draw shade) image.Image {
	img := image.NewNRGBA(image.Rect(0, 0, photoWidth, photoHeight))
	for y := range photoHeight {
		for x := range photoWidth {
			r, g, b := draw(float64(x)/(photoWidth-1), float64(y)/(photoHeight-1))
			img.SetNRGBA(x, y, color.NRGBA{R: channel(r), G: channel(g), B: channel(b), A: 255})
		}
	}
	return img
}

func channel(v float64) uint8 { return uint8(math.Round(math.Min(1, math.Max(0, v)) * 255)) }

func mix(a, b, t float64) float64 { return a + (b-a)*t }

func blend(from, to [3]float64, t float64) (float64, float64, float64) {
	return mix(from[0], to[0], t), mix(from[1], to[1], t), mix(from[2], to[2], t)
}

func hue(h, s, v float64) (float64, float64, float64) {
	h = math.Mod(h, 1) * 6
	c := v * s
	x := c * (1 - math.Abs(math.Mod(h, 2)-1))
	m := v - c
	switch int(h) {
	case 0:
		return c + m, x + m, m
	case 1:
		return x + m, c + m, m
	case 2:
		return m, c + m, x + m
	case 3:
		return m, x + m, c + m
	case 4:
		return x + m, m, c + m
	default:
		return c + m, m, x + m
	}
}

func smooth(edge0, edge1, x float64) float64 {
	t := math.Min(1, math.Max(0, (x-edge0)/(edge1-edge0)))
	return t * t * (3 - 2*t)
}

var photos = []photo{
	{"Aurora", paint(func(u, v float64) (float64, float64, float64) {
		r, g, b := blend([3]float64{0.02, 0.05, 0.16}, [3]float64{0.05, 0.35, 0.40}, v)
		band := 0.5 + 0.5*math.Sin(u*9+math.Sin(v*5)*2.2)
		glow := smooth(0.25, 0.9, band) * smooth(0.0, 0.7, 1-v)
		return mix(r, 0.35, glow), mix(g, 0.95, glow), mix(b, 0.6, glow)
	})},
	{"Dunes", paint(func(u, v float64) (float64, float64, float64) {
		r, g, b := blend([3]float64{0.98, 0.78, 0.55}, [3]float64{0.97, 0.55, 0.33}, v)
		for i, tone := range [][3]float64{{0.86, 0.5, 0.28}, {0.72, 0.37, 0.2}, {0.52, 0.26, 0.15}} {
			ridge := 0.45 + 0.17*float64(i) + 0.07*math.Sin(u*(4+2*float64(i))+float64(i)*1.7)
			cover := smooth(ridge, ridge+0.012, v)
			r, g, b = mix(r, tone[0], cover), mix(g, tone[1], cover), mix(b, tone[2], cover)
		}
		return r, g, b
	})},
	{"Tidepool", paint(func(u, v float64) (float64, float64, float64) {
		d := math.Hypot((u-0.5)*1.5, v-0.5)
		r, g, b := blend([3]float64{0.65, 0.93, 0.9}, [3]float64{0.02, 0.28, 0.4}, smooth(0, 0.75, d))
		ring := 0.5 + 0.5*math.Cos(d*46)
		return mix(r, 1, ring*0.16), mix(g, 1, ring*0.16), mix(b, 1, ring*0.16)
	})},
	{"Ember", paint(func(u, v float64) (float64, float64, float64) {
		t := u*0.55 + (1-v)*0.65
		t += 0.06 * math.Sin(u*14) * math.Sin(v*9)
		if t < 0.45 {
			return blend([3]float64{0.05, 0.02, 0.04}, [3]float64{0.65, 0.1, 0.05}, t/0.45)
		}
		return blend([3]float64{0.65, 0.1, 0.05}, [3]float64{1, 0.85, 0.35}, (t-0.45)/0.55)
	})},
	{"Moss", paint(func(u, v float64) (float64, float64, float64) {
		cell := 0.5 + 0.5*math.Sin(u*38)*math.Sin(v*26)
		r, g, b := blend([3]float64{0.1, 0.24, 0.12}, [3]float64{0.45, 0.68, 0.3}, cell)
		fog := smooth(0.3, 1, v) * 0.35
		return mix(r, 0.85, fog), mix(g, 0.92, fog), mix(b, 0.8, fog)
	})},
	{"Dusk", paint(func(u, v float64) (float64, float64, float64) {
		horizon := 0.62
		if v > horizon {
			r, g, b := blend([3]float64{0.11, 0.07, 0.2}, [3]float64{0.04, 0.03, 0.09}, (v-horizon)/(1-horizon))
			glint := smooth(0.06, 0, math.Abs(u-0.5)) * smooth(1, horizon, v) * (0.5 + 0.5*math.Sin(v*90))
			return mix(r, 1, glint*0.5), mix(g, 0.7, glint*0.5), mix(b, 0.4, glint*0.5)
		}
		r, g, b := blend([3]float64{0.25, 0.14, 0.45}, [3]float64{1, 0.55, 0.3}, v/horizon)
		sun := smooth(0.14, 0.1, math.Hypot((u-0.5)*1.5, v-0.52))
		return mix(r, 1, sun), mix(g, 0.9, sun), mix(b, 0.6, sun)
	})},
	{"Ridge", paint(func(u, v float64) (float64, float64, float64) {
		r, g, b := blend([3]float64{0.78, 0.88, 0.96}, [3]float64{0.95, 0.97, 1}, v)
		for i, tone := range [][3]float64{{0.62, 0.74, 0.87}, {0.38, 0.52, 0.72}, {0.17, 0.27, 0.46}} {
			crest := 0.3 + 0.2*float64(i) + 0.12*math.Abs(math.Sin(u*(3+float64(i)*1.5)+float64(i)))
			cover := smooth(crest, crest+0.012, v)
			r, g, b = mix(r, tone[0], cover), mix(g, tone[1], cover), mix(b, tone[2], cover)
		}
		return r, g, b
	})},
	{"Lagoon", paint(func(u, v float64) (float64, float64, float64) {
		wave := math.Sin(v*38+math.Sin(u*7)*1.8) * 0.5
		r, g, b := blend([3]float64{0.03, 0.4, 0.5}, [3]float64{0.3, 0.85, 0.85}, 0.5+wave*0.5)
		shine := smooth(0.8, 1, math.Sin(u*5+v*21))
		return mix(r, 1, shine*0.35), mix(g, 1, shine*0.35), mix(b, 1, shine*0.35)
	})},
	{"Prism", paint(func(u, v float64) (float64, float64, float64) {
		angle := math.Atan2(v-0.5, (u-0.5)*1.5)/(2*math.Pi) + 0.5
		d := math.Hypot((u-0.5)*1.5, v-0.5)
		return hue(angle+d*0.3, 0.75, mix(1, 0.55, smooth(0.1, 0.8, d)))
	})},
}

func main() {
	preview.Run("Gallery", 640, 520, App())
}
