package tracker

import (
	"bufio"
	"encoding/json"
	"fmt"
	"html/template"
	"os"
	"sort"
	"strings"
	"time"
)

const reportTemplate = `<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="UTF-8">
<meta name="viewport" content="width=device-width, initial-scale=1.0">
<title>Slack API Metrics Report</title>
<style>
  * { box-sizing: border-box; margin: 0; padding: 0; }
  body { font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", sans-serif; background: #f5f5f5; color: #333; }
  .header { background: #4a154b; color: white; padding: 24px 32px; }
  .header h1 { font-size: 24px; font-weight: 600; }
  .header .meta { font-size: 13px; opacity: 0.75; margin-top: 6px; }
  .container { max-width: 1100px; margin: 0 auto; padding: 32px 24px; }
  .cards { display: grid; grid-template-columns: repeat(auto-fit, minmax(180px, 1fr)); gap: 16px; margin-bottom: 32px; }
  .card { background: white; border-radius: 8px; padding: 20px; box-shadow: 0 1px 3px rgba(0,0,0,0.08); }
  .card .value { font-size: 32px; font-weight: 700; color: #4a154b; }
  .card .label { font-size: 13px; color: #666; margin-top: 4px; }
  .section { background: white; border-radius: 8px; padding: 24px; box-shadow: 0 1px 3px rgba(0,0,0,0.08); margin-bottom: 24px; }
  .section h2 { font-size: 16px; font-weight: 600; margin-bottom: 16px; color: #1a1a1a; border-bottom: 1px solid #eee; padding-bottom: 10px; }
  table { width: 100%; border-collapse: collapse; font-size: 14px; }
  th { text-align: left; padding: 8px 12px; font-weight: 600; color: #555; font-size: 12px; text-transform: uppercase; letter-spacing: 0.5px; border-bottom: 2px solid #eee; }
  td { padding: 8px 12px; border-bottom: 1px solid #f0f0f0; }
  tr:last-child td { border-bottom: none; }
  tr:hover td { background: #fafafa; }
  .badge { display: inline-block; padding: 2px 8px; border-radius: 12px; font-size: 11px; font-weight: 600; }
  .badge-sdk { background: #e8f4fd; color: #0070c9; }
  .badge-edge { background: #fef3e2; color: #d97706; }
  .badge-mixed { background: #f0fdf4; color: #16a34a; }
  .bar { height: 8px; background: #4a154b; border-radius: 4px; min-width: 2px; }
  .bar-cell { width: 120px; }
  .success { color: #16a34a; }
  .error { color: #dc2626; }
  canvas { width: 100% !important; height: 200px !important; }
  .no-data { color: #999; font-size: 14px; text-align: center; padding: 24px; }
  .cmd-detail { font-family: "SF Mono", "Fira Code", monospace; font-size: 12px; background: #f5f5f5; padding: 2px 6px; border-radius: 4px; }
</style>
</head>
<body>
<div class="header">
  <h1>⚡ Slack API Metrics Report</h1>
  <div class="meta">Generated {{.GeneratedAt}} · Data range: {{.DataRange}} · File: {{.FilePath}}</div>
</div>
<div class="container">

  <div class="cards">
    <div class="card"><div class="value">{{.TotalCalls}}</div><div class="label">Total API Calls</div></div>
    <div class="card"><div class="value">{{.UniqueEndpoints}}</div><div class="label">Unique Endpoints</div></div>
    <div class="card"><div class="value">{{.UniqueCommands}}</div><div class="label">Commands Run</div></div>
    <div class="card"><div class="value">{{.AvgDurationMs}}ms</div><div class="label">Avg Duration</div></div>
    <div class="card"><div class="value">{{.ErrorRate}}%</div><div class="label">Error Rate</div></div>
  </div>

  <div class="section">
    <h2>📊 Timeline — Calls Per Day</h2>
    {{if .TimelineLabels}}
    <canvas id="timeline"></canvas>
    <script>
    (function() {
      var labels = {{.TimelineLabelsJSON}};
      var data = {{.TimelineDataJSON}};
      var canvas = document.getElementById('timeline');
      var ctx = canvas.getContext('2d');
      canvas.width = canvas.offsetWidth * window.devicePixelRatio;
      canvas.height = 200 * window.devicePixelRatio;
      ctx.scale(window.devicePixelRatio, window.devicePixelRatio);
      var w = canvas.offsetWidth, h = 200;
      var maxVal = Math.max.apply(null, data) || 1;
      var pad = { top: 20, right: 20, bottom: 40, left: 40 };
      var chartW = w - pad.left - pad.right;
      var chartH = h - pad.top - pad.bottom;
      var barW = Math.max(4, Math.floor(chartW / data.length) - 4);
      var gap = Math.floor(chartW / data.length);
      ctx.fillStyle = '#f9f9f9';
      ctx.fillRect(0, 0, w, h);
      // grid lines
      ctx.strokeStyle = '#eee'; ctx.lineWidth = 1;
      for (var i = 0; i <= 4; i++) {
        var y = pad.top + chartH - (chartH / 4 * i);
        ctx.beginPath(); ctx.moveTo(pad.left, y); ctx.lineTo(w - pad.right, y); ctx.stroke();
        ctx.fillStyle = '#aaa'; ctx.font = '11px sans-serif'; ctx.textAlign = 'right';
        ctx.fillText(Math.round(maxVal / 4 * i), pad.left - 4, y + 4);
      }
      // bars
      for (var j = 0; j < data.length; j++) {
        var bh = Math.round((data[j] / maxVal) * chartH);
        var bx = pad.left + j * gap + (gap - barW) / 2;
        var by = pad.top + chartH - bh;
        ctx.fillStyle = '#4a154b';
        ctx.fillRect(bx, by, barW, bh);
        // label
        ctx.fillStyle = '#666'; ctx.font = '10px sans-serif'; ctx.textAlign = 'center';
        var lbl = labels[j];
        if (lbl.length > 5) lbl = lbl.slice(5); // strip year, show MM-DD
        ctx.fillText(lbl, bx + barW / 2, pad.top + chartH + 14);
        // value on top
        if (data[j] > 0) {
          ctx.fillStyle = '#4a154b'; ctx.font = '10px sans-serif';
          ctx.fillText(data[j], bx + barW / 2, by - 4);
        }
      }
    })();
    </script>
    {{else}}<div class="no-data">No timeline data available.</div>{{end}}
  </div>

  <div class="section">
    <h2>🔗 Top Endpoints</h2>
    {{if .Endpoints}}
    <table>
      <thead><tr><th>Endpoint</th><th>Source</th><th>Calls</th><th>Avg Duration</th><th>Errors</th><th style="width:120px"></th></tr></thead>
      <tbody>
      {{range .Endpoints}}
      <tr>
        <td><strong>{{.Endpoint}}</strong></td>
        <td><span class="badge badge-{{.Source}}">{{.Source}}</span></td>
        <td>{{.Count}}</td>
        <td>{{.AvgMs}}ms</td>
        <td class="{{if gt .Errors 0}}error{{else}}success{{end}}">{{.Errors}}</td>
        <td class="bar-cell"><div class="bar" style="width:{{.BarPct}}%"></div></td>
      </tr>
      {{end}}
      </tbody>
    </table>
    {{else}}<div class="no-data">No endpoint data.</div>{{end}}
  </div>

  <div class="section">
    <h2>💻 By Command</h2>
    {{if .Commands}}
    <table>
      <thead><tr><th>Command</th><th>Runs</th><th>Total Calls</th><th>Calls/Run</th><th>Endpoints Hit</th></tr></thead>
      <tbody>
      {{range .Commands}}
      <tr>
        <td><span class="cmd-detail">slack-cli {{.Command}}</span></td>
        <td>{{.Runs}}</td>
        <td>{{.TotalCalls}}</td>
        <td>{{.CallsPerRun}}</td>
        <td>{{.EndpointList}}</td>
      </tr>
      {{end}}
      </tbody>
    </table>
    {{else}}<div class="no-data">No command data.</div>{{end}}
  </div>

</div>
</body>
</html>`

// reportData holds all computed values for the HTML template.
type reportData struct {
	GeneratedAt        string
	DataRange          string
	FilePath           string
	TotalCalls         int
	UniqueEndpoints    int
	UniqueCommands     int
	AvgDurationMs      int64
	ErrorRate          string
	TimelineLabels     []string
	TimelineLabelsJSON template.JS
	TimelineDataJSON   template.JS
	Endpoints          []endpointRow
	Commands           []commandRow
}

type endpointRow struct {
	Endpoint string
	Source   string
	Count    int
	AvgMs    int64
	Errors   int
	BarPct   int
}

type commandRow struct {
	Command      string
	Runs         int
	TotalCalls   int
	CallsPerRun  string
	EndpointList string
}

// LoadEntries reads and returns all JSONL entries from path, optionally
// filtering to those at or after 'since' (zero value = no filter).
func LoadEntries(path string, since time.Time) ([]Entry, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	var entries []Entry
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		var e Entry
		if err := json.Unmarshal([]byte(line), &e); err != nil {
			continue // skip malformed lines
		}
		if !since.IsZero() {
			t, err := time.Parse(time.RFC3339, e.Ts)
			if err != nil || t.Before(since) {
				continue
			}
		}
		entries = append(entries, e)
	}
	return entries, scanner.Err()
}

// GenerateReport reads entries from path, applies the since filter, and writes
// a self-contained HTML report to outputPath.
func GenerateReport(path string, since time.Time, outputPath string) error {
	entries, err := LoadEntries(path, since)
	if err != nil {
		return fmt.Errorf("reading metrics: %w", err)
	}

	data := buildReportData(entries, since, path)

	tmpl, err := template.New("report").Parse(reportTemplate)
	if err != nil {
		return fmt.Errorf("parsing template: %w", err)
	}

	out, err := os.Create(outputPath)
	if err != nil {
		return fmt.Errorf("creating output: %w", err)
	}
	defer out.Close()

	return tmpl.Execute(out, data)
}

func buildReportData(entries []Entry, since time.Time, filePath string) reportData {
	if len(entries) == 0 {
		return reportData{
			GeneratedAt: time.Now().Format("2006-01-02 15:04:05"),
			DataRange:   "no data",
			FilePath:    filePath,
		}
	}

	// Aggregate by endpoint
	type epKey struct{ endpoint, source string }
	epStats := make(map[epKey]*struct {
		count   int
		totalMs int64
		errors  int
	})
	// Aggregate by command
	type cmdRun struct {
		endpoints map[string]struct{}
	}
	cmdStats := make(map[string]*struct {
		runs      map[string]struct{} // unique run IDs — we use ts+command combo per invocation
		calls     int
		endpoints map[string]struct{}
	})
	// Timeline: calls per day
	dayCount := make(map[string]int)

	var earliest, latest time.Time
	var totalMs int64
	var totalErrors int

	for i := range entries {
		e := &entries[i]
		t, err := time.Parse(time.RFC3339, e.Ts)
		if err != nil {
			continue
		}

		if earliest.IsZero() || t.Before(earliest) {
			earliest = t
		}
		if latest.IsZero() || t.After(latest) {
			latest = t
		}

		// endpoint stats
		key := epKey{e.Endpoint, e.Source}
		if epStats[key] == nil {
			epStats[key] = &struct {
				count   int
				totalMs int64
				errors  int
			}{}
		}
		epStats[key].count++
		epStats[key].totalMs += e.DurationMs
		if !e.Success {
			epStats[key].errors++
			totalErrors++
		}
		totalMs += e.DurationMs

		// command stats
		cmd := e.Command
		if cmdStats[cmd] == nil {
			cmdStats[cmd] = &struct {
				runs      map[string]struct{}
				calls     int
				endpoints map[string]struct{}
			}{
				runs:      make(map[string]struct{}),
				endpoints: make(map[string]struct{}),
			}
		}
		// approximate "runs" by day+command combination (good enough heuristic)
		runKey := t.Format("2006-01-02") + "|" + cmd
		cmdStats[cmd].runs[runKey] = struct{}{}
		cmdStats[cmd].calls++
		cmdStats[cmd].endpoints[e.Endpoint] = struct{}{}

		// timeline
		day := t.Format("2006-01-02")
		dayCount[day]++
	}

	n := len(entries)
	var avgMs int64
	if n > 0 {
		avgMs = totalMs / int64(n)
	}
	errRate := "0.0"
	if n > 0 {
		errRate = fmt.Sprintf("%.1f", float64(totalErrors)/float64(n)*100)
	}

	// Data range string
	dataRange := "all time"
	if !since.IsZero() {
		dataRange = fmt.Sprintf("since %s", since.Format("2006-01-02"))
	}
	if !earliest.IsZero() {
		dataRange += fmt.Sprintf(" (%s → %s)", earliest.Format("2006-01-02"), latest.Format("2006-01-02"))
	}

	// Build endpoint rows sorted by count desc
	var epRows []endpointRow
	maxCount := 0
	for k, v := range epStats {
		if v.count > maxCount {
			maxCount = v.count
		}
		avg := int64(0)
		if v.count > 0 {
			avg = v.totalMs / int64(v.count)
		}
		src := k.source
		if src == "" {
			src = "sdk"
		}
		epRows = append(epRows, endpointRow{
			Endpoint: k.endpoint,
			Source:   src,
			Count:    v.count,
			AvgMs:    avg,
			Errors:   v.errors,
		})
	}
	sort.Slice(epRows, func(i, j int) bool { return epRows[i].Count > epRows[j].Count })
	for i := range epRows {
		if maxCount > 0 {
			epRows[i].BarPct = epRows[i].Count * 100 / maxCount
		}
	}

	// Build command rows sorted by total calls desc
	var cmdRows []commandRow
	for cmd, v := range cmdStats {
		runs := len(v.runs)
		cpr := "0"
		if runs > 0 {
			cpr = fmt.Sprintf("%.1f", float64(v.calls)/float64(runs))
		}
		var eps []string
		for ep := range v.endpoints {
			eps = append(eps, ep)
		}
		sort.Strings(eps)
		cmdRows = append(cmdRows, commandRow{
			Command:      cmd,
			Runs:         runs,
			TotalCalls:   v.calls,
			CallsPerRun:  cpr,
			EndpointList: strings.Join(eps, ", "),
		})
	}
	sort.Slice(cmdRows, func(i, j int) bool { return cmdRows[i].TotalCalls > cmdRows[j].TotalCalls })

	// Build timeline: fill every day in range
	var days []string
	if !earliest.IsZero() {
		cur := earliest.Truncate(24 * time.Hour)
		end := latest.Truncate(24 * time.Hour)
		for !cur.After(end) {
			days = append(days, cur.Format("2006-01-02"))
			cur = cur.Add(24 * time.Hour)
		}
	}
	var timelineData []int
	for _, d := range days {
		timelineData = append(timelineData, dayCount[d])
	}

	// Build JSON arrays for template
	labelsJSON := toJSONArray(days)
	dataJSON := toIntJSONArray(timelineData)

	// Unique counts
	uniqueEndpoints := len(epStats)
	uniqueCommands := len(cmdStats)

	return reportData{
		GeneratedAt:        time.Now().Format("2006-01-02 15:04:05"),
		DataRange:          dataRange,
		FilePath:           filePath,
		TotalCalls:         n,
		UniqueEndpoints:    uniqueEndpoints,
		UniqueCommands:     uniqueCommands,
		AvgDurationMs:      avgMs,
		ErrorRate:          errRate,
		TimelineLabels:     days,
		TimelineLabelsJSON: template.JS(labelsJSON),
		TimelineDataJSON:   template.JS(dataJSON),
		Endpoints:          epRows,
		Commands:           cmdRows,
	}
}

func toJSONArray(ss []string) string {
	b, _ := json.Marshal(ss)
	return string(b)
}

func toIntJSONArray(ii []int) string {
	b, _ := json.Marshal(ii)
	return string(b)
}
