package main

import (
	"context"

	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/platform/open"
)

const (
	openDocsURL     = "https://masterkeysrd.github.io/kite/"
	openRepoURL     = "https://github.com/masterkeysrd/kite"
	openDefaultPath = "README.md"
)

type openRequest struct {
	label    string
	target   string
	emptyMsg string
	run      openAction
}

type openLaunchState struct {
	pending *openRequest
	status  string
	failed  bool
}

type OpenSectionProps struct {
	Store   *capabilitiesStore
	Styles  Styles
	Actions hostActions
}

// OpenSection is the launcher card that sends open requests to the desktop.
var OpenSection = kitex.FC("OpenSection", func(p OpenSectionProps) kitex.Node {
	s := p.Styles

	openURLFn := p.Actions.OpenURL
	if openURLFn == nil {
		openURLFn = open.URLContext
	}
	openPathFn := p.Actions.OpenPath
	if openPathFn == nil {
		openPathFn = open.PathContext
	}
	revealFn := p.Actions.RevealPath
	if revealFn == nil {
		revealFn = open.RevealContext
	}

	state, setState := kitex.UseState(openLaunchState{
		status: "Choose a resource to send a request to your desktop.",
	})

	current := state()
	pending := current.pending
	kitex.UseAsyncEffect(func(ctx context.Context) {
		if pending == nil {
			return
		}
		err := pending.run(ctx, pending.target)
		if ctx.Err() != nil {
			return
		}
		status := pending.label + ": request sent."
		failed := false
		if err != nil {
			status = pending.label + ": " + err.Error()
			failed = true
		}
		setState(openLaunchState{status: status, failed: failed})
		if p.Store != nil {
			p.Store.log("Launcher: " + status)
		}
	}, pending)

	submit := func(r openRequest) {
		if state().pending != nil {
			return
		}
		if r.target == "" {
			setState(openLaunchState{status: r.emptyMsg, failed: true})
			return
		}
		setState(openLaunchState{
			pending: &r,
			status:  r.label + ": sending request…",
		})
	}

	feedbackStyle := s.StatusBanner
	if current.failed {
		feedbackStyle = s.ErrorBanner
	}

	return gfx.View(gfx.ViewProps{ID: "card-open", Style: s.Card},
		CardHeader.Props(CardHeaderProps{
			Styles: s,
			Title:  "Resource Launcher",
			Pill: gfx.View.Style(s.PillMuted,
				kitex.Text("platform/open"),
			),
		}),
		gfx.View.Style(s.Body,
			kitex.Text("Open HTTP/HTTPS/mailto URLs in the default handler, open local "+
				"files or directories, or reveal paths in the file manager."),
		),
		URLLauncher.Props(URLLauncherProps{
			Styles:   s,
			Busy:     pending != nil,
			Run:      openURLFn,
			OnSubmit: submit,
		}),
		PathLauncher.Props(PathLauncherProps{
			Styles:   s,
			Busy:     pending != nil,
			Open:     openPathFn,
			Reveal:   revealFn,
			OnSubmit: submit,
		}),
		gfx.View(gfx.ViewProps{ID: "open-status", Style: feedbackStyle},
			kitex.Text(current.status),
		),
	)
})

// URLLauncherProps configures a URLLauncher.
type URLLauncherProps struct {
	Styles   Styles
	Busy     bool
	Run      openAction
	OnSubmit func(openRequest)
}

// URLLauncher edits a URL and opens it in the default handler.
var URLLauncher = kitex.FC("URLLauncher", func(p URLLauncherProps) kitex.Node {
	s := p.Styles

	targetURL, setTargetURL := kitex.UseState(openDocsURL)

	openURL := func() {
		p.OnSubmit(openRequest{
			label:    "Open documentation",
			target:   targetURL(),
			emptyMsg: "Enter a URL.",
			run:      p.Run,
		})
	}

	presets := disabledWhen(chipsOf(urlPresetChoices, "", setTargetURL), p.Busy)

	return kitex.Fragment(
		gfx.View.Style(s.Label,
			kitex.Text("URL (http, https, or mailto)"),
		),
		gfx.TextInput(gfx.TextInputProps{
			ID:              "open-url-input",
			Value:           targetURL(),
			AccessibleLabel: "Target URL",
			Style:           s.Field,
			OnChange:        setTargetURL,
		}),
		gfx.View.Style(s.WrapRow,
			gfx.Button(gfx.ButtonProps{
				ID:       "open-url",
				Style:    s.Primary,
				Disabled: p.Busy,
				OnPress:  openURL,
			},
				kitex.Text("Open documentation"),
			),
			kitex.Map(presets, func(c chipSpec, _ int) kitex.Node {
				return ChipButton.Props(ChipButtonProps{Key: c.ID, Styles: s, Spec: c})
			}),
		),
	)
})

// PathLauncherProps configures a PathLauncher.
type PathLauncherProps struct {
	Styles   Styles
	Busy     bool
	Open     openAction
	Reveal   openAction
	OnSubmit func(openRequest)
}

// PathLauncher edits a local path and opens or reveals it.
var PathLauncher = kitex.FC("PathLauncher", func(p PathLauncherProps) kitex.Node {
	s := p.Styles

	localPath, setLocalPath := kitex.UseState(openDefaultPath)

	openPath := func() {
		p.OnSubmit(openRequest{
			label:    "Open path",
			target:   localPath(),
			emptyMsg: "Enter a local path.",
			run:      p.Open,
		})
	}

	revealPath := func() {
		p.OnSubmit(openRequest{
			label:    "Reveal path",
			target:   localPath(),
			emptyMsg: "Enter a local path.",
			run:      p.Reveal,
		})
	}

	presets := disabledWhen(chipsOf(pathPresetChoices, localPath(), setLocalPath), p.Busy)

	return kitex.Fragment(
		gfx.View.Style(s.Label,
			kitex.Text("Local path (absolute or relative)"),
		),
		gfx.TextInput(gfx.TextInputProps{
			ID:              "open-local-path",
			Value:           localPath(),
			AccessibleLabel: "Local path",
			Style:           s.Field,
			OnChange:        setLocalPath,
		}),
		gfx.View.Style(s.WrapRow,
			kitex.Map(presets, func(c chipSpec, _ int) kitex.Node {
				return ChipButton.Props(ChipButtonProps{Key: c.ID, Styles: s, Spec: c})
			}),
		),
		gfx.View.Style(s.WrapRow,
			gfx.Button(gfx.ButtonProps{
				ID:       "open-path",
				Style:    s.Primary,
				Disabled: p.Busy,
				OnPress:  openPath,
			},
				kitex.Text("Open path"),
			),
			gfx.Button(gfx.ButtonProps{
				ID:       "open-reveal-path",
				Style:    s.Quiet,
				Disabled: p.Busy,
				OnPress:  revealPath,
			},
				kitex.Text("Reveal path"),
			),
		),
	)
})

var urlPresetChoices = []choice[string]{
	{"open-preset-url-docs", "Kite Docs", openDocsURL},
	{"open-preset-url-repo", "GitHub Repo", openRepoURL},
}

var pathPresetChoices = []choice[string]{
	{"open-preset-readme", "README.md", "README.md"},
	{"open-preset-gomod", "go.mod", "go.mod"},
	{"open-preset-docs", "docs/gfx/services.md", "docs/gfx/services.md"},
}
