package main

// HTML report rendering for harness results. The report is a single
// self-contained HTML file (no scripts or external assets) with metric tables
// and per-run frame-interval charts, so it can be opened directly in a
// browser or attached to CI artifacts from any machine.

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"html/template"
	"io"
	"maps"
	"math"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
)

type seriesPair struct {
	Name   string
	Series series
}

type doc struct {
	Binary    string
	Platform  string
	WarmupNS  time.Duration
	Scenarios []seriesPair
}

func (d *doc) UnmarshalJSON(data []byte) error {
	dec := json.NewDecoder(bytes.NewReader(data))
	t, err := dec.Token()
	if err != nil {
		return err
	}
	if d0, ok := t.(json.Delim); !ok || d0 != '{' {
		return errors.New("expected results object")
	}
	for dec.More() {
		t, err := dec.Token()
		if err != nil {
			return err
		}
		key, ok := t.(string)
		if !ok {
			return errors.New("expected object key")
		}
		switch key {
		case "binary":
			if err := dec.Decode(&d.Binary); err != nil {
				return err
			}
		case "platform":
			if err := dec.Decode(&d.Platform); err != nil {
				return err
			}
		case "warmup_ns":
			var ns int64
			if err := dec.Decode(&ns); err != nil {
				return err
			}
			d.WarmupNS = time.Duration(ns)
		case "scenarios":
			d.Scenarios, err = decodeScenarios(dec)
			if err != nil {
				return err
			}
		default:
			var skip json.RawMessage
			if err := dec.Decode(&skip); err != nil {
				return err
			}
		}
	}
	_, err = dec.Token()
	return err
}

func decodeScenarios(dec *json.Decoder) ([]seriesPair, error) {
	t, err := dec.Token()
	if err != nil {
		return nil, err
	}
	if t == nil {
		return nil, nil
	}
	if d0, ok := t.(json.Delim); !ok || d0 != '{' {
		return nil, errors.New("expected scenarios object")
	}
	var pairs []seriesPair
	for dec.More() {
		t, err := dec.Token()
		if err != nil {
			return nil, err
		}
		name, ok := t.(string)
		if !ok {
			return nil, errors.New("expected scenario name")
		}
		var s series
		if err := dec.Decode(&s); err != nil {
			return nil, fmt.Errorf("scenario %q: %w", name, err)
		}
		pairs = append(pairs, seriesPair{Name: name, Series: s})
	}
	_, err = dec.Token()
	return pairs, err
}

// parseReport decodes benchmark JSON for rendering: either a harness results
// object or a standalone array of Unix-nanosecond frame timestamps written by
// the benchmark app's -out flag.
func parseReport(data []byte) (*doc, error) {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 {
		return nil, errors.New("empty input")
	}
	if trimmed[0] == '[' {
		var marks []int64
		if err := json.Unmarshal(trimmed, &marks); err != nil {
			return nil, fmt.Errorf("frame timestamps: %w", err)
		}
		if len(marks) < 2 {
			return nil, errors.New("frame timestamp array needs at least two timestamps")
		}
		if !slices.IsSorted(marks) {
			return nil, errors.New("frame timestamps out of order")
		}
		r := result{Marks: marks, Elapsed: time.Duration(marks[len(marks)-1] - marks[0]), Window: []int64{marks[0], marks[len(marks)-1]}}
		r.Metrics = frameMetrics(&r)
		return &doc{Platform: "frame timestamp array", Scenarios: []seriesPair{{Name: "frames", Series: series{Runs: []result{r}, Medians: r.Metrics}}}}, nil
	}
	var d doc
	if err := json.Unmarshal(trimmed, &d); err != nil {
		return nil, err
	}
	if len(d.Scenarios) == 0 {
		return nil, errors.New("no scenarios in results")
	}
	for _, sp := range d.Scenarios {
		if len(sp.Series.Runs) == 0 {
			return nil, fmt.Errorf("scenario %q has no runs", sp.Name)
		}
	}
	return &d, nil
}

// intervals returns frame gaps in nanoseconds, restricted to the window when
// one is present (matching the frameStats rule).
func intervals(r *result) []int64 {
	var stamps []int64
	for _, t := range r.Marks {
		if len(r.Window) == 2 && (t < r.Window[0] || t >= r.Window[1]) {
			continue
		}
		stamps = append(stamps, t)
	}
	var out []int64
	for i := 1; i < len(stamps); i++ {
		out = append(out, stamps[i]-stamps[i-1])
	}
	return out
}

// nearestRank matches the frameStats p99 rule: sorted gaps indexed by
// (p*n-1)/100.
func nearestRank(sorted []int64, p int) *float64 {
	if len(sorted) == 0 {
		return nil
	}
	v := float64(sorted[(p*len(sorted)-1)/100]) / 1e6
	return &v
}

// frameMetrics derives frame statistics for standalone arrays, which carry no
// metrics object of their own.
func frameMetrics(r *result) metrics {
	m := metrics{"frames": new(float64(len(r.Marks)))}
	if r.Elapsed > 0 {
		m["fps"] = new(float64(len(r.Marks)) / r.Elapsed.Seconds())
	}
	g := intervals(r)
	slices.Sort(g)
	m["p50_ms"] = nearestRank(g, 50)
	m["p95_ms"] = nearestRank(g, 95)
	m["p99_ms"] = nearestRank(g, 99)
	return m
}

func formatMetric(name string, v *float64) string {
	if v == nil || math.IsNaN(*v) {
		return "—"
	}
	switch {
	case name == "frames":
		return strconv.FormatFloat(*v, 'f', 0, 64)
	case strings.HasSuffix(name, "_bytes"):
		return fmt.Sprintf("%.1f MiB (%s B)", *v/(1<<20), strconv.FormatFloat(*v, 'f', 0, 64))
	case strings.HasPrefix(name, "bytes_"):
		return strconv.FormatFloat(*v, 'f', 0, 64) + " B"
	case strings.HasPrefix(name, "esc_"), name == "writes_total":
		return strconv.FormatFloat(*v, 'f', 0, 64)
	case strings.HasSuffix(name, "_ms"):
		return strconv.FormatFloat(*v, 'f', 2, 64) + " ms"
	case strings.HasSuffix(name, "_pct"):
		return strconv.FormatFloat(*v, 'f', 1, 64) + " %"
	default:
		return strconv.FormatFloat(*v, 'g', 4, 64)
	}
}

var metricOrder = []string{"ready_ms", "cpu_pct", "frames", "fps", "p50_ms", "p95_ms", "p99_ms", "sampled_peak_rss_bytes", "sampled_peak_footprint_bytes", "lifetime_peak_rss_bytes",
	"bytes_total", "bytes_per_frame_median", "bytes_per_frame_p99", "writes_total", "writes_per_frame_median",
	"esc_cursor", "esc_sgr", "esc_erase", "esc_other", "esc_printable"}

func metricKeys(sets ...metrics) []string {
	var present []string
	for _, m := range sets {
		present = append(present, slices.Sorted(maps.Keys(m))...)
	}
	keys := []string{}
	for _, k := range metricOrder {
		if slices.Contains(present, k) {
			keys = append(keys, k)
		}
	}
	for _, k := range slices.Sorted(slices.Values(present)) {
		if !slices.Contains(keys, k) {
			keys = append(keys, k)
		}
	}
	return keys
}

type kv struct {
	Key   string
	Value string
}

func summarize(m metrics, keys []string) []kv {
	out := make([]kv, 0, len(keys))
	for _, k := range keys {
		out = append(out, kv{Key: k, Value: formatMetric(k, m[k])})
	}
	return out
}

const (
	chartW    = 760
	chartH    = 190
	chartLeft = 52
	chartTop  = 14
)

func chartSVG(marks []int64, window []int64) template.HTML {
	if len(window) != 2 || window[1] <= window[0] {
		return template.HTML(`<div class="muted small">No measurement window; frame chart unavailable.</div>`)
	}
	var stamps []int64
	for _, t := range marks {
		if t >= window[0] && t < window[1] {
			stamps = append(stamps, t)
		}
	}
	if len(stamps) < 2 {
		return template.HTML(fmt.Sprintf(`<div class="muted small">Only %d frames inside the measurement window; nothing to chart.</div>`, len(stamps)))
	}
	gaps := make([]int64, 0, len(stamps)-1)
	for i := 1; i < len(stamps); i++ {
		gaps = append(gaps, stamps[i]-stamps[i-1])
	}
	sorted := slices.Clone(gaps)
	slices.Sort(sorted)
	med := sorted[(50*len(sorted)-1)/100]
	p99 := sorted[(99*len(sorted)-1)/100]
	span := window[1] - window[0]
	ceil := max(p99*3/2, med*4, 1)
	plotW := float64(chartW - chartLeft - 14)
	plotH := float64(chartH - chartTop - 32)
	y := func(g int64) float64 { return chartTop + plotH*(1-float64(min(g, ceil))/float64(ceil)) }
	x := func(t int64) float64 { return float64(chartLeft) + plotW*float64(t-window[0])/float64(span) }
	var b strings.Builder
	fmt.Fprintf(&b, `<svg viewBox="0 0 %d %d" role="img" aria-label="Frame interval chart">`, chartW, chartH)
	fmt.Fprintf(&b, `<line x1="%d" x2="%d" y1="%.1f" y2="%.1f" stroke="#30363d"/>`, chartLeft, chartW-14, chartTop+plotH, chartTop+plotH)
	guide := func(v int64, color, label string) {
		fmt.Fprintf(&b, `<line x1="%d" x2="%d" y1="%.1f" y2="%.1f" stroke="%s" stroke-dasharray="4 3"/>`, chartLeft, chartW-14, y(v), y(v), color)
		fmt.Fprintf(&b, `<text x="%d" y="%.1f" fill="%s" font-size="10" text-anchor="end">%s %.1f ms</text>`, chartW-14, y(v)-3, color, label, float64(v)/1e6)
	}
	guide(med, "#3fb950", "p50")
	if p99 != med {
		guide(p99, "#f85149", "p99")
	}
	clipped := 0
	for i, g := range gaps {
		color := "#58a6ff"
		if g > ceil {
			color = "#f85149"
			clipped++
		}
		fmt.Fprintf(&b, `<line x1="%.1f" x2="%.1f" y1="%.1f" y2="%.1f" stroke="%s" stroke-width="1.2"><title>interval %d: %.2f ms</title></line>`,
			x(stamps[i]), x(stamps[i]), y(g), chartTop+plotH, color, i+1, float64(g)/1e6)
	}
	if clipped > 0 {
		fmt.Fprintf(&b, `<text x="%d" y="%d" fill="#f85149" font-size="10">%d interval(s) above axis max, clipped</text>`, chartLeft+4, chartTop+12, clipped)
	}
	fmt.Fprintf(&b, `<text x="%d" y="%.1f" fill="#8b949e" font-size="10" text-anchor="end">%.1f</text><text x="%d" y="%.1f" fill="#8b949e" font-size="10" text-anchor="end">0 ms</text>`,
		chartLeft-6, y(ceil)+3, float64(ceil)/1e6, chartLeft-6, chartTop+plotH+3)
	fmt.Fprintf(&b, `<text x="%d" y="%d" fill="#8b949e" font-size="10">0 s</text><text x="%d" y="%d" fill="#8b949e" font-size="10" text-anchor="end">%.1f s</text>`,
		chartLeft, chartH-6, chartW-14, chartH-6, float64(span)/1e9)
	b.WriteString(`</svg>`)
	return template.HTML(b.String())
}

type runView struct {
	Num     int
	Metrics []kv
	Meta    string
	Chart   template.HTML
	Hist    template.HTML
	// TermChart is empty unless the run carries terminal output data.
	TermChart template.HTML
	Interval  int
}

var histEdgesMS = []float64{1, 2, 4, 8, 16, 25, 33, 50, 100, 250, 500, 1000}

func histBinLabel(i int) string {
	switch {
	case i == 0:
		return fmt.Sprintf("<%g", histEdgesMS[0])
	case i == len(histEdgesMS):
		return fmt.Sprintf("≥%g", histEdgesMS[len(histEdgesMS)-1])
	default:
		return fmt.Sprintf("%g–%g", histEdgesMS[i-1], histEdgesMS[i])
	}
}

func histBin(ms float64) int {
	return sort.Search(len(histEdgesMS), func(i int) bool { return ms < histEdgesMS[i] })
}

func histogramSVG(gaps []int64) template.HTML {
	if len(gaps) == 0 {
		return template.HTML(`<div class="muted small">No frame intervals to histogram.</div>`)
	}
	sorted := slices.Clone(gaps)
	slices.Sort(sorted)
	medBin := histBin(float64(sorted[(50*len(sorted)-1)/100]) / 1e6)
	p99Bin := histBin(float64(sorted[(99*len(sorted)-1)/100]) / 1e6)
	counts := make([]int, len(histEdgesMS)+1)
	for _, g := range gaps {
		counts[histBin(float64(g)/1e6)]++
	}
	peak := max(slices.Max(counts), 1)
	const (
		w, h   = 760, 170
		left   = 40
		bottom = 36
		top    = 16
	)
	binW := float64(w-left-14) / float64(len(counts))
	plotH := float64(h - top - bottom)
	var b strings.Builder
	fmt.Fprintf(&b, `<svg viewBox="0 0 %d %d" role="img" aria-label="Frame interval histogram">`, w, h)
	fmt.Fprintf(&b, `<line x1="%d" x2="%d" y1="%.1f" y2="%.1f" stroke="#30363d"/>`, left, w-14, float64(top)+plotH, float64(top)+plotH)
	for i, c := range counts {
		if c == 0 {
			continue
		}
		bh := plotH * float64(c) / float64(peak)
		bx := float64(left) + binW*float64(i) + 2
		color := "#388bfd"
		switch i {
		case p99Bin:
			color = "#f85149"
		case medBin:
			color = "#3fb950"
		}
		fmt.Fprintf(&b, `<rect x="%.1f" y="%.1f" width="%.1f" height="%.1f" fill="%s"/>`, bx, float64(top)+plotH-bh, binW-4, bh, color)
		fmt.Fprintf(&b, `<text x="%.1f" y="%.1f" fill="#e6edf3" font-size="10" text-anchor="middle">%d</text>`, bx+(binW-4)/2, float64(top)+plotH-bh-3, c)
	}
	for i := range counts {
		fmt.Fprintf(&b, `<text x="%.1f" y="%d" fill="#8b949e" font-size="10" text-anchor="middle">%s ms</text>`, float64(left)+binW*(float64(i)+0.5), h-18, html.EscapeString(histBinLabel(i)))
	}
	fmt.Fprintf(&b, `<text x="%d" y="%d" fill="#8b949e" font-size="10" text-anchor="end">frames</text>`, left-6, top+10)
	fmt.Fprintf(&b, `<text x="%d" y="%d" fill="#8b949e" font-size="10" text-anchor="start">green = p50 bin, red = p99 bin</text>`, left, h-4)
	b.WriteString(`</svg>`)
	return template.HTML(b.String())
}

type bar struct {
	Name  string
	Label string
	Pct   float64
}

type compareRow struct {
	Metric string
	Hint   string
	Bars   []bar
}

var comparisonMetrics = []struct {
	Key, Hint string
}{
	{"fps", "higher is better"},
	{"p99_ms", "lower is better"},
	{"cpu_pct", "lower is better"},
	{"sampled_peak_footprint_bytes", "lower is better"},
}

func buildComparison(scenarios []seriesPair) []compareRow {
	var rows []compareRow
	for _, cm := range comparisonMetrics {
		var maxV float64
		for _, sp := range scenarios {
			if v := sp.Series.Medians[cm.Key]; v != nil && !math.IsNaN(*v) {
				maxV = math.Max(maxV, *v)
			}
		}
		if maxV <= 0 {
			continue
		}
		row := compareRow{Metric: cm.Key, Hint: cm.Hint}
		for _, sp := range scenarios {
			v := sp.Series.Medians[cm.Key]
			if v == nil || math.IsNaN(*v) {
				row.Bars = append(row.Bars, bar{Name: sp.Name, Label: "—"})
				continue
			}
			row.Bars = append(row.Bars, bar{Name: sp.Name, Label: formatMetric(cm.Key, v), Pct: 100 * *v / maxV})
		}
		rows = append(rows, row)
	}
	return rows
}

type scenarioView struct {
	Name        string
	RunCount    int
	Duration    string
	Medians     []kv
	RunViews    []runView
	HasWindows  bool
	SampleNotes string
	// TermHead and TermRows are empty unless a run carries terminal output data.
	TermHead []string
	TermRows [][]string
}

type column struct {
	Name    string
	Summary []string
}

type report struct {
	Binary      string
	Platform    string
	Generated   string
	SummaryKeys []string
	Columns     []column
	Compare     []compareRow
	Scenarios   []scenarioView
}

func build(d *doc) *report {
	rep := &report{Binary: d.Binary, Platform: d.Platform, Generated: time.Now().UTC().Format("2006-01-02 15:04 UTC")}
	if rep.Binary == "" {
		rep.Binary = "(frame timestamp array)"
	}
	var keySets []metrics
	for _, sp := range d.Scenarios {
		keySets = append(keySets, sp.Series.Medians)
	}
	summaryKeys := metricKeys(keySets...)
	rep.SummaryKeys = summaryKeys
	for _, sp := range d.Scenarios {
		sum := make([]string, len(summaryKeys))
		for i, k := range summaryKeys {
			sum[i] = formatMetric(k, sp.Series.Medians[k])
		}
		rep.Columns = append(rep.Columns, column{Name: sp.Name, Summary: sum})
	}
	rep.Compare = buildComparison(d.Scenarios)
	for _, sp := range d.Scenarios {
		keys := metricKeys(sp.Series.Medians)
		sv := scenarioView{Name: sp.Name, RunCount: len(sp.Series.Runs), Medians: summarize(sp.Series.Medians, keys)}
		for i := range sp.Series.Runs {
			r := &sp.Series.Runs[i]
			rv := runView{Num: i + 1, Metrics: summarize(r.Metrics, keys)}
			var meta []string
			if len(r.Window) == 2 {
				sv.HasWindows = true
				sv.Duration = fmt.Sprintf("%.1f s", float64(r.Window[1]-r.Window[0])/1e9)
				meta = append(meta, fmt.Sprintf("window %s → %s UTC",
					time.Unix(0, r.Window[0]).UTC().Format("15:04:05.000"),
					time.Unix(0, r.Window[1]).UTC().Format("15:04:05.000")))
			}
			if r.CPU > 0 {
				meta = append(meta, fmt.Sprintf("%.0f ms CPU", float64(r.CPU)/1e6))
			}
			rv.Meta = strings.Join(meta, " · ")
			rv.Interval = len(intervals(r))
			rv.Chart = chartSVG(r.Marks, r.Window)
			rv.Hist = histogramSVG(intervals(r))
			if r.Term != nil {
				rv.TermChart = bytesChartSVG(r.Term.BytesPerFrame)
			}
			sv.RunViews = append(sv.RunViews, rv)
		}
		if sv.TermRows = termTable(sp.Series.Runs); sv.TermRows != nil {
			sv.TermHead = termTableHead
		}
		if sv.HasWindows {
			sv.SampleNotes = "CPU and memory sampled every ~100 ms inside the window; frame gaps below are adjacent submissions inside it."
		}
		rep.Scenarios = append(rep.Scenarios, sv)
	}
	return rep
}

var tmpl = template.Must(template.New("report").Parse(`<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>Kite bench report</title>
<link rel="icon" href="data:,">
<style>
:root { color-scheme: dark; }
body { margin: 0; background: #0d1117; color: #e6edf3; font: 15px/1.55 -apple-system, BlinkMacSystemFont, "Segoe UI", Helvetica, Arial, sans-serif; }
main { max-width: 920px; margin: 0 auto; padding: 32px 20px 64px; }
h1 { font-size: 24px; margin: 0 0 4px; }
h2 { font-size: 19px; margin: 40px 0 8px; border-bottom: 1px solid #21262d; padding-bottom: 6px; }
h3 { font-size: 15px; margin: 24px 0 4px; color: #e6edf3; font-weight: 600; }
.meta { color: #8b949e; font-size: 13px; overflow-wrap: anywhere; }
table { border-collapse: collapse; width: 100%; margin: 12px 0; font-variant-numeric: tabular-nums; }
th, td { padding: 6px 10px; border: 1px solid #21262d; text-align: right; font-size: 14px; }
th:first-child, td:first-child { text-align: left; }
thead th { background: #161b22; color: #8b949e; font-weight: 600; }
svg { width: 100%; height: auto; background: #0d1117; border: 1px solid #21262d; border-radius: 6px; margin-top: 6px; }
.runmeta { color: #8b949e; font-size: 12.5px; margin: 2px 0 0; }
.metrics { color: #8b949e; font-size: 12.5px; margin: 0 0 4px; }
.muted { color: #8b949e; }
.small { font-size: 13px; }
.bar { display: grid; grid-template-columns: 150px 1fr 150px; gap: 10px; align-items: center; margin: 4px 0; font-size: 13px; }
.bar-name { color: #8b949e; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.bar-track { display: block; height: 14px; background: #161b22; border-radius: 4px; overflow: hidden; }
.bar-fill { display: block; height: 100%; background: #1f6feb; }
.bar-val { text-align: right; font-variant-numeric: tabular-nums; }
.hint { color: #8b949e; font-weight: 400; font-size: 12.5px; }
.howto { color: #8b949e; font-size: 13px; border-left: 3px solid #30363d; padding: 2px 0 2px 12px; margin: 16px 0 0; }
footer { margin-top: 48px; color: #8b949e; font-size: 12.5px; border-top: 1px solid #21262d; padding-top: 10px; }
</style>
</head>
<body>
<main>
<h1>Kite bench report</h1>
<p class="meta">Binary: {{.Binary}}<br>Platform: {{.Platform}} &middot; Generated {{.Generated}}</p>
<p class="howto">Each sustained run plots frame-to-frame gaps across its measurement window (blue; red where a gap exceeds the axis maximum). Histograms bucket the same gaps on a log-style scale: the green bin holds p50, the red bin holds p99. Lower frame gaps and higher fps are better; CPU is one core per 100%.</p>

<h2>Summary (medians)</h2>
<table>
<thead><tr><th>Metric</th>{{range .Columns}}<th>{{.Name}}</th>{{end}}</tr></thead>
<tbody>
{{range $i, $k := .SummaryKeys}}<tr><th>{{$k}}</th>{{range $.Columns}}<td>{{index .Summary $i}}</td>{{end}}</tr>
{{end}}</tbody>
</table>

{{if .Compare}}
<h2>Comparison</h2>
<p class="small muted">Bars are scaled to the best-scoring scenario in each row's metric (largest median value).</p>
{{range .Compare}}
<h3>{{.Metric}} <span class="hint">{{.Hint}}</span></h3>
{{range .Bars}}<div class="bar"><span class="bar-name">{{.Name}}</span><span class="bar-track"><span class="bar-fill" style="width: {{printf "%.1f" .Pct}}%"></span></span><span class="bar-val">{{.Label}}</span></div>
{{end}}{{end}}
{{end}}

{{range .Scenarios}}
<h2>{{.Name}}</h2>
<p class="small muted">{{.RunCount}} run(s){{if .Duration}} &middot; measurement window ≈ {{.Duration}}{{end}}</p>
{{if .Medians}}<p class="metrics">Medians: {{range $i, $m := .Medians}}{{if $i}} &middot; {{end}}{{$m.Key}} {{$m.Value}}{{end}}</p>{{end}}
{{if .SampleNotes}}<p class="runmeta">{{.SampleNotes}}</p>{{end}}
{{if .TermRows}}<table>
<thead><tr>{{range .TermHead}}<th>{{.}}</th>{{end}}</tr></thead>
<tbody>
{{range .TermRows}}<tr>{{range .}}<td>{{.}}</td>{{end}}</tr>
{{end}}</tbody>
</table>
<p class="runmeta">Terminal output inside the measurement window; escape columns count sequences, printable counts grapheme clusters.</p>{{end}}
{{range .RunViews}}
<h3>Run {{.Num}} <span class="muted">— {{.Interval}} frame intervals</span></h3>
{{if .Meta}}<p class="runmeta">{{.Meta}}</p>{{end}}
<p class="metrics">{{range $i, $m := .Metrics}}{{if $i}} &middot; {{end}}{{$m.Key}} {{$m.Value}}{{end}}</p>
{{.Chart}}
{{.Hist}}
{{.TermChart}}
{{end}}
{{end}}
<footer>Generated by examples/bench/harness. 100% CPU is one core; sampled memory peaks can miss brief spikes; frame marks are submissions, not display scanouts.</footer>
</main>
</body>
</html>
`))

func renderHTML(w io.Writer, d *doc) error {
	return tmpl.Execute(w, build(d))
}
