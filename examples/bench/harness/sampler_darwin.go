package main

import (
	"fmt"
	"os"
	"syscall"
	"time"

	"github.com/ebitengine/purego"
)

type rusageV0 struct {
	UUID                                                           [16]byte
	User, System, PackageWakeups, InterruptWakeups, Pageins, Wired uint64
	Resident, Footprint, Start, Exit                               uint64
}

func newSampler() (sampler, error) {
	handle, err := purego.Dlopen("/usr/lib/libproc.dylib", purego.RTLD_NOW|purego.RTLD_LOCAL)
	if err != nil {
		return nil, err
	}
	var usage func(int32, int32, *rusageV0) int32
	address, err := purego.Dlsym(handle, "proc_pid_rusage")
	if err != nil {
		return nil, err
	}
	purego.RegisterFunc(&usage, address)
	var timebase func(*[2]uint32) int32
	address, err = purego.Dlsym(purego.RTLD_DEFAULT, "mach_timebase_info")
	if err != nil {
		return nil, err
	}
	purego.RegisterFunc(&timebase, address)
	var tb [2]uint32
	if timebase(&tb) != 0 || tb[0] == 0 || tb[1] == 0 {
		return nil, fmt.Errorf("invalid mach_timebase_info: %v", tb)
	}
	return func(pid int) (sample, error) {
		var r rusageV0
		if usage(int32(pid), 0, &r) != 0 || r.Exit != 0 {
			return sample{}, fmt.Errorf("no live proc_pid_rusage sample for pid %d", pid)
		}
		ticks := r.User + r.System
		n, d := uint64(tb[0]), uint64(tb[1])
		ns := ticks/d*n + ticks%d*n/d
		return sample{time.Now(), ns, r.Resident, r.Footprint}, nil
	}, nil
}

func peakRSS(state *os.ProcessState) int64 { return state.SysUsage().(*syscall.Rusage).Maxrss }
