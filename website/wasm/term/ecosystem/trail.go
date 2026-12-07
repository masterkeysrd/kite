package ecosystem

import (
	"fmt"
	"strings"

	"github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/term"
	"github.com/masterkeysrd/kite/term/style"
	"github.com/masterkeysrd/kite/website/wasm/term/demo"
)

func init() {
	demo.Register(demo.Spec{
		Name: "doc-trail",
		Cols: 48,
		Rows: 13,
		Node: func() kitex.Node {
			return term.Box.Style(demo.Default.Container, TrailProgress())
		},
	})
}

var trailStyles = func() struct {
	root      style.Style
	history   style.Style
	line      style.Style
	prompt    style.Style
	command   style.Style
	check     style.Style
	stepName  style.Style
	detail    style.Style
	muted     style.Style
	logTag    style.Style
	live      style.Style
	statusRow style.Style
	liveBadge style.Style
	doneBadge style.Style
	bar       style.Style
	barDone   style.Style
	pointer   style.Style
	complete  style.Style
	actions   style.Style
	primary   style.Style
	button    style.Style
} {
	btnHover := style.S().
		Background(style.Hex("#24324d")).
		Foreground(style.Hex("#f8fafc")).
		Bold(true).
		Reverse(false)
	btnActive := style.S().
		Background(style.Hex("#163a59")).
		Foreground(style.Hex("#38bdf8")).
		Bold(true).
		Reverse(false)
	btnDisabled := style.S().
		Background(style.Hex("#182235")).
		Foreground(style.Hex("#64748b")).
		Bold(false)

	primaryHover := style.S().
		Background(style.Hex("#1a476d")).
		Foreground(style.Hex("#ffffff")).
		Bold(true).
		Reverse(false)
	primaryFocus := primaryHover.Foreground(style.Hex("#38bdf8"))
	primaryActive := primaryFocus.Background(style.Hex("#0e283e"))

	return struct {
		root      style.Style
		history   style.Style
		line      style.Style
		prompt    style.Style
		command   style.Style
		check     style.Style
		stepName  style.Style
		detail    style.Style
		muted     style.Style
		logTag    style.Style
		live      style.Style
		statusRow style.Style
		liveBadge style.Style
		doneBadge style.Style
		bar       style.Style
		barDone   style.Style
		pointer   style.Style
		complete  style.Style
		actions   style.Style
		primary   style.Style
		button    style.Style
	}{
		root: style.S().
			Display(style.DisplayFlex).
			FlexDirection(style.FlexColumn).
			Width(style.Percent(100)),
		history: style.S().
			Height(style.Cells(5)),
		line: style.S().
			WhiteSpace(style.WhiteSpacePre),
		prompt: style.S().
			Foreground(style.Hex("#38bdf8")).
			Bold(true),
		command: style.S().
			Foreground(style.Hex("#f8fafc")).
			Bold(true),
		check: style.S().
			Foreground(style.Hex("#34d399")).
			Bold(true),
		stepName: style.S().
			Foreground(style.Hex("#e2e8f0")).
			Bold(true),
		detail: style.S().
			Foreground(style.Hex("#94a3b8")),
		muted: style.S().
			Foreground(style.Hex("#8ca0ba")),
		logTag: style.S().
			Foreground(style.Hex("#fbbf24")).
			Bold(true),
		live: style.S().
			BorderTop(true, style.Hex("#334866")).
			Width(style.Percent(100)),
		statusRow: style.S().
			Display(style.DisplayFlex).
			FlexDirection(style.FlexRow).
			AlignItems(style.AlignCenter).
			Gap(0, 1),
		liveBadge: style.S().
			Background(style.Hex("#163a59")).
			Foreground(style.Hex("#38bdf8")).
			Bold(true).
			Padding(0, 1),
		doneBadge: style.S().
			Background(style.Hex("#12352c")).
			Foreground(style.Hex("#34d399")).
			Bold(true).
			Padding(0, 1),
		bar: style.S().
			Foreground(style.Hex("#38bdf8")),
		barDone: style.S().
			Foreground(style.Hex("#34d399")),
		pointer: style.S().
			Foreground(style.Hex("#38bdf8")).
			Bold(true),
		complete: style.S().
			Foreground(style.Hex("#34d399")).
			Bold(true),
		actions: style.S().
			Display(style.DisplayFlex).
			FlexDirection(style.FlexRow).
			AlignItems(style.AlignCenter).
			Gap(0, 1).
			Margin(1, 0, 0, 0),
		primary: style.S().
			Border(style.EmptyBorder()).
			Padding(0, 1).
			Background(style.Hex("#133450")).
			Foreground(style.Hex("#f8fafc")).
			Bold(true).
			Reverse(false).
			Hover(primaryHover).
			Focus(primaryFocus).
			Active(primaryActive).
			Disabled(btnDisabled),
		button: style.S().
			Border(style.EmptyBorder()).
			Padding(0, 1).
			Background(style.Hex("#182235")).
			Foreground(style.Hex("#e2e8f0")).
			Reverse(false).
			Hover(btnHover).
			Focus(btnHover).
			Active(btnActive).
			Disabled(btnDisabled),
	}
}()

//snippet:start doc-trail
type pipelineStep struct {
	name    string
	elapsed string
	detail  string
	task    string
}

type scrollEntry struct {
	id      int
	isLog   bool
	name    string
	elapsed string
	detail  string
}

var pipelineSteps = []pipelineStep{
	{"lint", "0.4s", "0 warnings", "checking 14 packages…"},
	{"build", "1.2s", "darwin/arm64", "compiling darwin/arm64…"},
	{"test", "2.1s", "42 passed", "running 42 unit tests…"},
	{"ship", "0.8s", "v2.4.0", "publishing v2.4.0…"},
}

var logNotes = []string{
	"cache hit: go-build",
	"reusing mod download cache",
	"signing checksums.txt",
}

func progressBar(done, total, width int) string {
	filled := (done * width) / total
	return strings.Repeat("█", filled) +
		strings.Repeat("░", width-filled)
}

func renderEntry(e scrollEntry, _ int) kitex.Node {
	key := fmt.Sprintf("entry-%d", e.id)
	return kitex.IfElseFn(e.isLog,
		func() kitex.Node {
			return term.Box(
				term.BoxProps{Key: key, Style: trailStyles.line},
				term.Span.Style(trailStyles.logTag, kitex.Text("[log] ")),
				term.Span.Style(trailStyles.detail, kitex.Text(e.detail)),
			)
		},
		func() kitex.Node {
			return term.Box(
				term.BoxProps{Key: key, Style: trailStyles.line},
				term.Span.Style(trailStyles.check, kitex.Text("✓ ")),
				term.Span.Style(
					trailStyles.stepName,
					kitex.Textf("%-5s", e.name),
				),
				term.Span.Style(
					trailStyles.muted,
					kitex.Textf("  %s  ", e.elapsed),
				),
				term.Span.Style(trailStyles.detail, kitex.Text(e.detail)),
			)
		},
	)
}

var TrailProgress = kitex.FC("TrailProgress", func(kitex.NoProps) kitex.Node {
	step, setStep := kitex.UseState(0)
	entries, setEntries := kitex.UseState([]scrollEntry(nil))
	logIdx, setLogIdx := kitex.UseState(0)

	appendEntry := func(e scrollEntry) {
		prev := entries()
		e.id = len(prev) + 1
		next := make([]scrollEntry, len(prev)+1)
		copy(next, prev)
		next[len(prev)] = e
		setEntries(next)
	}

	handleNext := func() {
		n := step()
		if n >= len(pipelineSteps) {
			return
		}
		s := pipelineSteps[n]
		appendEntry(scrollEntry{
			name:    s.name,
			elapsed: s.elapsed,
			detail:  s.detail,
		})
		setStep(n + 1)
	}

	handleLog := func() {
		i := logIdx()
		appendEntry(scrollEntry{
			isLog:  true,
			detail: logNotes[i%len(logNotes)],
		})
		setLogIdx(i + 1)
	}

	handleReset := func() {
		setStep(0)
		setEntries(nil)
		setLogIdx(0)
	}

	n := step()
	total := len(pipelineSteps)
	done := n >= total
	bar := progressBar(n, total, 8)

	visible := entries()
	if len(visible) > 5 {
		visible = visible[len(visible)-5:]
	}

	return term.Box.Style(trailStyles.root,
		term.Box.Style(trailStyles.line,
			term.Span.Style(trailStyles.prompt, kitex.Text("$ ")),
			term.Span.Style(
				trailStyles.command,
				kitex.Text("kite release v2.4.0"),
			),
		),
		term.Box.Style(trailStyles.history,
			kitex.If(len(visible) == 0, func() kitex.Node {
				return term.Box.Style(
					trailStyles.muted,
					kitex.Text("Waiting for finished steps or logs…"),
				)
			}),
			kitex.Map(visible, renderEntry),
		),
		term.Box.Style(trailStyles.live,
			term.Box.Style(trailStyles.statusRow,
				kitex.IfElse(done,
					term.Span.Style(trailStyles.doneBadge, kitex.Text("DONE")),
					term.Span.Style(trailStyles.liveBadge, kitex.Text("LIVE")),
				),
				term.Span.Style(
					trailStyles.bar.When(done, trailStyles.barDone),
					kitex.Text(bar),
				),
				term.Span.Style(
					trailStyles.muted,
					kitex.Textf("%d/%d", n, total),
				),
			),
			kitex.IfElseFn(done,
				func() kitex.Node {
					return term.Box.Style(
						trailStyles.complete,
						kitex.Textf("✓ Release complete (%d/%d)", n, total),
					)
				},
				func() kitex.Node {
					cur := pipelineSteps[n]
					return term.Box.Style(trailStyles.line,
						term.Span.Style(trailStyles.pointer, kitex.Text("▸ ")),
						term.Span.Style(
							trailStyles.stepName,
							kitex.Textf("%-5s", cur.name),
						),
						term.Span.Style(
							trailStyles.detail,
							kitex.Text("  "+cur.task),
						),
					)
				},
			),
			term.Box.Style(trailStyles.actions,
				term.Button(term.ButtonProps{
					Style:    trailStyles.primary,
					Disabled: done,
					OnPress:  handleNext,
				}, kitex.Text("Next step")),
				term.Button(term.ButtonProps{
					Style:   trailStyles.button,
					OnPress: handleLog,
				}, kitex.Text("Log note")),
				term.Button(term.ButtonProps{
					Style:   trailStyles.button,
					OnPress: handleReset,
				}, kitex.Text("Reset")),
			),
		),
	)
})

//snippet:end
