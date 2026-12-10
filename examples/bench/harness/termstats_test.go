package main

import (
	"slices"
	"testing"
	"time"
)

func TestClassifier(t *testing.T) {
	for _, tc := range []struct {
		name  string
		input string
		want  escapeCounts
	}{
		{"ascii", "hi!", escapeCounts{Printable: 3}},
		{"utf8", "é世", escapeCounts{Printable: 2}},
		{"sgr", "\x1b[1;31mX\x1b[0m", escapeCounts{SGR: 2, Printable: 1}},
		{"sgr truecolor", "\x1b[38;2;1;2;3m", escapeCounts{SGR: 1}},
		{"cursor csi", "\x1b[2;3H\x1b[5A\x1b[10G\x1b[s\x1b[u", escapeCounts{Cursor: 5}},
		{"cursor c0", "\r\n\t\b", escapeCounts{Cursor: 4}},
		{"cursor save restore", "\x1b7\x1b8", escapeCounts{Cursor: 2}},
		{"erase", "\x1b[2J\x1b[K\x1b[3X", escapeCounts{Erase: 3}},
		{"private modes", "\x1b[?25l\x1b[?2026h\x1b[>4;1m", escapeCounts{Other: 3}},
		{"osc bel", "\x1b]0;title\x07", escapeCounts{Other: 1}},
		{"osc st", "\x1b]8;;https://example.com\x1b\\", escapeCounts{Other: 1}},
		{"bell", "\x07", escapeCounts{Other: 1}},
		{"insert and repeat", "\x1b[3@\x1b[4b", escapeCounts{Other: 2}},
		{"mixed", "\x1b[H\x1b[2Jab\x1b[1mc\x1b[0m\r\n", escapeCounts{
			Cursor: 3, Erase: 1, SGR: 2, Printable: 3,
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var c classifier
			if got := c.write([]byte(tc.input)); got != tc.want {
				t.Fatalf("got %+v, want %+v", got, tc.want)
			}
			if len(c.pending) != 0 {
				t.Fatalf("pending %q", c.pending)
			}
		})
	}
}

func TestClassifierSplitsAnywhere(t *testing.T) {
	input := []byte("\x1b[H\x1b[2Jé世\x1b[38;2;1;2;3mab\x1b]0;t\x07\x1b[?25l\r\n")
	var whole classifier
	want := whole.write(input)
	for i := 1; i < len(input); i++ {
		var c classifier
		got := c.write(input[:i])
		got.add(c.write(input[i:]))
		if got != want {
			t.Fatalf("split at %d: got %+v, want %+v", i, got, want)
		}
	}
}

func TestClassifierPendingEscape(t *testing.T) {
	var c classifier
	if got := c.write([]byte("\x1b")); got != (escapeCounts{}) {
		t.Fatal(got)
	}
	if got := c.write([]byte("[0m")); got != (escapeCounts{SGR: 1}) {
		t.Fatal(got)
	}
}

func TestAttribute(t *testing.T) {
	marks := []int64{100, 200, 300, 400}
	chunks := []chunk{
		{at: 120, bytes: 9},
		{at: 160, bytes: 3},
		{at: 210, bytes: 5},
		{at: 250, bytes: 7},
		{at: 310, bytes: 11},
		{at: 399, bytes: 1},
		{at: 400, bytes: 100},
	}
	cost := attribute(marks, 150, 400, chunks)
	if want := []int64{12, 12}; !slices.Equal(cost.bytes, want) {
		t.Fatalf("bytes %v, want %v", cost.bytes, want)
	}
	if want := []int64{2, 2}; !slices.Equal(cost.writes, want) {
		t.Fatalf("writes %v, want %v", cost.writes, want)
	}
	if got := attribute(nil, 0, 10, chunks); len(got.bytes) != 0 {
		t.Fatal(got)
	}
}

func TestAttributeEveryFrameWrites(t *testing.T) {
	const gap = int64(8 * time.Millisecond)
	var marks []int64
	var chunks []chunk
	for i := range int64(10) {
		mark := 1000 + i*gap
		marks = append(marks, mark)
		chunks = append(chunks, chunk{at: mark + gap/2, bytes: 4000 + i})
	}
	lo, hi := marks[0], marks[len(marks)-1]+gap
	r := result{Metrics: metrics{}, Marks: marks, Window: []int64{lo, hi}}
	termStats(&r, chunks, lo, hi, 120, 40)
	for i, b := range r.Term.BytesPerFrame {
		if want := 4000 + int64(i); b != want {
			t.Fatalf("frame %d bytes = %d, want %d", i, b, want)
		}
	}
	if got := *r.Metrics["bytes_per_frame_median"]; got != 4004.5 {
		t.Fatalf("median = %v, want 4004.5", got)
	}
}

func TestAttributeSilentFramesCountAsZero(t *testing.T) {
	const gap = int64(8 * time.Millisecond)
	var marks []int64
	var chunks []chunk
	for i := range int64(10) {
		mark := 1000 + i*gap
		marks = append(marks, mark)
		if i%2 == 0 {
			chunks = append(chunks, chunk{at: mark + gap/2, bytes: 4000})
		}
	}
	lo, hi := marks[0], marks[len(marks)-1]+gap
	r := result{Metrics: metrics{}, Marks: marks, Window: []int64{lo, hi}}
	termStats(&r, chunks, lo, hi, 120, 40)
	zeros := 0
	for _, b := range r.Term.BytesPerFrame {
		if b == 0 {
			zeros++
		}
	}
	if zeros != 5 || *r.Metrics["bytes_per_frame_median"] != 2000 {
		t.Fatalf("zeros = %d, median = %v", zeros, *r.Metrics["bytes_per_frame_median"])
	}
}

func TestTermStats(t *testing.T) {
	chunks := []chunk{
		{at: 160, bytes: 3, counts: escapeCounts{Printable: 3}},
		{at: 210, bytes: 5, counts: escapeCounts{SGR: 1, Printable: 4}},
		{at: 310, bytes: 11, counts: escapeCounts{Cursor: 2, Erase: 1}},
		{at: 500, bytes: 99, counts: escapeCounts{Other: 9}},
	}
	r := result{Metrics: metrics{}, Marks: []int64{200, 300}, Window: []int64{150, 400}}
	termStats(&r, chunks, 150, 400, 120, 40)
	if r.Term == nil || r.Term.BytesTotal != 19 || r.Term.WritesTotal != 3 {
		t.Fatalf("%+v", r.Term)
	}
	if want := (escapeCounts{Cursor: 2, SGR: 1, Erase: 1, Printable: 7}); r.Term.Escapes != want {
		t.Fatalf("escapes %+v, want %+v", r.Term.Escapes, want)
	}
	if want := []int64{5, 11}; !slices.Equal(r.Term.BytesPerFrame, want) {
		t.Fatalf("per frame %v, want %v", r.Term.BytesPerFrame, want)
	}
	if *r.Metrics["bytes_per_frame_median"] != 8 || *r.Metrics["bytes_per_frame_p99"] != 11 {
		t.Fatal(r.Metrics)
	}
	if *r.Metrics["writes_per_frame_median"] != 1 || *r.Metrics["bytes_total"] != 19 {
		t.Fatal(r.Metrics)
	}
	idle := result{Metrics: metrics{}, Marks: []int64{}, Window: []int64{150, 400}}
	termStats(&idle, chunks, 150, 400, 120, 40)
	if idle.Metrics["bytes_per_frame_median"] != nil || len(idle.Term.BytesPerFrame) != 0 {
		t.Fatal(idle.Metrics)
	}
	m := medians([]result{idle, r})
	if *m["bytes_total"] != 19 || *m["bytes_per_frame_median"] != 8 {
		t.Fatal(m)
	}
}

func TestOutputLog(t *testing.T) {
	var l outputLog
	base := time.Unix(1, 0)
	l.record(base, []byte("ab\x1b[1"))
	l.record(base.Add(time.Second), []byte("mc"))
	chunks, overflow := l.snapshot()
	if overflow || len(chunks) != 2 {
		t.Fatal(chunks, overflow)
	}
	if chunks[0].bytes != 5 || chunks[0].counts != (escapeCounts{Printable: 2}) {
		t.Fatalf("%+v", chunks[0])
	}
	if chunks[1].counts != (escapeCounts{SGR: 1, Printable: 1}) {
		t.Fatalf("%+v", chunks[1])
	}
	if chunks[1].at-chunks[0].at != int64(time.Second) {
		t.Fatal(chunks)
	}
}

func TestPercentiles(t *testing.T) {
	if median([]int64{1, 2, 3, 4}) != 2.5 || median([]int64{7}) != 7 {
		t.Fatal("median")
	}
	values := make([]int64, 100)
	for i := range values {
		values[i] = int64(i + 1)
	}
	if p99(values) != 99 {
		t.Fatal(p99(values))
	}
}

func TestBytesChart(t *testing.T) {
	if bytesChartSVG(nil) != "" {
		t.Fatal("expected no chart without frames")
	}
	if got := bytesChartSVG([]int64{10, 20, 4000}); len(got) == 0 {
		t.Fatal("expected a chart")
	}
}
