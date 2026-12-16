// Regression tests for Kitex Reconciler — covers GitHub issue #16 (moved VDOM nodes changing root element type must not resurrect detached DOM nodes).
package regressions

import (
	"slices"
	"strings"
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/term/element"
	"github.com/masterkeysrd/kite/term/style"
	"github.com/masterkeysrd/kite/term/termtest"
	"github.com/masterkeysrd/kite/term/ui"
)

func TestKitexMovedSegmentRootTypeChangeDoesNotResurrectDOM(t *testing.T) {
	env := termtest.New(t, termtest.Config{Width: 80, Height: 5})
	defer env.Close()

	type segProps struct {
		Label   string
		WithSep bool
	}

	ModeSegment := kitex.FC("ModeSegment", func(p segProps) kitex.Node {
		if p.WithSep {
			return ui.Box(ui.BoxProps{ID: "mode-box"},
				ui.Span(ui.SpanProps{}, kitex.Text(p.Label)),
				ui.Span(ui.SpanProps{}, kitex.Text(" · ")),
			)
		}
		return ui.Span(ui.SpanProps{ID: "mode-span"}, kitex.Text(p.Label))
	})

	UsageSegment := kitex.FC("UsageSegment", func(p segProps) kitex.Node {
		if p.WithSep {
			return ui.Box(ui.BoxProps{ID: "usage-box"},
				ui.Span(ui.SpanProps{}, kitex.Text(p.Label)),
				ui.Span(ui.SpanProps{}, kitex.Text(" · ")),
			)
		}
		return ui.Span(ui.SpanProps{ID: "usage-span"}, kitex.Text(p.Label))
	})

	HintSegment := kitex.FC("HintSegment", func(_ kitex.NoProps) kitex.Node {
		return ui.Span(ui.SpanProps{ID: "hint"}, kitex.Text("hint "))
	})

	Spacer := kitex.FC("Spacer", func(_ kitex.NoProps) kitex.Node {
		return ui.Box(ui.BoxProps{
			ID:    "spacer",
			Style: style.S().Flex(1),
		})
	})

	ModelSegment := kitex.FC("ModelSegment", func(_ kitex.NoProps) kitex.Node {
		return ui.Span(ui.SpanProps{ID: "model"}, kitex.Text(" | model"))
	})

	var setShowHint func(bool)
	StatusBar := kitex.FC("StatusBar", func(_ kitex.NoProps) kitex.Node {
		showHint, setter := kitex.UseState(true)
		setShowHint = setter

		var children []kitex.Node
		if showHint() {
			children = append(children,
				HintSegment(),
				Spacer(),
				ModeSegment.Props(segProps{Label: "auto", WithSep: true}),
				UsageSegment.Props(segProps{Label: "usage", WithSep: true}),
				ModelSegment(),
			)
		} else {
			children = append(children,
				ModeSegment.Props(segProps{Label: "auto", WithSep: false}),
				Spacer(),
				UsageSegment.Props(segProps{Label: "usage", WithSep: false}),
				ModelSegment(),
			)
		}

		return ui.Box(ui.BoxProps{
			ID:    "status-row",
			Style: style.S().Display(style.DisplayFlex).FlexDirection(style.FlexRow).Width(style.Cells(80)).Height(style.Cells(1)),
		}, children...)
	})

	container := element.Box()
	env.Mount(container)
	root := ui.CreateRoot(container)
	defer root.Unmount()

	root.Render(StatusBar())
	env.Flush()

	// Hide HintSegment -> shifts keyless siblings and flips ModeSegment & UsageSegment from Box to Span.
	setShowHint(false)
	env.Flush()

	statusRow := env.QuerySelector("#status-row")
	var gotTagsAndIDs []string
	for child := range statusRow.ChildNodes() {
		if el, ok := child.(dom.Element); ok {
			gotTagsAndIDs = append(gotTagsAndIDs, el.TagName()+"#"+el.ID())
		}
	}
	wantTagsAndIDs := []string{"span#mode-span", "box#spacer", "span#usage-span", "span#model"}
	if !slices.Equal(gotTagsAndIDs, wantTagsAndIDs) {
		t.Fatalf("unexpected DOM children after hiding hint: got %v, want %v", gotTagsAndIDs, wantTagsAndIDs)
	}

	line := env.DumpText()
	if strings.Count(line, "auto") != 1 {
		t.Fatalf("expected 'auto' to appear once on screen, got %d in %q", strings.Count(line, "auto"), line)
	}
	if strings.Count(line, "usage") != 1 {
		t.Fatalf("expected 'usage' to appear once on screen, got %d in %q", strings.Count(line, "usage"), line)
	}
	if strings.Contains(line, " · ") {
		t.Fatalf("expected old separator ' · ' from replaced Box to be gone, got %q", line)
	}
}
