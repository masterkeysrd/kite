package element_test

import (
	"runtime"
	"testing"
	"unsafe"

	"github.com/masterkeysrd/kite/term/element"
	"github.com/masterkeysrd/kite/term/style"
	"github.com/masterkeysrd/kite/term/termtest"
)

// TestHotStructSizeBudgets guards per-node memory: default and intrinsic
// styles are shared pointers, so a BoxElement must not grow back to hold
// inline styles.
func TestHotStructSizeBudgets(t *testing.T) {
	tests := []struct {
		name string
		got  uintptr
		max  uintptr
	}{
		{"BoxElement", unsafe.Sizeof(element.BoxElement{}), 504},
	}
	for _, tc := range tests {
		t.Logf("sizeof(%s) = %d bytes", tc.name, tc.got)
		if tc.got > tc.max {
			t.Errorf("sizeof(%s) = %d bytes, exceeds budget %d bytes", tc.name, tc.got, tc.max)
		}
	}
}

// TestListRowHeapBudget guards the memory a mounted list row retains across
// elements, render objects, computed styles and fragments. Each row is the
// bench list's shape: a flex box with two boxes, each holding a text node.
func TestListRowHeapBudget(t *testing.T) {
	const (
		rows   = 2000
		budget = 9_800 // bytes per row; ~15% above the measured value
	)
	rowStyle := style.S().Display(style.DisplayFlex).Height(style.Cells(1)).Padding(0, 2)
	label := style.S().Display(style.DisplayBlock).Flex(1).Bold(true)
	reading := style.S().
		Display(style.DisplayBlock).
		Width(style.Cells(24)).
		TextAlign(style.TextAlignRight)

	env := termtest.New(t, termtest.Config{Width: 120, Height: 40})
	env.Mount(element.Box())
	env.Flush()
	before := retainedHeap()

	entries := make([]any, rows)
	for i := range entries {
		entries[i] = element.Box(
			element.Box(element.Text("Sensor "+string(rune('A'+i%26)))).Style(label),
			element.Box(element.Text("1200 mV  /  NOMINAL")).Style(reading),
		).Style(rowStyle)
	}
	env.Mount(element.Box(entries...).Style(style.S().OverflowY(style.OverflowAuto)))
	env.Flush()
	perRow := (int64(retainedHeap()) - int64(before)) / rows
	runtime.KeepAlive(env)

	t.Logf("retained heap: %d bytes/row (budget %d)", perRow, budget)
	if perRow > budget {
		t.Errorf("retained heap = %d bytes/row, exceeds budget %d", perRow, budget)
	}
}

func retainedHeap() uint64 {
	runtime.GC()
	runtime.GC()
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	return m.HeapAlloc
}
