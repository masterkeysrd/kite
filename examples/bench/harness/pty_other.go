//go:build !darwin && !linux

package main

import (
	"errors"
	"os"
	"os/exec"
	"runtime"
)

var errPTYUnsupported = errors.New("-port term is not supported on " + runtime.GOOS)

type ptyRun struct {
	master *os.File
}

func startPTY(*exec.Cmd, int, int) (*ptyRun, error) { return nil, errPTYUnsupported }
func (*ptyRun) resize(int, int) error               { return errPTYUnsupported }
func (*ptyRun) releaseSlave()                       {}
func (*ptyRun) close()                              {}
