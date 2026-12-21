package style

import (
	"encoding/json"
	"slices"
	"strings"
	"sync"
)

// PositionArea selects where a positioned box sits relative to its anchor,
// mirroring the CSS position-area property. The zero value is
// PositionAreaAuto, which leaves the box to the overlay's own placement.
type PositionArea uint8

const (
	// PositionAreaAuto applies no anchor-relative area.
	PositionAreaAuto PositionArea = iota
	// PositionAreaTopStart places the box above the anchor, start-aligned.
	PositionAreaTopStart
	// PositionAreaTopCenter places the box above the anchor, centered.
	PositionAreaTopCenter
	// PositionAreaTopEnd places the box above the anchor, end-aligned.
	PositionAreaTopEnd
	// PositionAreaBottomStart places the box below the anchor, start-aligned.
	PositionAreaBottomStart
	// PositionAreaBottomCenter places the box below the anchor, centered.
	PositionAreaBottomCenter
	// PositionAreaBottomEnd places the box below the anchor, end-aligned.
	PositionAreaBottomEnd
	// PositionAreaLeftStart places the box left of the anchor, top-aligned.
	PositionAreaLeftStart
	// PositionAreaLeftCenter places the box left of the anchor, centered.
	PositionAreaLeftCenter
	// PositionAreaLeftEnd places the box left of the anchor, bottom-aligned.
	PositionAreaLeftEnd
	// PositionAreaRightStart places the box right of the anchor, top-aligned.
	PositionAreaRightStart
	// PositionAreaRightCenter places the box right of the anchor, centered.
	PositionAreaRightCenter
	// PositionAreaRightEnd places the box right of the anchor, bottom-aligned.
	PositionAreaRightEnd
	// PositionAreaCenter centers the box over the anchor.
	PositionAreaCenter
)

var positionAreaNames = [...]string{
	PositionAreaAuto:         "auto",
	PositionAreaTopStart:     "top-start",
	PositionAreaTopCenter:    "top-center",
	PositionAreaTopEnd:       "top-end",
	PositionAreaBottomStart:  "bottom-start",
	PositionAreaBottomCenter: "bottom-center",
	PositionAreaBottomEnd:    "bottom-end",
	PositionAreaLeftStart:    "left-start",
	PositionAreaLeftCenter:   "left-center",
	PositionAreaLeftEnd:      "left-end",
	PositionAreaRightStart:   "right-start",
	PositionAreaRightCenter:  "right-center",
	PositionAreaRightEnd:     "right-end",
	PositionAreaCenter:       "center",
}

// String returns the position-area keyword.
func (a PositionArea) String() string {
	if int(a) >= len(positionAreaNames) {
		return "auto"
	}

	return positionAreaNames[a]
}

// AnchorFallback is one position-try-fallbacks step, tried in order when the
// preferred position area does not fit. The zero value is AnchorFallbackNone.
type AnchorFallback uint8

const (
	// AnchorFallbackNone is a no-op step.
	AnchorFallbackNone AnchorFallback = iota
	// AnchorFallbackFlipBlock mirrors the area across the block axis.
	AnchorFallbackFlipBlock
	// AnchorFallbackFlipInline mirrors the area across the inline axis.
	AnchorFallbackFlipInline
	// AnchorFallbackFlipStart swaps the block and inline axes.
	AnchorFallbackFlipStart
)

var anchorFallbackNames = [...]string{
	AnchorFallbackNone:       "none",
	AnchorFallbackFlipBlock:  "flip-block",
	AnchorFallbackFlipInline: "flip-inline",
	AnchorFallbackFlipStart:  "flip-start",
}

// String returns the position-try-fallbacks keyword.
func (f AnchorFallback) String() string {
	if int(f) >= len(anchorFallbackNames) {
		return "none"
	}

	return anchorFallbackNames[f]
}

// AnchorData is the resolved CSS anchor-positioning configuration of an
// element: the name it exposes as an anchor, the anchor it positions against,
// and how it is placed.
type AnchorData struct {
	AnchorName     string
	PositionAnchor string
	Area           PositionArea
	Fallbacks      []AnchorFallback
}

// isZero reports whether d declares nothing.
func (d AnchorData) isZero() bool {
	return d.AnchorName == "" &&
		d.PositionAnchor == "" &&
		d.Area == PositionAreaAuto &&
		len(d.Fallbacks) == 0
}

// anchorKey encodes d as a canonical interning key.
func (d AnchorData) anchorKey() string {
	var b strings.Builder
	b.WriteString(d.AnchorName)
	b.WriteByte(0)
	b.WriteString(d.PositionAnchor)
	b.WriteByte(0)
	b.WriteByte(byte(d.Area))
	for _, f := range d.Fallbacks {
		b.WriteByte(byte(f))
	}

	return b.String()
}

// AnchorSpec is a comparable handle to interned [AnchorData] held by
// [Computed]. Equal configurations share a handle, so computed styles that
// carry one stay comparable. The zero value is unset.
type AnchorSpec uint32

var anchorTable = struct {
	mu    sync.RWMutex
	ids   map[string]AnchorSpec
	items []AnchorData
}{
	ids: make(map[string]AnchorSpec),
}

// NewAnchorSpec interns d. A configuration that declares nothing yields the
// unset zero value.
func NewAnchorSpec(d AnchorData) AnchorSpec {
	if d.isZero() {
		return 0
	}

	key := d.anchorKey()

	anchorTable.mu.RLock()
	id, ok := anchorTable.ids[key]
	anchorTable.mu.RUnlock()
	if ok {
		return id
	}

	anchorTable.mu.Lock()
	defer anchorTable.mu.Unlock()

	if id, ok := anchorTable.ids[key]; ok {
		return id
	}

	d.Fallbacks = slices.Clone(d.Fallbacks)
	anchorTable.items = append(anchorTable.items, d)
	id = AnchorSpec(len(anchorTable.items))
	anchorTable.ids[key] = id

	return id
}

// IsSet reports whether a configuration is present.
func (a AnchorSpec) IsSet() bool { return a != 0 }

// Value returns a copy of the interned configuration, or the zero value when
// unset.
func (a AnchorSpec) Value() AnchorData {
	if a == 0 {
		return AnchorData{}
	}

	anchorTable.mu.RLock()
	d := anchorTable.items[a-1]
	anchorTable.mu.RUnlock()

	d.Fallbacks = slices.Clone(d.Fallbacks)

	return d
}

// MarshalJSON serializes the configuration, or null when unset.
func (a AnchorSpec) MarshalJSON() ([]byte, error) {
	if a == 0 {
		return []byte("null"), nil
	}

	return json.Marshal(a.Value())
}

const (
	anchorBitName uint8 = 1 << iota
	anchorBitPositionAnchor
	anchorBitArea
	anchorBitFallbacks
)

// anchorStyle is the sparse anchor-positioning declaration stored inside
// [effectsStyle].
type anchorStyle struct {
	name      string
	anchor    string
	area      PositionArea
	fallbacks []AnchorFallback
	set       uint8
}

// mergeFrom copies every property set in o over a.
func (a *anchorStyle) mergeFrom(o *anchorStyle) {
	if o.set&anchorBitName != 0 {
		a.name = o.name
	}
	if o.set&anchorBitPositionAnchor != 0 {
		a.anchor = o.anchor
	}
	if o.set&anchorBitArea != 0 {
		a.area = o.area
	}
	if o.set&anchorBitFallbacks != 0 {
		a.fallbacks = o.fallbacks
	}

	a.set |= o.set
}

// changes reports whether merging o over a would alter a.
func (a *anchorStyle) changes(o *anchorStyle) bool {
	if o.set&^a.set != 0 {
		return true
	}

	return !a.equalOn(o, o.set)
}

// equalOn compares only the properties selected by mask.
func (a *anchorStyle) equalOn(o *anchorStyle, mask uint8) bool {
	if mask&anchorBitName != 0 && a.name != o.name {
		return false
	}
	if mask&anchorBitPositionAnchor != 0 && a.anchor != o.anchor {
		return false
	}
	if mask&anchorBitArea != 0 && a.area != o.area {
		return false
	}
	if mask&anchorBitFallbacks != 0 && !slices.Equal(a.fallbacks, o.fallbacks) {
		return false
	}

	return true
}

// applyTo overlays the set properties onto base.Anchor.
func (a *anchorStyle) applyTo(base *Computed) {
	data := base.Anchor.Value()
	if a.set&anchorBitName != 0 {
		data.AnchorName = a.name
	}
	if a.set&anchorBitPositionAnchor != 0 {
		data.PositionAnchor = a.anchor
	}
	if a.set&anchorBitArea != 0 {
		data.Area = a.area
	}
	if a.set&anchorBitFallbacks != 0 {
		data.Fallbacks = a.fallbacks
	}

	base.Anchor = NewAnchorSpec(data)
}

// marshalJSON writes the set properties into m.
func (a *anchorStyle) marshalJSON(m map[string]any) {
	if a.set&anchorBitName != 0 {
		m["AnchorName"] = a.name
	}
	if a.set&anchorBitPositionAnchor != 0 {
		m["PositionAnchor"] = a.anchor
	}
	if a.set&anchorBitArea != 0 {
		m["PositionArea"] = a.area.String()
	}
	if a.set&anchorBitFallbacks != 0 {
		names := make([]string, len(a.fallbacks))
		for i, f := range a.fallbacks {
			names[i] = f.String()
		}

		m["PositionTryFallbacks"] = names
	}
}

// AnchorName sets the name under which the element can be referenced as an
// anchor, mirroring CSS anchor-name.
func (s Style) AnchorName(name string) Style {
	if s.effects != nil && s.effects.anchor.set&anchorBitName != 0 &&
		s.effects.anchor.name == name {
		return s
	}

	e := cloneEffects(s.effects)
	e.anchor.name = name
	e.anchor.set |= anchorBitName
	e.set |= effAnchor
	s.effects = e

	return s
}

// AnchorNameOpt returns the optional anchor name.
func (s Style) AnchorNameOpt() Optional[string] {
	if s.effects == nil || s.effects.anchor.set&anchorBitName == 0 {
		return None[string]()
	}

	return Some(s.effects.anchor.name)
}

// PositionAnchor sets the name of the anchor the element is positioned
// against, mirroring CSS position-anchor.
func (s Style) PositionAnchor(name string) Style {
	if s.effects != nil && s.effects.anchor.set&anchorBitPositionAnchor != 0 &&
		s.effects.anchor.anchor == name {
		return s
	}

	e := cloneEffects(s.effects)
	e.anchor.anchor = name
	e.anchor.set |= anchorBitPositionAnchor
	e.set |= effAnchor
	s.effects = e

	return s
}

// PositionAnchorOpt returns the optional position anchor name.
func (s Style) PositionAnchorOpt() Optional[string] {
	if s.effects == nil || s.effects.anchor.set&anchorBitPositionAnchor == 0 {
		return None[string]()
	}

	return Some(s.effects.anchor.anchor)
}

// PositionArea sets where the element sits relative to its anchor, mirroring
// CSS position-area.
func (s Style) PositionArea(area PositionArea) Style {
	if s.effects != nil && s.effects.anchor.set&anchorBitArea != 0 &&
		s.effects.anchor.area == area {
		return s
	}

	e := cloneEffects(s.effects)
	e.anchor.area = area
	e.anchor.set |= anchorBitArea
	e.set |= effAnchor
	s.effects = e

	return s
}

// PositionAreaOpt returns the optional position area.
func (s Style) PositionAreaOpt() Optional[PositionArea] {
	if s.effects == nil || s.effects.anchor.set&anchorBitArea == 0 {
		return None[PositionArea]()
	}

	return Some(s.effects.anchor.area)
}

// PositionTryFallbacks sets the fallback steps tried, in priority order, when
// the preferred position area does not fit, mirroring CSS
// position-try-fallbacks.
func (s Style) PositionTryFallbacks(fallbacks ...AnchorFallback) Style {
	if s.effects != nil && s.effects.anchor.set&anchorBitFallbacks != 0 &&
		slices.Equal(s.effects.anchor.fallbacks, fallbacks) {
		return s
	}

	e := cloneEffects(s.effects)
	e.anchor.fallbacks = slices.Clone(fallbacks)
	e.anchor.set |= anchorBitFallbacks
	e.set |= effAnchor
	s.effects = e

	return s
}

// PositionTryFallbacksOpt returns a copy of the optional fallback steps.
func (s Style) PositionTryFallbacksOpt() Optional[[]AnchorFallback] {
	if s.effects == nil || s.effects.anchor.set&anchorBitFallbacks == 0 {
		return None[[]AnchorFallback]()
	}

	return Some(slices.Clone(s.effects.anchor.fallbacks))
}
