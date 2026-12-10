package main

import (
	"image"
	"image/color"
	"math"
	"slices"
	"strings"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/examples/gfx/demoutil"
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

// GalleryStyle holds the styles of App.
type GalleryStyle struct {
	Page, Card, Filter style.Style
}

var galleryStyle = GalleryStyle{
	Page:   demoutil.PageStyle.Padding(20),
	Card:   demoutil.PanelCardStyle.Padding(18).Height(style.Pct(100)),
	Filter: style.S().Width(style.Pct(100)).MarginBottom(10),
}

// App is a photo gallery with a name filter and a full-screen viewer.
var App = kitex.FC("GalleryApp", func(kitex.NoProps) kitex.Node {
	s := galleryStyle
	filter, setFilter := kitex.UseState("")
	opened, setOpened := kitex.UseState("")
	zoom, setZoom := kitex.UseState(0)
	thumbs := kitex.UseRef(map[string]*element.ButtonElement{})

	visible := slices.DeleteFunc(slices.Clone(photos), func(p photo) bool {
		return !matches(p, filter())
	})
	index := slices.IndexFunc(visible, func(p photo) bool {
		return p.Name == opened()
	})

	open := func(name string) {
		setOpened(name)
		setZoom(0)
	}

	closeViewer := func() {
		name := opened()
		setOpened("")
		setZoom(0)
		if el := thumbs.Current[name]; el != nil {
			el.Focus()
		}
	}

	register := func(name string, el *element.ButtonElement) {
		thumbs.Current[name] = el
	}

	showAt := func(i int) {
		open(visible[i].Name)
	}

	return gfx.View.Style(s.Page,
		gfx.View.Style(s.Card,
			GalleryHeader.Props(GalleryHeaderProps{Shown: len(visible), Total: len(photos)}),
			gfx.TextInput(gfx.TextInputProps{
				ID:              "filter",
				AccessibleLabel: "Filter photos",
				Placeholder:     "Filter by name",
				Value:           filter(),
				Style:           s.Filter,
				OnChange:        setFilter,
			}),
			PhotoGrid.Props(PhotoGridProps{
				Photos:   visible,
				Filter:   filter(),
				OnOpen:   open,
				Register: register,
			}),
		),
		kitex.If(index >= 0, func() kitex.Node {
			return Viewer.Props(ViewerProps{
				Photos:  visible,
				Index:   index,
				Zoom:    zoom(),
				OnShow:  showAt,
				OnZoom:  setZoom,
				OnClose: closeViewer,
			})
		}),
	)
})

// GalleryHeaderStyle holds the styles of GalleryHeader.
type GalleryHeaderStyle struct {
	Header, Eyebrow, Title, Count style.Style
}

var galleryHeaderStyle = GalleryHeaderStyle{
	Header: style.S().
		Display(style.DisplayFlex).
		AlignItems(style.AlignCenter).
		JustifyContent(style.JustifyBetween).
		MarginBottom(10),
	Eyebrow: demoutil.EyebrowStyle,
	Title:   style.S().FontSize(26).FontWeight(style.FontWeightBold),
	Count:   demoutil.SubtitleStyle,
}

// GalleryHeaderProps configures a GalleryHeader.
type GalleryHeaderProps struct {
	Shown int
	Total int
}

// GalleryHeader shows the title and how many photos match the filter.
var GalleryHeader = kitex.FC("GalleryHeader", func(p GalleryHeaderProps) kitex.Node {
	s := galleryHeaderStyle

	return gfx.View.Style(s.Header,
		gfx.View(gfx.ViewProps{},
			gfx.View.Style(s.Eyebrow,
				kitex.Text("LIBRARY   /   PHOTOS"),
			),
			gfx.View.Style(s.Title,
				kitex.Text("Gallery"),
			),
		),
		gfx.View(gfx.ViewProps{ID: "count", Style: s.Count},
			kitex.Textf("%d of %d photos", p.Shown, p.Total),
		),
	)
})

// PhotoGridStyle holds the styles of PhotoGrid.
type PhotoGridStyle struct {
	Grid, Empty style.Style
}

var photoGridStyle = PhotoGridStyle{
	Grid: style.S().
		Display(style.DisplayFlex).
		FlexWrap(style.FlexWrapOn).
		AlignContent(style.AlignStart).
		Height(style.Px(390)).
		OverflowY(style.OverflowAuto).
		OverflowX(style.OverflowHidden).
		ScrollbarY(true),
	Empty: style.S().Color(demoutil.Muted).Padding(14, 4),
}

// PhotoGridProps configures a PhotoGrid.
type PhotoGridProps struct {
	Photos   []photo
	Filter   string
	OnOpen   func(name string)
	Register func(name string, el *element.ButtonElement)
}

// PhotoGrid lays out the thumbnails, or a note when the filter matches none.
var PhotoGrid = kitex.FC("PhotoGrid", func(p PhotoGridProps) kitex.Node {
	s := photoGridStyle

	return gfx.View(gfx.ViewProps{ID: "grid", Style: s.Grid},
		kitex.If(len(p.Photos) == 0, func() kitex.Node {
			return gfx.View(gfx.ViewProps{ID: "empty", Style: s.Empty},
				kitex.Textf("No photos match “%s”.", strings.TrimSpace(p.Filter)),
			)
		}),
		kitex.Map(p.Photos, func(ph photo, _ int) kitex.Node {
			return Thumb.Props(ThumbProps{
				Key:      ph.Name,
				Photo:    ph,
				OnOpen:   p.OnOpen,
				Register: p.Register,
			})
		}),
	)
})

// ThumbStyle holds the styles of Thumb.
type ThumbStyle struct {
	Thumb, Image, Caption style.Style
}

var thumbStyle = ThumbStyle{
	Thumb: style.S().
		Display(style.DisplayBlock).
		Width(style.Px(thumbWidth+12)).
		Margin(0, 12, 12, 0).
		Padding(6).
		TextAlign(style.TextAlignLeft).
		Border(style.BorderRounded(1, style.Transparent, 12)).
		FocusVisible(&demoutil.FocusRing).
		Hover(&demoutil.QuietHoverStyle),

	Image: style.S().
		Width(style.Px(thumbWidth)).
		Height(style.Px(thumbHeight)).
		Border(style.BorderRounded(1, demoutil.Line, 8)).
		Media(demoutil.DarkQuery, style.S().
			Border(style.BorderRounded(1, demoutil.DarkLine, 8))),

	Caption: style.S().FontSize(13).Margin(6, 0, 0, 2),
}

// ThumbProps configures a Thumb.
type ThumbProps struct {
	Key      string
	Photo    photo
	OnOpen   func(name string)
	Register func(name string, el *element.ButtonElement)
}

// Thumb is a photo thumbnail that opens the viewer when pressed.
var Thumb = kitex.FC("Thumb", func(p ThumbProps) kitex.Node {
	s := thumbStyle

	track := refFunc(func(n kitex.HostNode) {
		el, _ := n.(*element.ButtonElement)
		p.Register(p.Photo.Name, el)
	})

	open := func() {
		p.OnOpen(p.Photo.Name)
	}

	return gfx.Button(gfx.ButtonProps{
		ID:              "thumb-" + strings.ToLower(p.Photo.Name),
		AccessibleLabel: "Open " + p.Photo.Name,
		Style:           s.Thumb,
		Ref:             track,
		OnPress:         open,
	},
		gfx.Image(gfx.ImageProps{Source: p.Photo.Image, Style: s.Image}),
		gfx.View.Style(s.Caption,
			kitex.Text(p.Photo.Name),
		),
	)
})

// ViewerStyle holds the styles of Viewer.
type ViewerStyle struct {
	Backdrop, Stage, Heading style.Style
}

var viewerStyle = ViewerStyle{
	Backdrop: style.S().
		Width(style.Pct(100)).
		Height(style.Pct(100)).
		Background(style.RGBA(11, 15, 25, 205)).
		BackdropFilter(style.BackdropBlur(12)),

	Stage: style.S().
		Display(style.DisplayFlex).
		FlexDirection(style.FlexColumn).
		AlignItems(style.AlignCenter).
		JustifyContent(style.JustifyCenter).
		RowGap(12).
		Width(style.Pct(100)).
		Height(style.Pct(100)),

	Heading: style.S().Color(demoutil.DarkInk).FontSize(14),
}

// ViewerProps configures a Viewer.
type ViewerProps struct {
	Photos  []photo
	Index   int
	Zoom    int
	OnShow  func(index int)
	OnZoom  func(level int)
	OnClose func()
}

// Viewer is a modal photo viewer with paging and zoom controls.
var Viewer = kitex.FC("Viewer", func(p ViewerProps) kitex.Node {
	s := viewerStyle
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
			stuck := el != nil && el.IsDisabled() && doc != nil && doc.IsFocused(el)
			if stuck && fallback != nil {
				fallback.Focus()
			}
		}
	})

	n := len(p.Photos)
	current := p.Photos[p.Index]
	scale := zoomLevels[p.Zoom]

	show := func(delta int) {
		p.OnShow((p.Index + delta + n) % n)
	}

	zoom := func(delta int) {
		p.OnZoom(min(max(p.Zoom+delta, 0), len(zoomLevels)-1))
	}

	showPrev := func() {
		show(-1)
	}

	showNext := func() {
		show(1)
	}

	zoomOutOne := func() {
		zoom(-1)
	}

	zoomInOne := func() {
		zoom(1)
	}

	onKeyDown := func(e *event.KeyEvent) {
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
	}

	onStageClick := func(e *event.MouseEvent) {
		t, ok := e.Target().(dom.Node)
		if ok && backdrop.Current != nil && t == dom.Node(backdrop.Current) {
			p.OnClose()
		}
	}

	return gfx.Overlay(gfx.OverlayProps{
		ID:              "viewer",
		Role:            "dialog",
		Style:           s.Backdrop,
		AccessibleLabel: current.Name,
		Config:          element.OverlayConfig{ZIndex: 50},
		OnKeyDown:       onKeyDown,
	},
		gfx.View(gfx.ViewProps{
			ID:      "viewer-stage",
			Ref:     backdrop,
			Style:   s.Stage,
			OnClick: onStageClick,
		},
			gfx.View(gfx.ViewProps{ID: "viewer-caption", Style: s.Heading},
				kitex.Textf(
					"%s  ·  %d of %d  ·  %d%%",
					current.Name, p.Index+1, n, int(scale*100),
				),
			),
			ViewerFrame.Props(ViewerFrameProps{Photo: current, Scale: scale}),
			ViewerControls.Props(ViewerControlsProps{
				ZoomMin:   p.Zoom == 0,
				ZoomMax:   p.Zoom == len(zoomLevels)-1,
				ZoomIn:    zoomIn,
				ZoomOut:   zoomOut,
				Close:     closeButton,
				OnPrev:    showPrev,
				OnNext:    showNext,
				OnZoomIn:  zoomInOne,
				OnZoomOut: zoomOutOne,
				OnClose:   p.OnClose,
			}),
		),
	)
})

// ViewerFrameStyle holds the styles of ViewerFrame.
type ViewerFrameStyle struct {
	Frame style.Style
}

var viewerFrameStyle = ViewerFrameStyle{
	Frame: style.S().
		Width(style.Px(fitWidth + 80)).
		Height(style.Px(fitHeight)).
		OverflowX(style.OverflowAuto).
		OverflowY(style.OverflowAuto).
		Background(style.Hex("#0b101b")).
		Border(style.BorderRounded(1, style.Hex("#263042"), 10)),
}

// ViewerFrameProps configures a ViewerFrame.
type ViewerFrameProps struct {
	Photo photo
	Scale float32
}

// ViewerFrame shows one photo at the given scale inside a scrollable frame.
var ViewerFrame = kitex.FC("ViewerFrame", func(p ViewerFrameProps) kitex.Node {
	s := viewerFrameStyle

	fit := style.S().
		Width(style.Px(fitWidth * p.Scale)).
		Height(style.Px(fitHeight * p.Scale))

	return gfx.View(gfx.ViewProps{ID: "viewer-frame", Key: p.Photo.Name, Style: s.Frame},
		gfx.Image(gfx.ImageProps{
			ID:              "viewer-image",
			Source:          p.Photo.Image,
			AccessibleLabel: p.Photo.Name,
			Style:           fit,
		}),
	)
})

// ViewerControlsStyle holds the styles of ViewerControls.
type ViewerControlsStyle struct {
	Controls style.Style
}

var viewerControlsStyle = ViewerControlsStyle{
	Controls: style.S().
		Display(style.DisplayFlex).
		AlignItems(style.AlignCenter).
		ColumnGap(8),
}

// ViewerControlsProps configures ViewerControls.
type ViewerControlsProps struct {
	ZoomMin   bool
	ZoomMax   bool
	ZoomIn    kitex.RefSetter
	ZoomOut   kitex.RefSetter
	Close     kitex.RefSetter
	OnPrev    func()
	OnNext    func()
	OnZoomIn  func()
	OnZoomOut func()
	OnClose   func()
}

// ViewerControls is the toolbar under the photo.
var ViewerControls = kitex.FC("ViewerControls", func(p ViewerControlsProps) kitex.Node {
	s := viewerControlsStyle

	return gfx.View.Style(s.Controls,
		ViewerControl.Props(ViewerControlProps{
			ID:         "viewer-prev",
			Label:      "Previous",
			Accessible: "Previous photo",
			OnPress:    p.OnPrev,
		}),
		ViewerControl.Props(ViewerControlProps{
			ID:         "viewer-next",
			Label:      "Next",
			Accessible: "Next photo",
			OnPress:    p.OnNext,
		}),
		ViewerControl.Props(ViewerControlProps{
			ID:         "viewer-zoom-out",
			Label:      "Zoom out",
			Accessible: "Zoom out",
			Disabled:   p.ZoomMin,
			Ref:        p.ZoomOut,
			OnPress:    p.OnZoomOut,
		}),
		ViewerControl.Props(ViewerControlProps{
			ID:         "viewer-zoom-in",
			Label:      "Zoom in",
			Accessible: "Zoom in",
			Disabled:   p.ZoomMax,
			Ref:        p.ZoomIn,
			OnPress:    p.OnZoomIn,
		}),
		ViewerControl.Props(ViewerControlProps{
			ID:         "viewer-close",
			Label:      "Close",
			Accessible: "Close viewer",
			Ref:        p.Close,
			OnPress:    p.OnClose,
		}),
	)
})

// ViewerControlStyle holds the styles of ViewerControl.
type ViewerControlStyle struct {
	Button style.Style
}

var viewerControlStyle = newViewerControlStyle()

func newViewerControlStyle() ViewerControlStyle {
	darkHover := style.S().Background(demoutil.SidebarBorder)

	return ViewerControlStyle{
		Button: style.S().
			Padding(7, 14).
			Color(demoutil.DarkInk).
			Border(style.BorderRounded(1, demoutil.Slate, 8)).
			FocusVisible(&demoutil.FocusRing).
			Hover(&darkHover).
			Disabled(&style.Style{}),
	}
}

// ViewerControlProps configures a ViewerControl.
type ViewerControlProps struct {
	ID         string
	Label      string
	Accessible string
	Disabled   bool
	Ref        kitex.RefSetter
	OnPress    func()
}

// ViewerControl is one button in the viewer toolbar.
var ViewerControl = kitex.FC("ViewerControl", func(p ViewerControlProps) kitex.Node {
	s := viewerControlStyle

	return gfx.Button(gfx.ButtonProps{
		ID:              p.ID,
		AccessibleLabel: p.Accessible,
		Style:           s.Button,
		Disabled:        p.Disabled,
		Ref:             p.Ref,
		OnPress:         p.OnPress,
	},
		kitex.Text(p.Label),
	)
})

type refFunc func(kitex.HostNode)

func (f refFunc) SetHostRef(n kitex.HostNode) { f(n) }

func matches(p photo, filter string) bool {
	name := strings.ToLower(p.Name)
	return strings.Contains(name, strings.ToLower(strings.TrimSpace(filter)))
}

// The photos are drawn in code, so the example needs no image files.
const (
	photoWidth  = 360
	photoHeight = 240
)

type photo struct {
	Name  string
	Image image.Image
}

type rgb [3]float64

// shade maps a position (u and v run from 0 to 1) to a color.
type shade func(u, v float64) (r, g, b float64)

func paint(draw shade) image.Image {
	img := image.NewNRGBA(image.Rect(0, 0, photoWidth, photoHeight))
	for y := range photoHeight {
		for x := range photoWidth {
			r, g, b := draw(float64(x)/(photoWidth-1), float64(y)/(photoHeight-1))
			img.SetNRGBA(x, y, color.NRGBA{
				R: channel(r),
				G: channel(g),
				B: channel(b),
				A: 255,
			})
		}
	}
	return img
}

func channel(v float64) uint8 { return uint8(math.Round(math.Min(1, math.Max(0, v)) * 255)) }

func mix(a, b, t float64) float64 { return a + (b-a)*t }

func blend(from, to rgb, t float64) (float64, float64, float64) {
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
		r, g, b := blend(rgb{0.02, 0.05, 0.16}, rgb{0.05, 0.35, 0.40}, v)
		band := 0.5 + 0.5*math.Sin(u*9+math.Sin(v*5)*2.2)
		glow := smooth(0.25, 0.9, band) * smooth(0.0, 0.7, 1-v)
		return mix(r, 0.35, glow), mix(g, 0.95, glow), mix(b, 0.6, glow)
	})},
	{"Dunes", paint(func(u, v float64) (float64, float64, float64) {
		r, g, b := blend(rgb{0.98, 0.78, 0.55}, rgb{0.97, 0.55, 0.33}, v)
		for i, tone := range []rgb{{0.86, 0.5, 0.28}, {0.72, 0.37, 0.2}, {0.52, 0.26, 0.15}} {
			ridge := 0.45 + 0.17*float64(i) + 0.07*math.Sin(u*(4+2*float64(i))+float64(i)*1.7)
			cover := smooth(ridge, ridge+0.012, v)
			r, g, b = mix(r, tone[0], cover), mix(g, tone[1], cover), mix(b, tone[2], cover)
		}
		return r, g, b
	})},
	{"Tidepool", paint(func(u, v float64) (float64, float64, float64) {
		d := math.Hypot((u-0.5)*1.5, v-0.5)
		r, g, b := blend(rgb{0.65, 0.93, 0.9}, rgb{0.02, 0.28, 0.4}, smooth(0, 0.75, d))
		ring := 0.5 + 0.5*math.Cos(d*46)
		return mix(r, 1, ring*0.16), mix(g, 1, ring*0.16), mix(b, 1, ring*0.16)
	})},
	{"Ember", paint(func(u, v float64) (float64, float64, float64) {
		t := u*0.55 + (1-v)*0.65
		t += 0.06 * math.Sin(u*14) * math.Sin(v*9)
		if t < 0.45 {
			return blend(rgb{0.05, 0.02, 0.04}, rgb{0.65, 0.1, 0.05}, t/0.45)
		}
		return blend(rgb{0.65, 0.1, 0.05}, rgb{1, 0.85, 0.35}, (t-0.45)/0.55)
	})},
	{"Moss", paint(func(u, v float64) (float64, float64, float64) {
		cell := 0.5 + 0.5*math.Sin(u*38)*math.Sin(v*26)
		r, g, b := blend(rgb{0.1, 0.24, 0.12}, rgb{0.45, 0.68, 0.3}, cell)
		fog := smooth(0.3, 1, v) * 0.35
		return mix(r, 0.85, fog), mix(g, 0.92, fog), mix(b, 0.8, fog)
	})},
	{"Dusk", paint(func(u, v float64) (float64, float64, float64) {
		horizon := 0.62
		if v > horizon {
			depth := (v - horizon) / (1 - horizon)
			r, g, b := blend(rgb{0.11, 0.07, 0.2}, rgb{0.04, 0.03, 0.09}, depth)
			glint := smooth(0.06, 0, math.Abs(u-0.5)) * smooth(1, horizon, v)
			glint *= 0.5 + 0.5*math.Sin(v*90)
			return mix(r, 1, glint*0.5), mix(g, 0.7, glint*0.5), mix(b, 0.4, glint*0.5)
		}
		r, g, b := blend(rgb{0.25, 0.14, 0.45}, rgb{1, 0.55, 0.3}, v/horizon)
		sun := smooth(0.14, 0.1, math.Hypot((u-0.5)*1.5, v-0.52))
		return mix(r, 1, sun), mix(g, 0.9, sun), mix(b, 0.6, sun)
	})},
	{"Ridge", paint(func(u, v float64) (float64, float64, float64) {
		r, g, b := blend(rgb{0.78, 0.88, 0.96}, rgb{0.95, 0.97, 1}, v)
		for i, tone := range []rgb{{0.62, 0.74, 0.87}, {0.38, 0.52, 0.72}, {0.17, 0.27, 0.46}} {
			sway := math.Abs(math.Sin(u*(3+float64(i)*1.5) + float64(i)))
			crest := 0.3 + 0.2*float64(i) + 0.12*sway
			cover := smooth(crest, crest+0.012, v)
			r, g, b = mix(r, tone[0], cover), mix(g, tone[1], cover), mix(b, tone[2], cover)
		}
		return r, g, b
	})},
	{"Lagoon", paint(func(u, v float64) (float64, float64, float64) {
		wave := math.Sin(v*38+math.Sin(u*7)*1.8) * 0.5
		r, g, b := blend(rgb{0.03, 0.4, 0.5}, rgb{0.3, 0.85, 0.85}, 0.5+wave*0.5)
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
