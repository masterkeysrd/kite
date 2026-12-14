package term

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/term"
	"github.com/masterkeysrd/kite/term/style"
)

type logMessageStyle struct {
	Message, Argument style.Style
}

var defaultLogMessageStyle = logMessageStyle{
	Message: style.S().
		Flex(1).
		MinWidth(style.Cells(0)).
		WhiteSpace(style.WhiteSpacePreWrap),
	Argument: style.S().OverflowWrap(style.OverflowWrapAnywhere),
}

type logMessageProps struct {
	Text string
}

var logMessage = kitex.FC("LogMessage", func(p logMessageProps) kitex.Node {
	s := defaultLogMessageStyle
	c := kitex.UseContext(workbench).colors
	parts := logParts(p.Text)

	return term.Box.Style(s.Message.Foreground(c.text),
		kitex.Map(parts, func(part logPart, _ int) kitex.Node {
			ink := c.text
			switch part.kind {
			case actionName, booleanValue:
				ink = c.accent
			case stringValue:
				ink = c.green
			case numberValue:
				ink = c.amber
			}
			argument := s.Argument.Foreground(ink)
			if part.kind == booleanValue {
				argument = argument.
					Display(style.DisplayInlineBlock).
					WhiteSpace(style.WhiteSpaceNoWrap)
			}
			return term.Span.Style(argument,
				kitex.Text(part.text),
			)
		}),
	)
})

type logKind uint8

const (
	plain logKind = iota
	actionName
	stringValue
	numberValue
	booleanValue
)

type logPart struct {
	text string
	kind logKind
}

var arguments = regexp.MustCompile(`"(?:\\.|[^"\\])*"|'(?:\\.|[^'\\])*'|[^\s,():=\[\]{}"']+`)

func logParts(message string) []logPart {
	end := strings.IndexAny(message, "(:")
	if end < 0 {
		end = strings.IndexAny(message, " \t\n")
	}
	if end < 0 {
		end = len(message)
	}
	parts := []logPart{{message[:end], actionName}}
	rest := message[end:]
	start := 0
	for _, span := range arguments.FindAllStringIndex(rest, -1) {
		value := rest[span[0]:span[1]]
		kind := plain
		switch value[0] {
		case '\'', '"':
			kind = stringValue
		default:
			if value == "true" || value == "false" {
				kind = booleanValue
			} else if _, err := strconv.ParseFloat(value, 64); err == nil {
				kind = numberValue
			}
		}
		if kind == plain && strings.HasPrefix(rest, ": ") && value != "null" && value != "nil" {
			kind = stringValue
		}
		if kind == plain {
			continue
		}
		if start < span[0] {
			parts = append(parts, logPart{rest[start:span[0]], plain})
		}
		parts = append(parts, logPart{value, kind})
		start = span[1]
	}
	if start < len(rest) {
		parts = append(parts, logPart{rest[start:], plain})
	}
	return parts
}
