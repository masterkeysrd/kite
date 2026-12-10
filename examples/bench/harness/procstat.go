package main

import (
	"bytes"
	"errors"
	"fmt"
	"strconv"
	"time"
)

const (
	clockTicksPerSecond = 100
	statUserField       = 11
	statSystemField     = 12
	statMinFields       = 13
	bytesPerKiB         = 1024
)

func parseProcStat(data []byte) (uint64, error) {
	end := bytes.LastIndexByte(data, ')')
	if end < 0 {
		return 0, errors.New("malformed /proc stat: no command field")
	}
	fields := bytes.Fields(data[end+1:])
	if len(fields) < statMinFields {
		return 0, errors.New("malformed /proc stat: too few fields")
	}
	user, err := strconv.ParseUint(string(fields[statUserField]), 10, 64)
	if err != nil {
		return 0, fmt.Errorf("utime: %w", err)
	}
	system, err := strconv.ParseUint(string(fields[statSystemField]), 10, 64)
	if err != nil {
		return 0, fmt.Errorf("stime: %w", err)
	}
	return (user + system) * uint64(time.Second/clockTicksPerSecond), nil
}

func parseProcStatus(data []byte) (rss, footprint uint64, err error) {
	var anon, shmem uint64
	var found [3]bool
	for line := range bytes.SplitSeq(data, []byte("\n")) {
		name, value, ok := bytes.Cut(line, []byte(":"))
		if !ok {
			continue
		}
		var target *uint64
		switch string(name) {
		case "VmRSS":
			target, found[0] = &rss, true
		case "RssAnon":
			target, found[1] = &anon, true
		case "RssShmem":
			target, found[2] = &shmem, true
		default:
			continue
		}
		digits := bytes.TrimSuffix(bytes.TrimSpace(value), []byte(" kB"))
		kib, perr := strconv.ParseUint(string(digits), 10, 64)
		if perr != nil {
			return 0, 0, fmt.Errorf("%s: %w", name, perr)
		}
		*target = kib * bytesPerKiB
	}
	if !found[0] {
		return 0, 0, errors.New("malformed /proc status: no VmRSS")
	}
	footprint = rss
	if found[1] && found[2] {
		footprint = anon + shmem
	}
	return rss, footprint, nil
}
