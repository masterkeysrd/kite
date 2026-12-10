package style

import (
	"encoding/json"
	"math"
	"unique"
)

// GridTracks is an immutable, comparable list of grid track sizes held by
// [Computed]. Equal lists compare equal, so computed styles that carry them
// stay comparable and can be shared. The zero value is an unset list.
type GridTracks struct {
	h unique.Handle[string]
}

const gridTrackKeySize = 5

// NewGridTracks interns tracks. A nil slice yields the unset zero value; an
// empty non-nil slice yields a set, empty list.
func NewGridTracks(tracks []GridTrackSize) GridTracks {
	if tracks == nil {
		return GridTracks{}
	}
	key := make([]byte, 0, len(tracks)*gridTrackKeySize)
	for _, d := range tracks {
		bits := math.Float32bits(d.value)
		key = append(key, byte(d.kind), byte(bits), byte(bits>>8), byte(bits>>16), byte(bits>>24))
	}
	return GridTracks{h: unique.Make(string(key))}
}

// IsSet reports whether the list was set, even if empty.
func (t GridTracks) IsSet() bool { return t != GridTracks{} }

// Len returns the number of tracks.
func (t GridTracks) Len() int {
	if !t.IsSet() {
		return 0
	}
	return len(t.h.Value()) / gridTrackKeySize
}

// Slice returns a fresh copy of the tracks, or nil when unset.
func (t GridTracks) Slice() []GridTrackSize {
	if !t.IsSet() {
		return nil
	}
	key := t.h.Value()
	out := make([]GridTrackSize, len(key)/gridTrackKeySize)
	for i := range out {
		b := key[i*gridTrackKeySize : (i+1)*gridTrackKeySize]
		bits := uint32(b[1]) | uint32(b[2])<<8 | uint32(b[3])<<16 | uint32(b[4])<<24
		out[i] = Dimension{kind: DimensionKind(b[0]), value: math.Float32frombits(bits)}
	}
	return out
}

// MarshalJSON serializes the tracks as the array they were built from, or
// null when unset.
func (t GridTracks) MarshalJSON() ([]byte, error) {
	return json.Marshal(t.Slice())
}

// BackdropFilterRef is a comparable reference to an interned [BackdropFilter]
// held by [Computed]. The zero value means no backdrop filter.
type BackdropFilterRef struct {
	h unique.Handle[BackdropFilter]
}

// NewBackdropFilterRef interns f. Filters that are the identity are treated as
// unset so they never reach the paint path.
func NewBackdropFilterRef(f BackdropFilter) BackdropFilterRef {
	if f.IsZero() {
		return BackdropFilterRef{}
	}
	return BackdropFilterRef{h: unique.Make(f)}
}

// IsSet reports whether a filter is present.
func (r BackdropFilterRef) IsSet() bool { return r != BackdropFilterRef{} }

// Get returns the filter and whether one is set.
func (r BackdropFilterRef) Get() (BackdropFilter, bool) {
	if !r.IsSet() {
		return BackdropFilter{}, false
	}
	return r.h.Value(), true
}

// MarshalJSON serializes the filter, or null when unset.
func (r BackdropFilterRef) MarshalJSON() ([]byte, error) {
	f, ok := r.Get()
	if !ok {
		return []byte("null"), nil
	}
	return json.Marshal(f)
}
