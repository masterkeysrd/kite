package layout_test

import (
	"testing"

	"github.com/masterkeysrd/kite/internal/layout"
	"github.com/masterkeysrd/kite/style"
)

// makeParentSpace is a helper that creates a parent ConstraintSpace with the
// given available/containing/container sizes.
func makeParentSpace(available, containing, container layout.Size, fixedBlock bool) layout.ConstraintSpace {
	space := layout.ConstraintSpace{
		AvailableSize:     available,
		ContainingSpace:   containing,
		ContainerSpace:    container,
		IsFixedInlineSize: true,
	}
	if fixedBlock {
		space.IsFixedBlockSize = true
	}
	return space
}

func TestBuildChildSpace_KindCells(t *testing.T) {
	child := &mockNode{style: &style.Computed{
		Width:  style.Cells(10),
		Height: style.Auto,
	}}

	parentSpace := makeParentSpace(layout.Sz(50, 50), layout.Sz(50, 50), layout.Sz(40, 40), false)
	cs := layout.BuildChildSpace(child, layout.Sz(40, 40), layout.Sz(50, 50), parentSpace)

	if !cs.IsFixedInlineSize {
		t.Error("expected IsFixedInlineSize=true for KindCells")
	}
	if cs.AvailableSize.Width != 10 {
		t.Errorf("expected AvailableSize.Width=10, got %d", cs.AvailableSize.Width)
	}
}

func TestBuildChildSpace_KindPercent(t *testing.T) {
	// 50% of a 100-wide containing space (border-box) must give 50.
	child := &mockNode{style: &style.Computed{
		Width:  style.Percent(50),
		Height: style.Auto,
	}}

	containingSpace := layout.Sz(100, 40)
	containerSpace := layout.Sz(80, 30) // content-box (smaller)
	parentSpace := makeParentSpace(containerSpace, containingSpace, containerSpace, false)
	cs := layout.BuildChildSpace(child, containerSpace, containingSpace, parentSpace)

	if !cs.IsFixedInlineSize {
		t.Error("expected IsFixedInlineSize=true for KindPercent")
	}
	// 50% of containerSpace.Width=80 (content-box, not border-box 100)
	if cs.AvailableSize.Width != 40 {
		t.Errorf("expected AvailableSize.Width=40 (50%% of content-box 80), got %d", cs.AvailableSize.Width)
	}
}

func TestBuildChildSpace_KindAuto(t *testing.T) {
	// auto width with margin should shrink available width.
	child := &mockNode{style: &style.Computed{
		Width:  style.Auto,
		Height: style.Auto,
		Margin: style.EdgeValues[int]{Left: 5, Right: 5},
	}}

	containerSpace := layout.Sz(80, 40)
	containingSpace := layout.Sz(100, 50)
	parentSpace := makeParentSpace(containerSpace, containingSpace, containerSpace, false)
	cs := layout.BuildChildSpace(child, containerSpace, containingSpace, parentSpace)

	if !cs.IsFixedInlineSize {
		t.Error("expected IsFixedInlineSize=true for KindAuto non-table")
	}
	// childAvailWidth = 80 - 5 - 5 = 70
	if cs.AvailableSize.Width != 70 {
		t.Errorf("expected AvailableSize.Width=70, got %d", cs.AvailableSize.Width)
	}
}

func TestBuildChildSpace_KindMaxContent(t *testing.T) {
	child := &mockNode{style: &style.Computed{
		Width:  style.MaxContent,
		Height: style.Auto,
	}}

	parentSpace := makeParentSpace(layout.Sz(80, 40), layout.Sz(100, 50), layout.Sz(80, 40), false)
	cs := layout.BuildChildSpace(child, layout.Sz(80, 40), layout.Sz(100, 50), parentSpace)

	if cs.IsFixedInlineSize {
		t.Error("expected IsFixedInlineSize=false for KindMaxContent")
	}
}

func TestBuildChildSpace_HeightPercent_FixedParent(t *testing.T) {
	child := &mockNode{style: &style.Computed{
		Width:  style.Auto,
		Height: style.Percent(50),
	}}

	containingSpace := layout.Sz(100, 40)
	containerSpace := layout.Sz(80, 30)
	parentSpace := makeParentSpace(containerSpace, containingSpace, containerSpace, true) // fixed block

	cs := layout.BuildChildSpace(child, containerSpace, containingSpace, parentSpace)

	if !cs.IsFixedBlockSize {
		t.Error("expected IsFixedBlockSize=true for percent height with fixed parent")
	}
	// 50% of containerSpace.Height=30 (content-box, not border-box 40) = 15
	if cs.AvailableSize.Height != 15 {
		t.Errorf("expected AvailableSize.Height=15 (50%% of content-box 30), got %d", cs.AvailableSize.Height)
	}
}

func TestBuildChildSpace_HeightPercent_AutoParent(t *testing.T) {
	child := &mockNode{style: &style.Computed{
		Width:  style.Auto,
		Height: style.Percent(50),
	}}

	containingSpace := layout.Sz(100, 40)
	containerSpace := layout.Sz(80, 30)
	parentSpace := makeParentSpace(containerSpace, containingSpace, containerSpace, false) // NOT fixed block

	cs := layout.BuildChildSpace(child, containerSpace, containingSpace, parentSpace)

	if cs.IsFixedBlockSize {
		t.Error("expected IsFixedBlockSize=false when parent block size is not fixed")
	}
}

func TestBuildChildSpace_PassthroughFields(t *testing.T) {
	child := &mockNode{style: &style.Computed{
		Width:  style.Auto,
		Height: style.Auto,
	}}

	containingSpace := layout.Sz(80, 60)
	containerSpace := layout.Sz(60, 40)
	parentSpace := makeParentSpace(containerSpace, containingSpace, containerSpace, false)

	cs := layout.BuildChildSpace(child, containerSpace, containingSpace, parentSpace)

	if cs.ContainingSpace != containingSpace {
		t.Errorf("expected ContainingSpace=%v, got %v", containingSpace, cs.ContainingSpace)
	}
	if cs.ContainerSpace != containerSpace {
		t.Errorf("expected ContainerSpace=%v, got %v", containerSpace, cs.ContainerSpace)
	}
}

func TestBuildChildSpace_DisplayTable_Auto(t *testing.T) {
	// Tables with auto width should NOT get IsFixedInlineSize (they shrink-wrap).
	child := &mockNode{style: &style.Computed{
		Display: style.DisplayTable,
		Width:   style.Auto,
		Height:  style.Auto,
	}}

	parentSpace := makeParentSpace(layout.Sz(80, 40), layout.Sz(100, 50), layout.Sz(80, 40), false)
	cs := layout.BuildChildSpace(child, layout.Sz(80, 40), layout.Sz(100, 50), parentSpace)

	if cs.IsFixedInlineSize {
		t.Error("expected IsFixedInlineSize=false for table with auto width")
	}
}

func BenchmarkBuildChildSpace(b *testing.B) {
	child := &mockNode{style: &style.Computed{
		Width:  style.Auto,
		Height: style.Auto,
		Margin: style.EdgeValues[int]{Left: 2, Right: 2, Top: 1, Bottom: 1},
	}}
	containerSpace := layout.Sz(80, 40)
	containingSpace := layout.Sz(100, 50)
	parentSpace := makeParentSpace(containerSpace, containingSpace, containerSpace, false)

	for b.Loop() {
		layout.BuildChildSpace(child, containerSpace, containingSpace, parentSpace)
	}
}

func BenchmarkSubpixelChildSpace(b *testing.B) {
	const px layout.Unit = 64
	size := layout.Sz(15*px, 40*px)
	child := scaleBox(style.DisplayBlock)
	child.style.Width = style.Percent(50)
	space := layout.NewConstraintSpaceBuilder(size).ToConstraintSpace()
	for b.Loop() {
		layout.BuildChildSpace(child, size, size, space)
	}
}
