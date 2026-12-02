// Package uv implements Kite's terminal backend using Ultraviolet to render
// frames and receive input from a terminal. New() uses the default terminal.
// Pass WithInput and WithOutput to New to use session streams, WithEnviron
// to replace the process environment, and WithSize for initial PTY dimensions.
// For example, after accepting an SSH session with a PTY:
//
//	b, err := uv.New(uv.WithInput(session), uv.WithOutput(session),
//		uv.WithEnviron([]string{"TERM=" + pty.Term}),
//		uv.WithSize(pty.Window.Width, pty.Window.Height))
//	if err != nil { return err }
//
// Forward each SSH window change with b.NotifyResize(win.Width, win.Height).
// NotifyResize is safe on another goroutine, including during shutdown.
// For blocking non-file streams, provide an io.ReadCloser whose Close unblocks
// Read. Restore may close that input after writing terminal reset sequences.
package uv
