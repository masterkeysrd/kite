//go:build !darwin

package main

import (
	"errors"
	"os"
)

func newSampler() (sampler, error)   { return nil, errors.New("the process sampler requires macOS") }
func peakRSS(*os.ProcessState) int64 { return 0 }
