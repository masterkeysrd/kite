package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/devtools"
	"github.com/masterkeysrd/kite/examples/term/demoutil"
	kx "github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/kitex/kitexdt"
	"github.com/masterkeysrd/kite/term"
	st "github.com/masterkeysrd/kite/term/style"
	"github.com/masterkeysrd/kite/trail"
	"github.com/masterkeysrd/kite/trail/traildt"
)

type Styles struct {
	CenteredRow  st.Style
	Success      st.Style
	StepName     st.Style
	Detail       st.Style
	Row          st.Style
	SummaryText  st.Style
	Muted        st.Style
	Paused       st.Style
	LiveBadge    st.Style
	Active       st.Style
	Highlight    st.Style
	DetailIndent st.Style
	DetailsBox   st.Style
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

	LiveBadge: st.S().
		Margin(0, 0, 0, 1).
		Foreground(colorGreen).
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

	DetailsBox: st.S().
		Margin(1, 0, 0, 0).
		Padding(0, 1).
		Border(st.SingleBorder().Color(colorDetailBrd)),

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

// CompletedStep pairs a finished step with its monotonically increasing sequence
// number and release tag for permanent <Static> scrollback output.
type CompletedStep struct {
	Seq     int
	Release string
	Step    BuildStep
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
	colorGreen     = st.RGB(50, 205, 50)
	colorCyan      = st.RGB(80, 200, 255)
	colorAmber     = st.RGB(255, 190, 60)
	colorWhite     = st.RGB(245, 245, 250)
	colorDimWhite  = st.RGB(200, 205, 215)
	colorGray      = st.RGB(130, 135, 150)
	colorDim       = st.RGB(90, 95, 110)
	colorBorder    = st.RGB(60, 90, 160)
	colorDetailBrd = st.RGB(55, 70, 110)
	colorBg        = st.RGB(18, 20, 28)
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

func releaseTag(cycle int) string {
	return fmt.Sprintf("v1.2.%d", cycle)
}

// App is the root functional component for the interactive trail demo.
var App = kx.FC("TrailDemoApp", func(_ kx.NoProps) kx.Node {
	app := trail.UseApp()

	completed, setCompleted := kx.UseState([]CompletedStep(nil))
	stepIdx, setStepIdx := kx.UseState(0)
	cycle, setCycle := kx.UseState(0)
	spinnerIdx, setSpinnerIdx := kx.UseState(0)
	stepTicks, setStepTicks := kx.UseState(0)
	paused, setPaused := kx.UseState(false)
	expanded, setExpanded := kx.UseState(false)

	emitNextStep := func() {
		currStep := stepIdx()
		currCycle := cycle()
		prev := completed()
		next := make([]CompletedStep, len(prev)+1)
		copy(next, prev)
		next[len(prev)] = CompletedStep{
			Seq:     len(prev) + 1,
			Release: releaseTag(currCycle),
			Step:    deploymentSteps[currStep],
		}
		setCompleted(next)

		nextStep := currStep + 1
		if nextStep >= len(deploymentSteps) {
			setStepIdx(0)
			setCycle(currCycle + 1)
		} else {
			setStepIdx(nextStep)
		}
		setStepTicks(0)
	}

	trail.UseInput(func(input string, k event.KeyEvent) {
		if input == "q" || input == "Q" || k.MatchString("q") {
			if app != nil {
				app.Exit(nil)
			}
			return
		}
		if input == " " || k.MatchString("space") {
			setPaused(!paused())
			return
		}
		if input == "n" || input == "N" || k.MatchString("n") {
			emitNextStep()
			return
		}
		if input == "e" || input == "E" || k.MatchString("e") {
			setExpanded(!expanded())
		}
	})

	kx.UseInterval(func() {
		if paused() {
			return
		}

		setSpinnerIdx((spinnerIdx() + 1) % len(spinnerFrames))

		currTicks := stepTicks() + 1
		if currTicks >= 12 {
			emitNextStep()
		} else {
			setStepTicks(currTicks)
		}
	}, 100*time.Millisecond)

	staticLogs := trail.Static(completed(), func(item CompletedStep, _ int) kx.Node {
		return term.Box.Style(styles.CenteredRow,
			term.Span.Style(styles.Success,
				kx.Text("✔ "),
			),
			term.Span.Style(styles.Muted,
				kx.Textf("[%s #%02d] ", item.Release, item.Seq),
			),
			term.Span.Style(styles.StepName,
				kx.Text(item.Step.Name),
			),
			term.Span.Style(styles.Detail,
				kx.Textf(" (%s)", item.Step.Duration),
			),
		)
	})

	stepIndex := stepIdx()
	currStep := deploymentSteps[stepIndex]
	nextStep := deploymentSteps[(stepIndex+1)%len(deploymentSteps)]
	totalSteps := len(deploymentSteps)
	totalEmitted := len(completed())
	bar := renderProgressBar(stepIndex, totalSteps, 22)
	pct := (stepIndex * 100) / totalSteps
	spFrame := spinnerFrames[spinnerIdx()]

	statusBadge := term.Span.Style(styles.LiveBadge, kx.Text("[LIVE]"))
	if paused() {
		statusBadge = term.Span.Style(styles.Paused, kx.Text("[PAUSED]"))
	}

	var expandedDetails kx.Node
	if expanded() {
		expandedDetails = term.Box(term.BoxProps{ID: "trail-details", Style: styles.DetailsBox},
			term.Box.Style(styles.Row,
				term.Span.Style(styles.Highlight, kx.Text("Cluster:  ")),
				term.Span.Style(styles.SummaryText, kx.Text("production-cluster (us-east-1)  •  Envoy mesh")),
			),
			term.Box.Style(styles.Row,
				term.Span.Style(styles.Highlight, kx.Text("Next up:  ")),
				term.Span.Style(styles.SummaryText, kx.Text(nextStep.Name)),
			),
			term.Box.Style(styles.Row,
				term.Span.Style(styles.Highlight, kx.Text("Scrollback: ")),
				term.Span.Style(styles.Detail, kx.Textf("%d permanent <Static> item(s) flushed above", totalEmitted)),
			),
		)
	}

	liveBox := term.Box(term.BoxProps{ID: "trail-live", Style: styles.Active},
		term.Box(term.BoxProps{ID: "trail-header", Style: styles.CenteredRow},
			term.Span.Style(styles.Highlight,
				kx.Textf("⚡ Kite Deploy %s", releaseTag(cycle())),
			),
			statusBadge,
			trail.Spacer(),
			term.Span.Style(styles.Muted,
				kx.Textf("step %d/%d  •  %d flushed", stepIndex+1, totalSteps, totalEmitted),
			),
		),
		trail.Newline(1),
		term.Box(term.BoxProps{ID: "trail-tasks"},
			term.Box.Style(styles.CenteredRow,
				term.Span.Style(styles.Highlight,
					kx.Text(spFrame+" "),
				),
				term.Span.Style(styles.StepName,
					kx.Textf("Step %d/%d: %s...", stepIndex+1, totalSteps, currStep.Name),
				),
			),
			term.Box.Style(styles.DetailIndent,
				term.Span.Style(styles.Detail,
					kx.Text("└─ "+currStep.Details),
				),
			),
			trail.Newline(1),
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
			expandedDetails,
		),
		trail.Newline(1),
		term.Box(term.BoxProps{ID: "trail-controls"},
			demoutil.KitexExitBar(
				demoutil.H("Space", "pause"),
				demoutil.H("n", "static log"),
				demoutil.H("e", "expand"),
				demoutil.H("F12", "devtools"),
				demoutil.H("Ctrl+D", "x-ray"),
				demoutil.H("q/Ctrl+C", "quit"),
			),
		),
	)

	return kx.Fragment(staticLogs, liveBox)
})

func main() {
	defer demoutil.SetupLogging()()

	kx.EnableDevMode = true

	inst, err := trail.New(App())
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	insp, err := devtools.Install(inst.Engine(), devtools.Options{})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	kitexdt.Register(insp)
	traildt.Register(insp, inst)

	if err := inst.Run(context.Background()); err != nil && !errors.Is(err, context.Canceled) {
		fmt.Fprintln(os.Stderr, err)
	}
}
