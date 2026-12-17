package domtest

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/masterkeysrd/kite/core/dom"
)

// Queries searches a public subtree, including overlays for document roots.
type Queries struct {
	root  dom.Node
	flush func()
	run   func(func() []dom.Element) []dom.Element
}

// OnLoop routes DOM reads through a synchronous test-side dispatcher.
// The dispatcher must execute each read on the document loop.
func (q Queries) OnLoop(run func(func() []dom.Element) []dom.Element) Queries {
	q.run = run
	return q
}

// Within scopes queries to root without advancing a frame.
func Within(root dom.Node) Queries { return Queries{root: root} }

// ForDocument binds a document and the frame step used by Find queries.
func ForDocument(doc dom.Document, flush func()) Queries {
	return Queries{root: doc, flush: flush}
}

// GetNodeByID returns the first public element with id, or nil.
func (q Queries) GetNodeByID(id string) dom.Element {
	if q.run != nil {
		return q.QueryByID(id)
	}
	if doc, ok := q.root.(dom.Document); ok {
		if el := doc.GetElementByID(id); el != nil {
			return el
		}
	}
	var visit func(dom.Node) dom.Element
	visit = func(n dom.Node) dom.Element {
		if n == nil {
			return nil
		}
		if el, ok := n.(dom.Element); ok && el.ID() == id {
			return el
		}
		for child := range n.ChildNodes() {
			if el := visit(child); el != nil {
				return el
			}
		}
		return nil
	}
	if el := visit(q.root); el != nil {
		return el
	}
	if doc, ok := q.root.(dom.Document); ok {
		for overlay := range doc.Overlays() {
			if el := visit(overlay); el != nil {
				return el
			}
		}
	}
	return nil
}

// Lookup locates elements in the public tree.
type Lookup interface {
	// GetNodeByID returns the matching element or nil on the document loop.
	GetNodeByID(id string) dom.Element
}

var _ Lookup = Queries{}

// ByID requires a matching element of type T.
func ByID[T dom.Node](tb testing.TB, env Lookup, id string) T {
	tb.Helper()
	var zero T
	if env == nil {
		tb.Fatalf("ByID(%q): env is nil", id)
		return zero
	}
	el := env.GetNodeByID(id)
	if el == nil {
		tb.Fatalf("ByID(%q): no matching element", id)
		return zero
	}
	typed, ok := el.(T)
	if !ok {
		tb.Fatalf("ByID(%q): got %T, want %T", id, el, zero)
	}
	return typed
}

func (q Queries) deepest(match func(string) bool) []dom.Element {
	var out []dom.Element
	seen := make(map[dom.Element]bool)
	var visit func(dom.Node) bool
	visit = func(n dom.Node) bool {
		if n == nil {
			return false
		}
		childMatched := false
		for child := range n.ChildNodes() {
			if visit(child) {
				childMatched = true
			}
		}
		el, ok := n.(dom.Element)
		if !ok || childMatched {
			return childMatched
		}
		if seen[el] {
			return true
		}
		if !match(el.TextContent()) {
			return false
		}
		seen[el] = true
		out = append(out, el)
		return true
	}
	visit(q.root)
	if doc, ok := q.root.(dom.Document); ok {
		for overlay := range doc.Overlays() {
			visit(overlay)
		}
	}
	return out
}

// QueryAllByText returns deepest substring matches, trimmed exact matches
// first. Empty text matches only empty content.
func (q Queries) QueryAllByText(text string) []dom.Element {
	if run := q.run; run != nil {
		q.run = nil
		return run(func() []dom.Element { return q.QueryAllByText(text) })
	}
	matches := q.deepest(func(s string) bool {
		return s == text || text != "" && strings.Contains(s, text)
	})
	if len(matches) < 2 {
		return matches
	}
	trimmed := strings.TrimSpace(text)
	var exact, partial []dom.Element
	for _, el := range matches {
		if strings.TrimSpace(el.TextContent()) == trimmed {
			exact = append(exact, el)
		} else {
			partial = append(partial, el)
		}
	}
	return append(exact, partial...)
}

// QueryAllByTextMatch returns the deepest regex matches in traversal order.
func (q Queries) QueryAllByTextMatch(re *regexp.Regexp) []dom.Element {
	if run := q.run; run != nil {
		q.run = nil
		return run(func() []dom.Element { return q.QueryAllByTextMatch(re) })
	}
	if re == nil {
		return nil
	}
	return q.deepest(re.MatchString)
}

func first(matches []dom.Element) dom.Element {
	if len(matches) == 0 {
		return nil
	}
	return matches[0]
}

// QueryByText returns the best text match or nil.
func (q Queries) QueryByText(text string) dom.Element { return first(q.QueryAllByText(text)) }

// QueryByTextMatch returns the first regex match or nil.
func (q Queries) QueryByTextMatch(re *regexp.Regexp) dom.Element {
	return first(q.QueryAllByTextMatch(re))
}

// GetAllByText requires at least one text match.
func (q Queries) GetAllByText(tb testing.TB, text string) []dom.Element {
	tb.Helper()
	matches := q.QueryAllByText(text)
	if len(matches) == 0 {
		tb.Fatalf("no element matching text %q", text)
	}
	return matches
}

// GetAllByTextMatch requires at least one regex match.
func (q Queries) GetAllByTextMatch(tb testing.TB, re *regexp.Regexp) []dom.Element {
	tb.Helper()
	matches := q.QueryAllByTextMatch(re)
	if len(matches) == 0 {
		tb.Fatalf("no element matching pattern %v", re)
	}
	return matches
}

// GetByText requires and returns the best text match.
func (q Queries) GetByText(tb testing.TB, text string) dom.Element {
	tb.Helper()
	return first(q.GetAllByText(tb, text))
}

// GetByTextMatch requires and returns the first regex match.
func (q Queries) GetByTextMatch(tb testing.TB, re *regexp.Regexp) dom.Element {
	tb.Helper()
	return first(q.GetAllByTextMatch(tb, re))
}

// FindByText flushes before each search until a match or cancellation.
func (q Queries) FindByText(ctx context.Context, text string) (dom.Element, error) {
	return q.find(ctx, func() dom.Element { return q.QueryByText(text) }, text)
}

// FindByTextMatch waits for a regex match with the same timing as FindByText.
func (q Queries) FindByTextMatch(ctx context.Context, re *regexp.Regexp) (dom.Element, error) {
	return q.find(ctx, func() dom.Element { return q.QueryByTextMatch(re) }, fmt.Sprint(re))
}

func (q Queries) find(
	ctx context.Context,
	query func() dom.Element,
	label string,
) (dom.Element, error) {
	ticker := time.NewTicker(5 * time.Millisecond)
	defer ticker.Stop()
	for {
		if q.flush != nil {
			q.flush()
		}
		if el := query(); el != nil {
			return el, nil
		}
		if ctx == nil {
			return nil, fmt.Errorf("no element matching %q", label)
		}
		select {
		case <-ctx.Done():
			return nil, fmt.Errorf("finding %q: %w", label, ctx.Err())
		case <-ticker.C:
		}
	}
}
