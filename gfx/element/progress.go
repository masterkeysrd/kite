package element

import (
	"fmt"
	"time"

	"github.com/masterkeysrd/kite/core/animation"
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/gfx/style"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
)

const indeterminateSpan = 40 // percent of the track the moving segment covers

// ProgressElement shows how far a task has come, like an HTML progress. It is
// determinate when it has a value and indeterminate when it does not: the
// filled segment then sweeps back and forth via a declarative paint-only
// transform animation while visible on screen.
type ProgressElement struct {
	elementBase[ProgressElement]
	value         float32
	max           float32
	indeterminate bool
	fill          *BoxElement
	fillStyle     style.Style
}

var _ Element = (*ProgressElement)(nil)

var (
	progressTrack = style.S().
			Display(style.DisplayInlineFlex).
			AlignItems(style.AlignStretch).
			Width(style.Px(160)).
			Height(style.Px(8)).
			Background(uaTrackBg).
			Border(style.BorderRounded(0, style.Transparent, 4)).
			OverflowX(style.OverflowHidden).
			OverflowY(style.OverflowHidden).
			Media(uaDarkQuery, style.S().Background(uaDarkTrackBg))
	progressFill = style.S().
			Flex(0, 0).
			Background(controlAccent).
			Border(style.BorderRounded(0, style.Transparent, 4)).
			Media(uaDarkQuery, style.S().Background(uaDarkAccent))
	// 40% fill translated by 150% of its own width travels from 0% to 60% of the track.
	progressSweep = &style.Animation{
		From:      style.S().Transform(style.TranslateX(style.Pct(0))),
		To:        style.S().Transform(style.TranslateX(style.Pct(150))),
		Duration:  900 * time.Millisecond,
		Ease:      animation.EaseInOutCubic,
		Direction: style.AnimationAlternate,
		Infinite:  true,
	}
)

// NewProgress creates a detached determinate progress bar in doc. value runs
// from 0 to the maximum, which is 1 unless [ProgressElement.SetMax] changes it.
func NewProgress(doc dom.Document, value float32) *ProgressElement {
	p := &ProgressElement{value: value, max: 1}
	p.initBase(doc.CreateElement("progress", p), p, elementStyles{Default: &progressTrack})
	p.fill = newUABox(doc, "ua-progress-fill", progressFill)
	root := doc.CreateElement("ua-progress-root", nil)
	root.AppendChild(p.fill)
	internaldom.AttachUARoot(p, root)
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
	p.assertMutable()
	p.value = v
	p.indeterminate = false
	p.sync()
	return p
}

// SetMax sets the value that counts as complete and returns the bar. Values
// that are not positive mean 1.
func (p *ProgressElement) SetMax(m float32) *ProgressElement {
	p.assertMutable()
	if m <= 0 {
		m = 1
	}
	p.max = m
	p.sync()
	return p
}

// SetIndeterminate switches between showing a value and animating, and returns the bar.
func (p *ProgressElement) SetIndeterminate(v bool) *ProgressElement {
	p.assertMutable()
	p.indeterminate = v
	p.sync()
	return p
}

// FillStyle styles the filled part of the bar and returns the bar. Use it to
// change the fill color or its corner radius.
func (p *ProgressElement) FillStyle(s style.Style) *ProgressElement {
	p.assertMutable()
	p.fillStyle = s
	p.sync()
	return p
}

func (p *ProgressElement) sync() {
	fill := style.S()
	if p.indeterminate {
		fill = fill.Width(style.Pct(indeterminateSpan)).Animation(progressSweep)
		p.RemoveAttribute("aria-valuenow")
		p.RemoveAttribute("aria-valuemax")
	} else {
		fill = fill.Width(style.Pct(p.Fraction() * 100)).Animation(nil)
		p.SetAttribute("aria-valuenow", fmt.Sprint(p.value))
		p.SetAttribute("aria-valuemax", fmt.Sprint(p.max))
	}
	p.fill.Style(progressFill.Merge(p.fillStyle).Merge(fill))
}
