package main

import (
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"batteye/model"
	"batteye/tui"
)

// ---------------------------------------------------------------------------
// parseConfig tests
// ---------------------------------------------------------------------------

func TestParseConfig_DefaultLive(t *testing.T) {
	cfg, err := parseConfig([]string{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.Command != CommandLive {
		t.Errorf("expected command %q, got %q", CommandLive, cfg.Command)
	}
	if cfg.Interval != 3*time.Second {
		t.Errorf("expected interval 3s, got %v", cfg.Interval)
	}
}

func TestParseConfig_Daemon(t *testing.T) {
	cfg, err := parseConfig([]string{"--daemon"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.Command != CommandDaemon {
		t.Errorf("expected command %q, got %q", CommandDaemon, cfg.Command)
	}
	if cfg.Interval != 30*time.Second {
		t.Errorf("expected interval 30s, got %v", cfg.Interval)
	}
}

func TestParseConfig_DaemonShortFlag(t *testing.T) {
	cfg, err := parseConfig([]string{"-d"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.Command != CommandDaemon {
		t.Errorf("expected command %q, got %q", CommandDaemon, cfg.Command)
	}
}

func TestParseConfig_CustomInterval(t *testing.T) {
	cfg, err := parseConfig([]string{"--interval", "5s"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.Interval != 5*time.Second {
		t.Errorf("expected interval 5s, got %v", cfg.Interval)
	}
}

func TestParseConfig_ShortInterval(t *testing.T) {
	cfg, err := parseConfig([]string{"-i", "10s"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.Interval != 10*time.Second {
		t.Errorf("expected interval 10s, got %v", cfg.Interval)
	}
}

func TestParseConfig_CustomDB(t *testing.T) {
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "test.db")
	cfg, err := parseConfig([]string{"--db", dbPath})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.DBPath != dbPath {
		t.Errorf("expected db path %q, got %q", dbPath, cfg.DBPath)
	}
}

func TestParseConfig_InvalidInterval(t *testing.T) {
	_, err := parseConfig([]string{"--interval", "notaduration"})
	if err == nil {
		t.Fatal("expected error for invalid interval")
	}
}

func TestParseConfig_ReportWindow(t *testing.T) {
	cfg, err := parseConfig([]string{"report", "--window", "7d"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.Command != CommandReport {
		t.Errorf("expected command %q, got %q", CommandReport, cfg.Command)
	}
	if cfg.Report.RangeKind != model.ReportRangeWindow {
		t.Errorf("expected range kind %q, got %q", model.ReportRangeWindow, cfg.Report.RangeKind)
	}
	if cfg.Report.Window != model.ReportWindow7D {
		t.Errorf("expected window %q, got %q", model.ReportWindow7D, cfg.Report.Window)
	}
}

func TestParseConfig_ReportDefault24h(t *testing.T) {
	cfg, err := parseConfig([]string{"report"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.Report.Window != model.ReportWindow24H {
		t.Errorf("expected default window 24h, got %q", cfg.Report.Window)
	}
}

func TestParseConfig_ReportAbsolute(t *testing.T) {
	from := "2024-01-15T00:00:00Z"
	to := "2024-01-16T00:00:00Z"
	cfg, err := parseConfig([]string{"report", "--from", from, "--to", to})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.Report.RangeKind != model.ReportRangeAbsolute {
		t.Errorf("expected range kind %q, got %q", model.ReportRangeAbsolute, cfg.Report.RangeKind)
	}
	expectedFrom, _ := time.Parse(time.RFC3339, from)
	expectedTo, _ := time.Parse(time.RFC3339, to)
	if !cfg.Report.From.Equal(expectedFrom) {
		t.Errorf("expected from %v, got %v", expectedFrom, cfg.Report.From)
	}
	if !cfg.Report.To.Equal(expectedTo) {
		t.Errorf("expected to %v, got %v", expectedTo, cfg.Report.To)
	}
}

func TestParseConfig_ReportInvalidWindow(t *testing.T) {
	_, err := parseConfig([]string{"report", "--window", "30d"})
	if err == nil {
		t.Fatal("expected error for invalid window")
	}
}

func TestParseConfig_ReportInvalidFrom(t *testing.T) {
	_, err := parseConfig([]string{"report", "--from", "bad", "--to", "2024-01-16T00:00:00Z"})
	if err == nil {
		t.Fatal("expected error for invalid --from time")
	}
}

func TestParseConfig_ReportInvalidTo(t *testing.T) {
	_, err := parseConfig([]string{"report", "--from", "2024-01-15T00:00:00Z", "--to", "bad"})
	if err == nil {
		t.Fatal("expected error for invalid --to time")
	}
}

// ---------------------------------------------------------------------------
// expandDBPath tests
// ---------------------------------------------------------------------------

func TestExpandDBPath_Tilde(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil {
		t.Skipf("cannot get home dir: %v", err)
	}

	path, err := expandDBPath("~/.batteye/test.db")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	expected := filepath.Join(home, ".batteye", "test.db")
	if path != expected {
		t.Errorf("expected %q, got %q", expected, path)
	}
}

func TestExpandDBPath_Absolute(t *testing.T) {
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "sub", "test.db")
	path, err := expandDBPath(dbPath)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if path != dbPath {
		t.Errorf("expected %q, got %q", dbPath, path)
	}
	// The parent directory should have been created.
	dir := filepath.Dir(path)
	info, err := os.Stat(dir)
	if err != nil {
		t.Fatalf("directory not created: %v", err)
	}
	if !info.IsDir() {
		t.Errorf("expected directory at %q", dir)
	}
}

// ---------------------------------------------------------------------------
// formatReport tests
// ---------------------------------------------------------------------------

func TestFormatReport_Basic(t *testing.T) {
	resp := model.ReportResponse{
		GeneratedAt:  time.Date(2024, 1, 15, 10, 30, 0, 0, time.UTC),
		Window:       model.ReportWindow24H,
		TotalSamples: 2880,
		DrainSeries: []model.DrainPoint{
			{Watts: 3.2},
			{Watts: 15.4},
			{Watts: 7.8},
		},
		TopApps: []model.AppEnergyPoint{
			{AppName: "Chrome", AvgWatts: 3.40, TotalWh: 81.6},
			{AppName: "Slack", AvgWatts: 0.90, TotalWh: 21.6},
		},
		HealthTrend: []model.HealthTrendPoint{
			{CycleCount: 150, HealthPct: 98.5},
			{CycleCount: 200, HealthPct: 97.2},
		},
	}

	output := formatReport(resp)

	checks := []string{
		"batteye Report (24h)",
		"Generated: 2024-01-15 10:30:00",
		"Samples: 2880",
		"Drain History",
		"Min: 3.2W",
		"Max: 15.4W",
		"Top Energy Consumers",
		"Chrome",
		"Slack",
		"Battery Health Trend",
		"150",
		"98.5%",
		"200",
		"97.2%",
	}

	for _, want := range checks {
		if !strings.Contains(output, want) {
			t.Errorf("output missing %q:\n%s", want, output)
		}
	}
}

func TestFormatReport_EmptySections(t *testing.T) {
	resp := model.ReportResponse{
		GeneratedAt:  time.Date(2024, 1, 15, 10, 30, 0, 0, time.UTC),
		Window:       model.ReportWindow24H,
		TotalSamples: 0,
	}

	output := formatReport(resp)

	if !strings.Contains(output, "batteye Report (24h)") {
		t.Errorf("expected header in output:\n%s", output)
	}
	if strings.Contains(output, "Drain History") {
		t.Errorf("unexpected Drain History section for empty data:\n%s", output)
	}
}

func TestFormatReport_CustomWindow(t *testing.T) {
	resp := model.ReportResponse{
		GeneratedAt:  time.Now(),
		TotalSamples: 0,
	}

	output := formatReport(resp)

	if !strings.Contains(output, "batteye Report (custom)") {
		t.Errorf("expected custom window label:\n%s", output)
	}
}

func TestFormatReport_DrainAvgCalculation(t *testing.T) {
	resp := model.ReportResponse{
		GeneratedAt:  time.Now(),
		Window:       model.ReportWindow24H,
		TotalSamples: 4,
		DrainSeries: []model.DrainPoint{
			{Watts: 4.0},
			{Watts: 8.0},
			{Watts: 12.0},
			{Watts: 16.0},
		},
	}

	output := formatReport(resp)

	// Avg should be 10.0.
	if !strings.Contains(output, "Avg: 10.0W") {
		t.Errorf("expected Avg: 10.0W in output:\n%s", output)
	}
	if !strings.Contains(output, "Min: 4.0W") {
		t.Errorf("expected Min: 4.0W in output:\n%s", output)
	}
	if !strings.Contains(output, "Max: 16.0W") {
		t.Errorf("expected Max: 16.0W in output:\n%s", output)
	}
}

// ---------------------------------------------------------------------------
// truncate tests
// ---------------------------------------------------------------------------

func TestTruncate(t *testing.T) {
	tests := []struct {
		input  string
		maxLen int
		want   string
	}{
		{"short", 10, "short"},
		{"exactly10.", 10, "exactly10."},
		{"this is way too long", 10, "this is w."},
		{"", 5, ""},
	}
	for _, tt := range tests {
		got := truncate(tt.input, tt.maxLen)
		if got != tt.want {
			t.Errorf("truncate(%q, %d) = %q, want %q", tt.input, tt.maxLen, got, tt.want)
		}
	}
}

// ---------------------------------------------------------------------------
// HandleRuntimeCommand tests
// ---------------------------------------------------------------------------

func TestHandleRuntimeCommand_UnsupportedInDaemon(t *testing.T) {
	rt := &runtime_{activeCmd: CommandDaemon}
	err := rt.HandleRuntimeCommand(nil, tui.RuntimeCommandToggleDaemon)
	if err != ErrRuntimeCommandUnsupported {
		t.Errorf("expected ErrRuntimeCommandUnsupported, got %v", err)
	}
}

func TestHandleRuntimeCommand_UnsupportedInReport(t *testing.T) {
	rt := &runtime_{activeCmd: CommandReport}
	err := rt.HandleRuntimeCommand(nil, tui.RuntimeCommandSwitchReport)
	if err != ErrRuntimeCommandUnsupported {
		t.Errorf("expected ErrRuntimeCommandUnsupported, got %v", err)
	}
}

func TestHandleRuntimeCommand_SwitchReportUnsupportedInLive(t *testing.T) {
	rt := &runtime_{activeCmd: CommandLive}
	err := rt.HandleRuntimeCommand(nil, tui.RuntimeCommandSwitchReport)
	if err != ErrRuntimeCommandUnsupported {
		t.Errorf("expected ErrRuntimeCommandUnsupported, got %v", err)
	}
}

func TestHandleRuntimeCommand_ToggleDaemonInLive(t *testing.T) {
	rt := &runtime_{activeCmd: CommandLive}
	err := rt.HandleRuntimeCommand(nil, tui.RuntimeCommandToggleDaemon)
	if err != nil {
		t.Errorf("expected nil, got %v", err)
	}
}

func TestHandleRuntimeCommand_ToggleDaemonTwice(t *testing.T) {
	rt := &runtime_{activeCmd: CommandLive}

	// First toggle: enable.
	if err := rt.HandleRuntimeCommand(nil, tui.RuntimeCommandToggleDaemon); err != nil {
		t.Fatalf("first toggle: %v", err)
	}
	rt.mu.Lock()
	if !rt.daemonOn {
		t.Error("expected daemonOn=true after first toggle")
	}
	rt.mu.Unlock()

	// Second toggle: disable.
	if err := rt.HandleRuntimeCommand(nil, tui.RuntimeCommandToggleDaemon); err != nil {
		t.Fatalf("second toggle: %v", err)
	}
	rt.mu.Lock()
	if rt.daemonOn {
		t.Error("expected daemonOn=false after second toggle")
	}
	rt.mu.Unlock()
}

// ---------------------------------------------------------------------------
// Ensure formatReport doesn't panic with edge cases
// ---------------------------------------------------------------------------

func TestFormatReport_SingleSample(t *testing.T) {
	resp := model.ReportResponse{
		GeneratedAt:  time.Now(),
		Window:       model.ReportWindow7D,
		TotalSamples: 1,
		DrainSeries: []model.DrainPoint{
			{Watts: 5.5},
		},
	}

	output := formatReport(resp)
	// min == max == avg for a single sample.
	if !strings.Contains(output, "Min: 5.5W") {
		t.Errorf("expected Min: 5.5W:\n%s", output)
	}
}

func TestFormatReport_DuplicateHealthCycles(t *testing.T) {
	resp := model.ReportResponse{
		GeneratedAt:  time.Now(),
		Window:       model.ReportWindow24H,
		TotalSamples: 3,
		HealthTrend: []model.HealthTrendPoint{
			{CycleCount: 100, HealthPct: 99.0},
			{CycleCount: 100, HealthPct: 99.0},
			{CycleCount: 200, HealthPct: 97.0},
		},
	}

	output := formatReport(resp)
	// Cycle 100 should appear only once.
	count := strings.Count(output, "100")
	if count != 1 {
		t.Errorf("expected cycle 100 once, found %d times:\n%s", count, output)
	}
}

// Suppress unused import warning for math in tests.
var _ = math.MaxFloat64
