package style

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/theme"
)

// ColorScheme is the host's preferred background appearance.
type ColorScheme = event.ColorScheme

const (
	// ColorSchemeUnknown means the host did not report a preference.
	ColorSchemeUnknown = event.ColorSchemeUnknown
	// ColorSchemeDark means the host prefers a dark appearance.
	ColorSchemeDark = event.ColorSchemeDark
	// ColorSchemeLight means the host prefers a light appearance.
	ColorSchemeLight = event.ColorSchemeLight
)

// Backdrop identifies the host window or panel's active native backdrop
// material (an alias for [theme.Backdrop]).
type Backdrop = theme.Backdrop

const (
	// BackdropOpaque represents an opaque surface with nothing showing through.
	BackdropOpaque = theme.BackdropOpaque
	// BackdropPanel represents a floating popover/panel backdrop material.
	BackdropPanel = theme.BackdropPanel
	// BackdropWindow represents a primary window backdrop material.
	BackdropWindow = theme.BackdropWindow
	// BackdropSidebar represents a sidebar/navigation backdrop material.
	BackdropSidebar = theme.BackdropSidebar
	// BackdropTransparent represents a see-through surface without a material.
	BackdropTransparent = theme.BackdropTransparent
)

const (
	backdropAnyMaterialMask uint8 = (1 << BackdropPanel) | (1 << BackdropWindow) |
		(1 << BackdropSidebar)
	backdropUnmatchable uint8 = 1 << 7
)

func backdropBit(b Backdrop) uint8 {
	if b > BackdropSidebar {
		return 0
	}
	return 1 << uint8(b)
}

type mediaOrientation uint8

const (
	orientationAny mediaOrientation = iota
	orientationPortrait
	orientationLandscape
)

// MediaContext bundles the host viewport, appearance, and active native
// backdrop conditions evaluated against a [MediaQuery]. Viewport dimensions are
// in logical pixels.
type MediaContext struct {
	Viewport            geom.Size
	ColorScheme         ColorScheme
	Backdrop            Backdrop
	ReducedTransparency bool
}

type mediaBranch struct {
	colorScheme  ColorScheme
	orientation  mediaOrientation
	backdropMask uint8
	// reducedTransparency constrains the branch to hosts matching
	// ctx.ReducedTransparency (Not() negates the whole branch).
	reducedTransparency bool
	negated             bool
	minWidth            float32
	maxWidth            float32
	minHeight           float32
	maxHeight           float32
	extraAnd            []mediaBranch
}

func (b mediaBranch) matchesSelf(ctx MediaContext) bool {
	if b.colorScheme != ColorSchemeUnknown && b.colorScheme != ctx.ColorScheme {
		return false
	}
	if b.backdropMask != 0 && (b.backdropMask&backdropBit(ctx.Backdrop)) == 0 {
		return false
	}
	if b.reducedTransparency && !ctx.ReducedTransparency {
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
		b.backdropMask != other.backdropMask ||
		b.reducedTransparency != other.reducedTransparency ||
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
		parts = append(parts, fmt.Sprintf("(min-width: %gpx)", b.minWidth))
	}
	if b.maxWidth > 0 {
		parts = append(parts, fmt.Sprintf("(max-width: %gpx)", b.maxWidth))
	}
	if b.minHeight > 0 {
		parts = append(parts, fmt.Sprintf("(min-height: %gpx)", b.minHeight))
	}
	if b.maxHeight > 0 {
		parts = append(parts, fmt.Sprintf("(max-height: %gpx)", b.maxHeight))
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
	if b.backdropMask != 0 {
		if b.backdropMask == backdropAnyMaterialMask {
			parts = append(parts, "(backdrop)")
		} else {
			var names []string
			for _, kind := range []Backdrop{
				BackdropOpaque, BackdropTransparent, BackdropPanel,
				BackdropWindow, BackdropSidebar,
			} {
				if b.backdropMask&backdropBit(kind) != 0 {
					names = append(names, kind.String())
				}
			}
			parts = append(parts, fmt.Sprintf("(backdrop: %s)", strings.Join(names, " | ")))
		}
	}
	if b.reducedTransparency {
		parts = append(parts, "(prefers-reduced-transparency: reduce)")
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
// conditional [MediaRule]. Zero-valued or non-positive size constraints are
// unconstrained. Start a chain with [Q].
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

// MinWidth constrains the active query branch to viewports at least w logical pixels wide.
func (q MediaQuery) MinWidth(w float32) MediaQuery {
	return q.editActive(func(b *mediaBranch) { b.minWidth = w })
}

// MaxWidth constrains the active query branch to viewports at most w logical pixels wide.
func (q MediaQuery) MaxWidth(w float32) MediaQuery {
	return q.editActive(func(b *mediaBranch) { b.maxWidth = w })
}

// MinHeight constrains the active query branch to viewports at least h logical pixels tall.
func (q MediaQuery) MinHeight(h float32) MediaQuery {
	return q.editActive(func(b *mediaBranch) { b.minHeight = h })
}

// MaxHeight constrains the active query branch to viewports at most h logical pixels tall.
func (q MediaQuery) MaxHeight(h float32) MediaQuery {
	return q.editActive(func(b *mediaBranch) { b.maxHeight = h })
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

// Backdrop constrains the active query branch to match the host surface's
// effective native backdrop. Calling Backdrop() with no arguments matches any
// material ([BackdropWindow], [BackdropSidebar] or [BackdropPanel]), so content
// can let the material show through. It does not match [BackdropTransparent]:
// on a see-through window without a material the app alone decides how
// transparent its content is. Passing one or more kinds matches only those
// (e.g. Q().Backdrop(BackdropWindow, BackdropPanel) or
// Q().Backdrop(BackdropTransparent)).
func (q MediaQuery) Backdrop(kinds ...Backdrop) MediaQuery {
	mask := backdropAnyMaterialMask
	if len(kinds) > 0 {
		mask = 0
		for _, k := range kinds {
			mask |= backdropBit(k)
		}
		if mask == 0 {
			mask = backdropUnmatchable
		}
	}
	return q.editActive(func(b *mediaBranch) { b.backdropMask = mask })
}

// ReducedTransparency constrains the active query branch to hosts whose OS
// reports the reduce-transparency accessibility preference
// ([theme.Theme.ReducedTransparency]). Q().ReducedTransparency().Not() matches
// hosts that do not report the preference.
func (q MediaQuery) ReducedTransparency() MediaQuery {
	return q.editActive(func(b *mediaBranch) { b.reducedTransparency = true })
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
// (e.g. Q().MaxWidth(640).Or().MaxHeight(480)).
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

// Matches reports whether viewport (in logical pixels) satisfies q. Queries
// with a [ColorScheme] constraint evaluate against [ColorSchemeUnknown].
func (q MediaQuery) Matches(viewport geom.Size) bool {
	return q.MatchesContext(MediaContext{Viewport: viewport})
}

// MatchesContext reports whether ctx satisfies q.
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

// String formats q as a CSS-like media query string (e.g.
// "(min-width: 640px) and (prefers-color-scheme: dark)").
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

// Media registers a conditional media rule on the style. When the host viewport
// and color scheme satisfy q, ruleStyle is merged on top of the style during
// style resolution.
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

// HasMediaRules reports whether the style contains conditional media rules.
func (s Style) HasMediaRules() bool {
	return len(s.mediaRules) > 0
}

// EvaluateMedia evaluates all registered media rules against viewport (in
// logical pixels), merges matching rule styles in declaration order, and
// returns the resulting sparse style with media rules cleared.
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

func mergeMediaRules(a, b []MediaRule) []MediaRule {
	if len(b) == 0 {
		return a
	}
	if len(a) == 0 {
		return b
	}
	merged := make([]MediaRule, 0, len(a)+len(b))
	merged = append(merged, a...)
	merged = append(merged, b...)
	return merged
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
	if other.backdropMask != 0 {
		if merged.backdropMask == 0 {
			merged.backdropMask = other.backdropMask
		} else {
			inter := merged.backdropMask & other.backdropMask
			if inter != 0 {
				merged.backdropMask = inter
			} else {
				conflict = true
			}
		}
	}
	if other.reducedTransparency {
		if !merged.reducedTransparency {
			merged.reducedTransparency = true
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
