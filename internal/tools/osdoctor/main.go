package main

import (
	"errors"
	"flag"
	"fmt"
	"os"

	"github.com/masterkeysrd/kite/x/osdrive"
)

type doctorMode uint8

const (
	askMissing doctorMode = iota
	checkOnly
)

func main() {
	check := flag.Bool("check", false, "report permissions without asking for them")
	flag.Parse()
	if flag.NArg() != 0 {
		fmt.Fprintln(os.Stderr, "usage: osdoctor [-check]")
		os.Exit(2)
	}
	mode := askMissing
	if *check {
		mode = checkOnly
	}
	if err := doctor(mode); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func doctor(mode doctorMode) error {
	p := osdrive.Check()
	missing := !p.Accessibility || !p.ScreenRecording
	if missing && mode == askMissing {
		asked, err := osdrive.Request()
		if err != nil && !errors.Is(err, osdrive.ErrUnsupported) {
			return err
		}
		p.Accessibility, p.ScreenRecording = asked.Accessibility, asked.ScreenRecording
	}
	report(p)
	list, err := osdrive.InputSources()
	if err != nil {
		return err
	}
	fmt.Println("Input sources:")
	for _, src := range list {
		fmt.Println("  " + src.ID)
	}
	if !p.Unlocked {
		fmt.Println("Unlock the desktop and switch to the active user session.")
	}
	if !p.Accessibility || !p.ScreenRecording {
		fmt.Println("Enable the missing permissions for the app you ran this from")
		fmt.Println("(your terminal or TaskSmith), restart that app, then run doctor again.")
		if mode == askMissing {
			fmt.Println("Settings is open on the first missing permission.")
		}
	}
	if !p.Unlocked || !p.Accessibility || !p.ScreenRecording {
		return errors.New("desktop not ready")
	}
	fmt.Println("Desktop ready for e2e tests.")

	return nil
}

func report(p osdrive.Permissions) {
	mark := func(ok bool) string {
		if ok {
			return "ok"
		}

		return "missing"
	}
	fmt.Printf("Accessibility:    %s\n", mark(p.Accessibility))
	fmt.Printf("Screen Recording: %s\n", mark(p.ScreenRecording))
	fmt.Printf("Unlocked session: %s\n", mark(p.Unlocked))
}
