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

	return kx.Fragment(
		trail.Static(completed(), func(item CompletedStep, _ int) kx.Node {
			return CompletedLine.Props(CompletedLineProps{Item: item})
		}),
		LivePanel.Props(LivePanelProps{
			Release:  releaseTag(cycle()),
			Paused:   paused(),
			Step:     stepIdx(),
			Spinner:  spinnerFrames[spinnerIdx()],
			Emitted:  len(completed()),
			Expanded: expanded(),
		}),
	)
})

// CompletedLineStyle holds the styles of CompletedLine.
type CompletedLineStyle struct {
	Row     st.Style
	Success st.Style
	Muted   st.Style
	Name    st.Style
	Detail  st.Style
}

var completedLineStyle = CompletedLineStyle{
	Row:     st.S().FlexDirection(st.FlexRow).AlignItems(st.AlignCenter),
	Success: st.S().Foreground(colorGreen).Bold(true),
	Muted:   st.S().Foreground(colorDim),
	Name:    st.S().Foreground(colorWhite).Bold(true),
	Detail:  st.S().Foreground(colorGray),
}

// CompletedLineProps configures CompletedLine.
type CompletedLineProps struct {
	Item CompletedStep
}

// CompletedLine is one permanent line of scrollback for a finished step.
var CompletedLine = kx.FC("CompletedLine", func(p CompletedLineProps) kx.Node {
	s := completedLineStyle

	return term.Box.Style(s.Row,
		term.Span.Style(s.Success,
			kx.Text("✔ "),
		),
		term.Span.Style(s.Muted,
			kx.Textf("[%s #%02d] ", p.Item.Release, p.Item.Seq),
		),
		term.Span.Style(s.Name,
			kx.Text(p.Item.Step.Name),
		),
		term.Span.Style(s.Detail,
			kx.Textf(" (%s)", p.Item.Step.Duration),
		),
	)
})

// LivePanelStyle holds the styles of LivePanel.
type LivePanelStyle struct {
	Box st.Style
}

var livePanelStyle = LivePanelStyle{
	Box: st.S().
		Margin(1, 0, 0, 0).
		Padding(0, 1).
		Border(st.RoundedBorder().Color(colorBorder)).
		Background(colorBg),
}

// LivePanelProps configures LivePanel.
type LivePanelProps struct {
	Release  string
	Paused   bool
	Step     int
	Spinner  string
	Emitted  int
	Expanded bool
}

// LivePanel is the redrawn region with the current step, progress and controls.
var LivePanel = kx.FC("LivePanel", func(p LivePanelProps) kx.Node {
	s := livePanelStyle

	return term.Box(term.BoxProps{ID: "trail-live", Style: s.Box},
		LiveHeader.Props(LiveHeaderProps{
			Release: p.Release,
			Paused:  p.Paused,
			Step:    p.Step,
			Emitted: p.Emitted,
		}),
		trail.Newline(1),
		LiveTasks.Props(LiveTasksProps{
			Step:     p.Step,
			Spinner:  p.Spinner,
			Emitted:  p.Emitted,
			Expanded: p.Expanded,
		}),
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
})

// LiveHeaderStyle holds the styles of LiveHeader.
type LiveHeaderStyle struct {
	Row       st.Style
	Highlight st.Style
	Paused    st.Style
	Live      st.Style
	Muted     st.Style
}

var liveHeaderStyle = LiveHeaderStyle{
	Row:       st.S().FlexDirection(st.FlexRow).AlignItems(st.AlignCenter),
	Highlight: st.S().Foreground(colorCyan).Bold(true),
	Paused:    st.S().Margin(0, 0, 0, 1).Foreground(colorAmber).Bold(true),
	Live:      st.S().Margin(0, 0, 0, 1).Foreground(colorGreen).Bold(true),
	Muted:     st.S().Foreground(colorDim),
}

// LiveHeaderProps configures LiveHeader.
type LiveHeaderProps struct {
	Release string
	Paused  bool
	Step    int
	Emitted int
}

// LiveHeader shows the release, the live or paused badge and the step counter.
var LiveHeader = kx.FC("LiveHeader", func(p LiveHeaderProps) kx.Node {
	s := liveHeaderStyle

	return term.Box(term.BoxProps{ID: "trail-header", Style: s.Row},
		term.Span.Style(s.Highlight,
			kx.Textf("⚡ Kite Deploy %s", p.Release),
		),
		kx.IfElseFn(p.Paused,
			func() kx.Node {
				return term.Span.Style(s.Paused,
					kx.Text("[PAUSED]"),
				)
			},
			func() kx.Node {
				return term.Span.Style(s.Live,
					kx.Text("[LIVE]"),
				)
			},
		),
		trail.Spacer(),
		term.Span.Style(s.Muted,
			kx.Textf("step %d/%d  •  %d flushed",
				p.Step+1, len(deploymentSteps), p.Emitted),
		),
	)
})

// LiveTasksStyle holds the styles of LiveTasks.
type LiveTasksStyle struct {
	Row          st.Style
	Highlight    st.Style
	StepName     st.Style
	DetailIndent st.Style
	Detail       st.Style
	Summary      st.Style
	ProgressBar  st.Style
	Percentage   st.Style
}

var liveTasksStyle = LiveTasksStyle{
	Row:          st.S().FlexDirection(st.FlexRow).AlignItems(st.AlignCenter),
	Highlight:    st.S().Foreground(colorCyan).Bold(true),
	StepName:     st.S().Foreground(colorWhite).Bold(true),
	DetailIndent: st.S().Margin(0, 0, 0, 2),
	Detail:       st.S().Foreground(colorGray),
	Summary:      st.S().Foreground(colorDimWhite),
	ProgressBar:  st.S().Foreground(colorCyan),
	Percentage:   st.S().Margin(0, 0, 0, 1).Foreground(colorWhite).Bold(true),
}

// LiveTasksProps configures LiveTasks.
type LiveTasksProps struct {
	Step     int
	Spinner  string
	Emitted  int
	Expanded bool
}

// LiveTasks shows the running step with its detail and the progress bar.
var LiveTasks = kx.FC("LiveTasks", func(p LiveTasksProps) kx.Node {
	s := liveTasksStyle
	total := len(deploymentSteps)
	current := deploymentSteps[p.Step]
	bar := renderProgressBar(p.Step, total, 22)
	pct := (p.Step * 100) / total

	return term.Box(term.BoxProps{ID: "trail-tasks"},
		term.Box.Style(s.Row,
			term.Span.Style(s.Highlight,
				kx.Text(p.Spinner+" "),
			),
			term.Span.Style(s.StepName,
				kx.Textf("Step %d/%d: %s...", p.Step+1, total, current.Name),
			),
		),
		term.Box.Style(s.DetailIndent,
			term.Span.Style(s.Detail,
				kx.Text("└─ "+current.Details),
			),
		),
		trail.Newline(1),
		term.Box.Style(s.Row,
			term.Span.Style(s.Summary,
				kx.Text("Progress: "),
			),
			term.Span.Style(s.ProgressBar,
				kx.Text("["+bar+"]"),
			),
			term.Span.Style(s.Percentage,
				kx.Textf("%3d%%", pct),
			),
		),
		kx.If(p.Expanded, func() kx.Node {
			return DeployDetails.Props(DeployDetailsProps{
				Next:    deploymentSteps[(p.Step+1)%total],
				Emitted: p.Emitted,
			})
		}),
	)
})

// DeployDetailsStyle holds the styles of DeployDetails.
type DeployDetailsStyle struct {
	Box       st.Style
	Row       st.Style
	Highlight st.Style
	Summary   st.Style
	Detail    st.Style
}

var deployDetailsStyle = DeployDetailsStyle{
	Box: st.S().
		Margin(1, 0, 0, 0).
		Padding(0, 1).
		Border(st.SingleBorder().Color(colorDetailBrd)),
	Row:       st.S().FlexDirection(st.FlexRow),
	Highlight: st.S().Foreground(colorCyan).Bold(true),
	Summary:   st.S().Foreground(colorDimWhite),
	Detail:    st.S().Foreground(colorGray),
}

// DeployDetailsProps configures DeployDetails.
type DeployDetailsProps struct {
	Next    BuildStep
	Emitted int
}

// DeployDetails is the expandable panel with cluster and scrollback details.
var DeployDetails = kx.FC("DeployDetails", func(p DeployDetailsProps) kx.Node {
	s := deployDetailsStyle

	return term.Box(term.BoxProps{ID: "trail-details", Style: s.Box},
		term.Box.Style(s.Row,
			term.Span.Style(s.Highlight,
				kx.Text("Cluster:  "),
			),
			term.Span.Style(s.Summary,
				kx.Text("production-cluster (us-east-1)  •  Envoy mesh"),
			),
		),
		term.Box.Style(s.Row,
			term.Span.Style(s.Highlight,
				kx.Text("Next up:  "),
			),
			term.Span.Style(s.Summary,
				kx.Text(p.Next.Name),
			),
		),
		term.Box.Style(s.Row,
			term.Span.Style(s.Highlight,
				kx.Text("Scrollback: "),
			),
			term.Span.Style(s.Detail,
				kx.Textf("%d permanent <Static> item(s) flushed above", p.Emitted),
			),
		),
	)
})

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
	{
		Name:     "Resolving package dependencies & lockfile",
		Duration: "142ms",
		Details:  "38 modules resolved, checksums verified",
	},
	{
		Name:     "Validating environment configuration & secrets",
		Duration: "85ms",
		Details:  "12 secrets loaded from KMS vault",
	},
	{
		Name:     "Compiling TypeScript & Vite frontend assets",
		Duration: "290ms",
		Details:  "bundle size: 412 KB (gzipped: 89 KB)",
	},
	{
		Name:     "Executing unit and integration test suite",
		Duration: "360ms",
		Details:  "52 tests passed, 0 failures, 100% assertions",
	},
	{
		Name:     "Building container image (linux/amd64)",
		Duration: "420ms",
		Details:  "image sha256:8f2a... layer cache 7/8 hit",
	},
	{
		Name:     "Scanning container for CVE vulnerabilities",
		Duration: "190ms",
		Details:  "0 critical, 0 high, security gates passed",
	},
	{
		Name:     "Pushing artifacts to internal container registry",
		Duration: "260ms",
		Details:  "pushed 12.4 MB to registry.kite.dev/app:v1.2.0",
	},
	{
		Name:     "Deploying canary pods to us-east-1 cluster",
		Duration: "340ms",
		Details:  "3/3 pods healthy, readiness probe ok",
	},
	{
		Name:     "Running synthetic latency & health checks",
		Duration: "210ms",
		Details:  "p99 latency 14ms, error rate 0.00%",
	},
	{
		Name:     "Promoting canary to 100% production traffic",
		Duration: "160ms",
		Details:  "traffic routed via Envoy mesh, release live",
	},
}

var spinnerFrames = []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}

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
