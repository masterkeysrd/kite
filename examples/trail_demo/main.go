package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/masterkeysrd/kite/backend/uv"
	"github.com/masterkeysrd/kite/devtools"
	"github.com/masterkeysrd/kite/element"
	"github.com/masterkeysrd/kite/engine"
	"github.com/masterkeysrd/kite/event"
	"github.com/masterkeysrd/kite/examples/demoutil"
	"github.com/masterkeysrd/kite/extras/kitex"
	"github.com/masterkeysrd/kite/extras/kitex/kitexdt"
	"github.com/masterkeysrd/kite/extras/trail"
	"github.com/masterkeysrd/kite/style"
)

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
	colorGreen      = style.RGB(50, 205, 50)
	colorCyan       = style.RGB(80, 200, 255)
	colorAmber      = style.RGB(255, 190, 60)
	colorWhite      = style.RGB(245, 245, 250)
	colorDimWhite   = style.RGB(200, 205, 215)
	colorGray       = style.RGB(130, 135, 150)
	colorDim        = style.RGB(90, 95, 110)
	colorBorder     = style.RGB(60, 90, 160)
	colorSummaryBrd = style.RGB(50, 180, 80)
	colorBg         = style.RGB(18, 20, 28)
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
var App = kitex.FC("TrailDemoApp", func(_ kitex.NoProps) kitex.Node {
	app := trail.UseApp()

	completed, setCompleted := kitex.UseState([]BuildStep(nil))
	stepIdx, setStepIdx := kitex.UseState(0)
	spinnerIdx, setSpinnerIdx := kitex.UseState(0)
	stepTicks, setStepTicks := kitex.UseState(0)
	paused, setPaused := kitex.UseState(false)
	done, setDone := kitex.UseState(false)
	exitDelay, setExitDelay := kitex.UseState(0)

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

	// Timer effect: kitex.UseInterval to tick spinner and advance steps.
	kitex.UseInterval(func() {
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
	staticLogs := trail.Static(completed(), func(item BuildStep, index int) kitex.Node {
		return kitex.Box.Style(
			style.S().
				FlexDirection(style.FlexRow).
				AlignItems(style.AlignCenter),
			kitex.Span.Style(
				style.S().
					Foreground(colorGreen).
					Bold(true),
				kitex.Text("✔ "),
			),
			kitex.Span.Style(
				style.S().
					Foreground(colorWhite).
					Bold(true),
				kitex.Text(item.Name),
			),
			kitex.Span.Style(
				style.S().Foreground(colorGray),
				kitex.Text(fmt.Sprintf(" (%s)", item.Duration)),
			),
		)
	})

	// Final summary box rendered upon completion
	if done() {
		summaryBox := kitex.Box.Style(
			style.S().
				Margin(1, 0, 0, 0).
				Padding(1, 2).
				Border(style.RoundedBorder().Color(colorSummaryBrd)).
				Background(colorBg),
			kitex.Box.Style(
				style.S().
					FlexDirection(style.FlexRow).
					AlignItems(style.AlignCenter),
				kitex.Span.Style(
					style.S().
						Foreground(colorGreen).
						Bold(true),
					kitex.Text("🎉 Deployment Pipeline Complete! "),
				),
				kitex.Span.Style(
					style.S().Foreground(colorGray),
					kitex.Text("(10/10 tasks finished in 3.2s)"),
				),
			),
			trail.Newline(1),
			kitex.Box.Style(
				style.S().FlexDirection(style.FlexRow),
				kitex.Span.Style(
					style.S().Foreground(colorDimWhite),
					kitex.Text("   Target:  production-cluster (us-east-1)  •  Release: v1.2.0"),
				),
			),
			kitex.Box.Style(
				style.S().FlexDirection(style.FlexRow),
				kitex.Span.Style(
					style.S().Foreground(colorDimWhite),
					kitex.Text("   Status:  All health probes passed  •  100% traffic routed"),
				),
			),
			trail.Newline(1),
			kitex.Box.Style(
				style.S().FlexDirection(style.FlexRow),
				kitex.Span.Style(
					style.S().Foreground(colorDim),
					kitex.Text("   (Execution log flushed above into terminal scrollback)"),
				),
			),
		)

		return kitex.Fragment(staticLogs, summaryBox)
	}

	// Active inline status frame rendered during execution
	stepIndex := stepIdx()
	currStep := deploymentSteps[stepIndex]
	completedCount := len(completed())
	totalCount := len(deploymentSteps)
	bar := renderProgressBar(completedCount, totalCount, 22)
	pct := (completedCount * 100) / totalCount
	spFrame := spinnerFrames[spinnerIdx()]

	var pauseBadge kitex.Node
	if paused() {
		pauseBadge = kitex.Span.Style(
			style.S().
				Margin(0, 0, 0, 1).
				Foreground(colorAmber).
				Bold(true),
			kitex.Text("[PAUSED]"),
		)
	}

	activeBox := kitex.Box.Style(
		style.S().
			Margin(1, 0, 0, 0).
			Padding(0, 1).
			Border(style.RoundedBorder().Color(colorBorder)).
			Background(colorBg),
		// Title & Pause indicator line
		kitex.Box.Style(
			style.S().
				FlexDirection(style.FlexRow).
				AlignItems(style.AlignCenter),
			kitex.Span.Style(
				style.S().
					Foreground(colorCyan).
					Bold(true),
				kitex.Text("⚡ Kite Deploy v1.2.0"),
			),
			pauseBadge,
			trail.Spacer(),
			kitex.Span.Style(
				style.S().Foreground(colorDim),
				kitex.Text(fmt.Sprintf("%d/%d steps", completedCount, totalCount)),
			),
		),
		trail.Newline(1),
		// Current active step with animated spinner
		kitex.Box.Style(
			style.S().
				FlexDirection(style.FlexRow).
				AlignItems(style.AlignCenter),
			kitex.Span.Style(
				style.S().
					Foreground(colorCyan).
					Bold(true),
				kitex.Text(spFrame+" "),
			),
			kitex.Span.Style(
				style.S().
					Foreground(colorWhite).
					Bold(true),
				kitex.Text(fmt.Sprintf("Step %d/%d: %s...", stepIndex+1, totalCount, currStep.Name)),
			),
		),
		// Step detail subtitle
		kitex.Box.Style(
			style.S().Margin(0, 0, 0, 2),
			kitex.Span.Style(
				style.S().Foreground(colorGray),
				kitex.Text("└─ "+currStep.Details),
			),
		),
		trail.Newline(1),
		// Progress bar & percentage
		kitex.Box.Style(
			style.S().
				FlexDirection(style.FlexRow).
				AlignItems(style.AlignCenter),
			kitex.Span.Style(
				style.S().Foreground(colorDimWhite),
				kitex.Text("Progress: "),
			),
			kitex.Span.Style(
				style.S().Foreground(colorCyan),
				kitex.Text("["+bar+"]"),
			),
			kitex.Span.Style(
				style.S().
					Margin(0, 0, 0, 1).
					Foreground(colorWhite).
					Bold(true),
				kitex.Text(fmt.Sprintf("%3d%%", pct)),
			),
		),
		trail.Newline(1),
		// Keyboard navigation hints
		demoutil.KitexExitBar(
			demoutil.H("p", "pause or resume"),
			demoutil.H("q / Esc / Ctrl+C", "quit"),
		),
	)

	return kitex.Fragment(staticLogs, activeBox)
})

func main() {
	defer demoutil.SetupLogging()()

	b, err := uv.New()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return
	}

	eng := engine.New(b, engine.Options{Inline: true})

	kitex.EnableDevMode = true
	container := element.Box().Style(style.S())
	eng.Mount(container)
	inst := trail.Attach(eng, container)
	kitex.Render(inst.Root(App()), container)

	ctx, cancel := demoutil.ExitContext(context.Background(), eng)
	defer cancel()

	insp, err := devtools.Install(eng, devtools.Options{})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return
	}
	kitexdt.Register(insp)

	if err := eng.Run(ctx); err != nil && !errors.Is(err, context.Canceled) {
		fmt.Fprintln(os.Stderr, err)
	}
}
