package text

import (
	"container/list"
	"sync"

	"github.com/masterkeysrd/kite/internal/layout"
)

const defaultBudgetBytes = 256 * 1024 // 256 KiB

// cacheKey uniquely identifies a shaping request.
type cacheKey struct {
	text         string
	fontSubsetID int
}

// cacheEntry holds the cached clusters for one (text, fontSubsetID) pair.
type cacheEntry struct {
	key      cacheKey
	clusters []layout.ShapedCluster
	cost     int // estimated byte cost toward the budget
}

// Shaper shapes text into grapheme clusters and caches results by
// (text, fontSubsetID) under a configurable byte-budget LRU policy.
// fontSubsetID is always 0 in kitex v2 (single font subset).
//
// Cached cluster slices are immutable and can be shared across layout passes.
type Shaper struct {
	mu          sync.Mutex
	budgetBytes int
	usedBytes   int
	index       map[cacheKey]*list.Element // key → list element
	lru         *list.List                 // front = MRU, back = LRU
}

// NewShaper creates a Shaper with the given byte budget. Pass 0 to use the
// default 256 KiB budget.
func NewShaper(budgetBytes int) *Shaper {
	if budgetBytes <= 0 {
		budgetBytes = defaultBudgetBytes
	}
	return &Shaper{
		budgetBytes: budgetBytes,
		index:       make(map[cacheKey]*list.Element),
		lru:         list.New(),
	}
}

// Shape returns the grapheme clusters for text, using fontSubsetID 0.
// The same []layout.ShapedCluster pointer is returned on every cache hit.
func (s *Shaper) Shape(text string) []layout.ShapedCluster {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.shapeWith(text, 0)
}

// ShapeRun adapts terminal cells to the layout run contract without copying clusters.
func (s *Shaper) ShapeRun(text string, _ layout.Node) layout.ShapedRun {
	return layout.ShapedRun{Clusters: s.Shape(text), Ascent: 1, LineHeight: 1}
}

// MeasureRun returns the total display cell width of text, reusing the
// shaping cache.
func (s *Shaper) MeasureRun(text string) int {
	total := 0
	for _, c := range s.Shape(text) {
		total += int(c.Advance)
	}
	return total
}

func (s *Shaper) shapeWith(text string, fontSubsetID int) []layout.ShapedCluster {
	key := cacheKey{text: text, fontSubsetID: fontSubsetID}
	if elem, ok := s.index[key]; ok {
		s.lru.MoveToFront(elem)
		return elem.Value.(*cacheEntry).clusters
	}

	clusters := Shape(text)
	cost := entryCost(text, clusters)

	e := &cacheEntry{key: key, clusters: clusters, cost: cost}
	elem := s.lru.PushFront(e)
	s.index[key] = elem
	s.usedBytes += cost

	// Evict LRU entries until within budget, but always keep the entry we
	// just inserted (Len > 1 guard).
	for s.usedBytes > s.budgetBytes && s.lru.Len() > 1 {
		back := s.lru.Back()
		if back == nil {
			break
		}
		evicted := back.Value.(*cacheEntry)
		s.usedBytes -= evicted.cost
		delete(s.index, evicted.key)
		s.lru.Remove(back)
	}

	return clusters
}

// entryCost estimates the byte budget consumed by a single cache entry.
// Each cluster occupies 32 bytes on a 64-bit host.
func entryCost(text string, clusters []layout.ShapedCluster) int {
	return len(text) + len(clusters)*32
}

var _ layout.TextShaper = (*Shaper)(nil)
