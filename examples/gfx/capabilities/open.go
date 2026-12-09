package main

import (
	"context"

	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/platform/open"
)

const (
	openDocsURL     = "https://masterkeysrd.github.io/kite/"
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

	targetURL, setTargetURL := kitex.UseState(openDocsURL)
	localPath, setLocalPath := kitex.UseState(openDefaultPath)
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

	urlValue := targetURL()
	pathValue := localPath()

	pathPresets := []struct {
		id     string
		label  string
		target string
	}{
		{"open-preset-readme", "README.md", "README.md"},
		{"open-preset-gomod", "go.mod", "go.mod"},
		{"open-preset-docs", "docs/gfx/services.md", "docs/gfx/services.md"},
	}
	presetBtns := make([]kitex.Node, 0, len(pathPresets))
	for _, pr := range pathPresets {
		preset := pr
		chipStyle := s.Chip
		if pathValue == preset.target {
			chipStyle = s.ChipActive
		}
		presetBtns = append(presetBtns, gfx.Button(gfx.ButtonProps{
			ID:       preset.id,
			Style:    chipStyle,
			Disabled: pending != nil,
			OnPress:  func() { setLocalPath(preset.target) },
		}, kitex.Text(preset.label)))
	}

	return gfx.View(gfx.ViewProps{ID: "card-open", Style: s.Card},
		gfx.View(gfx.ViewProps{Style: s.CardHeader},
			gfx.View(gfx.ViewProps{Style: s.CardTitle}, kitex.Text("Resource Launcher")),
			gfx.View(gfx.ViewProps{Style: s.PillMuted}, kitex.Text("platform/open")),
		),
		gfx.View(gfx.ViewProps{Style: s.Body},
			kitex.Text("Open HTTP/HTTPS/mailto URLs in the default handler, open local files or directories, or reveal paths in the file manager."),
		),
		gfx.View(gfx.ViewProps{Style: s.Label}, kitex.Text("URL (http, https, or mailto)")),
		gfx.TextInput(gfx.TextInputProps{
			ID:              "open-url-input",
			Value:           urlValue,
			AccessibleLabel: "Target URL",
			Style:           s.Field,
			OnChange:        setTargetURL,
		}),
		gfx.View(gfx.ViewProps{Style: s.WrapRow},
			gfx.Button(gfx.ButtonProps{
				ID:       "open-url",
				Style:    s.Primary,
				Disabled: pending != nil,
				OnPress: func() {
					submit(openRequest{
						label:    "Open documentation",
						target:   urlValue,
						emptyMsg: "Enter a URL.",
						run:      openURLFn,
					})
				},
			}, kitex.Text("Open documentation")),
			gfx.Button(gfx.ButtonProps{
				ID:       "open-preset-url-docs",
				Style:    s.Chip,
				Disabled: pending != nil,
				OnPress:  func() { setTargetURL(openDocsURL) },
			}, kitex.Text("Kite Docs")),
			gfx.Button(gfx.ButtonProps{
				ID:       "open-preset-url-repo",
				Style:    s.Chip,
				Disabled: pending != nil,
				OnPress:  func() { setTargetURL("https://github.com/masterkeysrd/kite") },
			}, kitex.Text("GitHub Repo")),
		),
		gfx.View(gfx.ViewProps{Style: s.Label}, kitex.Text("Local path (absolute or relative)")),
		gfx.TextInput(gfx.TextInputProps{
			ID:              "open-local-path",
			Value:           pathValue,
			AccessibleLabel: "Local path",
			Style:           s.Field,
			OnChange:        setLocalPath,
		}),
		gfx.View(gfx.ViewProps{Style: s.WrapRow}, presetBtns...),
		gfx.View(gfx.ViewProps{Style: s.WrapRow},
			gfx.Button(gfx.ButtonProps{
				ID:       "open-path",
				Style:    s.Primary,
				Disabled: pending != nil,
				OnPress: func() {
					submit(openRequest{
						label:    "Open path",
						target:   pathValue,
						emptyMsg: "Enter a local path.",
						run:      openPathFn,
					})
				},
			}, kitex.Text("Open path")),
			gfx.Button(gfx.ButtonProps{
				ID:       "open-reveal-path",
				Style:    s.Quiet,
				Disabled: pending != nil,
				OnPress: func() {
					submit(openRequest{
						label:    "Reveal path",
						target:   pathValue,
						emptyMsg: "Enter a local path.",
						run:      revealFn,
					})
				},
			}, kitex.Text("Reveal path")),
		),
		gfx.View(gfx.ViewProps{ID: "open-status", Style: feedbackStyle},
			kitex.Text(current.status),
		),
	)
})
