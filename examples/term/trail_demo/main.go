package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/examples/term/demoutil"
	kx "github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/term"
	st "github.com/masterkeysrd/kite/term/style"
	"github.com/masterkeysrd/kite/trail"
)

type Styles struct {
	CenteredRow  st.Style
	Success      st.Style
	StepName     st.Style
	Detail       st.Style
	Summary      st.Style
	Row          st.Style
	SummaryText  st.Style
	Muted        st.Style
	Paused       st.Style
	Active       st.Style
	Highlight    st.Style
	DetailIndent st.Style
	ProgressBar  st.Style
	Percentage   st.Style
}

var styles = Styles{
	CenteredRow: st.S().
		FlexDirection(st.FlexRow).
		AlignItems(st.AlignCenter),

	Success: st.S().
		Foreground(colorGreen).
		Bold(true),

	StepName: st.S().
		Foreground(colorWhite).
		Bold(true),

	Detail: st.S().
		Foreground(colorGray),

	Summary: st.S().
		Margin(1, 0, 0, 0).
		Padding(1, 2).
		Border(st.RoundedBorder().Color(colorSummaryBrd)).
		Background(colorBg),

	Row: st.S().
		FlexDirection(st.FlexRow),

	SummaryText: st.S().
		Foreground(colorDimWhite),

	Muted: st.S().
		Foreground(colorDim),

	Paused: st.S().
		Margin(0, 0, 0, 1).
		Foreground(colorAmber).
		Bold(true),

	Active: st.S().
		Margin(1, 0, 0, 0).
		Padding(0, 1).
		Border(st.RoundedBorder().Color(colorBorder)).
		Background(colorBg),

	Highlight: st.S().
		Foreground(colorCyan).
		Bold(true),

	DetailIndent: st.S().
		Margin(0, 0, 0, 2),

	ProgressBar: st.S().
		Foreground(colorCyan),

	Percentage: st.S().
		Margin(0, 0, 0, 1).
		Foreground(colorWhite).
		Bold(true),
}

// BuildStep represents a single step in our simulated deployment pipeline.
type BuildStep struct {
	Name     string
	Duration string
	Details  string
}

var deploymentSteps = []BuildStep{
	{Name: "Resolving package dependencies & lockfile", Duration: "142ms", Details: "38 modules resolved, checksums verified"},
	{Name: "Validating environment configuration & secrets", Duration: "85ms", Details: "12 secrets loaded from KMS vault"},
	{Name: "Compiling TypeScript & Vite frontend assets", Duration: "290ms", Details: "bundle size: 412 KB (gzipped: 89 KB)"},
	{Name: "Executing unit and integration test suite", Duration: "360ms", Details: "52 tests passed, 0 failures, 100% assertions"},
	{Name: "Building container image (linux/amd64)", Duration: "420ms", Details: "image sha256:8f2a... layer cache 7/8 hit"},
	{Name: "Scanning container for CVE vulnerabilities", Duration: "190ms", Details: "0 critical, 0 high, security gates passed"},
	{Name: "Pushing artifacts to internal container registry", Duration: "260ms", Details: "pushed 12.4 MB to registry.kite.dev/app:v1.2.0"},
	{Name: "Deploying canary pods to us-east-1 cluster", Duration: "340ms", Details: "3/3 pods healthy, readiness probe ok"},
	{Name: "Running synthetic latency & health checks", Duration: "210ms", Details: "p99 latency 14ms, error rate 0.00%"},
	{Name: "Promoting canary to 100% production traffic", Duration: "160ms", Details: "traffic routed via Envoy mesh, release live"},
}

var spinnerFrames = []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}

var (
	colorGreen      = st.RGB(50, 205, 50)
	colorCyan       = st.RGB(80, 200, 255)
	colorAmber      = st.RGB(255, 190, 60)
	colorWhite      = st.RGB(245, 245, 250)
	colorDimWhite   = st.RGB(200, 205, 215)
	colorGray       = st.RGB(130, 135, 150)
	colorDim        = st.RGB(90, 95, 110)
	colorBorder     = st.RGB(60, 90, 160)
	colorSummaryBrd = st.RGB(50, 180, 80)
	colorBg         = st.RGB(18, 20, 28)
)

func renderProgressBar(completed, total, barWidth int) string {
	if total <= 0 {
		return ""
	}
	if completed > total {
		completed = total
	}
	filled := (completed * barWidth) / total
	empty := barWidth - filled
	return strings.Repeat("█", filled) + strings.Repeat("░", empty)
}

// App is the root functional component for the trail demo.
var App = kx.FC("TrailDemoApp", func(_ kx.NoProps) kx.Node {
	app := trail.UseApp()

	completed, setCompleted := kx.UseState([]BuildStep(nil))
	stepIdx, setStepIdx := kx.UseState(0)
	spinnerIdx, setSpinnerIdx := kx.UseState(0)
	stepTicks, setStepTicks := kx.UseState(0)
	paused, setPaused := kx.UseState(false)
	done, setDone := kx.UseState(false)
	exitDelay, setExitDelay := kx.UseState(0)

	// Keyboard controls:
	// 'q' or 'Esc' -> exit immediately
	// 'p' -> toggle pause / resume
	trail.UseInput(func(input string, k event.KeyEvent) {
		if input == "q" || input == "Q" || k.MatchString("q", "esc", "escape") {
			if app != nil {
				app.Exit(nil)
			}
			return
		}
		if input == "p" || input == "P" || k.MatchString("p") {
			setPaused(!paused())
		}
	})

	// Timer effect: kx.UseInterval to tick spinner and advance steps.
	kx.UseInterval(func() {
		if done() {
			currDelay := exitDelay() + 1
			setExitDelay(currDelay)
			// Wait 7 ticks (~560ms) after showing final summary box, then cleanly exit
			if currDelay >= 7 && app != nil {
				app.Exit(nil)
			}
			return
		}

		if paused() {
			return
		}

		// Advance animated spinner frame
		setSpinnerIdx((spinnerIdx() + 1) % len(spinnerFrames))

		// Advance step progression every 4 ticks (~320ms per step)
		currTicks := stepTicks() + 1
		if currTicks >= 4 {
			currStep := stepIdx()
			if currStep < len(deploymentSteps) {
				prev := completed()
				next := make([]BuildStep, len(prev)+1)
				copy(next, prev)
				next[len(prev)] = deploymentSteps[currStep]
				setCompleted(next)

				nextStep := currStep + 1
				setStepIdx(nextStep)
				setStepTicks(0)

				if nextStep >= len(deploymentSteps) {
					setDone(true)
				}
			}
		} else {
			setStepTicks(currTicks)
		}
	}, 80*time.Millisecond)

	// Static logs: Permanently flush completed tasks above into terminal scrollback
	staticLogs := trail.Static(completed(), func(item BuildStep, index int) kx.Node {
		return term.Box.Style(styles.CenteredRow,
			term.Span.Style(styles.Success,
				kx.Text("✔ "),
			),
			term.Span.Style(styles.StepName,
				kx.Text(item.Name),
			),
			term.Span.Style(styles.Detail,
				kx.Textf(" (%s)", item.Duration),
			),
		)
	})

	// Final summary box rendered upon completion
	if done() {
		summaryBox := term.Box.Style(styles.Summary,
			term.Box.Style(styles.CenteredRow,
				term.Span.Style(styles.Success,
					kx.Text("🎉 Deployment Pipeline Complete! "),
				),
				term.Span.Style(styles.Detail,
					kx.Text("(10/10 tasks finished in 3.2s)"),
				),
			),
			trail.Newline(1),
			term.Box.Style(styles.Row,
				term.Span.Style(
					styles.SummaryText,
					kx.Text("   Target:  production-cluster (us-east-1)  •  Release: v1.2.0"),
				),
			),
			term.Box.Style(styles.Row,
				term.Span.Style(styles.SummaryText,
					kx.Text("   Status:  All health probes passed  •  100% traffic routed"),
				),
			),
			trail.Newline(1),
			term.Box.Style(styles.Row,
				term.Span.Style(styles.Muted,
					kx.Text("   (Execution log flushed above into terminal scrollback)"),
				),
			),
		)

		return kx.Fragment(staticLogs, summaryBox)
	}

	// Active inline status frame rendered during execution
	stepIndex := stepIdx()
	currStep := deploymentSteps[stepIndex]
	completedCount := len(completed())
	totalCount := len(deploymentSteps)
	bar := renderProgressBar(completedCount, totalCount, 22)
	pct := (completedCount * 100) / totalCount
	spFrame := spinnerFrames[spinnerIdx()]

	var pauseBadge kx.Node
	if paused() {
		pauseBadge = term.Span.Style(styles.Paused,
			kx.Text("[PAUSED]"),
		)
	}

	activeBox := term.Box.Style(styles.Active,
		// Title & Pause indicator line
		term.Box.Style(styles.CenteredRow,
			term.Span.Style(styles.Highlight,
				kx.Text("⚡ Kite Deploy v1.2.0"),
			),
			pauseBadge,
			trail.Spacer(),
			term.Span.Style(styles.Muted,
				kx.Textf("%d/%d steps", completedCount, totalCount),
			),
		),
		trail.Newline(1),
		// Current active step with animated spinner
		term.Box.Style(styles.CenteredRow,
			term.Span.Style(styles.Highlight,
				kx.Text(spFrame+" "),
			),
			term.Span.Style(styles.StepName,
				kx.Textf("Step %d/%d: %s...", stepIndex+1, totalCount, currStep.Name),
			),
		),
		// Step detail subtitle
		term.Box.Style(styles.DetailIndent,
			term.Span.Style(styles.Detail,
				kx.Text("└─ "+currStep.Details),
			),
		),
		trail.Newline(1),
		// Progress bar & percentage
		term.Box.Style(styles.CenteredRow,
			term.Span.Style(styles.SummaryText,
				kx.Text("Progress: "),
			),
			term.Span.Style(styles.ProgressBar,
				kx.Text("["+bar+"]"),
			),
			term.Span.Style(styles.Percentage,
				kx.Textf("%3d%%", pct),
			),
		),
		trail.Newline(1),
		// Keyboard navigation hints
		demoutil.KitexExitBar(
			demoutil.H("p", "pause or resume"),
			demoutil.H("q / Esc / Ctrl+C", "quit"),
		),
	)

	return kx.Fragment(staticLogs, activeBox)
})

func main() {
	defer demoutil.SetupLogging()()

	kx.EnableDevMode = true
	if err := trail.Run(context.Background(), App()); err != nil && !errors.Is(err, context.Canceled) {
		fmt.Fprintln(os.Stderr, err)
	}
}
