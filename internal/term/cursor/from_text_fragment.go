package cursor

import (
	internaldom "github.com/masterkeysrd/kite/internal/dom"
	"github.com/masterkeysrd/kite/internal/layout"
	"github.com/masterkeysrd/kite/internal/text"
	"github.com/masterkeysrd/kite/term/element"
)

// FromTextFragment translates a byte offset within an IFC fragment tree into a
// terminal-cell coordinate (x, y) suitable for positioning the hardware cursor.
//
// # Fragment tree structure
//
// root is the block-level fragment produced by the inline formatting context
// (IFC). Its direct children (root.Children) are line-box fragments — one per
// visual line. Each line-box fragment may contain one or more text-run child
// fragments (Fragment.Text != nil) and/or atomic-inline children (non-text
// fragments whose Size.Width contributes to the visual column offset but whose
// byte count is zero).
//
// # Algorithm
//
// Y-axis: the function iterates root.Children (line boxes) and accumulates the
// total byte length of each line by summing len(cluster.Bytes) for every text
// cluster in every text-fragment descendant. The first line whose cumulative
// byte total causes the running byte sum to reach or exceed byteOffset yields y.
//
// X-axis: within the matching line box, text-fragment children are walked in
// order. For each layout.ShapedCluster, Advance is accumulated until the cluster
// whose byte range encloses byteOffset is reached. The accumulated cell-width
// before that cluster is x.
//
// Atomic inlines: non-text child fragments contribute 0 bytes and their
// Size.Width cells to the visual X. This handles inline-block elements that
// appear before or between text runs.
//
// Trailing offset: when byteOffset equals the total byte length of the
// fragment tree, the function returns the cell position immediately after the
// last cluster on the last line (x past the last glyph, y at the last line).
//
// # Return values
//
// Returns (x, y, true) on success. Returns (0, 0, false) if root is nil, the
// tree contains no children, or byteOffset exceeds the total byte length of the
// fragment tree.
//
// # TSK-023
//
// This is the canonical cursor-positioning helper introduced in TSK-023. It
// replaces bespoke per-widget cursor math that was duplicated across render
// objects such as render.Input and render.TextArea.
func FromTextFragment(root *layout.Fragment, byteOffset int) (x, y int, ok bool) {
	cx, cy, ok := TextPosition(root, byteOffset)
	return int(cx), int(cy), ok
}

type FragmentHitTester struct{}

var _ layout.TextHitTester = FragmentHitTester{}

func TextPosition(root *layout.Fragment, byteOffset int) (layout.Unit, layout.Unit, bool) {
	return FragmentHitTester{}.PositionForOffset(root, byteOffset)
}

func (tester FragmentHitTester) PositionForOffset(root *layout.Fragment, byteOffset int) (x, y layout.Unit, ok bool) {
	if root == nil || byteOffset < 0 {
		return 0, 0, false
	}
	if len(root.Children) == 0 {
		if len(root.Text) == 0 {
			return 0, 0, byteOffset == 0 && root.Size.Height > 0
		}
		for _, cluster := range root.Text {
			if byteOffset <= 0 {
				return x, 0, true
			}
			x += max(0, cluster.Advance)
			byteOffset -= len(cluster.Bytes)
		}
		if byteOffset <= 0 {
			return x, 0, true
		}
		return 0, 0, false
	}
	var last layout.FragmentLink
	var lastBytes int
	original := byteOffset
	for i, child := range root.Children {
		if child.Fragment == nil || isSynthesizedAdornment(child.Fragment) {
			continue
		}
		length := countLineBytes(child.Fragment)
		boundary := byteOffset == length && length > 0 && i+1 < len(root.Children)
		if boundary && child.Fragment.IsLineBox && root.Node != nil {
			area, ok := internaldom.Outer(root.Node.LogicalNode()).(*element.TextAreaElement)
			if ok && text.PrefersLineEnd(&area.Controller, original) {
				return tester.positionInChild(child, length)
			}
		}
		if byteOffset < length {
			return tester.positionInChild(child, byteOffset)
		}
		byteOffset -= length
		last, lastBytes = child, length
	}
	if byteOffset == 0 && last.Fragment != nil {
		return tester.positionInChild(last, lastBytes)
	}
	return 0, 0, false
}

func (tester FragmentHitTester) positionInChild(child layout.FragmentLink, offset int) (layout.Unit, layout.Unit, bool) {
	x, y, ok := tester.PositionForOffset(child.Fragment, offset)
	if !ok {
		return 0, 0, false
	}
	return child.Offset.X + x, child.Offset.Y + y, true
}

// countLineBytes returns the total number of UTF-8 bytes contained in all text
// clusters of a line-box fragment and its descendants. Atomic-inline children
// contribute 0 bytes. Synthesized fragments are skipped.
func countLineBytes(lineBox *layout.Fragment) int {
	if lineBox == nil {
		return 0
	}

	// Skip synthesized text fragments (like list markers) that do not
	// participate in the logical byte-offset model.
	if isSynthesizedAdornment(lineBox) {
		return 0
	}

	total := 0
	for _, c := range lineBox.Text {
		total += len(c.Bytes)
	}
	for _, childLink := range lineBox.Children {
		total += countLineBytes(childLink.Fragment)
	}
	return total
}

func isSynthesizedAdornment(f *layout.Fragment) bool {
	return f.Node == nil && f.ParentNode != nil && len(f.Text) > 0
}
