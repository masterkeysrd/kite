package domtest

import (
	"context"
	"fmt"
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
)

// Screen binds required queries to a test and keeps the document's frame step.
type Screen struct {
	Queries
	tb testing.TB
}

// Bind reports required query failures to tb.
func (q Queries) Bind(tb testing.TB) Screen { return Screen{q, tb} }

// Within searches a public subtree with the same test and frame step.
func (s Screen) Within(el dom.Element) Screen {
	s.root = el
	return s
}

func (q Queries) elements(match func(dom.Element) bool) []dom.Element {
	if run := q.run; run != nil {
		q.run = nil
		return run(func() []dom.Element { return q.elements(match) })
	}
	var result []dom.Element
	seen := make(map[dom.Element]bool)
	var visit func(dom.Node)
	visit = func(n dom.Node) {
		if n == nil {
			return
		}
		if el, ok := n.(dom.Element); ok {
			if seen[el] {
				return
			}
			seen[el] = true
			if match(el) {
				result = append(result, el)
			}
		}
		for child := range n.ChildNodes() {
			visit(child)
		}
	}
	visit(q.root)
	if doc, ok := q.root.(dom.Document); ok {
		for overlay := range doc.Overlays() {
			visit(overlay)
		}
	}
	return result
}

// QueryAllByRole returns matches in document order. An empty name accepts any name.
func (q Queries) QueryAllByRole(role dom.Role, name string) []dom.Element {
	return q.elements(func(el dom.Element) bool {
		if dom.IsAriaHidden(el) || dom.IsInert(el) {
			return false
		}

		return dom.RoleOf(el) == role && (name == "" || dom.AccessibleName(el) == name)
	})
}

// QueryAllByLabelText returns controls named by a label or aria-label.
func (q Queries) QueryAllByLabelText(name string) []dom.Element {
	return q.elements(func(el dom.Element) bool {
		return name != "" && !dom.IsAriaHidden(el) && !dom.IsInert(el) &&
			dom.LabelText(el) == name
	})
}

// QueryAllByID returns all public elements with the given ID.
func (q Queries) QueryAllByID(id string) []dom.Element {
	return q.elements(func(el dom.Element) bool { return id != "" && el.ID() == id })
}

// QueryByRole returns the first match or nil.
func (q Queries) QueryByRole(role dom.Role, name string) dom.Element {
	return first(q.QueryAllByRole(role, name))
}

// QueryByLabelText returns the first labeled element or nil.
func (q Queries) QueryByLabelText(name string) dom.Element {
	return first(q.QueryAllByLabelText(name))
}

// QueryByID returns the first match or nil.
func (q Queries) QueryByID(id string) dom.Element { return first(q.QueryAllByID(id)) }

func (s Screen) require(matches []dom.Element, description string) []dom.Element {
	s.tb.Helper()
	if len(matches) == 0 {
		s.tb.Fatalf("no element matching %s", description)
	}
	return matches
}

// GetAllByRole requires at least one matching role and name.
func (s Screen) GetAllByRole(role dom.Role, name string) []dom.Element {
	s.tb.Helper()
	return s.require(s.QueryAllByRole(role, name), fmt.Sprintf("role %q name %q", role, name))
}

// GetByRole requires a matching role and name.
func (s Screen) GetByRole(role dom.Role, name string) dom.Element {
	s.tb.Helper()
	return first(s.GetAllByRole(role, name))
}

// GetAllByLabelText requires at least one matching label.
func (s Screen) GetAllByLabelText(name string) []dom.Element {
	s.tb.Helper()
	return s.require(s.QueryAllByLabelText(name), fmt.Sprintf("label %q", name))
}

// GetByLabelText requires a control with this label.
func (s Screen) GetByLabelText(name string) dom.Element {
	s.tb.Helper()
	return first(s.GetAllByLabelText(name))
}

// GetAllByID requires at least one matching ID.
func (s Screen) GetAllByID(id string) []dom.Element {
	s.tb.Helper()
	return s.require(s.QueryAllByID(id), fmt.Sprintf("ID %q", id))
}

// GetByID requires an element with this ID.
func (s Screen) GetByID(id string) dom.Element {
	s.tb.Helper()
	return first(s.GetAllByID(id))
}

// GetAllByText requires at least one matching element.
func (s Screen) GetAllByText(text string) []dom.Element {
	s.tb.Helper()
	return s.Queries.GetAllByText(s.tb, text)
}

// GetByText requires the best text match.
func (s Screen) GetByText(text string) dom.Element {
	s.tb.Helper()
	return s.Queries.GetByText(s.tb, text)
}

func (q Queries) findAll(
	ctx context.Context,
	query func() []dom.Element,
	label string,
) ([]dom.Element, error) {
	var result []dom.Element
	_, err := q.find(ctx, func() dom.Element {
		result = query()
		return first(result)
	}, label)
	return result, err
}

// FindAllByRole waits for one or more matching roles.
func (q Queries) FindAllByRole(
	ctx context.Context,
	role dom.Role,
	name string,
) ([]dom.Element, error) {
	return q.findAll(ctx, func() []dom.Element { return q.QueryAllByRole(role, name) },
		fmt.Sprintf("%s %s", role, name))
}

// FindByRole waits for the first matching role.
func (q Queries) FindByRole(ctx context.Context, role dom.Role, name string) (dom.Element, error) {
	els, err := q.FindAllByRole(ctx, role, name)
	return first(els), err
}

// FindAllByText waits for one or more text matches.
func (q Queries) FindAllByText(ctx context.Context, text string) ([]dom.Element, error) {
	return q.findAll(ctx, func() []dom.Element { return q.QueryAllByText(text) }, text)
}

// FindAllByLabelText waits for one or more labeled controls.
func (q Queries) FindAllByLabelText(ctx context.Context, name string) ([]dom.Element, error) {
	return q.findAll(ctx, func() []dom.Element { return q.QueryAllByLabelText(name) }, name)
}

// FindByLabelText waits for the first labeled control.
func (q Queries) FindByLabelText(ctx context.Context, name string) (dom.Element, error) {
	els, err := q.FindAllByLabelText(ctx, name)
	return first(els), err
}

// FindAllByID waits for one or more matching IDs.
func (q Queries) FindAllByID(ctx context.Context, id string) ([]dom.Element, error) {
	return q.findAll(ctx, func() []dom.Element { return q.QueryAllByID(id) }, id)
}

// FindByID waits for the first matching ID.
func (q Queries) FindByID(ctx context.Context, id string) (dom.Element, error) {
	els, err := q.FindAllByID(ctx, id)
	return first(els), err
}
