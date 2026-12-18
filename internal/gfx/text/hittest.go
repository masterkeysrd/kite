package text

import (
	"github.com/masterkeysrd/kite/internal/gfx"
	"github.com/masterkeysrd/kite/internal/layout"
)

type HitTester struct{}

var _ layout.TextHitTester = HitTester{}

func (tester HitTester) PositionForOffset(
	root *layout.Fragment,
	byteOffset int,
) (x, y layout.Unit, ok bool) {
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
	for _, child := range root.Children {
		if child.Fragment == nil || isSynthesizedAdornment(child.Fragment) {
			continue
		}
		length := countLineBytes(child.Fragment)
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

func (tester HitTester) positionInChild(
	child layout.FragmentLink,
	offset int,
) (layout.Unit, layout.Unit, bool) {
	x, y, ok := tester.PositionForOffset(child.Fragment, offset)
	if !ok {
		return 0, 0, false
	}
	return child.Offset.X + x, child.Offset.Y + y, true
}

func countLineBytes(lineBox *layout.Fragment) int {
	if lineBox == nil {
		return 0
	}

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

func (tester HitTester) OffsetAtPoint(root *layout.Fragment, point layout.Point) int {
	if root == nil {
		return 0
	}
	if len(root.Children) == 0 {
		return resolveXOffset(root, point.X)
	}

	targetX, targetY := point.X, point.Y
	runningBytes := 0
	scrollX, scrollY := scrollOffset(root)

	for i, lineLink := range root.Children {
		lineBox := lineLink.Fragment
		if lineBox == nil || isSynthesizedAdornment(lineBox) {
			continue
		}

		childX := lineLink.Offset.X - scrollX
		childY := lineLink.Offset.Y - scrollY
		lineBottom := childY + lineBox.Size.Height

		lastOnLine := func() bool {
			isLastOnLine := i+1 == len(root.Children) || !root.IsLineBox
			if i+1 < len(root.Children) {
				nextLink := root.Children[i+1]
				nextY := nextLink.Offset.Y - scrollY
				nextBottom := nextY
				if nextLink.Fragment != nil {
					nextBottom += nextLink.Fragment.Size.Height
				}
				if nextY < lineBottom && nextBottom > childY {
					isLastOnLine = false
				}
			}

			return isLastOnLine
		}

		if root.IsLineBox || (targetY >= childY && targetY < lineBottom) {
			isLastOnLine := lastOnLine()

			if targetX <= childX+lineBox.Size.Width || isLastOnLine {
				childPoint := layout.Pt(targetX-childX, targetY-childY)
				return runningBytes + tester.OffsetAtPoint(lineBox, childPoint)
			}
		} else if childY > targetY && root.Node != nil && root.Node.LayoutStyle() != nil &&
			root.Node.LayoutStyle().FlexDirection != layout.FlexRow &&
			root.Node.LayoutStyle().FlexDirection != layout.FlexRowReverse {
			return runningBytes
		}

		runningBytes += countLineBytes(lineBox)
	}

	return runningBytes
}

func scrollOffset(f *layout.Fragment) (x, y layout.Unit) {
	if f.Node == nil || f.Node.LayoutStyle() == nil {
		return 0, 0
	}
	s := f.Node.LayoutStyle()
	if s.OverflowX == layout.OverflowVisible && s.OverflowY == layout.OverflowVisible {
		return 0, 0
	}
	el, ok := f.Node.LogicalNode().(interface{ Scroll() (float32, float32) })
	if !ok {
		return 0, 0
	}
	rawX, rawY := el.Scroll()
	maxX, maxY := layout.MaxScroll(f)
	if s.OverflowX != layout.OverflowVisible {
		x = max(0, min(gfx.PxToUnit(rawX), maxX))
	}
	if s.OverflowY != layout.OverflowVisible {
		y = max(0, min(gfx.PxToUnit(rawY), maxY))
	}
	return x, y
}

func resolveXOffset(run *layout.Fragment, x layout.Unit) int {
	offset := 0
	for _, cluster := range run.Text {
		if cluster.BreakClass == layout.BreakMandatory || x < cluster.Advance/2 {
			return offset
		}
		x -= cluster.Advance
		offset += len(cluster.Bytes)
	}
	return offset
}
