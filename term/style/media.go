package style

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
)

// ColorScheme is the host's preferred background appearance.
type ColorScheme = event.ColorScheme

const (
	ColorSchemeUnknown = event.ColorSchemeUnknown
	ColorSchemeDark    = event.ColorSchemeDark
	ColorSchemeLight   = event.ColorSchemeLight
)

type mediaOrientation uint8

const (
	orientationAny mediaOrientation = iota
	orientationPortrait
	orientationLandscape
)

// MediaContext bundles the host conditions evaluated against a [MediaQuery].
type MediaContext struct {
	Viewport    geom.Size
	ColorScheme ColorScheme
}

type mediaBranch struct {
	colorScheme ColorScheme
	orientation mediaOrientation
	negated     bool
	minWidth    float32
	maxWidth    float32
	minHeight   float32
	maxHeight   float32
	extraAnd    []mediaBranch
}

func (b mediaBranch) matchesSelf(ctx MediaContext) bool {
	if b.colorScheme != ColorSchemeUnknown && b.colorScheme != ctx.ColorScheme {
		return false
	}
	vp := ctx.Viewport
	switch b.orientation {
	case orientationPortrait:
		if vp.Height <= vp.Width {
			return false
		}
	case orientationLandscape:
		if vp.Width < vp.Height || (vp.Width == 0 && vp.Height == 0) {
			return false
		}
	}
	if b.minWidth > 0 && vp.Width < b.minWidth {
		return false
	}
	if b.maxWidth > 0 && vp.Width > b.maxWidth {
		return false
	}
	if b.minHeight > 0 && vp.Height < b.minHeight {
		return false
	}
	if b.maxHeight > 0 && vp.Height > b.maxHeight {
		return false
	}
	return true
}

func (b mediaBranch) matches(ctx MediaContext) bool {
	matched := b.matchesSelf(ctx)
	if matched {
		for _, sub := range b.extraAnd {
			if !sub.matches(ctx) {
				matched = false
				break
			}
		}
	}
	if b.negated {
		return !matched
	}
	return matched
}

func (b mediaBranch) equal(other mediaBranch) bool {
	if b.colorScheme != other.colorScheme ||
		b.orientation != other.orientation ||
		b.negated != other.negated ||
		b.minWidth != other.minWidth ||
		b.maxWidth != other.maxWidth ||
		b.minHeight != other.minHeight ||
		b.maxHeight != other.maxHeight ||
		len(b.extraAnd) != len(other.extraAnd) {
		return false
	}
	for i := range b.extraAnd {
		if !b.extraAnd[i].equal(other.extraAnd[i]) {
			return false
		}
	}
	return true
}

func (b mediaBranch) and(other mediaBranch) mediaBranch {
	if !b.negated && !other.negated && len(b.extraAnd) == 0 && len(other.extraAnd) == 0 {
		if merged, ok := b.mergeSimple(other); ok {
			return merged
		}
	}
	if b.negated {
		return mediaBranch{extraAnd: []mediaBranch{b, other}}
	}
	out := b
	out.extraAnd = append(slices.Clip(out.extraAnd), other)
	return out
}

func (b mediaBranch) formatParts() []string {
	var parts []string
	if b.minWidth > 0 {
		parts = append(parts, fmt.Sprintf("(min-width: %g)", b.minWidth))
	}
	if b.maxWidth > 0 {
		parts = append(parts, fmt.Sprintf("(max-width: %g)", b.maxWidth))
	}
	if b.minHeight > 0 {
		parts = append(parts, fmt.Sprintf("(min-height: %g)", b.minHeight))
	}
	if b.maxHeight > 0 {
		parts = append(parts, fmt.Sprintf("(max-height: %g)", b.maxHeight))
	}
	switch b.orientation {
	case orientationPortrait:
		parts = append(parts, "(orientation: portrait)")
	case orientationLandscape:
		parts = append(parts, "(orientation: landscape)")
	}
	if b.colorScheme != ColorSchemeUnknown {
		parts = append(parts, fmt.Sprintf("(prefers-color-scheme: %s)", b.colorScheme))
	}
	for _, sub := range b.extraAnd {
		parts = append(parts, sub.String())
	}
	return parts
}

func (b mediaBranch) String() string {
	parts := b.formatParts()
	var body string
	if len(parts) == 0 {
		body = "all"
	} else {
		body = strings.Join(parts, " and ")
	}
	if b.negated {
		if len(parts) > 1 {
			return "not (" + body + ")"
		}
		return "not " + body
	}
	return body
}

// MediaQuery describes viewport, orientation, and color-scheme conditions for a
// conditional [MediaRule]. Start a chain with [Q].
type MediaQuery struct {
	first mediaBranch
	or    []mediaBranch
}

// MediaRule associates a [MediaQuery] with an overriding [Style].
type MediaRule struct {
	Query MediaQuery
	Style Style
}

// Q returns an empty [MediaQuery] to start a query builder chain.
func Q() MediaQuery {
	return MediaQuery{}
}

func (q MediaQuery) editActive(fn func(*mediaBranch)) MediaQuery {
	if len(q.or) == 0 {
		fn(&q.first)
		return q
	}
	q.or = slices.Clone(q.or)
	fn(&q.or[len(q.or)-1])
	return q
}

// MinWidth constrains the active query branch to viewports at least w cells wide.
func (q MediaQuery) MinWidth(w int) MediaQuery {
	return q.editActive(func(b *mediaBranch) { b.minWidth = float32(w) })
}

// MaxWidth constrains the active query branch to viewports at most w cells wide.
func (q MediaQuery) MaxWidth(w int) MediaQuery {
	return q.editActive(func(b *mediaBranch) { b.maxWidth = float32(w) })
}

// MinHeight constrains the active query branch to viewports at least h cells tall.
func (q MediaQuery) MinHeight(h int) MediaQuery {
	return q.editActive(func(b *mediaBranch) { b.minHeight = float32(h) })
}

// MaxHeight constrains the active query branch to viewports at most h cells tall.
func (q MediaQuery) MaxHeight(h int) MediaQuery {
	return q.editActive(func(b *mediaBranch) { b.maxHeight = float32(h) })
}

// ColorScheme constrains the active query branch to match only the given host [ColorScheme].
func (q MediaQuery) ColorScheme(scheme ColorScheme) MediaQuery {
	return q.editActive(func(b *mediaBranch) { b.colorScheme = scheme })
}

// Dark constrains the active query branch to match [ColorSchemeDark].
func (q MediaQuery) Dark() MediaQuery {
	return q.ColorScheme(ColorSchemeDark)
}

// Light constrains the active query branch to match [ColorSchemeLight].
func (q MediaQuery) Light() MediaQuery {
	return q.ColorScheme(ColorSchemeLight)
}

// Portrait constrains the active query branch to viewports taller than they are wide.
func (q MediaQuery) Portrait() MediaQuery {
	return q.editActive(func(b *mediaBranch) { b.orientation = orientationPortrait })
}

// Landscape constrains the active query branch to non-empty viewports at least as wide as tall.
func (q MediaQuery) Landscape() MediaQuery {
	return q.editActive(func(b *mediaBranch) { b.orientation = orientationLandscape })
}

// And combines q and other with logical AND (distributing over OR branches).
func (q MediaQuery) And(other MediaQuery) MediaQuery {
	if len(q.or) == 0 && len(other.or) == 0 {
		return MediaQuery{first: q.first.and(other.first)}
	}
	aLen := 1 + len(q.or)
	bLen := 1 + len(other.or)
	var out MediaQuery
	out.or = make([]mediaBranch, 0, aLen*bLen-1)
	firstSet := false
	for i := range aLen {
		ab := q.first
		if i > 0 {
			ab = q.or[i-1]
		}
		for j := range bLen {
			bb := other.first
			if j > 0 {
				bb = other.or[j-1]
			}
			combined := ab.and(bb)
			if !firstSet {
				out.first = combined
				firstSet = true
			} else {
				out.or = append(out.or, combined)
			}
		}
	}
	return out
}

// Or combines q with other via logical OR. Calling Or() with no arguments
// begins a new OR branch inline so subsequent constraints apply to that branch
// (e.g. Q().MaxWidth(60).Or().MaxHeight(20)).
func (q MediaQuery) Or(other ...MediaQuery) MediaQuery {
	if len(other) == 0 {
		q.or = append(slices.Clip(q.or), mediaBranch{})
		return q
	}
	extra := 0
	for _, o := range other {
		extra += 1 + len(o.or)
	}
	next := make([]mediaBranch, 0, len(q.or)+extra)
	next = append(next, q.or...)
	for _, o := range other {
		next = append(next, o.first)
		next = append(next, o.or...)
	}
	q.or = next
	return q
}

// Not returns the logical negation of q: q.Not().MatchesContext(ctx) is always
// equal to !q.MatchesContext(ctx).
func (q MediaQuery) Not() MediaQuery {
	if len(q.or) == 0 {
		q.first.negated = !q.first.negated
		return q
	}
	terms := make([]mediaBranch, 0, 1+len(q.or))
	first := q.first
	first.negated = !first.negated
	terms = append(terms, first)
	for _, b := range q.or {
		b.negated = !b.negated
		terms = append(terms, b)
	}
	return MediaQuery{first: mediaBranch{extraAnd: terms}}
}

// Equal reports whether q and other represent the same media query structure.
func (q MediaQuery) Equal(other MediaQuery) bool {
	if !q.first.equal(other.first) || len(q.or) != len(other.or) {
		return false
	}
	for i := range q.or {
		if !q.or[i].equal(other.or[i]) {
			return false
		}
	}
	return true
}

// Matches returns true if the given viewport size satisfies all constraints of q.
func (q MediaQuery) Matches(viewport geom.Size) bool {
	return q.MatchesContext(MediaContext{Viewport: viewport})
}

// MatchesContext returns true if ctx satisfies q.
func (q MediaQuery) MatchesContext(ctx MediaContext) bool {
	if q.first.matches(ctx) {
		return true
	}
	for _, b := range q.or {
		if b.matches(ctx) {
			return true
		}
	}
	return false
}

// String formats q as a CSS-like media query string.
func (q MediaQuery) String() string {
	if len(q.or) == 0 {
		return q.first.String()
	}
	parts := make([]string, 0, 1+len(q.or))
	parts = append(parts, q.first.String())
	for _, b := range q.or {
		parts = append(parts, b.String())
	}
	return strings.Join(parts, ", ")
}

// MarshalJSON serializes MediaQuery as a readable CSS-like string for DevTools
// inspection.
func (q MediaQuery) MarshalJSON() ([]byte, error) {
	return json.Marshal(q.String())
}

// Media registers a conditional media rule on the style. If the viewport matches
// q, ruleStyle is merged on top of this style.
func (s Style) Media(q MediaQuery, ruleStyle Style) Style {
	s.mediaRules = append(slices.Clip(s.mediaRules), MediaRule{Query: q, Style: ruleStyle})
	return s
}

// MediaFunc registers a conditional media rule built by fn(S()). It produces
// the same [MediaRule] as [Style.Media] with zero extra runtime resolution cost.
func (s Style) MediaFunc(q MediaQuery, fn func(Style) Style) Style {
	if fn == nil {
		return s
	}
	return s.Media(q, fn(S()))
}

// MediaOpt returns the optional slice of conditional media rules without
// copying the backing slice.
func (s Style) MediaOpt() Optional[[]MediaRule] {
	if len(s.mediaRules) == 0 {
		return None[[]MediaRule]()
	}
	return Some(s.mediaRules)
}

// HasMediaRules returns true if the style contains conditional media rules.
func (s Style) HasMediaRules() bool {
	return len(s.mediaRules) > 0
}

// EvaluateMedia matches all registered media rules against the given viewport size,
// merges the matching rule styles, and returns the resolved style.
func (s Style) EvaluateMedia(viewport geom.Size) Style {
	return s.EvaluateMediaContext(MediaContext{Viewport: viewport})
}

// EvaluateMediaContext evaluates all registered media rules against ctx, merges
// matching rule styles in declaration order, and returns the resulting sparse
// style with media rules cleared.
func (s Style) EvaluateMediaContext(ctx MediaContext) Style {
	if len(s.mediaRules) == 0 {
		return s
	}
	res := s
	res.mediaRules = nil

	for _, rule := range s.mediaRules {
		if rule.Query.MatchesContext(ctx) {
			matched := rule.Style
			if len(matched.mediaRules) > 0 {
				matched = matched.EvaluateMediaContext(ctx)
			}
			res = res.Merge(matched)
		}
	}
	res.mediaRules = nil
	return res
}

func equalMediaRules(a, b []MediaRule) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if !a[i].Query.Equal(b[i].Query) {
			return false
		}
		if !a[i].Style.Equal(b[i].Style) {
			return false
		}
	}
	return true
}

func (b mediaBranch) mergeSimple(other mediaBranch) (mediaBranch, bool) {
	merged := b
	conflict := false
	merged.intersectDimensions(other)

	if other.colorScheme != ColorSchemeUnknown {
		if merged.colorScheme == ColorSchemeUnknown || merged.colorScheme == other.colorScheme {
			merged.colorScheme = other.colorScheme
		} else {
			conflict = true
		}
	}
	if other.orientation != orientationAny {
		if merged.orientation == orientationAny || merged.orientation == other.orientation {
			merged.orientation = other.orientation
		} else {
			conflict = true
		}
	}

	return merged, !conflict
}

func (b *mediaBranch) intersectDimensions(other mediaBranch) {
	if other.minWidth > 0 {
		if b.minWidth == 0 || other.minWidth > b.minWidth {
			b.minWidth = other.minWidth
		}
	}
	if other.maxWidth > 0 {
		if b.maxWidth == 0 || other.maxWidth < b.maxWidth {
			b.maxWidth = other.maxWidth
		}
	}
	if other.minHeight > 0 {
		if b.minHeight == 0 || other.minHeight > b.minHeight {
			b.minHeight = other.minHeight
		}
	}
	if other.maxHeight > 0 {
		if b.maxHeight == 0 || other.maxHeight < b.maxHeight {
			b.maxHeight = other.maxHeight
		}
	}
}
