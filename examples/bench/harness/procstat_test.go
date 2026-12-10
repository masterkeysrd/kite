package main

import (
	"testing"
	"time"
)

func TestParseProcStat(t *testing.T) {
	line := "42 (my (odd) app) S 1 42 42 0 -1 4194560 100 0 0 0 150 50 0 0 20 0 1 0 100 0 0"
	got, err := parseProcStat([]byte(line))
	if err != nil {
		t.Fatal(err)
	}
	if want := uint64(200 * (time.Second / clockTicksPerSecond)); got != want {
		t.Fatalf("got %d, want %d", got, want)
	}
	for _, bad := range []string{"", "42 (x) S 1", "42 (x) S 1 2 3 4 5 6 7 8 9 10 a b c"} {
		if _, err := parseProcStat([]byte(bad)); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
}

func TestParseProcStatus(t *testing.T) {
	status := "Name:\tapp\nVmRSS:\t   2048 kB\nRssAnon:\t 1024 kB\n" +
		"RssFile:\t 900 kB\nRssShmem:\t 4 kB\n"
	rss, footprint, err := parseProcStatus([]byte(status))
	if err != nil {
		t.Fatal(err)
	}
	if rss != 2048*bytesPerKiB || footprint != 1028*bytesPerKiB {
		t.Fatal(rss, footprint)
	}
	rss, footprint, err = parseProcStatus([]byte("VmRSS: 8 kB\n"))
	if err != nil || rss != 8*bytesPerKiB || footprint != rss {
		t.Fatal(rss, footprint, err)
	}
	for _, bad := range []string{"", "Name:\tapp\n", "VmRSS: x kB\n"} {
		if _, _, err := parseProcStatus([]byte(bad)); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
}
