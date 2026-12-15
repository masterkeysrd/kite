package element_test

import (
	"runtime"
	"strconv"
	"testing"
	"unsafe"

	"github.com/masterkeysrd/kite/gfx/element"
	"github.com/masterkeysrd/kite/gfx/gfxtest"
	"github.com/masterkeysrd/kite/gfx/style"
)

// TestHotStructSizeBudgets guards per-node memory: default and intrinsic
// styles are shared pointers, so a ViewElement must not grow back to hold
// inline styles.
func TestHotStructSizeBudgets(t *testing.T) {
	tests := []struct {
		name string
		got  uintptr
		max  uintptr
	}{
		{"ViewElement", unsafe.Sizeof(element.ViewElement{}), 352},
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
// bench list's shape: a flex view with two text children.
func TestListRowHeapBudget(t *testing.T) {
	const (
		rows   = 2000
		budget = 11_000 // bytes per row; ~15% above the measured value
	)
	rowStyle := style.S().
		Display(style.DisplayFlex).
		AlignItems(style.AlignCenter).
		Height(style.Px(48)).
		Padding(0, 20)

	label := style.S().
		Display(style.DisplayBlock).
		Flex(1).
		FontSize(15).
		FontWeight(style.FontWeightBold)

	reading := style.S().
		Display(style.DisplayBlock).
		Width(style.Px(168)).
		TextAlign(style.TextAlignRight).
		FontSize(13).
		Color(style.Hex("#6ce5b8"))

	env := gfxtest.New(t, 800, 700)
	env.Window.Body().AppendChild(element.View())
	env.Flush()
	before := retainedHeap()

	entries := make([]any, rows)
	for i := range entries {
		entries[i] = element.View(
			element.Text("Sensor "+string(rune('A'+i%26))).Style(label),
			element.Text(strconv.Itoa(1200+i%800)+" mV  /  NOMINAL").Style(reading),
		).Style(rowStyle)
	}
	body := env.Window.Body()
	body.RemoveChild(body.FirstChild())
	body.AppendChild(element.View(entries...).Style(style.S().OverflowY(style.OverflowAuto)))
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
