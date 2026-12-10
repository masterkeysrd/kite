//go:build darwin || linux

package main

import (
	"os"
	"os/exec"
	"syscall"

	"golang.org/x/sys/unix"
)

const (
	ptmxPath = "/dev/ptmx"
	childTTY = 0
)

type ptyRun struct {
	master *os.File
	slave  *os.File
}

func control(f *os.File, fn func(fd int) error) error {
	conn, err := f.SyscallConn()
	if err != nil {
		return err
	}
	var inner error
	if err := conn.Control(func(fd uintptr) { inner = fn(int(fd)) }); err != nil {
		return err
	}
	return inner
}

func setWinsize(f *os.File, cols, rows int) error {
	ws := &unix.Winsize{Row: uint16(rows), Col: uint16(cols)}
	return control(f, func(fd int) error {
		return unix.IoctlSetWinsize(fd, unix.TIOCSWINSZ, ws)
	})
}

func startPTY(cmd *exec.Cmd, cols, rows int) (*ptyRun, error) {
	master, name, err := openMaster()
	if err != nil {
		return nil, err
	}
	slave, err := os.OpenFile(name, os.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		master.Close()
		return nil, err
	}
	p := &ptyRun{master: master, slave: slave}
	if err := p.resize(cols, rows); err != nil {
		p.close()
		return nil, err
	}
	cmd.Stdin, cmd.Stdout = slave, slave
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true, Ctty: childTTY}
	return p, nil
}

func (p *ptyRun) resize(cols, rows int) error {
	return setWinsize(p.master, cols, rows)
}

func (p *ptyRun) releaseSlave() {
	if p.slave != nil {
		p.slave.Close()
		p.slave = nil
	}
}

func (p *ptyRun) close() {
	p.releaseSlave()
	p.master.Close()
}
