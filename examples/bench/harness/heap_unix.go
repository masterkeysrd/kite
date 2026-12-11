//go:build unix

package main

import (
	"os"
	"syscall"
)

func requestHeap(p *os.Process) error { return p.Signal(syscall.SIGUSR1) }
