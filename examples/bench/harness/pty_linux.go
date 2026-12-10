package main

import (
	"os"
	"strconv"
	"syscall"

	"golang.org/x/sys/unix"
)

const ptsPrefix = "/dev/pts/"

func openMaster() (*os.File, string, error) {
	master, err := os.OpenFile(ptmxPath, os.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		return nil, "", err
	}
	var number int
	err = control(master, func(fd int) error {
		if err := unix.IoctlSetPointerInt(fd, unix.TIOCSPTLCK, 0); err != nil {
			return err
		}
		n, err := unix.IoctlGetInt(fd, unix.TIOCGPTN)
		number = n
		return err
	})
	if err != nil {
		master.Close()
		return nil, "", err
	}
	return master, ptsPrefix + strconv.Itoa(number), nil
}
