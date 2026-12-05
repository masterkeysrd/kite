package element

import (
	"fmt"
	"time"

	"github.com/masterkeysrd/kite/core/animation"
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/gfx/style"
)

const indeterminateSpan = 40 // percent of the track the moving segment covers

// ProgressElement shows how far a task has come, like an HTML progress. It is
// determinate when it has a value and indeterminate when it does not: the
// filled segment then slides back and forth while the element is connected.
type ProgressElement struct {
	elementBase[ProgressElement]
	value         float32
	max           float32
	indeterminate bool
	spacer, fill  *ViewElement
	fillStyle     style.Style
	playback      *animation.Playback
	forward       bool
}

var (
	_ Element       = (*ProgressElement)(nil)
	_ dom.Lifecycle = (*ProgressElement)(nil)
)

var (
	progressTrack = style.S().
			Display(style.DisplayInlineFlex).
			AlignItems(style.AlignStretch).
			Width(style.Px(160)).
			Height(style.Px(8)).
			Background(style.Hex("#dde8eb")).
			Border(style.BorderRounded(0, style.Transparent, 4)).
			OverflowX(style.OverflowHidden).
			OverflowY(style.OverflowHidden)
	progressFill = style.S().
			Flex(style.FlexItem{Basis: style.Auto()}).
			Background(controlAccent).
			Border(style.BorderRounded(0, style.Transparent, 4))
)

// NewProgress creates a detached determinate progress bar in doc. value runs
// from 0 to the maximum, which is 1 unless [ProgressElement.SetMax] changes it.
func NewProgress(doc dom.Document, value float32) *ProgressElement {
	p := &ProgressElement{value: value, max: 1, forward: true}
	p.initBase(doc.CreateElement("progress", p), p, progressTrack)
	p.spacer = newUAView(doc, "ua-progress-spacer", style.S().Flex(style.FlexItem{Basis: style.Auto()}))
	p.fill = newUAView(doc, "ua-progress-fill", progressFill)
	root := doc.CreateElement("ua-progress-root", nil)
	root.AppendChild(p.spacer)
	root.AppendChild(p.fill)
	p.AttachUARoot(root)
	p.SetRole("progressbar")
	p.SetAttribute("aria-valuemin", "0")
	p.sync()
	return p
}

// Progress creates a detached determinate progress bar.
func Progress(value float32) *ProgressElement {
	return NewProgress(orphanDocument, value)
}

// Value returns the current value.
func (p *ProgressElement) Value() float32 { return p.value }

// Max returns the value that counts as complete.
func (p *ProgressElement) Max() float32 { return p.max }

// Indeterminate reports whether the bar is animating instead of showing a value.
func (p *ProgressElement) Indeterminate() bool { return p.indeterminate }

// Fraction returns the completed share from 0 to 1.
func (p *ProgressElement) Fraction() float32 {
	if p.max <= 0 {
		return 0
	}
	return min(max(p.value/p.max, 0), 1)
}

// SetValue sets the current value and returns the bar. It ends the
// indeterminate state.
func (p *ProgressElement) SetValue(v float32) *ProgressElement {
	p.value = v
	p.indeterminate = false
	p.sync()
	return p
}

// SetMax sets the value that counts as complete and returns the bar. Values
// that are not positive mean 1.
func (p *ProgressElement) SetMax(m float32) *ProgressElement {
	if m <= 0 {
		m = 1
	}
	p.max = m
	p.sync()
	return p
}

// SetIndeterminate switches between showing a value and animating, and returns the bar.
func (p *ProgressElement) SetIndeterminate(v bool) *ProgressElement {
	p.indeterminate = v
	p.sync()
	return p
}

// FillStyle styles the filled part of the bar and returns the bar. Use it to
// change the fill color or its corner radius.
func (p *ProgressElement) FillStyle(s style.Style) *ProgressElement {
	p.fillStyle = s
	p.sync()
	return p
}

func (p *ProgressElement) sync() {
	fill := style.S()
	if p.indeterminate {
		fill = fill.Width(style.Percent(indeterminateSpan))
		p.RemoveAttribute("aria-valuenow")
		p.RemoveAttribute("aria-valuemax")
		// A running animation owns the spacer; leave it alone so a re-render
		// does not send the segment back to the start.
		if p.playback == nil {
			p.spacer.Style(style.S().Width(style.Percent(0)))
			p.startAnimation()
		}
	} else {
		p.stopAnimation()
		fill = fill.Width(style.Percent(p.Fraction() * 100))
		p.SetAttribute("aria-valuenow", fmt.Sprint(p.value))
		p.SetAttribute("aria-valuemax", fmt.Sprint(p.max))
		p.spacer.Style(style.S().Width(style.Percent(0)))
	}
	p.fill.Style(progressFill.Merge(p.fillStyle).Merge(fill))
}

func (p *ProgressElement) stopAnimation() {
	if p.playback != nil {
		p.playback.Cancel()
		p.playback = nil
	}
}

// startAnimation slides the moving segment from one end of the track to the
// other, then back, until the bar is determinate or disconnected.
func (p *ProgressElement) startAnimation() {
	if !p.indeterminate || !p.IsConnected() || p.playback != nil {
		return
	}
	win, ok := dom.HostAs[animation.FrameScheduler](p.OwnerDocument())
	if !ok {
		return
	}
	from, to := 0.0, float64(100-indeterminateSpan)
	if !p.forward {
		from, to = to, from
	}
	tween := animation.Float(from, to, 900*time.Millisecond, func(v float64) {
		if p.IsConnected() {
			p.spacer.Style(style.S().Width(style.Percent(float32(v))))
		}
	}).Ease(animation.EaseInOutCubic).OnComplete(func() {
		p.playback = nil
		p.forward = !p.forward
		p.startAnimation()
	})
	p.playback = animation.Play(win, tween)
}

// OnConnected starts the indeterminate animation, if the bar needs one.
func (p *ProgressElement) OnConnected() { p.startAnimation() }

// OnDisconnected stops the indeterminate animation.
func (p *ProgressElement) OnDisconnected() { p.stopAnimation() }
