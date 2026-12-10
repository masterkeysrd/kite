//go:build !darwin && !linux

package main

import (
	"errors"
	"os"
)

func newSampler() (sampler, error) {
	return nil, errors.New("the process sampler requires macOS or Linux")
}
func peakRSS(*os.ProcessState) int64 { return 0 }
