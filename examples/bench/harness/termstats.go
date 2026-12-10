package main

import (
	"slices"
	"sort"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/charmbracelet/x/ansi"
)

const (
	maxPending    = 1 << 16
	maxChunks     = 1 << 22
	c0Limit       = 0x20
	deleteByte    = 0x7f
	escByte       = 0x1b
	privateFirst  = '<'
	privateLast   = '?'
	csiParamIndex = 2
)

type escapeCounts struct {
	Cursor    uint64 `json:"cursor"`
	SGR       uint64 `json:"sgr"`
	Erase     uint64 `json:"erase"`
	Other     uint64 `json:"other"`
	Printable uint64 `json:"printable"`
}

func (c *escapeCounts) add(o escapeCounts) {
	c.Cursor += o.Cursor
	c.SGR += o.SGR
	c.Erase += o.Erase
	c.Other += o.Other
	c.Printable += o.Printable
}

type classifier struct {
	pending []byte
}

func (c *classifier) write(p []byte) escapeCounts {
	var counts escapeCounts
	buf := p
	if len(c.pending) > 0 {
		buf = append(c.pending, p...)
	}
	c.pending = nil
	body := buf[:len(buf)-incompleteTail(buf)]
	i := 0
	for i < len(body) {
		seq, _, n, state := ansi.DecodeSequence(body[i:], ansi.NormalState, nil)
		if state != ansi.NormalState && n == len(body)-i {
			break
		}
		if n == 0 {
			i++
			continue
		}
		classifySequence(seq, &counts)
		i += n
	}
	rest := buf[i:]
	switch {
	case len(rest) > maxPending:
		counts.Other++
	case len(rest) > 0:
		c.pending = append([]byte(nil), rest...)
	}
	return counts
}

func incompleteTail(b []byte) int {
	for i := 1; i < utf8.UTFMax && i <= len(b); i++ {
		tail := b[len(b)-i:]
		if !utf8.RuneStart(tail[0]) {
			continue
		}
		if tail[0] >= utf8.RuneSelf && !utf8.FullRune(tail) {
			return i
		}
		return 0
	}
	return 0
}

func classifySequence(seq []byte, counts *escapeCounts) {
	switch {
	case len(seq) == 0:
	case ansi.HasCsiPrefix(seq):
		classifyCSI(seq, counts)
	case seq[0] == escByte:
		classifyEscape(seq, counts)
	case seq[0] < c0Limit || seq[0] == deleteByte:
		classifyControl(seq[0], counts)
	default:
		counts.Printable++
	}
}

func classifyControl(b byte, counts *escapeCounts) {
	switch b {
	case '\r', '\n', '\b', '\t':
		counts.Cursor++
	default:
		counts.Other++
	}
}

func classifyEscape(seq []byte, counts *escapeCounts) {
	if len(seq) == 2 && (seq[1] == '7' || seq[1] == '8') {
		counts.Cursor++
		return
	}
	counts.Other++
}

func classifyCSI(seq []byte, counts *escapeCounts) {
	start := csiParamIndex
	if seq[0] != escByte {
		start = 1
	}
	if start < len(seq) && seq[start] >= privateFirst && seq[start] <= privateLast {
		counts.Other++
		return
	}
	switch seq[len(seq)-1] {
	case 'm':
		counts.SGR++
	case 'A', 'B', 'C', 'D', 'E', 'F', 'G', 'H', 'I', 'Z', '`', 'a', 'd', 'e', 'f', 's', 'u':
		counts.Cursor++
	case 'J', 'K', 'X':
		counts.Erase++
	default:
		counts.Other++
	}
}

type chunk struct {
	at     int64
	bytes  int64
	counts escapeCounts
}

type outputLog struct {
	mu       sync.Mutex
	cls      classifier
	chunks   []chunk
	overflow bool
}

func (l *outputLog) Write(p []byte) (int, error) {
	l.record(time.Now(), p)
	return len(p), nil
}

func (l *outputLog) record(at time.Time, p []byte) {
	l.mu.Lock()
	defer l.mu.Unlock()
	counts := l.cls.write(p)
	if len(l.chunks) >= maxChunks {
		l.overflow = true
		return
	}
	l.chunks = append(l.chunks, chunk{at: at.UnixNano(), bytes: int64(len(p)), counts: counts})
}

func (l *outputLog) snapshot() ([]chunk, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return slices.Clone(l.chunks), l.overflow
}

type frameCost struct {
	bytes  []int64
	writes []int64
}

func attribute(marks []int64, lo, hi int64, chunks []chunk) frameCost {
	var starts []int64
	for _, t := range marks {
		if t >= lo && t < hi {
			starts = append(starts, t)
		}
	}
	cost := frameCost{bytes: make([]int64, len(starts)), writes: make([]int64, len(starts))}
	for _, c := range chunks {
		if c.at < lo || c.at >= hi {
			continue
		}
		j := sort.Search(len(starts), func(i int) bool { return starts[i] > c.at }) - 1
		if j < 0 {
			continue
		}
		cost.bytes[j] += c.bytes
		cost.writes[j]++
	}
	return cost
}

type windowTotals struct {
	bytes   int64
	writes  int64
	escapes escapeCounts
}

func totals(chunks []chunk, lo, hi int64) windowTotals {
	var t windowTotals
	for _, c := range chunks {
		if c.at < lo || c.at >= hi {
			continue
		}
		t.bytes += c.bytes
		t.writes++
		t.escapes.add(c.counts)
	}
	return t
}

func median(sorted []int64) float64 {
	n := len(sorted)
	return float64(sorted[(n-1)/2]+sorted[n/2]) / 2
}

func p99(sorted []int64) float64 {
	return float64(sorted[(99*len(sorted)-1)/100])
}

type termResult struct {
	Cols           int          `json:"cols"`
	Rows           int          `json:"rows"`
	BytesTotal     int64        `json:"bytes_total"`
	WritesTotal    int64        `json:"writes_total"`
	Escapes        escapeCounts `json:"escapes"`
	BytesPerFrame  []int64      `json:"bytes_per_frame,omitempty"`
	WritesPerFrame []int64      `json:"writes_per_frame,omitempty"`
}

func termStats(r *result, chunks []chunk, lo, hi int64, cols, rows int) {
	t := totals(chunks, lo, hi)
	tr := &termResult{
		Cols:        cols,
		Rows:        rows,
		BytesTotal:  t.bytes,
		WritesTotal: t.writes,
		Escapes:     t.escapes,
	}
	r.Term = tr
	r.Metrics["bytes_total"] = new(float64(t.bytes))
	r.Metrics["writes_total"] = new(float64(t.writes))
	r.Metrics["esc_cursor"] = new(float64(t.escapes.Cursor))
	r.Metrics["esc_sgr"] = new(float64(t.escapes.SGR))
	r.Metrics["esc_erase"] = new(float64(t.escapes.Erase))
	r.Metrics["esc_other"] = new(float64(t.escapes.Other))
	r.Metrics["esc_printable"] = new(float64(t.escapes.Printable))
	r.Metrics["bytes_per_frame_median"] = nil
	r.Metrics["bytes_per_frame_p99"] = nil
	r.Metrics["writes_per_frame_median"] = nil
	if r.Window == nil {
		return
	}
	cost := attribute(r.Marks, lo, hi, chunks)
	tr.BytesPerFrame, tr.WritesPerFrame = cost.bytes, cost.writes
	if len(cost.bytes) == 0 {
		return
	}
	bytes, writes := slices.Clone(cost.bytes), slices.Clone(cost.writes)
	slices.Sort(bytes)
	slices.Sort(writes)
	r.Metrics["bytes_per_frame_median"] = new(median(bytes))
	r.Metrics["bytes_per_frame_p99"] = new(p99(bytes))
	r.Metrics["writes_per_frame_median"] = new(median(writes))
}
