package main

import (
	"fmt"
	"os"
	"strconv"
	"syscall"
	"time"
)

func newSampler() (sampler, error) {
	return func(pid int) (sample, error) {
		dir := "/proc/" + strconv.Itoa(pid)
		stat, err := os.ReadFile(dir + "/stat")
		if err != nil {
			return sample{}, fmt.Errorf("no live /proc sample for pid %d: %w", pid, err)
		}
		status, err := os.ReadFile(dir + "/status")
		if err != nil {
			return sample{}, fmt.Errorf("no live /proc sample for pid %d: %w", pid, err)
		}
		cpu, err := parseProcStat(stat)
		if err != nil {
			return sample{}, err
		}
		rss, footprint, err := parseProcStatus(status)
		if err != nil {
			return sample{}, err
		}
		return sample{time.Now(), cpu, rss, footprint}, nil
	}, nil
}

func peakRSS(state *os.ProcessState) int64 {
	return state.SysUsage().(*syscall.Rusage).Maxrss * bytesPerKiB
}
