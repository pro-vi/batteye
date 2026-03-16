# batteye Implementation Plan (Contract-First)

**Date:** 2026-03-15  
**Status:** Draft for Oracle Review  
**Platform:** macOS (Apple Silicon)

## Overview [id:section:overview]

`batteye` is a greenfield Go terminal UI battery monitor with three user modes:
1. Live dashboard (`sudo batteye`)
2. Background logging (`sudo batteye --daemon`)
3. Historical report (`batteye report`)

This artifact defines implementation contracts, repository files, ordered delivery steps, verification criteria, and non-obvious decisions.

## Scope [id:section:scope]

In scope:
1. Data collection from `powermetrics`, `ioreg`, and `pmset`
2. Domain modeling and prediction contracts
3. Bubble Tea TUI contracts and key actions
4. SQLite persistence and report query contracts
5. CLI orchestration contracts for live, daemon, and report modes

Out of scope (V1):
1. Automatic process termination
2. macOS Notification Center integration
3. Menu bar app
4. Web UI
5. Per-process GPU attribution

## Files [id:section:files]

| # | Path | Purpose |
|---|---|---|
| 1 | `go.mod` | Module and dependency definitions |
| 2 | `main.go` | CLI entrypoint, mode selection, lifecycle wiring |
| 3 | `collector/collector.go` | Collector contracts, request types, error contracts |
| 4 | `collector/powermetrics.go` | Powermetrics-backed collector implementation |
| 5 | `collector/battery.go` | BatteryInfoProvider implementation |
| 6 | `collector/assertions.go` | AssertionProbe implementation |
| 7 | `model/sample.go` | Core domain sample types |
| 8 | `model/aggregator.go` | Aggregation contracts and display snapshot types |
| 9 | `model/predictor.go` | Prediction contracts and output types |
| 10 | `model/report.go` | Report output contracts |
| 10a | `model/report_gen.go` | Report generator contract and implementation |
| 11 | `store/store.go` | Storage contracts, retention contract, storage errors |
| 12 | `store/sqlite.go` | SQLite store implementation and schema bootstrap |
| 13 | `tui/app.go` | Root Bubble Tea model contracts and composition |
| 14 | `tui/header.go` | Header panel contract surface |
| 15 | `tui/processes.go` | Process panel contract surface |
| 16 | `tui/whatif.go` | What-if panel contract surface |
| 17 | `tui/alerts.go` | Alerts panel contract surface |
| 18 | `theme/styles.go` | Palette and style token contracts |

## Contracts [id:section:contracts]

### Core Domain Types [id:interface:Sample]

```go
package model

import "time"

type Sample struct {
    Timestamp time.Time
    Battery   BatterySample
    Power     PowerSample
    Processes []ProcessSample
}

type BatterySample struct {
    CurrentPercent int
    VoltageMV      float64
    AmperageMA     float64
    WattsDrain     float64
    TemperatureC   float64
    CycleCount     int
    HealthPct      int
    DesignCapacity int
    NominalCapacity int
    IsCharging     bool
    TimeRemainingMin int
}

type PowerSample struct {
    PackageW float64
    CPUW     float64
    GPUW     float64
    ECoresW  float64
    PCoresW  float64
}

type ProcessSample struct {
    PID         int
    Name        string
    Coalition   string
    CPUPercent  float64
    CPUTimeMS   float64
    IdleWakeups int
    CWD         string
}
```

### Collector Contracts [id:interface:Collector]

```go
package collector

import (
    "context"
    "time"

    "batteye/model"
)

type Mode string

const (
    ModeLive   Mode = "live"
    ModeDaemon Mode = "daemon"
)

type StartRequest struct {
    Mode     Mode
    Interval time.Duration
}

type SampleStream <-chan model.Sample
type ErrorStream <-chan error

type Collector interface {
    Start(ctx context.Context, req StartRequest) (SampleStream, ErrorStream, error)
    Stop(ctx context.Context) error
}
```

### Battery Metadata Contracts [id:interface:BatteryInfoProvider]

```go
package collector

import (
    "context"
    "errors"
    "time"
)

type BatteryInfoProvider interface {
    ReadHealth(ctx context.Context) (BatteryHealth, error)
}

// [id:interface:AssertionProbe]
type AssertionProbe interface {
    ReadAssertions(ctx context.Context) ([]SleepAssertion, error)
}

type BatteryHealth struct {
    CycleCount      int
    DesignCapacity  int
    NominalCapacity int
    HealthPct       int
    TemperatureC    float64
    VoltageMV       float64
    AmperageMA      float64
    IsCharging      bool
}

type SleepAssertion struct {
    PID   int
    Name  string
    Type  string
    Age   time.Duration
}

var (
    ErrPrivilegeRequired = errors.New("privilege required")
    ErrCollectorRunning  = errors.New("collector already running")
    ErrCollectorStopped  = errors.New("collector not running")
)
```

### Aggregation Contracts [id:interface:Aggregator]

```go
package model

type Aggregator interface {
    Push(s Sample)
    Snapshot() DisplaySnapshot
}

type DisplaySnapshot struct {
    Battery       SmoothedBattery
    Power         SmoothedPower
    AppGroups     []AppGroup
    SystemWatts   float64
    TimeRemainingMin float64
}

type AppGroup struct {
    Name        string
    Coalition   string
    Instances   []ProcessInfo
    TotalCPUPct float64
    EstWatts    float64
    CostMinPerHour float64
}

type ProcessInfo struct {
    PID    int
    Name   string
    CPUPct float64
    CWD    string
}

type SmoothedBattery struct {
    CurrentPct    int
    DrainWatts    float64
    TimeRemMin    float64
    HealthPct     int
    IsCharging    bool
    CycleCount    int
}

type SmoothedPower struct {
    PackageW float64
    CPUW     float64
    GPUW     float64
}
```

### Prediction Contracts [id:interface:Predictor]

```go
package model

type Predictor interface {
    WhatIf(snap DisplaySnapshot, removeApps []string) WhatIfResult
    HealthTrajectory(currentCycles int, currentHealthPct int) []HealthPoint
}

type WhatIfResult struct {
    NewWatts      float64
    NewTimeRemMin float64
    GainMin       float64
}

type HealthPoint struct {
    Cycles    int
    HealthPct float64
}
```

### Report Contracts [id:interface:ReportContract]

```go
package model

import (
    "context"
    "errors"
    "time"
)

type ReportWindow string

const (
    ReportWindow24H ReportWindow = "24h"
    ReportWindow7D  ReportWindow = "7d"
)

type ReportRangeKind string

const (
    ReportRangeWindow   ReportRangeKind = "window"
    ReportRangeAbsolute ReportRangeKind = "absolute"
)

type ReportRequest struct {
    RangeKind ReportRangeKind
    Window    ReportWindow
    From      time.Time
    To        time.Time
    Limit     int
}

type ReportResponse struct {
    GeneratedAt   time.Time
    Window        ReportWindow
    DrainSeries   []DrainPoint
    TopApps       []AppEnergyPoint
    HealthTrend   []HealthTrendPoint
    TotalSamples  int
}

type DrainPoint struct {
    Timestamp time.Time
    Watts     float64
}

type AppEnergyPoint struct {
    AppName        string
    Coalition      string
    TotalWh        float64
    AvgWatts       float64
    CostUSDPerHour float64
    SampleCount    int
}

type HealthTrendPoint struct {
    Timestamp  time.Time
    CycleCount int
    HealthPct  float64
}

// [id:interface:ReportDataSource]
// ReportDataSource abstracts store queries needed by the report generator.
// store.Store satisfies this interface. Defined in model to break the
// model → store → model import cycle so report_gen.go stays in package model.
type ReportDataSource interface {
    QueryDrainHistory(ctx context.Context, from, to time.Time) ([]DrainPoint, error)
    QueryTopApps(ctx context.Context, from, to time.Time, limit int) ([]AppEnergyPoint, error)
    QueryHealthTrend(ctx context.Context, from, to time.Time) ([]HealthTrendPoint, error)
}

// [id:interface:ReportService]
type ReportService interface {
    Build(ctx context.Context, req ReportRequest) (ReportResponse, error)
}

// NewReportService constructor contract — takes a ReportDataSource dependency.
// Implemented in model/report_gen.go.
// func NewReportService(src ReportDataSource) ReportService

var (
    ErrInvalidReportRequest = errors.New("invalid report request")
    ErrInvalidReportRange   = errors.New("invalid report time range")
)
```

`ReportRequest` validation contract: `RangeKind=ReportRangeWindow` requires non-empty `Window` and zero-valued `From`/`To`; `RangeKind=ReportRangeAbsolute` requires zero `Window` and non-zero `From`/`To` with `From` before `To`. Violations return `ErrInvalidReportRequest` or `ErrInvalidReportRange`.

`ReportDataSource` returns model-native types (`DrainPoint`, `AppEnergyPoint`, `HealthTrendPoint`) so `model` never imports `store`. The `store.Store` implementation maps `StoredSample` rows into these model types internally.

### Storage Contracts [id:interface:Store]

```go
package store

import (
    "context"
    "errors"
    "time"

    "batteye/model"
)

// TimestampUnit: all `timestamp` columns store Unix epoch seconds (int64, UTC).
const TimestampUnitEpochSeconds = "epoch_seconds"

type RetentionPolicy struct {
    MaxAge time.Duration
}

type StoredSample struct {
    Timestamp   time.Time
    BatteryPct  int
    IsCharging  bool
    WattsTotal  float64
    CPUW        float64
    GPUW        float64
    TempC       float64
    VoltageMV   float64
    AmperageMA  float64
    CycleCount  int
    MaxCapPct   int
}

type Store interface {
    Init(ctx context.Context, policy RetentionPolicy) error
    WriteSample(ctx context.Context, s model.Sample, apps []model.AppGroup) error
    QueryDrainHistory(ctx context.Context, from, to time.Time) ([]StoredSample, error)
    QueryTopApps(ctx context.Context, from, to time.Time, limit int) ([]model.AppEnergyPoint, error)
    QueryHealthTrend(ctx context.Context, from, to time.Time) ([]model.HealthTrendPoint, error)
    Prune(ctx context.Context) error
    Close() error

    // ReportDataSource adapter — returns model-native types for report generation.
    // Implemented by mapping StoredSample → model.DrainPoint, aggregating
    // app_samples → model.AppEnergyPoint, and sampling health columns →
    // model.HealthTrendPoint. This lets store.Store satisfy model.ReportDataSource.
    AsReportDataSource() model.ReportDataSource
}

type MetaKey string

const (
    MetaKeySchemaVersion MetaKey = "schema_version"
    MetaKeyCreatedAt     MetaKey = "created_at"
)

const SchemaVersion = "1"

var (
    ErrStoreClosed      = errors.New("store closed")
    ErrInvalidTimeRange = errors.New("invalid time range")
    ErrSchemaMismatch   = errors.New("schema version mismatch")
)
```

`Store.Init` writes `MetaKeySchemaVersion` on first creation and checks it on subsequent opens, returning `ErrSchemaMismatch` if the stored version differs from `SchemaVersion`.

`Store.Prune` retention contract: deletes all rows from `samples` and `app_samples` where `timestamp` is older than `MaxAge`. Seed spec value: `MaxAge` = 30 days. **Downsampling is explicitly out of scope for V1** — the seed spec mentions downsampling after 7 days, but this plan defers it to avoid schema and query complexity without a proven need. See decision D8.

### TUI Contracts [id:interface:TUIContracts] [id:interface:TUIModel]

```go
package tui

import (
    "time"

    tea "github.com/charmbracelet/bubbletea"

    "batteye/collector"
    "batteye/model"
)

type Panel int

const (
    PanelHeader Panel = iota
    PanelProcesses
    PanelWhatIf
    PanelAlerts
)

type ViewMode string

const (
    ViewModeDashboard ViewMode = "dashboard"
    ViewModeReport    ViewMode = "report"
)

type KeyAction string

const (
    ActionUp            KeyAction = "up"
    ActionDown          KeyAction = "down"
    ActionExpand        KeyAction = "expand"
    ActionCollapse      KeyAction = "collapse"
    ActionSelect        KeyAction = "select"
    ActionCyclePanels   KeyAction = "cycle_panels"
    ActionSort          KeyAction = "sort"
    ActionClearWhatIf   KeyAction = "clear_whatif"
    ActionSelectAll     KeyAction = "select_all"
    ActionJumpTop       KeyAction = "jump_top"
    ActionJumpBottom    KeyAction = "jump_bottom"
    ActionToggleDaemon  KeyAction = "toggle_daemon"
    ActionSwitchReport  KeyAction = "switch_report"
    ActionQuit          KeyAction = "quit"
    ActionHelp          KeyAction = "help"
)

type KeyMap struct {
    Bindings map[KeyAction][]string
}

var DefaultKeyMap = KeyMap{
    Bindings: map[KeyAction][]string{
        ActionUp:           {"k"},
        ActionDown:         {"j"},
        ActionExpand:       {"l"},
        ActionCollapse:     {"h"},
        ActionSelect:       {"space", "enter"},
        ActionCyclePanels:  {"tab"},
        ActionSort:         {"s"},
        ActionClearWhatIf:  {"x"},
        ActionSelectAll:    {"a"},
        ActionJumpTop:      {"g"},
        ActionJumpBottom:   {"G"},
        ActionToggleDaemon: {"d"},
        ActionSwitchReport: {"r"},
        ActionQuit:         {"q"},
        ActionHelp:         {"?"},
    },
}

type TickMsg struct {
    At time.Time
}

type SampleUpdatedMsg struct {
    Snap model.DisplaySnapshot
}

type AlertsUpdatedMsg struct {
    Assertions []collector.SleepAssertion
    Warnings   []string
}

type SizeMsg struct {
    Width  int
    Height int
}

type RuntimeCommand string

const (
    RuntimeCommandToggleDaemon RuntimeCommand = "toggle_daemon"
    RuntimeCommandSwitchReport RuntimeCommand = "switch_report"
)

type RuntimeCommandMsg struct {
    Command RuntimeCommand
}

type PanelModel interface {
    Panel() Panel
    SetFocused(focused bool)
    SetSize(width int, height int)
    SetSnapshot(snap model.DisplaySnapshot)
    Update(msg tea.Msg) (PanelModel, tea.Cmd)
    View() string
}

type AppModel interface {
    tea.Model
    ActivePanelID() Panel
    CurrentViewMode() ViewMode
    KeyMap() KeyMap
}

type RuntimeCommandSink interface {
    EnqueueRuntimeCommand(cmd RuntimeCommandMsg) error
}

type App struct {
    ActivePanel  Panel
    ViewMode     ViewMode
    Predictor    model.Predictor
    Snapshot     model.DisplaySnapshot
    Width        int
    Height       int
    Panels       map[Panel]PanelModel
    RuntimeQueue chan RuntimeCommandMsg
}

// Compile-time interface assertions — added in Step 10 when methods are implemented:
// var _ tea.Model = (*App)(nil)
// var _ AppModel = (*App)(nil)
```

Runtime command semantics: the TUI may emit `RuntimeCommandMsg` in live mode. `HandleRuntimeCommand` returns `ErrRuntimeCommandUnsupported` when a runtime command is not supported for the active mode. CLI startup mode selection (`live`, `daemon`, `report`) remains the authoritative mode boundary.

### Theme Contracts [id:interface:ThemeContracts]

```go
package theme

import "github.com/charmbracelet/lipgloss"

type ColorToken string

const (
    ColorBackground ColorToken = "background"
    ColorSurface    ColorToken = "surface"
    ColorPrimary    ColorToken = "primary"
    ColorSuccess    ColorToken = "success"
    ColorWarning    ColorToken = "warning"
    ColorDanger     ColorToken = "danger"
    ColorMuted      ColorToken = "muted"
)

type StyleToken string

const (
    StyleHeaderTitle      StyleToken = "header_title"
    StylePanelTitle       StyleToken = "panel_title"
    StyleTableRowNormal   StyleToken = "table_row_normal"
    StyleTableRowSelected StyleToken = "table_row_selected"
    StyleAlertCritical    StyleToken = "alert_critical"
    StyleHelpHint         StyleToken = "help_hint"
)

type Theme interface {
    Palette() map[ColorToken]lipgloss.Color
    Style(token StyleToken) lipgloss.Style
}
```

### CLI Contracts [id:interface:CLI]

```go
package main

import (
    "context"
    "errors"
    "time"

    "batteye/collector"
    "batteye/model"
    "batteye/store"
    "batteye/tui"
)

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
}

// [id:interface:Runtime]
type Runtime interface {
    RunLive(ctx context.Context, cfg Config) error
    RunDaemon(ctx context.Context, cfg Config) error
    RunReport(ctx context.Context, cfg Config, req model.ReportRequest) (model.ReportResponse, error)
    HandleRuntimeCommand(ctx context.Context, cmd tui.RuntimeCommand) error
    Shutdown(ctx context.Context) error
}

type Dependencies struct {
    Collector collector.Collector
    Store     store.Store
    Reporter  model.ReportService  // constructed via model.NewReportService(store.AsReportDataSource())
}

var (
    ErrUnsupportedPlatform = errors.New("unsupported platform")
    ErrInvalidCommand      = errors.New("invalid command")
    ErrRuntimeCommandUnsupported = errors.New("runtime command unsupported in current mode")
)
```

### App Lifecycle Contracts [id:interface:AppLifecycle]

```go
package main

import (
    "context"

    "batteye/tui"
)

type Lifecycle interface {
    Start(ctx context.Context, cfg Config) error
    HandleRuntimeCommand(ctx context.Context, cmd tui.RuntimeCommand) error
    Stop(ctx context.Context) error
}
```

`HandleRuntimeCommand` returns `ErrRuntimeCommandUnsupported` when a command is not valid for the active `Command`. In that case runtime mode remains unchanged.

## Schema [id:section:schema]

All `timestamp` columns in this schema store Unix epoch seconds (`int64`, UTC).
`samples.is_charging` stores boolean state as `0` (false) or `1` (true).

```sql
-- [id:schema:meta]
CREATE TABLE IF NOT EXISTS meta (
    key   TEXT PRIMARY KEY,
    value TEXT NOT NULL
);

-- [id:schema:samples]
CREATE TABLE IF NOT EXISTS samples (
    timestamp    INTEGER PRIMARY KEY,
    battery_pct  INTEGER NOT NULL,
    is_charging  INTEGER NOT NULL DEFAULT 0,
    watts_total  REAL NOT NULL,
    cpu_w        REAL NOT NULL,
    gpu_w        REAL NOT NULL,
    temp_c       REAL NOT NULL,
    voltage_mv   REAL NOT NULL,
    amperage_ma  REAL NOT NULL,
    cycle_count  INTEGER NOT NULL,
    max_cap_pct  INTEGER NOT NULL
);

-- [id:schema:app_samples]
CREATE TABLE IF NOT EXISTS app_samples (
    timestamp   INTEGER NOT NULL,
    app_name    TEXT NOT NULL,
    coalition   TEXT NOT NULL,
    cpu_pct     REAL NOT NULL,
    est_watts   REAL NOT NULL,
    pid_count   INTEGER NOT NULL,
    PRIMARY KEY (timestamp, app_name, coalition)
);

-- [id:schema:index-samples-time]
CREATE INDEX IF NOT EXISTS idx_samples_time ON samples(timestamp);

-- [id:schema:index-app-time]
CREATE INDEX IF NOT EXISTS idx_app_samples_time ON app_samples(timestamp);
```

## Steps [id:section:steps]

### Step 1: Scaffold and Contracts [id:step:1]
Create directories, `go.mod`, and contract-only files for `collector`, `model`, `store`, `tui`, `theme`, and CLI config.

Verify [id:verify:step-1]: `go build ./...` succeeds and all contract files in the Files table exist.

### Step 2: Collector Runtime [id:step:2]
Implement `collector/powermetrics.go` to satisfy the collector interface for both `ModeLive` and `ModeDaemon`.

Verify [id:verify:step-2]: `go test ./collector/...` passes with fixture-based tests and one manual privileged run confirms sample delivery.

### Step 3: Supplementary Battery Providers [id:step:3]
Implement `collector/battery.go` to satisfy `BatteryInfoProvider` and `collector/assertions.go` to satisfy `AssertionProbe`.

Verify [id:verify:step-3]: `go test ./collector/...` passes with command-output fixtures.

### Step 4: Aggregation Layer [id:step:4]
Implement `model/aggregator.go` to satisfy the aggregation interface and output core-domain compatible snapshots.

Verify [id:verify:step-4]: `go test ./model/...` passes for grouping, ranking, and snapshot stability assertions.

### Step 5: Prediction Layer [id:step:5]
Implement `model/predictor.go` to satisfy the prediction interface.

Verify [id:verify:step-5]: `go test ./model/...` passes for what-if and health trajectory contract fixtures.

### Step 5a: Report Generator [id:step:5a]
Implement `model/report_gen.go` to satisfy `ReportService` via `NewReportService(src ReportDataSource)`. The `ReportDataSource` dependency is injected at construction; `store.Store.AsReportDataSource()` provides the production implementation. Tests use a fixture `ReportDataSource` stub.

Verify [id:verify:step-5a]: `go test ./model/...` passes for report generation with a fixture `ReportDataSource`, including `ReportRequest` validation for both `ReportRangeWindow` and `ReportRangeAbsolute`. No `store` import in `model/` packages.

### Step 6: Storage Contracts and SQLite Implementation [id:step:6]
Implement `store/sqlite.go` to satisfy the storage interface and bootstrap the Schema section contract.

Verify [id:verify:step-6]: `go test ./store/...` passes for init, write/read including `is_charging`, query range validation, Unix-seconds timestamp storage, prune behavior, `QueryHealthTrend`, and `AsReportDataSource()` returning a valid `model.ReportDataSource`.

### Step 7: Theme Tokens and Header Panel [id:step:7]
Implement style tokens in `theme/styles.go` and header panel rendering in `tui/header.go`.

Verify [id:verify:step-7]: `go test ./tui/...` passes for header view contract snapshots and `go build ./...` succeeds.

### Step 8: Process Panel [id:step:8]
Implement process list model behavior in `tui/processes.go` for panel navigation, expand/collapse, and sort actions.

Verify [id:verify:step-8]: `go test ./tui/...` passes for selection, expansion state, and action mapping.

### Step 9: What-If and Alerts Panels [id:step:9]
Implement selectable what-if panel and alert state panel in `tui/whatif.go` and `tui/alerts.go`.

Verify [id:verify:step-9]: `go test ./tui/...` passes for selection state and alert rendering contracts.

### Step 10: Root TUI Composition [id:step:10]
Implement `tui/app.go` wiring panel models, `SampleUpdatedMsg`, `AlertsUpdatedMsg`, and runtime command dispatch.

Verify [id:verify:step-10]: `go test ./tui/...` passes; compile-time assertions `var _ tea.Model = (*App)(nil)` and `var _ AppModel = (*App)(nil)` compile; contract tests confirm keymap coverage for `j/k`, `h/l`, `Tab`, `Space`, `s`, `x`, `a`, `g`, `G`, `Enter`, `d`, `r`, `q`, `?`.

### Step 11: CLI Mode Orchestration [id:step:11]
Implement `main.go` mode routing for live, daemon, and report using the CLI, lifecycle, collector, and storage contracts.

Verify [id:verify:step-11]: `go build -o batteye .` succeeds; non-privileged live/daemon execution returns `ErrPrivilegeRequired`; report mode executes against a populated DB; lifecycle `Start/Stop` tests pass; `HandleRuntimeCommand` returns `ErrRuntimeCommandUnsupported` for mode-incompatible runtime commands.

### Step 12: Integration and Release Gate [id:step:12]
Run end-to-end validation for lifecycle cleanup, persistence, and report outputs.

Verify [id:verify:step-12]: `go test ./...` and `go vet ./...` pass; manual lifecycle check confirms collector subprocess exits on app termination.

## Decisions [id:section:decisions]

| ID | Decision | Options | Choice | Rationale |
|---|---|---|---|---|
| [id:decision:D1] | Collector stream framing contract | `Scanner` split vs custom reader API | `Scanner` split contract | Keeps collector output as a sample stream under the collector contract with minimal call surface |
| [id:decision:D2] | Battery amperage numeric contract | Signed integer field vs unsigned raw field | Signed `AmperageMA float64` | Aligns storage and UI contracts with discharging/charging sign semantics |
| [id:decision:D3] | SQLite driver contract | cgo driver vs pure-Go driver | pure-Go `modernc.org/sqlite` | Preserves portable, cgo-free build contract |
| [id:decision:D4] | TUI composition boundary | monolithic model vs panel composition | panel composition | Each panel has isolated contract tests and reduces root model churn |
| [id:decision:D5] | Smoothing persistence boundary | store smoothed vs store raw | store raw only | Preserves analytical fidelity for report recalculation |
| [id:decision:D6] | Process CWD attribution contract | eager CWD population vs lazy CWD population | lazy CWD population | Keeps collection contract bounded for live and daemon intervals |
| [id:decision:D7] | Runtime command contract for `d`/`r` keys | ignore runtime commands vs emit typed runtime commands | emit `RuntimeCommandMsg` and handle through lifecycle contracts | Preserves required keybindings while keeping mode ownership in the runtime layer |
| [id:decision:D8] | Storage retention contract | unbounded storage vs delete-only retention vs downsample-after-7d | delete-only retention via `MaxAge` (30 days); downsampling deferred to V2 | Seed spec mentions downsample after 7 days but V1 cuts it: at 3s live / 30s daemon intervals, 30 days of raw data is ~90K–2.6M rows — well within SQLite capacity. Avoids rollup schema, averaged-data queries, and dual-resolution report logic. Approved product change. |
| [id:decision:D9] | Seed naming alignment contract | preserve seed field names vs normalized engineering names | normalized names with unit suffixes (`VoltageMV`, `AmperageMA`) | Keeps interfaces unit-explicit while preserving deterministic mappings to seed fields |
| [id:decision:D10] | Daemon aggregation coupling | daemon uses Aggregator vs daemon writes raw samples directly | daemon uses shared Aggregator | Ensures consistent AppGroup grouping for storage across live and daemon modes without duplicating coalition logic |
