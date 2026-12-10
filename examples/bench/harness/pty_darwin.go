package main

import (
	"bytes"
	"os"
	"syscall"
	"unsafe"

	"golang.org/x/sys/unix"
)

const ptyNameSize = 128

func openMaster() (*os.File, string, error) {
	master, err := os.OpenFile(ptmxPath, os.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		return nil, "", err
	}
	var name [ptyNameSize]byte
	err = control(master, func(fd int) error {
		if err := unix.IoctlSetInt(fd, unix.TIOCPTYGRANT, 0); err != nil {
			return err
		}
		if err := unix.IoctlSetInt(fd, unix.TIOCPTYUNLK, 0); err != nil {
			return err
		}
		_, _, errno := syscall.Syscall(
			syscall.SYS_IOCTL,
			uintptr(fd),
			uintptr(unix.TIOCPTYGNAME),
			uintptr(unsafe.Pointer(&name[0])),
		)
		if errno != 0 {
			return errno
		}
		return nil
	})
	if err != nil {
		master.Close()
		return nil, "", err
	}
	return master, string(name[:bytes.IndexByte(name[:], 0)]), nil
}
