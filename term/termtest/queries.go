package termtest

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/masterkeysrd/kite/core/dom"
)

// QueryAllByText walks the logical DOM and active overlays in depth-first order,
// returning the deepest matching dom.Element nodes whose TextContent contains text
// (or equals "" when text == ""). Exact trimmed matches are ordered before
// substring matches.
func (e *Environment) QueryAllByText(text string) []dom.Element {
	if e == nil || e.Engine == nil || e.Document() == nil {
		return nil
	}
	matches := e.queryAllByTextMatchFn(func(content string) bool {
		if text == "" {
			return content == ""
		}
		return strings.Contains(content, text)
	})
	if len(matches) <= 1 {
		return matches
	}

	trimmed := strings.TrimSpace(text)
	var exact, substr []dom.Element
	for _, el := range matches {
		if strings.TrimSpace(el.TextContent()) == trimmed {
			exact = append(exact, el)
		} else {
			substr = append(substr, el)
		}
	}
	return append(exact, substr...)
}

// QueryByText returns the first element matching text, or nil if none matches.
func (e *Environment) QueryByText(text string) dom.Element {
	matches := e.QueryAllByText(text)
	if len(matches) == 0 {
		return nil
	}
	return matches[0]
}

// GetByText returns the first element matching text, failing the test with a
// diagnostic screen dump if no element matches.
func (e *Environment) GetByText(tb testing.TB, text string) dom.Element {
	tb.Helper()
	el := e.QueryByText(text)
	if el == nil {
		tb.Fatalf("termtest.GetByText(%q): no matching element found.\nScreen:\n%s", text, e.safeDumpText())
		return nil
	}
	return el
}

// GetAllByText returns all deepest elements matching text, failing the test with
// a diagnostic screen dump if none matches.
func (e *Environment) GetAllByText(tb testing.TB, text string) []dom.Element {
	tb.Helper()
	els := e.QueryAllByText(text)
	if len(els) == 0 {
		tb.Fatalf("termtest.GetAllByText(%q): no matching element found.\nScreen:\n%s", text, e.safeDumpText())
		return nil
	}
	return els
}

// QueryAllByTextMatch walks the logical DOM and active overlays in depth-first
// order, returning the deepest matching dom.Element nodes whose TextContent
// matches re.
func (e *Environment) QueryAllByTextMatch(re *regexp.Regexp) []dom.Element {
	if e == nil || e.Engine == nil || e.Document() == nil || re == nil {
		return nil
	}
	return e.queryAllByTextMatchFn(re.MatchString)
}

// QueryByTextMatch returns the first deepest element whose TextContent matches
// re, or nil if none matches.
func (e *Environment) QueryByTextMatch(re *regexp.Regexp) dom.Element {
	matches := e.QueryAllByTextMatch(re)
	if len(matches) == 0 {
		return nil
	}
	return matches[0]
}

// GetByTextMatch returns the first deepest element whose TextContent matches
// re, failing the test with a diagnostic screen dump if none matches.
func (e *Environment) GetByTextMatch(tb testing.TB, re *regexp.Regexp) dom.Element {
	tb.Helper()
	el := e.QueryByTextMatch(re)
	if el == nil {
		pattern := "<nil>"
		if re != nil {
			pattern = re.String()
		}
		tb.Fatalf("termtest.GetByTextMatch(%q): no matching element found.\nScreen:\n%s", pattern, e.safeDumpText())
		return nil
	}
	return el
}

// FindByText flushes and checks QueryByText immediately, then polls every 5ms
// (flushing before each check) until a matching element is found or ctx is done.
func (e *Environment) FindByText(ctx context.Context, text string) (dom.Element, error) {
	if e == nil {
		return nil, fmt.Errorf("termtest.FindByText(%q): environment is nil", text)
	}
	e.Flush()
	if el := e.QueryByText(text); el != nil {
		return el, nil
	}
	if ctx == nil {
		return nil, fmt.Errorf("termtest.FindByText(%q): no matching element found", text)
	}
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("termtest.FindByText(%q): %w", text, err)
	}

	ticker := time.NewTicker(5 * time.Millisecond)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return nil, fmt.Errorf("termtest.FindByText(%q): %w", text, ctx.Err())
		case <-ticker.C:
			e.Flush()
			if el := e.QueryByText(text); el != nil {
				return el, nil
			}
		}
	}
}

// ClickElement computes the center coordinates of el's bounding rect, sends a
// left mouse click there, and flushes a frame.
func (e *Environment) ClickElement(el dom.Element) {
	if e == nil || el == nil {
		return
	}
	if e.Backend != nil && e.Backend.LastFrame().Surface == nil {
		e.Flush()
	}
	r, ok := el.GetBoundingClientRect()
	if !ok {
		e.Flush()
		r, _ = el.GetBoundingClientRect()
	}
	cx := r.Origin.X + max(0, r.Size.Width/2)
	cy := r.Origin.Y + max(0, r.Size.Height/2)
	e.Click(int(cx), int(cy))
	e.Flush()
}

// ClickByID resolves the element with id and clicks it via ClickElement, failing
// the test if no element with id exists.
func (e *Environment) ClickByID(tb testing.TB, id string) {
	tb.Helper()
	if e == nil {
		tb.Fatalf("termtest.ClickByID(%q): environment is nil", id)
		return
	}
	el := e.GetNodeByID(id)
	if el == nil {
		tb.Fatalf("termtest.ClickByID(%q): no element found with id %q.\nScreen:\n%s", id, id, e.safeDumpText())
		return
	}
	e.ClickElement(el)
}

// ClickByText resolves the element matching text via GetByText and clicks it
// via ClickElement.
func (e *Environment) ClickByText(tb testing.TB, text string) {
	tb.Helper()
	if e == nil {
		tb.Fatalf("termtest.ClickByText(%q): environment is nil", text)
		return
	}
	el := e.GetByText(tb, text)
	if el == nil {
		return
	}
	e.ClickElement(el)
}

func (e *Environment) queryAllByTextMatchFn(match func(string) bool) []dom.Element {
	var out []dom.Element
	seen := make(map[dom.Element]struct{})
	doc := e.Document()
	collectDeepestTextMatches(doc, match, seen, &out)
	for ov := range doc.Overlays() {
		collectDeepestTextMatches(ov, match, seen, &out)
	}
	return out
}

func collectDeepestTextMatches(n dom.Node, match func(string) bool, seen map[dom.Element]struct{}, out *[]dom.Element) bool {
	if n == nil {
		return false
	}
	var childMatched bool
	for child := range n.ChildNodes() {
		if collectDeepestTextMatches(child, match, seen, out) {
			childMatched = true
		}
	}
	el, ok := n.(dom.Element)
	if !ok {
		return childMatched
	}
	if _, already := seen[el]; already {
		return childMatched
	}
	seen[el] = struct{}{}
	if childMatched {
		return true
	}
	if match(el.TextContent()) {
		*out = append(*out, el)
		return true
	}
	return false
}

func (e *Environment) safeDumpText() string {
	if e == nil || e.Backend == nil {
		return ""
	}
	return e.DumpText()
}
