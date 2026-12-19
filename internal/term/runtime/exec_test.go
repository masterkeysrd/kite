package runtime_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"testing"
	"time"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/key"
	"github.com/masterkeysrd/kite/internal/term/runtime"
	"github.com/masterkeysrd/kite/internal/term/terminal"
	"github.com/masterkeysrd/kite/term/backend"
	"github.com/masterkeysrd/kite/term/backend/headless"
	"github.com/masterkeysrd/kite/term/element"
)

func TestExecChild(t *testing.T) {
	switch os.Getenv("KITE_TEST_EXEC_CHILD") {
	case "wait":
		fmt.Fprint(os.Stdout, "!")
		var buf [1]byte
		if _, err := io.ReadFull(os.Stdin, buf[:]); err != nil {
			os.Exit(2)
		}
		os.Exit(0)
	case "exit":
		os.Exit(7)
	case "ok":
		os.Exit(0)
	}
}

func child(mode string) *exec.Cmd {
	cmd := exec.Command(os.Args[0], "-test.run=^TestExecChild$")
	cmd.Env = append(os.Environ(), "KITE_TEST_EXEC_CHILD="+mode, "GORACE=atexit_sleep_ms=0")
	return cmd
}

func TestExecProcessRunning(t *testing.T) {
	for _, callback := range []bool{false, true} {
		t.Run(fmt.Sprintf("callback=%v", callback), func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			b := headless.New(20, 4)
			e := runtime.New(b, runtime.Options{})
			e.Mount(element.Input("ready"))
			cmd := child("wait")
			r, w, err := os.Pipe()
			if err != nil {
				t.Fatal(err)
			}
			defer r.Close()
			defer w.Close()
			cmd.Stdin = r
			ready, signal, err := os.Pipe()
			if err != nil {
				t.Fatal(err)
			}
			defer ready.Close()
			defer signal.Close()
			cmd.Stdout = signal
			done := make(chan error, 1)
			proxy := terminal.FromDocument(e.Document())

			run := func() {
				done <- proxy.ExecProcess(ctx, cmd)
			}
			if callback {
				e.Document().AddEventListener(event.EventKeyDown, func(ev event.Event) {
					if ev.(*event.KeyEvent).Code == 'a' {
						run()
					}
				})
			}

			runDone := make(chan error, 1)
			go func() { runDone <- e.Run(ctx) }()
			defer func() { cancel(); <-runDone }()
			for b.FrameCount() == 0 && ctx.Err() == nil {
				time.Sleep(time.Millisecond)
			}
			if callback {
				b.PostEvent(&backend.RawKeyEvent{Key: key.Key{Code: 'a'}})
			} else {
				go run()
			}
			_ = ready.SetReadDeadline(time.Now().Add(3 * time.Second))
			var ack [1]byte
			if _, err := io.ReadFull(ready, ack[:]); err != nil {
				t.Fatal(err)
			}
			if !b.Suspended() || b.ResumeCount() != 0 {
				t.Fatal("child started outside suspension")
			}
			frames := b.FrameCount()
			b.PostEvent(&backend.RawKeyEvent{Key: key.Key{Code: 'b'}})
			e.RequestFrame()
			time.Sleep(3 * runtime.MinFrameInterval)
			if len(b.Events()) != 1 || b.FrameCount() != frames {
				t.Fatal("input or paint advanced during handoff")
			}
			if err := e.ExecProcess(ctx, child("ok")); !errors.Is(err, runtime.ErrExecBusy) {
				t.Fatal(err)
			}
			if _, err := w.Write([]byte("x")); err != nil {
				t.Fatal(err)
			}
			if err := <-done; err != nil {
				t.Fatal(err)
			}
			for b.FrameCount() == frames && ctx.Err() == nil {
				time.Sleep(time.Millisecond)
			}
			if b.Suspended() || b.ResumeCount() != 1 || b.FrameCount() == frames {
				t.Fatal("missing resume or repaint")
			}
		})
	}
}

func TestExecErrors(t *testing.T) {
	b := headless.New(20, 4)
	e := runtime.New(b, runtime.Options{})
	defer e.Stop()
	injected := errors.New("injected")
	cmd := child("ok")
	b.SetSuspendErrors(injected, nil)
	if err := e.ExecProcess(t.Context(), cmd); !errors.Is(err, injected) || cmd.Process != nil || b.ResumeCount() != 0 {
		t.Fatal(err)
	}
	b.SetSuspendErrors(nil, injected)
	if err := e.ExecProcess(t.Context(), child("ok")); !errors.Is(err, injected) {
		t.Fatal(err)
	}
	var exit *exec.ExitError
	if err := e.ExecProcess(t.Context(), child("exit")); !errors.Is(err, injected) || !errors.As(err, &exit) || exit.ExitCode() != 7 {
		t.Fatal(err)
	}
	b.SetSuspendErrors(nil, nil)
	if err := b.Resume(); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	cmd = child("ok")
	if err := e.ExecProcess(ctx, cmd); !errors.Is(err, context.Canceled) || cmd.Process != nil {
		t.Fatal(err)
	}
	ctx, cancel = context.WithCancel(t.Context())
	defer cancel()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	defer w.Close()
	cmd = child("wait")
	cmd.Stdin = r
	ready, signal, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer ready.Close()
	defer signal.Close()
	cmd.Stdout = signal
	done := make(chan error, 1)
	go func() {
		done <- e.ExecProcess(ctx, cmd)
	}()

	var ack [1]byte
	if _, err := io.ReadFull(ready, ack[:]); err != nil {
		t.Fatal(err)
	}
	cancel()
	if err := <-done; !errors.Is(err, context.Canceled) || b.Suspended() {
		t.Fatal(err)
	}
	unsupported := runtime.New(struct{ backend.Backend }{b}, runtime.Options{})
	defer unsupported.Stop()
	execErr := unsupported.ExecProcess(t.Context(), child("ok"))
	if !errors.Is(execErr, runtime.ErrExecUnsupported) {
		t.Fatal(execErr)
	}
}

func TestExecProcess_StopSkipsResume(t *testing.T) {
	b := headless.New(20, 4)
	e := runtime.New(b, runtime.Options{})

	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	defer w.Close()

	ready, signal, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer ready.Close()
	defer signal.Close()

	cmd := child("wait")
	cmd.Stdin = r
	cmd.Stdout = signal

	done := make(chan error, 1)
	go func() {
		done <- e.ExecProcess(t.Context(), cmd)
	}()

	var ack [1]byte
	if _, err := io.ReadFull(ready, ack[:]); err != nil {
		t.Fatal(err)
	}

	e.Stop()
	<-done

	if b.SuspendCount() != 1 {
		t.Fatalf("SuspendCount = %d, want 1", b.SuspendCount())
	}
	if b.ResumeCount() != 0 {
		t.Fatalf("ResumeCount = %d, want 0 when engine stops during ExecProcess", b.ResumeCount())
	}
}
