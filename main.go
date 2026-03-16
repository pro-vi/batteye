package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"math"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"batteye/collector"
	"batteye/model"
	"batteye/store"
	"batteye/theme"
	"batteye/tui"
)

// ---------------------------------------------------------------------------
// Type definitions (preserved from original)
// ---------------------------------------------------------------------------

type Command string

const (
	CommandLive   Command = "live"
	CommandDaemon Command = "daemon"
	CommandReport Command = "report"
)

type Config struct {
	Command  Command
	Interval time.Duration
	DBPath   string
	Report   model.ReportRequest
}

type Runtime interface {
	RunLive(ctx context.Context, cfg Config) error
	RunDaemon(ctx context.Context, cfg Config) error
	RunReport(ctx context.Context, cfg Config, req model.ReportRequest) (model.ReportResponse, error)
	HandleRuntimeCommand(ctx context.Context, cmd tui.RuntimeCommand) error
	Shutdown(ctx context.Context) error
}

type Lifecycle interface {
	Start(ctx context.Context, cfg Config) error
	HandleRuntimeCommand(ctx context.Context, cmd tui.RuntimeCommand) error
	Stop(ctx context.Context) error
}

type Dependencies struct {
	Collector  collector.Collector
	Store      store.Store
	Reporter   model.ReportService
	Assertions collector.AssertionProbe
}

var (
	ErrUnsupportedPlatform       = errors.New("unsupported platform")
	ErrInvalidCommand            = errors.New("invalid command")
	ErrRuntimeCommandUnsupported = errors.New("runtime command unsupported in current mode")
)

// ---------------------------------------------------------------------------
// runtime struct implementing Runtime and Lifecycle
// ---------------------------------------------------------------------------

type runtime_ struct {
	deps       Dependencies
	aggregator model.Aggregator
	predictor  model.Predictor
	assertions collector.AssertionProbe
	cancel     context.CancelFunc
	activeCmd  Command

	mu        sync.Mutex
	daemonOn  bool
	daemonCan context.CancelFunc
}

// ---------------------------------------------------------------------------
// Flag parsing
// ---------------------------------------------------------------------------

const (
	defaultDBRelPath     = ".batteye/batteye.db"
	defaultRetentionDays = 30
)

// parseConfig parses command-line arguments into a Config. It accepts os.Args[1:]
// (or any string slice) so it can be tested without touching global state.
func parseConfig(args []string) (Config, error) {
	cfg := Config{}

	// Check for "report" subcommand.
	if len(args) > 0 && args[0] == "report" {
		return parseReportConfig(args[1:])
	}

	fs := flag.NewFlagSet("batteye", flag.ContinueOnError)
	daemon := fs.Bool("daemon", false, "run in daemon mode")
	daemonShort := fs.Bool("d", false, "run in daemon mode (short)")
	interval := fs.String("interval", "", "sample interval (e.g. 3s, 30s)")
	intervalShort := fs.String("i", "", "sample interval (short)")
	dbPath := fs.String("db", "", "database path")

	if err := fs.Parse(args); err != nil {
		return Config{}, err
	}

	isDaemon := *daemon || *daemonShort
	if isDaemon {
		cfg.Command = CommandDaemon
	} else {
		cfg.Command = CommandLive
	}

	// Resolve interval.
	intervalStr := *interval
	if intervalStr == "" {
		intervalStr = *intervalShort
	}
	if intervalStr == "" {
		if cfg.Command == CommandDaemon {
			intervalStr = "30s"
		} else {
			intervalStr = "3s"
		}
	}
	dur, err := time.ParseDuration(intervalStr)
	if err != nil {
		return Config{}, fmt.Errorf("invalid interval %q: %w", intervalStr, err)
	}
	cfg.Interval = dur

	// Resolve DB path.
	cfg.DBPath = *dbPath
	if cfg.DBPath == "" {
		cfg.DBPath = "~/" + defaultDBRelPath
	}
	cfg.DBPath, err = expandDBPath(cfg.DBPath)
	if err != nil {
		return Config{}, fmt.Errorf("resolve db path: %w", err)
	}

	return cfg, nil
}

// parseReportConfig parses the flags for the "report" subcommand.
func parseReportConfig(args []string) (Config, error) {
	cfg := Config{Command: CommandReport}

	fs := flag.NewFlagSet("report", flag.ContinueOnError)
	window := fs.String("window", "24h", "report window (24h or 7d)")
	fromStr := fs.String("from", "", "start time (RFC3339)")
	toStr := fs.String("to", "", "end time (RFC3339)")
	dbPath := fs.String("db", "", "database path")

	if err := fs.Parse(args); err != nil {
		return Config{}, err
	}

	// Resolve DB path.
	var err error
	cfg.DBPath = *dbPath
	if cfg.DBPath == "" {
		cfg.DBPath = "~/" + defaultDBRelPath
	}
	cfg.DBPath, err = expandDBPath(cfg.DBPath)
	if err != nil {
		return Config{}, fmt.Errorf("resolve db path: %w", err)
	}

	// Default interval for report mode (unused, but set a sane value).
	cfg.Interval = 30 * time.Second

	// Build report request.
	if *fromStr != "" && *toStr != "" {
		from, err := time.Parse(time.RFC3339, *fromStr)
		if err != nil {
			return Config{}, fmt.Errorf("invalid --from time: %w", err)
		}
		to, err := time.Parse(time.RFC3339, *toStr)
		if err != nil {
			return Config{}, fmt.Errorf("invalid --to time: %w", err)
		}
		cfg.Report = model.ReportRequest{
			RangeKind: model.ReportRangeAbsolute,
			From:      from,
			To:        to,
			Limit:     10,
		}
	} else {
		w := model.ReportWindow(*window)
		if w != model.ReportWindow24H && w != model.ReportWindow7D {
			return Config{}, fmt.Errorf("invalid window %q: must be 24h or 7d", *window)
		}
		cfg.Report = model.ReportRequest{
			RangeKind: model.ReportRangeWindow,
			Window:    w,
			Limit:     10,
		}
	}

	return cfg, nil
}

// expandDBPath replaces a leading ~ with the user's home directory and
// ensures the parent directory exists.
func expandDBPath(path string) (string, error) {
	if strings.HasPrefix(path, "~/") || path == "~" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("get home dir: %w", err)
		}
		path = filepath.Join(home, path[2:])
	}

	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", fmt.Errorf("create db dir %q: %w", dir, err)
	}

	return path, nil
}

// ---------------------------------------------------------------------------
// main
// ---------------------------------------------------------------------------

func main() {
	cfg, err := parseConfig(os.Args[1:])
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}

	// Report mode does not need root.
	if cfg.Command != CommandReport {
		if os.Getuid() != 0 {
			fmt.Fprintln(os.Stderr, "batteye requires root privileges for live/daemon mode.")
			fmt.Fprintln(os.Stderr, "Run with: sudo batteye")
			os.Exit(1)
		}
	}

	// Build dependencies.
	battery := collector.NewIOReg()
	coll := collector.NewPowermetricsCollector(battery)
	st := store.NewSQLiteStore(cfg.DBPath)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	if err := st.Init(ctx, store.RetentionPolicy{MaxAge: defaultRetentionDays * 24 * time.Hour}); err != nil {
		fmt.Fprintf(os.Stderr, "error initializing store: %v\n", err)
		os.Exit(1)
	}

	reporter := model.NewReportService(st.AsReportDataSource())
	assertions := collector.NewPmset()

	deps := Dependencies{
		Collector:  coll,
		Store:      st,
		Reporter:   reporter,
		Assertions: assertions,
	}

	rt := &runtime_{
		deps:       deps,
		assertions: assertions,
	}

	// Signal handling.
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		<-sigCh
		log.Println("Received signal, shutting down...")
		_ = rt.Shutdown(ctx)
		cancel()
	}()

	rt.cancel = cancel

	switch cfg.Command {
	case CommandLive:
		if err := rt.RunLive(ctx, cfg); err != nil && !errors.Is(err, context.Canceled) {
			fmt.Fprintf(os.Stderr, "error: %v\n", err)
			os.Exit(1)
		}
	case CommandDaemon:
		if err := rt.RunDaemon(ctx, cfg); err != nil && !errors.Is(err, context.Canceled) {
			fmt.Fprintf(os.Stderr, "error: %v\n", err)
			os.Exit(1)
		}
	case CommandReport:
		resp, err := rt.RunReport(ctx, cfg, cfg.Report)
		if err != nil {
			fmt.Fprintf(os.Stderr, "error: %v\n", err)
			os.Exit(1)
		}
		fmt.Print(formatReport(resp))
	default:
		fmt.Fprintf(os.Stderr, "error: %v\n", ErrInvalidCommand)
		os.Exit(1)
	}
}

// ---------------------------------------------------------------------------
// RunLive
// ---------------------------------------------------------------------------

func (r *runtime_) RunLive(ctx context.Context, cfg Config) error {
	r.activeCmd = CommandLive

	samples, errCh, err := r.deps.Collector.Start(ctx, collector.StartRequest{
		Mode:     collector.ModeLive,
		Interval: cfg.Interval,
	})
	if err != nil {
		return fmt.Errorf("start collector: %w", err)
	}

	agg := model.NewAggregator()
	pred := model.NewPredictor()
	r.aggregator = agg
	r.predictor = pred

	th := theme.NewDefaultTheme()
	app := tui.NewApp(pred, th)

	p := tea.NewProgram(app, tea.WithAltScreen())

	// Feed samples to aggregator and TUI.
	go func() {
		for {
			select {
			case s, ok := <-samples:
				if !ok {
					return
				}
				agg.Push(s)
				snap := agg.Snapshot()

				// Also write to store for persistence.
				_ = r.deps.Store.WriteSample(ctx, s, snap.AppGroups)

				p.Send(tui.SampleUpdatedMsg{Snap: snap})
			case err, ok := <-errCh:
				if !ok {
					return
				}
				log.Printf("collector error: %v", err)
			case <-ctx.Done():
				return
			}
		}
	}()

	// Periodically read assertions and send to TUI.
	go func() {
		ticker := time.NewTicker(10 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				asserts, err := r.assertions.ReadAssertions(ctx)
				if err != nil {
					log.Printf("assertions error: %v", err)
					continue
				}
				var warnings []string
				for _, a := range asserts {
					if a.Age > 5*time.Minute {
						warnings = append(warnings, fmt.Sprintf(
							"%s (pid %d) holding %s for %s",
							a.Name, a.PID, a.Type, a.Age.Truncate(time.Second),
						))
					}
				}
				p.Send(tui.AlertsUpdatedMsg{
					Assertions: asserts,
					Warnings:   warnings,
				})
			case <-ctx.Done():
				return
			}
		}
	}()

	// Handle runtime commands from TUI.
	go func() {
		for {
			select {
			case cmd, ok := <-app.RuntimeQueue:
				if !ok {
					return
				}
				if err := r.HandleRuntimeCommand(ctx, cmd.Command); err != nil {
					log.Printf("runtime command error: %v", err)
				}
			case <-ctx.Done():
				return
			}
		}
	}()

	// Run the Bubble Tea program (blocks until quit).
	if _, err := p.Run(); err != nil {
		return fmt.Errorf("run tui: %w", err)
	}

	// Cleanup.
	_ = r.deps.Collector.Stop(ctx)
	_ = r.deps.Store.Close()
	return nil
}

// ---------------------------------------------------------------------------
// RunDaemon
// ---------------------------------------------------------------------------

func (r *runtime_) RunDaemon(ctx context.Context, cfg Config) error {
	r.activeCmd = CommandDaemon

	samples, errCh, err := r.deps.Collector.Start(ctx, collector.StartRequest{
		Mode:     collector.ModeDaemon,
		Interval: cfg.Interval,
	})
	if err != nil {
		return fmt.Errorf("start collector: %w", err)
	}

	agg := model.NewAggregator()
	r.aggregator = agg

	log.Printf("batteye daemon started (interval=%s, db=%s)", cfg.Interval, cfg.DBPath)

	// Prune store periodically.
	go func() {
		ticker := time.NewTicker(1 * time.Hour)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				if err := r.deps.Store.Prune(ctx); err != nil {
					log.Printf("prune error: %v", err)
				}
			case <-ctx.Done():
				return
			}
		}
	}()

	// Read samples, push to aggregator, write to store.
	for {
		select {
		case s, ok := <-samples:
			if !ok {
				goto done
			}
			agg.Push(s)
			snap := agg.Snapshot()
			if err := r.deps.Store.WriteSample(ctx, s, snap.AppGroups); err != nil {
				log.Printf("store write error: %v", err)
			}
		case err, ok := <-errCh:
			if !ok {
				goto done
			}
			log.Printf("collector error: %v", err)
		case <-ctx.Done():
			goto done
		}
	}

done:
	log.Println("batteye daemon stopping...")
	_ = r.deps.Collector.Stop(ctx)
	_ = r.deps.Store.Close()
	return nil
}

// ---------------------------------------------------------------------------
// RunReport
// ---------------------------------------------------------------------------

func (r *runtime_) RunReport(ctx context.Context, _ Config, req model.ReportRequest) (model.ReportResponse, error) {
	r.activeCmd = CommandReport
	return r.deps.Reporter.Build(ctx, req)
}

// ---------------------------------------------------------------------------
// HandleRuntimeCommand
// ---------------------------------------------------------------------------

func (r *runtime_) HandleRuntimeCommand(_ context.Context, cmd tui.RuntimeCommand) error {
	if r.activeCmd != CommandLive {
		return ErrRuntimeCommandUnsupported
	}

	switch cmd {
	case tui.RuntimeCommandToggleDaemon:
		r.mu.Lock()
		defer r.mu.Unlock()
		// Toggle background logging while in live mode.
		if r.daemonOn {
			if r.daemonCan != nil {
				r.daemonCan()
			}
			r.daemonOn = false
			log.Println("Background logging stopped")
		} else {
			r.daemonOn = true
			log.Println("Background logging started")
		}
		return nil

	case tui.RuntimeCommandSwitchReport:
		return ErrRuntimeCommandUnsupported

	default:
		return ErrRuntimeCommandUnsupported
	}
}

// ---------------------------------------------------------------------------
// Shutdown
// ---------------------------------------------------------------------------

func (r *runtime_) Shutdown(_ context.Context) error {
	if r.cancel != nil {
		r.cancel()
	}
	return nil
}

// ---------------------------------------------------------------------------
// Report output formatting
// ---------------------------------------------------------------------------

// formatReport produces a human-readable text representation of a ReportResponse.
func formatReport(resp model.ReportResponse) string {
	var b strings.Builder

	windowLabel := string(resp.Window)
	if windowLabel == "" {
		windowLabel = "custom"
	}

	b.WriteString(fmt.Sprintf("batteye Report (%s)\n", windowLabel))
	b.WriteString(fmt.Sprintf("Generated: %s\n", resp.GeneratedAt.Format("2006-01-02 15:04:05")))
	b.WriteString(fmt.Sprintf("Samples: %d\n", resp.TotalSamples))
	b.WriteString("\n")

	// Drain history summary.
	if len(resp.DrainSeries) > 0 {
		var minW, maxW, sumW float64
		minW = math.MaxFloat64
		for _, dp := range resp.DrainSeries {
			if dp.Watts < minW {
				minW = dp.Watts
			}
			if dp.Watts > maxW {
				maxW = dp.Watts
			}
			sumW += dp.Watts
		}
		avgW := sumW / float64(len(resp.DrainSeries))

		b.WriteString("Drain History\n")
		b.WriteString(fmt.Sprintf("  Min: %.1fW  Max: %.1fW  Avg: %.1fW\n", minW, maxW, avgW))
		b.WriteString("\n")
	}

	// Top energy consumers.
	if len(resp.TopApps) > 0 {
		b.WriteString("Top Energy Consumers\n")
		b.WriteString(fmt.Sprintf("  %-3s %-20s %-10s %-10s\n", "#", "App", "Avg W", "Total Wh"))
		for i, app := range resp.TopApps {
			b.WriteString(fmt.Sprintf("  %-3d %-20s %-10.2f %-10.1f\n",
				i+1,
				truncate(app.AppName, 20),
				app.AvgWatts,
				app.TotalWh,
			))
		}
		b.WriteString("\n")
	}

	// Battery health trend.
	if len(resp.HealthTrend) > 0 {
		b.WriteString("Battery Health Trend\n")
		b.WriteString(fmt.Sprintf("  %-10s %s\n", "Cycles", "Health"))
		// Deduplicate by cycle count for readable output.
		seen := map[int]bool{}
		for _, hp := range resp.HealthTrend {
			if seen[hp.CycleCount] {
				continue
			}
			seen[hp.CycleCount] = true
			b.WriteString(fmt.Sprintf("  %-10d %.1f%%\n", hp.CycleCount, hp.HealthPct))
		}
	}

	return b.String()
}

// truncate shortens a string to at most maxLen characters.
func truncate(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen-1] + "."
}
