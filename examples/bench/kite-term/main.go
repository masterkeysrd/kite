package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"sync"
	"time"

	"github.com/masterkeysrd/kite/examples/bench/frames"
	"github.com/masterkeysrd/kite/term"
	"github.com/masterkeysrd/kite/term/backend/uv"
)

const defaultReadyFD = 3

type session struct {
	flags  frames.Flags
	rec    *frames.Recorder
	cancel context.CancelFunc
	once   sync.Once
	errc   chan error
	timer  *time.Timer
}

func (s *session) finish(err error) {
	s.once.Do(func() {
		s.errc <- err
		s.cancel()
	})
}

func (s *session) frame(now time.Time) {
	if err := s.rec.Record(now); err != nil || s.flags.Scenario == "startup" {
		s.finish(err)
		return
	}
	if s.timer == nil {
		s.timer = time.AfterFunc(s.flags.Duration, func() { s.finish(nil) })
	}
}

func run(args []string) error {
	f, err := frames.ParseWith(args, frames.Defaults{ReadyFD: defaultReadyFD})
	if errors.Is(err, flag.ErrHelp) {
		return nil
	}
	if err != nil {
		return err
	}
	rec, err := frames.New(f)
	if err != nil {
		return err
	}
	b, err := uv.New()
	if err != nil {
		return errors.Join(err, rec.Close())
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	s := &session{flags: f, rec: rec, cancel: cancel, errc: make(chan error, 1)}

	eng := term.New(b)
	root, tick := newScene(f.Scenario)
	eng.Mount(root)
	var start time.Time
	advance := func(now time.Time) { tick(now.Sub(start)) }
	animated := tick != nil && (f.Scenario != "scroll" || f.AutoScroll)
	eng.OnFrameRendered(func() {
		now := time.Now()
		if start.IsZero() {
			start = now
		}
		s.frame(now)
		if animated {
			eng.RequestAnimationFrame(advance)
		}
	})

	runErr := eng.Run(ctx)
	if errors.Is(runErr, context.Canceled) {
		runErr = nil
	}
	if s.timer != nil {
		s.timer.Stop()
	}
	var frameErr error
	select {
	case frameErr = <-s.errc:
	default:
	}
	return errors.Join(runErr, frameErr, rec.Close())
}

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
