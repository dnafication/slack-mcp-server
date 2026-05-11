// Package tracker records Slack API calls to a JSONL file for later analysis.
// Enabled when SLACK_MCP_METRICS=1. All functions are safe to call regardless
// of whether tracking is enabled — they become no-ops when disabled.
package tracker

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// Entry is a single Slack API call record written to the JSONL file.
type Entry struct {
	Ts         string `json:"ts"`
	Command    string `json:"command"`
	Endpoint   string `json:"endpoint"`
	Source     string `json:"source"` // "sdk" or "edge"
	DurationMs int64  `json:"duration_ms"`
	Success    bool   `json:"success"`
}

var (
	mu      sync.Mutex
	file    *os.File
	command string
	enabled bool
)

// Init initialises the tracker. cmd should be os.Args[1:] joined with spaces.
// No-op if SLACK_MCP_METRICS != "1".
func Init(cmd string) {
	if os.Getenv("SLACK_MCP_METRICS") != "1" {
		return
	}
	enabled = true
	command = cmd

	path := MetricsPath()
	var err error
	file, err = os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		fmt.Fprintf(os.Stderr, "tracker: could not open %s: %v\n", path, err)
		enabled = false
	}
}

// Record appends one API call entry to the JSONL file.
// No-op when tracking is disabled.
func Record(endpoint, source string, duration time.Duration, err error) {
	if !enabled || file == nil {
		return
	}
	e := Entry{
		Ts:         time.Now().UTC().Format(time.RFC3339),
		Command:    command,
		Endpoint:   endpoint,
		Source:     source,
		DurationMs: duration.Milliseconds(),
		Success:    err == nil,
	}
	b, _ := json.Marshal(e)

	mu.Lock()
	defer mu.Unlock()
	_, _ = file.Write(b)
	_, _ = file.Write([]byte("\n"))
}

// Close flushes and closes the JSONL file.
func Close() {
	mu.Lock()
	defer mu.Unlock()
	if file != nil {
		_ = file.Close()
		file = nil
	}
}

// MetricsPath returns the canonical path to the JSONL metrics file.
func MetricsPath() string {
	cacheDir, err := os.UserCacheDir()
	if err != nil {
		cacheDir = "."
	}
	dir := filepath.Join(cacheDir, "slack-mcp-server")
	_ = os.MkdirAll(dir, 0755)
	return filepath.Join(dir, "api-calls.jsonl")
}

// Enabled reports whether metrics collection is active.
func Enabled() bool { return enabled }
