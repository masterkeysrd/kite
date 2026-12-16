// Regression tests for Kitex Reconciler — covers GitHub issue #16 (moved VDOM nodes changing root element type must not resurrect detached DOM nodes).
package regressions

import (
	"slices"
	"strings"
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/term"
	"github.com/masterkeysrd/kite/term/element"
	"github.com/masterkeysrd/kite/term/style"
	"github.com/masterkeysrd/kite/term/termtest"
)

func TestKitexMovedSegmentRootTypeChangeDoesNotResurrectDOM(t *testing.T) {
	env := termtest.New(t, 80, 5)
	defer env.Close()

	type segProps struct {
		Label   string
		WithSep bool
	}

	ModeSegment := kitex.FC("ModeSegment", func(p segProps) kitex.Node {
		if p.WithSep {
			return term.Box(term.BoxProps{ID: "mode-box"},
				term.Span(term.SpanProps{}, kitex.Text(p.Label)),
				term.Span(term.SpanProps{}, kitex.Text(" · ")),
			)
		}
		return term.Span(term.SpanProps{ID: "mode-span"}, kitex.Text(p.Label))
	})

	UsageSegment := kitex.FC("UsageSegment", func(p segProps) kitex.Node {
		if p.WithSep {
			return term.Box(term.BoxProps{ID: "usage-box"},
				term.Span(term.SpanProps{}, kitex.Text(p.Label)),
				term.Span(term.SpanProps{}, kitex.Text(" · ")),
			)
		}
		return term.Span(term.SpanProps{ID: "usage-span"}, kitex.Text(p.Label))
	})

	HintSegment := kitex.FC("HintSegment", func(_ kitex.NoProps) kitex.Node {
		return term.Span(term.SpanProps{ID: "hint"}, kitex.Text("hint "))
	})

	Spacer := kitex.FC("Spacer", func(_ kitex.NoProps) kitex.Node {
		return term.Box(term.BoxProps{
			ID:    "spacer",
			Style: style.S().Flex(1),
		})
	})

	ModelSegment := kitex.FC("ModelSegment", func(_ kitex.NoProps) kitex.Node {
		return term.Span(term.SpanProps{ID: "model"}, kitex.Text(" | model"))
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

		return term.Box(term.BoxProps{
			ID:    "status-row",
			Style: style.S().Display(style.DisplayFlex).FlexDirection(style.FlexRow).Width(style.Cells(80)).Height(style.Cells(1)),
		}, children...)
	})

	container := element.Box()
	env.Mount(container)
	root := term.CreateRootIn(container)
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
