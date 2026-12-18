package domtest

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/masterkeysrd/kite/core/dom"
)

type selector struct{ kind, value, name string }

func argument(s string) (string, string, bool) {
	if strings.HasPrefix(s, `"`) {
		quoted, err := strconv.QuotedPrefix(s)
		if err != nil {
			return "", "", false
		}
		v, err := strconv.Unquote(quoted)

		return v, s[len(quoted):], err == nil && v != ""
	}
	v, rest, _ := strings.Cut(s, " ")

	return v, " " + rest, v != "" && !strings.ContainsAny(v, "\"\n\t=")
}

func parseSelector(s string) (selector, error) {
	invalid := fmt.Errorf("invalid domtest query %q", s)
	kind, args, ok := strings.Cut(strings.TrimSpace(s), "=")
	if !ok {
		return selector{}, invalid
	}
	v, rest, ok := argument(args)
	if !ok {
		return selector{}, invalid
	}
	sel := selector{kind: kind, value: v}
	switch kind {
	case "role":
		if strings.TrimSpace(rest) != "" {
			name, found := strings.CutPrefix(strings.TrimLeft(rest, " "), "name=")
			if !found || !strings.HasPrefix(rest, " ") {
				return selector{}, invalid
			}
			sel.name, rest, ok = argument(name)
		}
	case "id", "text", "label":
	default:
		return selector{}, invalid
	}
	if !ok || strings.TrimSpace(rest) != "" {
		return selector{}, invalid
	}

	return sel, nil
}

// QueryAll accepts role=textbox name="Name", text=, label= or id= queries.
// Quote values containing spaces with double quotes. Name is optional for roles.
func (q Queries) QueryAll(query string) ([]dom.Element, error) {
	s, err := parseSelector(query)
	if err != nil {
		return nil, err
	}
	switch s.kind {
	case "role":
		return q.QueryAllByRole(dom.Role(s.value), s.name), nil
	case "label":
		return q.QueryAllByLabelText(s.value), nil
	case "text":
		return q.QueryAllByText(s.value), nil
	default:
		return q.QueryAllByID(s.value), nil
	}
}
