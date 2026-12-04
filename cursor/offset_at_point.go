package cursor

import (
	"github.com/masterkeysrd/kite/internal/layout"
)

// ByteOffsetAtPoint translates a terminal-cell coordinate (targetX, targetY)
// relative to the IFC fragment tree's origin into a byte offset.
func ByteOffsetAtPoint(root *layout.Fragment, targetX, targetY int) int {
	return OffsetAtPosition(root, layout.Unit(targetX), layout.Unit(targetY))
}

func OffsetAtPosition(root *layout.Fragment, targetX, targetY layout.Unit) int {
	return FragmentHitTester{}.OffsetAtPoint(root, layout.Pt(targetX, targetY))
}

func (tester FragmentHitTester) OffsetAtPoint(root *layout.Fragment, point layout.Point) int {
	targetX, targetY := point.X, point.Y
	if root == nil {
		return 0
	}

	if len(root.Children) == 0 && len(root.Text) > 0 {
		return resolveXOffset(root, targetX)
	}

	if len(root.Children) == 0 {
		return 0
	}

	runningBytes := 0

	var scrollX, scrollY layout.Unit
	if root.Node != nil && root.Node.LayoutStyle() != nil {
		s := root.Node.LayoutStyle()
		if s.OverflowX != layout.OverflowVisible || s.OverflowY != layout.OverflowVisible {
			if ln := root.Node.LogicalNode(); ln != nil {
				if el, ok := ln.(interface{ Scroll() (x, y float32) }); ok {
					rawX, rawY := el.Scroll()
					maxSX, maxSY := layout.MaxScroll(root)
					scrollX = layout.Unit(max(0, min(rawX, float32(maxSX))))
					scrollY = layout.Unit(max(0, min(rawY, float32(maxSY))))
				}
			}
		}
	}

	for i, lineLink := range root.Children {
		lineBox := lineLink.Fragment

		// Skip synthesized text fragments (like list markers) that do not
		// participate in the logical byte-offset model.
		if lineBox == nil || isSynthesizedAdornment(lineBox) {
			continue
		}

		childX := lineLink.Offset.X - scrollX
		childY := lineLink.Offset.Y - scrollY

		// Does this child contain targetY?
		if root.IsLineBox || (targetY >= childY && targetY < childY+lineBox.Size.Height) {
			// This child is on the correct line.

			// If targetX is within this child, or if it's the LAST child on this line,
			// we recurse into it.
			isLastOnLine := i+1 == len(root.Children) || !root.IsLineBox
			if i+1 < len(root.Children) {
				nextLink := root.Children[i+1]
				nextY := nextLink.Offset.Y - scrollY
				if nextY >= childY && nextY < childY+lineBox.Size.Height {
					isLastOnLine = false
				}
			}

			if targetX <= childX+lineBox.Size.Width || isLastOnLine {
				return runningBytes + tester.OffsetAtPoint(lineBox, layout.Pt(targetX-childX, targetY-childY))
			}
			// TargetX is past this child and there are more siblings on the same line.
		} else if childY > targetY {
			// If we passed targetY.
			if runningBytes == 0 {
				return 0
			}
			// Otherwise return end of previous line.
			return runningBytes
		}

		runningBytes += countLineBytes(lineBox)
	}

	return runningBytes
}

func resolveXOffset(run *layout.Fragment, targetX layout.Unit) int {
	var x layout.Unit
	offset := 0
	for _, cluster := range run.Text {
		if cluster.BreakClass == layout.BreakMandatory || targetX <= x {
			break
		}
		x += max(0, cluster.Advance)
		if targetX < x {
			break
		}
		offset += len(cluster.Bytes)
	}
	return offset
}
