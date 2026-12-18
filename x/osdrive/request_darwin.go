package osdrive

import (
	"os/exec"
	"unsafe"
)

// Request asks macOS for each missing permission with the system dialog, then
// opens the Settings page of the first one still missing and returns the state
// afterwards. macOS grants permissions to the app that launched the process
// (usually the terminal), shows each dialog at most once per app, and applies
// a new grant only after that app restarts, so the Settings page is the
// fallback when no dialog appears.
func Request() (Permissions, error) {
	if err := load(); err != nil {
		return Permissions{}, err
	}
	p := Check()
	if !p.Accessibility {
		p.Accessibility = askAccessibility()
	}
	if !p.ScreenRecording {
		p.ScreenRecording = cg.requestCapture()
	}
	if page := settingsPage(p); page != "" {
		if err := exec.Command("/usr/bin/open", page).Run(); err != nil {
			return p, err
		}
	}

	return p, nil
}

// askAccessibility calls AXIsProcessTrustedWithOptions with the prompt option
// set, which shows the system dialog and lists the app in Settings.
func askAccessibility() bool {
	keys := []uintptr{cg.promptOption}
	values := []uintptr{cf.booleanTrue}
	options := cf.dictionary(
		0,
		unsafe.SliceData(keys),
		unsafe.SliceData(values),
		len(keys),
		cf.keyCallbacks,
		cf.valueCallbacks,
	)
	if options == 0 {
		return cg.trusted()
	}
	defer cf.release(options)

	return cg.trustedAsking(options)
}
