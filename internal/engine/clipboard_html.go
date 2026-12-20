package engine

import (
	"math"
	"strconv"
	"strings"

	"github.com/masterkeysrd/kite/core/dom"
)

const (
	// normalFontWeight is the CSS weight that needs no declaration.
	normalFontWeight = 400
	// boldFontWeight is the CSS weight a plain bold flag stands for.
	boldFontWeight = 700

	// spanMarkupBytes bounds the markup one styled run adds besides its CSS.
	spanMarkupBytes = 32
	// blockMarkupBytes is the markup one block adds: <div> and </div>.
	blockMarkupBytes = 11
	// escapeHeadroomDivisor reserves one extra byte per this many text bytes
	// for entity escapes.
	escapeHeadroomDivisor = 8
)

// Bits of a declarations table index, one per flag that picks a constant.
const (
	declBold = 1 << iota
	declItalic
	declUnderline
	declStrikethrough
)

// standardDeclarations holds the CSS of every bold (weight 700), italic,
// underline and strikethrough combination, indexed by the decl* bits.
var standardDeclarations = [16]string{
	"",
	"font-weight:700",
	"font-style:italic",
	"font-weight:700;font-style:italic",
	"text-decoration:underline",
	"font-weight:700;text-decoration:underline",
	"font-style:italic;text-decoration:underline",
	"font-weight:700;font-style:italic;text-decoration:underline",
	"text-decoration:line-through",
	"font-weight:700;text-decoration:line-through",
	"font-style:italic;text-decoration:line-through",
	"font-weight:700;font-style:italic;text-decoration:line-through",
	"text-decoration:underline line-through",
	"font-weight:700;text-decoration:underline line-through",
	"font-style:italic;text-decoration:underline line-through",
	"font-weight:700;font-style:italic;text-decoration:underline line-through",
}

// CopyStyle describes resolved inline and block formatting for one node
// during a default copy's text/html serialization. It carries no colors,
// backgrounds or fonts, so a theme never leaks into the destination app.
type CopyStyle struct {
	// Bold marks bold text when FontWeight does not say otherwise.
	Bold bool
	// FontWeight is the CSS numeric weight; 0 or 400 is normal.
	FontWeight int
	// Italic marks italic text.
	Italic bool
	// Underline draws a line under the text.
	Underline bool
	// Strikethrough draws a line through the text.
	Strikethrough bool
	// Block marks block, list-item and table-row containers.
	Block bool
}

// copyTokenKind tells the kinds of copyToken apart.
type copyTokenKind uint8

const (
	copyText copyTokenKind = iota
	copyLineBreak
	copyBlockEdge
)

// copyToken is one piece of the selection in tree order.
type copyToken struct {
	kind copyTokenKind
	text string
	css  string
}

// htmlLineBreak is implemented by the <br> element.
type htmlLineBreak interface{ IsBr() bool }

// SerializeSelectionHTML returns the text/html form of the document
// selection, or "" when the selection is empty or carries no formatting
// beyond plain inline text. It visits the same text as Selection.String.
func SerializeSelectionHTML(
	doc dom.Document,
	styleOf func(dom.Node) CopyStyle,
	selectable func(dom.Node) bool,
) string {
	if doc == nil || styleOf == nil {
		return ""
	}

	selection := doc.Selection()
	if selection == nil || selection.IsCollapsed() || selection.RangeCount() == 0 {
		return ""
	}

	selected := selection.GetRangeAt(0)
	if selected == nil {
		return ""
	}

	walk := &copyWalk{
		startNode:  selected.StartContainer(),
		startIndex: selected.StartOffset(),
		endNode:    selected.EndContainer(),
		endIndex:   selected.EndOffset(),
		styleOf:    styleOf,
		selectable: selectable,
	}

	root := selected.CommonAncestorContainer()
	walk.partial(root, walk.parentDeclarations(root))

	return renderCopyHTML(walk.tokens, walk.styled)
}

// copyWalk collects the tokens of a range in tree order.
type copyWalk struct {
	startNode, endNode   dom.Node
	startIndex, endIndex int
	styleOf              func(dom.Node) CopyStyle
	selectable           func(dom.Node) bool
	tokens               []copyToken
	styled               bool
}

// parentDeclarations returns the CSS a top-level text node inherits from its
// parent. Elements pass their own CSS down, so they need none.
func (w *copyWalk) parentDeclarations(node dom.Node) string {
	if node.Kind() != dom.KindText {
		return ""
	}

	parent := node.Parent()
	if parent == nil {
		return ""
	}

	style := w.styleOf(parent)

	return style.declarations()
}

// partial visits a node that holds a range boundary or contains one.
// parentCSS is the CSS of the node's parent when node is text.
func (w *copyWalk) partial(node dom.Node, parentCSS string) {
	if node.Kind() == dom.KindText {
		w.characters(node, parentCSS)

		return
	}

	style := w.styleOf(node)
	childCSS := style.declarations()

	w.blockEdge(style.Block)

	startsHere := node == w.startNode
	endsHere := node == w.endNode
	startsBelow := !startsHere && node.Contains(w.startNode)
	endsBelow := !endsHere && node.Contains(w.endNode)
	started := !startsBelow

	index := -1
	for child := node.FirstChild(); child != nil; child = child.NextSibling() {
		index++
		position := index

		if endsHere && position >= w.endIndex {
			break
		}
		if startsHere && position < w.startIndex {
			continue
		}

		holdsStart := startsBelow && child.Contains(w.startNode)
		if !started && !holdsStart {
			continue
		}

		started = true
		holdsEnd := endsBelow && child.Contains(w.endNode)

		if holdsStart || holdsEnd {
			w.partial(child, childCSS)
		} else {
			w.whole(child, childCSS)
		}
		if holdsEnd {
			break
		}
	}

	w.blockEdge(style.Block)
}

// whole visits a node the range fully contains. parentCSS is the CSS of the
// node's parent when node is text.
func (w *copyWalk) whole(node dom.Node, parentCSS string) {
	if node.Kind() == dom.KindText {
		w.characters(node, parentCSS)

		return
	}

	if br, ok := node.(htmlLineBreak); ok && br.IsBr() {
		if w.selectable == nil || w.selectable(node) {
			w.tokens = append(w.tokens, copyToken{kind: copyLineBreak})
			w.styled = true
		}

		return
	}

	style := w.styleOf(node)
	childCSS := style.declarations()

	w.blockEdge(style.Block)

	for child := node.FirstChild(); child != nil; child = child.NextSibling() {
		w.whole(child, childCSS)
	}

	w.blockEdge(style.Block)
}

// blockEdge records the start or end of a block container.
func (w *copyWalk) blockEdge(isBlock bool) {
	if isBlock {
		w.tokens = append(w.tokens, copyToken{kind: copyBlockEdge})
	}
}

// characters records the selected runes of a text node. Interior nodes reuse
// their data; only boundary nodes are sliced, by byte offset.
func (w *copyWalk) characters(node dom.Node, css string) {
	text, ok := node.(dom.TextNode)
	if !ok || (w.selectable != nil && !w.selectable(node)) {
		return
	}

	data := text.Data()

	if node == w.startNode || node == w.endNode {
		from, to := 0, math.MaxInt

		if node == w.startNode {
			from = w.startIndex
		}
		if node == w.endNode {
			to = w.endIndex
		}

		data = sliceRunes(data, from, to)
	}
	if data == "" {
		return
	}
	if css != "" {
		w.styled = true
	}

	w.tokens = append(w.tokens, copyToken{
		kind: copyText,
		text: data,
		css:  css,
	})
}

// sliceRunes returns the runes of s in [from, to) without allocating. Out of
// range offsets are clamped to the string.
func sliceRunes(s string, from, to int) string {
	if from >= to {
		return ""
	}

	start, end := len(s), len(s)
	index := 0

	for pos := range s {
		if index == from {
			start = pos
		}
		if index == to {
			end = pos

			break
		}

		index++
	}

	if start >= end {
		return ""
	}

	return s[start:end]
}

// hasFormat reports whether s asks for any inline formatting.
func (s CopyStyle) hasFormat() bool {
	return s.cssWeight() != 0 || s.Italic || s.Underline || s.Strikethrough
}

// declarations returns the inline CSS of s in a fixed property order, or ""
// when s asks for nothing beyond the defaults. Standard weights return shared
// constants; only a custom numeric weight builds a new string.
func (s CopyStyle) declarations() string {
	if !s.hasFormat() {
		return ""
	}

	weight := s.cssWeight()

	var index int

	if s.Italic {
		index |= declItalic
	}
	if s.Underline {
		index |= declUnderline
	}
	if s.Strikethrough {
		index |= declStrikethrough
	}

	switch weight {
	case 0:
		return standardDeclarations[index]
	case boldFontWeight:
		return standardDeclarations[index|declBold]
	}

	custom := "font-weight:" + strconv.Itoa(weight)
	if rest := standardDeclarations[index]; rest != "" {
		custom += ";" + rest
	}

	return custom
}

// cssWeight returns the weight to declare, or 0 for normal text.
func (s CopyStyle) cssWeight() int {
	if s.FontWeight > 0 && s.FontWeight != normalFontWeight {
		return s.FontWeight
	}
	if s.Bold {
		return boldFontWeight
	}

	return 0
}

// renderCopyHTML turns tokens into markup. It returns "" for plain inline
// text, which needs no text/html form.
func renderCopyHTML(tokens []copyToken, styled bool) string {
	blocks := splitCopyBlocks(tokens)
	if len(blocks) == 0 || (!styled && len(blocks) == 1) {
		return ""
	}

	var out strings.Builder

	out.Grow(estimateCopyHTML(tokens, len(blocks)))

	for _, block := range blocks {
		if len(blocks) == 1 {
			writeCopyBlock(&out, block)

			continue
		}

		out.WriteString("<div>")
		writeCopyBlock(&out, block)
		out.WriteString("</div>")
	}

	return out.String()
}

// estimateCopyHTML returns a buffer size that covers the markup of tokens
// without reallocating in the common case.
func estimateCopyHTML(tokens []copyToken, blocks int) int {
	size := blocks * blockMarkupBytes

	for _, token := range tokens {
		size += len(token.text) + len(token.text)/escapeHeadroomDivisor

		if token.css != "" {
			size += len(token.css) + spanMarkupBytes
		}
	}

	return size
}

// splitCopyBlocks groups tokens between block edges, dropping empty groups.
// Each group is a sub-slice of tokens; nothing is copied.
func splitCopyBlocks(tokens []copyToken) [][]copyToken {
	var blocks [][]copyToken

	start := 0

	for i, token := range tokens {
		if token.kind != copyBlockEdge {
			continue
		}
		if i > start {
			blocks = append(blocks, tokens[start:i:i])
		}

		start = i + 1
	}
	if start < len(tokens) {
		blocks = append(blocks, tokens[start:len(tokens):len(tokens)])
	}

	return blocks
}

// writeCopyBlock writes the runs of one block, merging neighbours that share
// a style into one span.
func writeCopyBlock(out *strings.Builder, tokens []copyToken) {
	open := ""

	for _, token := range tokens {
		if token.kind == copyLineBreak {
			closeCopySpan(out, open)
			open = ""

			out.WriteString("<br>")

			continue
		}
		if token.css != open {
			closeCopySpan(out, open)
			open = ""

			if token.css != "" {
				out.WriteString(`<span style="`)
				writeEscapedHTML(out, token.css)
				out.WriteString(`">`)

				open = token.css
			}
		}

		writeEscapedHTML(out, token.text)
	}

	closeCopySpan(out, open)
}

// closeCopySpan ends the span for open, if any.
func closeCopySpan(out *strings.Builder, open string) {
	if open != "" {
		out.WriteString("</span>")
	}
}

// writeEscapedHTML writes s with the entities html.EscapeString would use,
// copying clean runs straight through.
func writeEscapedHTML(out *strings.Builder, s string) {
	start := 0

	for i := range len(s) {
		var entity string

		switch s[i] {
		case '&':
			entity = "&amp;"
		case '<':
			entity = "&lt;"
		case '>':
			entity = "&gt;"
		case '"':
			entity = "&#34;"
		case '\'':
			entity = "&#39;"
		default:
			continue
		}

		out.WriteString(s[start:i])
		out.WriteString(entity)

		start = i + 1
	}

	out.WriteString(s[start:])
}
