package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const harnessJSON = `{
  "binary": "/tmp/kite-bench",
  "platform": "darwin/arm64",
  "warmup_ns": 2000000000,
  "scenarios": {
    "startup": {
      "runs": [{"metrics": {"ready_ms": 120.5}, "cpu_ns": 0, "frame_marks_unix_ns": []}],
      "medians": {"ready_ms": 120.5}
    },
    "scroll": {
      "runs": [
        {"metrics": {"ready_ms": 130, "cpu_pct": 42.5, "frames": 3, "fps": 3, "p99_ms": 0.4, "sampled_peak_rss_bytes": 104857600},
         "window_unix_ns": [1000000000, 2000000000], "elapsed_ns": 1000000000, "cpu_ns": 425000000,
         "frame_marks_unix_ns": [500000000, 1100000000, 1500000000, 1900000000, 2500000000]},
        {"metrics": {"ready_ms": 131, "cpu_pct": 43.5, "frames": 3, "fps": 3, "p99_ms": 0.5, "sampled_peak_rss_bytes": 105906176},
         "window_unix_ns": [1000000000, 2000000000], "elapsed_ns": 1000000000, "cpu_ns": 435000000,
         "frame_marks_unix_ns": [1200000000, 1600000000, 1990000000]}
      ],
      "medians": {"ready_ms": 130.5, "cpu_pct": 43, "frames": 3, "fps": 3, "p99_ms": 0.45, "sampled_peak_rss_bytes": 105381888}
    }
  }
}`

func TestParseReportKeepsScenarioOrder(t *testing.T) {
	d, err := parseReport([]byte(harnessJSON))
	if err != nil {
		t.Fatal(err)
	}
	if d.Binary != "/tmp/kite-bench" || d.Platform != "darwin/arm64" || d.WarmupNS != 2*time.Second {
		t.Fatal(d)
	}
	var got []string
	for _, sp := range d.Scenarios {
		got = append(got, sp.Name)
	}
	if strings.Join(got, ",") != "startup,scroll" {
		t.Fatalf("scenario order = %v", got)
	}
	scroll := d.Scenarios[1].Series
	if len(scroll.Runs) != 2 || *scroll.Medians["cpu_pct"] != 43 {
		t.Fatal(scroll)
	}
}

func TestParseReportFrameArray(t *testing.T) {
	d, err := parseReport([]byte(`[1000000000, 1016000000, 1032000000, 1048000000]`))
	if err != nil {
		t.Fatal(err)
	}
	r := d.Scenarios[0].Series.Runs[0]
	if *r.Metrics["frames"] != 4 || *r.Metrics["p50_ms"] != 16 || *r.Metrics["p99_ms"] != 16 {
		t.Fatal(r.Metrics)
	}
	if got := *r.Metrics["fps"]; got < 83.3 || got > 83.4 {
		t.Fatalf("fps = %v", got)
	}
}

func TestParseReportRejects(t *testing.T) {
	for _, in := range []string{"", "  ", `[1]`, `[2,1]`, `{}`, `{"scenarios":{}}`, `not json`, `[]`, `{"scenarios":{"idle":{"runs":[],"medians":{}}}}`} {
		if _, err := parseReport([]byte(in)); err == nil {
			t.Fatalf("accepted %q", in)
		}
	}
}

func TestFrameMetricsMatchesFrameStatsP99(t *testing.T) {
	r := &result{Marks: []int64{1, 100, 200, 400, 1100}, Window: []int64{100, 1100}, Elapsed: 1000}
	m := frameMetrics(r)
	if *m["frames"] != 5 || *m["fps"] != 5000000 {
		t.Fatal(m)
	}
	if *m["p99_ms"] != 0.0002 {
		t.Fatalf("p99 = %v, want frameStats nearest-rank 0.0002", *m["p99_ms"])
	}
}

func TestFormatMetric(t *testing.T) {
	if got := formatMetric("p99_ms", new(12.345)); got != "12.35 ms" {
		t.Fatal(got)
	}
	if formatMetric("p99_ms", nil) != "—" {
		t.Fatal("nil")
	}
	if got := formatMetric("sampled_peak_rss_bytes", new(float64(104857600))); got != "100.0 MiB (104857600 B)" {
		t.Fatal(got)
	}
	if got := formatMetric("cpu_pct", new(42.53)); got != "42.5 %" {
		t.Fatal(got)
	}
	if got := formatMetric("frames", new(1234.6)); got != "1235" {
		t.Fatal(got)
	}
}

func TestRenderHTMLHarnessReport(t *testing.T) {
	d, err := parseReport([]byte(harnessJSON))
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := renderHTML(&buf, d); err != nil {
		t.Fatal(err)
	}
	html := buf.String()
	for _, want := range []string{
		"<!doctype html>",
		"/tmp/kite-bench",
		"darwin/arm64",
		"<th>startup</th>",
		"<th>scroll</th>",
		"ready_ms",
		"100.0 MiB",
		"<svg viewBox",
		"p50", "p99",
		"Run 2",
		"window 00:00:01.000 → 00:00:02.000 UTC",
	} {
		if !strings.Contains(html, want) {
			t.Errorf("missing %q", want)
		}
	}
	if n := strings.Count(html, "<svg"); n != 4 {
		t.Errorf("svg count = %d, want 4 (timeline and histogram per windowed run)", n)
	}
	if strings.Contains(html, "NaN") || strings.Contains(html, "&lt;svg") {
		t.Error("escaping or numeric leak")
	}
	if !strings.Contains(html, "frame chart unavailable") {
		t.Error("startup run without window should note missing chart")
	}
	if !strings.Contains(html, "Comparison") || !strings.Contains(html, `class="bar-fill" style="width: 100.0%"`) {
		t.Error("comparison section missing or unscaled")
	}
}

func TestChartClipsOutliers(t *testing.T) {
	marks := []int64{0}
	at := int64(0)
	for range 200 {
		at += 16_000_000
		marks = append(marks, at)
	}
	at += 900_000_000
	marks = append(marks, at)
	html := string(chartSVG(marks, []int64{0, at + 1}))
	if !strings.Contains(html, "1 interval(s) above axis max, clipped") {
		t.Fatal("stall not flagged as clipped")
	}
	if !strings.Contains(html, `stroke="#f85149" stroke-width="1.2"><title>interval 201: 900.00 ms`) {
		t.Fatal("clipped interval not drawn in outlier color")
	}
}

func TestHistogramBins(t *testing.T) {
	gaps := []int64{500_000, 16_000_000, 16_500_000, 2_000_000_000}
	html := string(histogramSVG(gaps))
	if !strings.Contains(html, "&lt;1 ms") {
		t.Fatal("first bin label not escaped")
	}
	if !strings.Contains(html, "≥1000 ms") {
		t.Fatal("missing overflow bin label")
	}
	if histBin(16) != 5 || histBin(0.5) != 0 || histBin(2000) != len(histEdgesMS) {
		t.Fatal("bin indices wrong")
	}
	if !strings.Contains(html, `>2</text>`) {
		t.Fatal("bar count label for the 16 ms bin missing")
	}
	if !strings.Contains(string(histogramSVG(nil)), "No frame intervals") {
		t.Fatal("empty histogram should explain itself")
	}
}

func TestBuildComparisonSkipsAbsentMetrics(t *testing.T) {
	raw := `{"scenarios":{
		"scroll":{"runs":[{"metrics":{"fps":60,"p99_ms":20}}],"medians":{"fps":60,"p99_ms":20}},
		"idle":{"runs":[{"metrics":{"fps":0}}],"medians":{"fps":0}}
	}}`
	d, err := parseReport([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	rows := buildComparison(d.Scenarios)
	if len(rows) != 2 || rows[0].Metric != "fps" || rows[1].Metric != "p99_ms" {
		t.Fatalf("rows = %+v", rows)
	}
	if rows[1].Bars[1].Label != "—" {
		t.Fatalf("missing value should render as a dash: %+v", rows[1].Bars)
	}
}

func TestChartFewFrames(t *testing.T) {
	html := string(chartSVG([]int64{5}, []int64{0, 1e9}))
	if !strings.Contains(html, "nothing to chart") {
		t.Fatal(html)
	}
}

func TestBuildUnknownMetricOrder(t *testing.T) {
	raw := `{"scenarios":{"idle":{"runs":[{"metrics":{"zzz_custom":1,"fps":2},"frame_marks_unix_ns":[]}],"medians":{"zzz_custom":1,"fps":2}}}}`
	d, err := parseReport([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	keys := metricKeys(d.Scenarios[0].Series.Medians)
	if strings.Join(keys, ",") != "fps,zzz_custom" {
		t.Fatal(keys)
	}
	var buf bytes.Buffer
	if err := renderHTML(&buf, d); err != nil {
		t.Fatal(err)
	}
}

func TestHeapMetricsOrderAndComparison(t *testing.T) {
	raw := `{"scenarios":{"idle":{"runs":[{"metrics":{"heap_after_gc_bytes":2097152,` +
		`"zzz_custom":1,"heap_live_bytes":4194304,"lifetime_peak_rss_bytes":9,"bytes_total":5},` +
		`"frame_marks_unix_ns":[]}],"medians":{"heap_after_gc_bytes":2097152,` +
		`"zzz_custom":1,"heap_live_bytes":4194304,"lifetime_peak_rss_bytes":9,"bytes_total":5}}}}`
	d, err := parseReport([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	keys := metricKeys(d.Scenarios[0].Series.Medians)
	want := "lifetime_peak_rss_bytes,heap_live_bytes,heap_after_gc_bytes,bytes_total,zzz_custom"
	if strings.Join(keys, ",") != want {
		t.Fatalf("keys = %v, want %s", keys, want)
	}
	if got := formatMetric("heap_after_gc_bytes", new(float64(2097152))); got != "2.0 MiB (2097152 B)" {
		t.Fatalf("formatMetric = %q", got)
	}
	rows := buildComparison(d.Scenarios)
	if len(rows) != 2 || rows[0].Metric != "heap_live_bytes" || rows[1].Metric != "heap_after_gc_bytes" {
		t.Fatalf("rows = %+v", rows)
	}
	var buf bytes.Buffer
	if err := renderHTML(&buf, d); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), "heap_after_gc_bytes") {
		t.Fatal("heap metrics missing from the HTML report")
	}
}

func TestViewRoundTrip(t *testing.T) {
	marks := []int64{}
	for i := range 200 {
		marks = append(marks, int64(1_700_000_000_000_000_000+i*16_666_666))
	}
	data, err := json.Marshal(marks)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	in := filepath.Join(dir, "frames.json")
	out := filepath.Join(dir, "report.html")
	if err := os.WriteFile(in, data, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := viewHTML(in, out); err != nil {
		t.Fatal(err)
	}
	html, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(html), "(frame timestamp array)") {
		t.Fatal("missing standalone binary label")
	}
	if err := viewHTML(filepath.Join(dir, "missing.json"), out); err == nil {
		t.Fatal("accepted missing input")
	}
}
