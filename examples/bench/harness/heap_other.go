//go:build !unix

package main

import (
	"errors"
	"os"
)

func requestHeap(*os.Process) error { return errors.ErrUnsupported }
