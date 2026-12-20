package dom

import (
	"regexp"
	"strings"

	"github.com/masterkeysrd/kite/core/dom"
)

type selectorList []selectorChain
type selectorChain []selectorStep

type selectorStep struct {
	combinator byte
	tag        string
	attributes []attributeTest
}

type attributeTest struct {
	name, operator, value string
}

const cssSpace = " \t\n\r\f"

var (
	identifier = regexp.MustCompile(`^[\w\pL\pM-]+`)
	attribute  = regexp.MustCompile(`^\[\s*([\w\pL\pM:-]+)\s*` +
		`(?:([~^$*]?=)\s*(?:"([^"]*)"|'([^']*)'|([\w\pL\pM-]+))\s*)?\]`)
)

// QuerySelector returns the first matching public descendant.
func (p *parentNode) QuerySelector(selector string) dom.Element {
	p.assertInTask()
	list := parseSelectors(selector)
	if len(list) == 0 {
		return nil
	}

	return p.find(list.matches)
}

// QuerySelectorAll snapshots matching descendants once each in tree order.
func (p *parentNode) QuerySelectorAll(selector string) []dom.Element {
	p.assertInTask()
	list := parseSelectors(selector)
	if len(list) == 0 {
		return nil
	}

	var result []dom.Element
	p.find(func(el dom.Element) bool {
		if list.matches(el) {
			result = append(result, el)
		}

		return false
	})

	return result
}

func (p *parentNode) find(match func(dom.Element) bool) dom.Element {
	if p.inUASubtree {
		return nil
	}
	for el := range p.Children() {
		if found := findInclusive(el, match); found != nil {
			return found
		}
	}

	return nil
}

func findInclusive(el dom.Element, match func(dom.Element) bool) dom.Element {
	if match(el) {
		return el
	}
	for child := range el.Children() {
		if found := findInclusive(child, match); found != nil {
			return found
		}
	}

	return nil
}

// Matches tests the element itself against a selector list.
func (e *Element) Matches(selector string) bool {
	e.assertInTask()

	return !e.inUASubtree && parseSelectors(selector).matches(e.self.(dom.Element))
}

// Closest searches inclusive element ancestors without crossing a closed root.
func (e *Element) Closest(selector string) dom.Element {
	e.assertInTask()
	list := parseSelectors(selector)
	for el := e.self.(dom.Element); el != nil && !IsUANode(el); el = el.ParentElement() {
		if list.matches(el) {
			return el
		}
	}

	return nil
}

func parseSelectors(input string) selectorList {
	var list selectorList
	var chain selectorChain
	var relation byte
	input = strings.TrimSpace(input)
	for {
		step, rest := parseCompound(input)
		if rest == input {
			return nil
		}
		step.combinator = relation
		chain = append(chain, step)
		input = strings.TrimLeft(rest, cssSpace)
		if input == "" {
			return append(list, chain)
		}

		relation = input[0]
		switch relation {
		case ',':
			list = append(list, chain)
			chain = nil
			relation = 0
		case '>', '+', '~':
		default:
			if rest == input {
				return nil
			}
			relation = ' '

			continue
		}
		input = strings.TrimLeft(input[1:], cssSpace)
	}
}

func parseCompound(input string) (selectorStep, string) {
	var step selectorStep
	if strings.HasPrefix(input, "*") {
		input = input[1:]
	} else {
		step.tag = identifier.FindString(input)
		input = input[len(step.tag):]
	}

	for len(input) != 0 {
		var test attributeTest
		switch input[0] {
		case '.', '#':
			value := identifier.FindString(input[1:])
			if value == "" {
				return step, input
			}
			test = attributeTest{name: "class", operator: "~=", value: value}
			if input[0] == '#' {
				test.name, test.operator = "id", "="
			}
			input = input[1+len(value):]
		case '[':
			parts := attribute.FindStringSubmatch(input)
			if parts == nil {
				return step, input
			}
			test = attributeTest{
				name:     parts[1],
				operator: parts[2],
				value:    strings.Join(parts[3:], ""),
			}
			input = input[len(parts[0]):]
		default:
			return step, input
		}
		step.attributes = append(step.attributes, test)
	}

	return step, input
}

func (list selectorList) matches(el dom.Element) bool {
	for _, chain := range list {
		if chain.matches(el) {
			return true
		}
	}

	return false
}

func (chain selectorChain) matches(el dom.Element) bool {
	last := len(chain) - 1
	step := chain[last]
	if el == nil || IsUANode(el) || !step.matches(el) {
		return false
	}
	if last == 0 {
		return true
	}

	prefix := chain[:last]
	switch step.combinator {
	case '>':
		return prefix.matches(el.ParentElement())
	case '+':
		return prefix.matches(el.PreviousElementSibling())
	case '~':
		for prev := el.PreviousElementSibling(); prev != nil; prev = prev.PreviousElementSibling() {
			if prefix.matches(prev) {
				return true
			}
		}
	case ' ':
		for parent := el.ParentElement(); parent != nil; parent = parent.ParentElement() {
			if prefix.matches(parent) {
				return true
			}
		}
	}

	return false
}

func (s selectorStep) matches(el dom.Element) bool {
	if s.tag != "" && s.tag != el.TagName() {
		return false
	}
	for _, test := range s.attributes {
		if value, ok := el.Attribute(test.name); !ok || !test.matches(value) {
			return false
		}
	}

	return true
}

func (a attributeTest) matches(value string) bool {
	switch a.operator {
	case "":
		return true
	case "=":
		return value == a.value
	case "~=":
		for token := range strings.FieldsFuncSeq(value, isCSSSpace) {
			if token == a.value {
				return true
			}
		}
	case "^=":
		return a.value != "" && strings.HasPrefix(value, a.value)
	case "$=":
		return a.value != "" && strings.HasSuffix(value, a.value)
	case "*=":
		return a.value != "" && strings.Contains(value, a.value)
	}

	return false
}

func isCSSSpace(r rune) bool { return strings.ContainsRune(cssSpace, r) }
