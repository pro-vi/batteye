package store

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	"batteye/model"

	_ "modernc.org/sqlite"
)

func newTestStore(t *testing.T) (*SQLiteStore, context.Context) {
	t.Helper()
	dbPath := filepath.Join(t.TempDir(), "test.db")
	s := NewSQLiteStore(dbPath)
	ctx := context.Background()
	if err := s.Init(ctx, RetentionPolicy{MaxAge: 24 * time.Hour}); err != nil {
		t.Fatalf("Init: %v", err)
	}
	return s, ctx
}

func makeSample(ts time.Time, battPct int, charging bool, watts float64) model.Sample {
	return model.Sample{
		Timestamp: ts,
		Battery: model.BatterySample{
			CurrentPercent: battPct,
			IsCharging:     charging,
			WattsDrain:     watts,
			VoltageMV:      12400,
			AmperageMA:     -1500,
			TemperatureC:   35.2,
			CycleCount:     42,
			HealthPct:      95,
		},
		Power: model.PowerSample{
			CPUW: 3.5,
			GPUW: 1.2,
		},
	}
}

func makeApps() []model.AppGroup {
	return []model.AppGroup{
		{
			Name:      "Safari",
			Coalition: "com.apple.Safari",
			Instances: []model.ProcessInfo{
				{PID: 100, Name: "Safari", CPUPct: 5.0},
				{PID: 101, Name: "Safari Web Content", CPUPct: 3.0},
			},
			TotalCPUPct: 8.0,
			EstWatts:    2.5,
		},
		{
			Name:      "Terminal",
			Coalition: "com.apple.Terminal",
			Instances: []model.ProcessInfo{
				{PID: 200, Name: "Terminal", CPUPct: 1.0},
			},
			TotalCPUPct: 1.0,
			EstWatts:    0.3,
		},
	}
}

func TestInitCreatesTablesAndMeta(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "test.db")
	s := NewSQLiteStore(dbPath)
	ctx := context.Background()

	if err := s.Init(ctx, RetentionPolicy{MaxAge: 24 * time.Hour}); err != nil {
		t.Fatalf("Init: %v", err)
	}
	defer s.Close()

	// Verify tables exist by querying them.
	for _, table := range []string{"meta", "samples", "app_samples"} {
		var name string
		err := s.db.QueryRowContext(ctx,
			"SELECT name FROM sqlite_master WHERE type='table' AND name=?", table,
		).Scan(&name)
		if err != nil {
			t.Errorf("table %q not found: %v", table, err)
		}
	}

	// Verify meta entries.
	var version string
	if err := s.db.QueryRowContext(ctx,
		"SELECT value FROM meta WHERE key=?", string(MetaKeySchemaVersion),
	).Scan(&version); err != nil {
		t.Fatalf("query schema_version: %v", err)
	}
	if version != SchemaVersion {
		t.Errorf("schema_version = %q, want %q", version, SchemaVersion)
	}

	var createdAt string
	if err := s.db.QueryRowContext(ctx,
		"SELECT value FROM meta WHERE key=?", string(MetaKeyCreatedAt),
	).Scan(&createdAt); err != nil {
		t.Fatalf("query created_at: %v", err)
	}
	if createdAt == "" {
		t.Error("created_at is empty")
	}
}

func TestInitExistingDBSucceeds(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "test.db")
	ctx := context.Background()
	policy := RetentionPolicy{MaxAge: 24 * time.Hour}

	// First init.
	s1 := NewSQLiteStore(dbPath)
	if err := s1.Init(ctx, policy); err != nil {
		t.Fatalf("first Init: %v", err)
	}
	s1.Close()

	// Second init on same DB should succeed.
	s2 := NewSQLiteStore(dbPath)
	if err := s2.Init(ctx, policy); err != nil {
		t.Fatalf("second Init: %v", err)
	}
	s2.Close()
}

func TestInitWrongSchemaVersion(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "test.db")
	ctx := context.Background()
	policy := RetentionPolicy{MaxAge: 24 * time.Hour}

	// Create DB with schema_version = "99".
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS meta (key TEXT PRIMARY KEY, value TEXT NOT NULL)`)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.ExecContext(ctx, `INSERT INTO meta (key, value) VALUES (?, ?)`,
		string(MetaKeySchemaVersion), "99")
	if err != nil {
		t.Fatal(err)
	}
	db.Close()

	s := NewSQLiteStore(dbPath)
	err = s.Init(ctx, policy)
	if err != ErrSchemaMismatch {
		t.Fatalf("expected ErrSchemaMismatch, got: %v", err)
	}
}

func TestWriteSampleAndQueryDrainHistory(t *testing.T) {
	s, ctx := newTestStore(t)
	defer s.Close()

	now := time.Now().Truncate(time.Second)
	sample := makeSample(now, 75, false, 8.5)
	apps := makeApps()

	if err := s.WriteSample(ctx, sample, apps); err != nil {
		t.Fatalf("WriteSample: %v", err)
	}

	from := now.Add(-1 * time.Minute)
	to := now.Add(1 * time.Minute)
	results, err := s.QueryDrainHistory(ctx, from, to)
	if err != nil {
		t.Fatalf("QueryDrainHistory: %v", err)
	}
	if len(results) != 1 {
		t.Fatalf("got %d results, want 1", len(results))
	}

	r := results[0]
	if !r.Timestamp.Equal(now) {
		t.Errorf("Timestamp = %v, want %v", r.Timestamp, now)
	}
	if r.BatteryPct != 75 {
		t.Errorf("BatteryPct = %d, want 75", r.BatteryPct)
	}
	if r.IsCharging != false {
		t.Errorf("IsCharging = %v, want false", r.IsCharging)
	}
	if r.WattsTotal != 8.5 {
		t.Errorf("WattsTotal = %f, want 8.5", r.WattsTotal)
	}
	if r.CPUW != 3.5 {
		t.Errorf("CPUW = %f, want 3.5", r.CPUW)
	}
	if r.GPUW != 1.2 {
		t.Errorf("GPUW = %f, want 1.2", r.GPUW)
	}
	if r.TempC != 35.2 {
		t.Errorf("TempC = %f, want 35.2", r.TempC)
	}
	if r.CycleCount != 42 {
		t.Errorf("CycleCount = %d, want 42", r.CycleCount)
	}
	if r.MaxCapPct != 95 {
		t.Errorf("MaxCapPct = %d, want 95", r.MaxCapPct)
	}
}

func TestWriteSampleIsChargingFlag(t *testing.T) {
	s, ctx := newTestStore(t)
	defer s.Close()

	now := time.Now().Truncate(time.Second)

	// Write a charging sample.
	chargingSample := makeSample(now, 80, true, 0.0)
	if err := s.WriteSample(ctx, chargingSample, nil); err != nil {
		t.Fatalf("WriteSample (charging): %v", err)
	}

	// Write a discharging sample 1 second later.
	dischargingSample := makeSample(now.Add(1*time.Second), 79, false, 5.0)
	if err := s.WriteSample(ctx, dischargingSample, nil); err != nil {
		t.Fatalf("WriteSample (discharging): %v", err)
	}

	// Verify raw DB values.
	var isChargingVal int
	err := s.db.QueryRowContext(ctx,
		"SELECT is_charging FROM samples WHERE timestamp = ?", now.Unix(),
	).Scan(&isChargingVal)
	if err != nil {
		t.Fatal(err)
	}
	if isChargingVal != 1 {
		t.Errorf("charging sample: is_charging = %d, want 1", isChargingVal)
	}

	err = s.db.QueryRowContext(ctx,
		"SELECT is_charging FROM samples WHERE timestamp = ?", now.Add(1*time.Second).Unix(),
	).Scan(&isChargingVal)
	if err != nil {
		t.Fatal(err)
	}
	if isChargingVal != 0 {
		t.Errorf("discharging sample: is_charging = %d, want 0", isChargingVal)
	}

	// Verify roundtrip through QueryDrainHistory.
	from := now.Add(-1 * time.Minute)
	to := now.Add(1 * time.Minute)
	results, err := s.QueryDrainHistory(ctx, from, to)
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 2 {
		t.Fatalf("got %d results, want 2", len(results))
	}
	if results[0].IsCharging != true {
		t.Error("first result should be charging")
	}
	if results[1].IsCharging != false {
		t.Error("second result should not be charging")
	}
}

func TestQueryDrainHistoryInvalidTimeRange(t *testing.T) {
	s, ctx := newTestStore(t)
	defer s.Close()

	now := time.Now()

	// from == to
	_, err := s.QueryDrainHistory(ctx, now, now)
	if err != ErrInvalidTimeRange {
		t.Errorf("from == to: got %v, want ErrInvalidTimeRange", err)
	}

	// from > to
	_, err = s.QueryDrainHistory(ctx, now.Add(time.Hour), now)
	if err != ErrInvalidTimeRange {
		t.Errorf("from > to: got %v, want ErrInvalidTimeRange", err)
	}
}

func TestQueryTopApps(t *testing.T) {
	s, ctx := newTestStore(t)
	defer s.Close()

	now := time.Now().Truncate(time.Second)

	// Write 3 samples with apps of varying energy consumption.
	for i := 0; i < 3; i++ {
		ts := now.Add(time.Duration(i) * time.Second)
		sample := makeSample(ts, 70-i, false, 10.0)
		apps := []model.AppGroup{
			{
				Name:        "HighEnergy",
				Coalition:   "com.high",
				Instances:   []model.ProcessInfo{{PID: 1}},
				TotalCPUPct: 50.0,
				EstWatts:    5.0,
			},
			{
				Name:        "MedEnergy",
				Coalition:   "com.med",
				Instances:   []model.ProcessInfo{{PID: 2}},
				TotalCPUPct: 20.0,
				EstWatts:    2.0,
			},
			{
				Name:        "LowEnergy",
				Coalition:   "com.low",
				Instances:   []model.ProcessInfo{{PID: 3}},
				TotalCPUPct: 5.0,
				EstWatts:    0.5,
			},
		}
		if err := s.WriteSample(ctx, sample, apps); err != nil {
			t.Fatalf("WriteSample[%d]: %v", i, err)
		}
	}

	from := now.Add(-1 * time.Minute)
	to := now.Add(1 * time.Minute)

	// Query top 2.
	results, err := s.QueryTopApps(ctx, from, to, 2)
	if err != nil {
		t.Fatalf("QueryTopApps: %v", err)
	}
	if len(results) != 2 {
		t.Fatalf("got %d results, want 2", len(results))
	}

	// Should be sorted by total energy descending.
	if results[0].AppName != "HighEnergy" {
		t.Errorf("first app = %q, want HighEnergy", results[0].AppName)
	}
	if results[1].AppName != "MedEnergy" {
		t.Errorf("second app = %q, want MedEnergy", results[1].AppName)
	}

	// HighEnergy: 3 samples * 5.0 = 15.0 total, 5.0 avg.
	if results[0].TotalWh != 15.0 {
		t.Errorf("HighEnergy TotalWh = %f, want 15.0", results[0].TotalWh)
	}
	if results[0].AvgWatts != 5.0 {
		t.Errorf("HighEnergy AvgWatts = %f, want 5.0", results[0].AvgWatts)
	}
	if results[0].SampleCount != 3 {
		t.Errorf("HighEnergy SampleCount = %d, want 3", results[0].SampleCount)
	}
	if results[0].Coalition != "com.high" {
		t.Errorf("HighEnergy Coalition = %q, want com.high", results[0].Coalition)
	}

	// Validate time range check.
	_, err = s.QueryTopApps(ctx, to, from, 10)
	if err != ErrInvalidTimeRange {
		t.Errorf("invalid range: got %v, want ErrInvalidTimeRange", err)
	}
}

func TestQueryHealthTrend(t *testing.T) {
	s, ctx := newTestStore(t)
	defer s.Close()

	now := time.Now().Truncate(time.Second)

	// Write samples with varying health and cycle counts.
	for i := 0; i < 3; i++ {
		ts := now.Add(time.Duration(i) * time.Second)
		sample := makeSample(ts, 80, false, 5.0)
		sample.Battery.CycleCount = 40 + i
		sample.Battery.HealthPct = 97 - i
		if err := s.WriteSample(ctx, sample, nil); err != nil {
			t.Fatalf("WriteSample[%d]: %v", i, err)
		}
	}

	from := now.Add(-1 * time.Minute)
	to := now.Add(1 * time.Minute)

	results, err := s.QueryHealthTrend(ctx, from, to)
	if err != nil {
		t.Fatalf("QueryHealthTrend: %v", err)
	}
	if len(results) != 3 {
		t.Fatalf("got %d results, want 3", len(results))
	}

	// Verify order and values.
	for i, r := range results {
		expectedCycle := 40 + i
		expectedHealth := float64(97 - i)
		if r.CycleCount != expectedCycle {
			t.Errorf("result[%d].CycleCount = %d, want %d", i, r.CycleCount, expectedCycle)
		}
		if r.HealthPct != expectedHealth {
			t.Errorf("result[%d].HealthPct = %f, want %f", i, r.HealthPct, expectedHealth)
		}
		expectedTs := now.Add(time.Duration(i) * time.Second)
		if !r.Timestamp.Equal(expectedTs) {
			t.Errorf("result[%d].Timestamp = %v, want %v", i, r.Timestamp, expectedTs)
		}
	}

	// Validate time range check.
	_, err = s.QueryHealthTrend(ctx, to, from)
	if err != ErrInvalidTimeRange {
		t.Errorf("invalid range: got %v, want ErrInvalidTimeRange", err)
	}
}

func TestPrune(t *testing.T) {
	s, ctx := newTestStore(t)
	defer s.Close()

	now := time.Now().Truncate(time.Second)

	// Write an old sample (2 days ago) and a recent sample.
	oldTs := now.Add(-48 * time.Hour)
	newTs := now.Add(-1 * time.Hour)

	oldSample := makeSample(oldTs, 60, false, 10.0)
	oldApps := []model.AppGroup{
		{
			Name:      "OldApp",
			Coalition: "com.old",
			Instances: []model.ProcessInfo{{PID: 1}},
			EstWatts:  3.0,
		},
	}
	if err := s.WriteSample(ctx, oldSample, oldApps); err != nil {
		t.Fatalf("WriteSample (old): %v", err)
	}

	newSample := makeSample(newTs, 90, false, 5.0)
	newApps := []model.AppGroup{
		{
			Name:      "NewApp",
			Coalition: "com.new",
			Instances: []model.ProcessInfo{{PID: 2}},
			EstWatts:  1.0,
		},
	}
	if err := s.WriteSample(ctx, newSample, newApps); err != nil {
		t.Fatalf("WriteSample (new): %v", err)
	}

	// Prune with MaxAge = 24h (the test store default).
	if err := s.Prune(ctx); err != nil {
		t.Fatalf("Prune: %v", err)
	}

	// Old sample should be gone.
	from := oldTs.Add(-1 * time.Minute)
	to := now.Add(1 * time.Minute)
	results, err := s.QueryDrainHistory(ctx, from, to)
	if err != nil {
		t.Fatalf("QueryDrainHistory after prune: %v", err)
	}
	if len(results) != 1 {
		t.Fatalf("got %d results, want 1 (old pruned)", len(results))
	}
	if !results[0].Timestamp.Equal(newTs) {
		t.Errorf("remaining sample at %v, want %v", results[0].Timestamp, newTs)
	}

	// Old app_samples should be gone too.
	var appCount int
	err = s.db.QueryRowContext(ctx,
		"SELECT COUNT(*) FROM app_samples WHERE timestamp = ?", oldTs.Unix(),
	).Scan(&appCount)
	if err != nil {
		t.Fatal(err)
	}
	if appCount != 0 {
		t.Errorf("old app_samples count = %d, want 0", appCount)
	}

	// New app_samples should remain.
	err = s.db.QueryRowContext(ctx,
		"SELECT COUNT(*) FROM app_samples WHERE timestamp = ?", newTs.Unix(),
	).Scan(&appCount)
	if err != nil {
		t.Fatal(err)
	}
	if appCount != 1 {
		t.Errorf("new app_samples count = %d, want 1", appCount)
	}
}

func TestAsReportDataSource(t *testing.T) {
	s, ctx := newTestStore(t)
	defer s.Close()

	now := time.Now().Truncate(time.Second)

	sample := makeSample(now, 75, false, 8.5)
	apps := makeApps()
	if err := s.WriteSample(ctx, sample, apps); err != nil {
		t.Fatalf("WriteSample: %v", err)
	}

	ds := s.AsReportDataSource()

	// Verify it satisfies the interface.
	var _ model.ReportDataSource = ds

	from := now.Add(-1 * time.Minute)
	to := now.Add(1 * time.Minute)

	// QueryDrainHistory -> DrainPoint.
	drainPoints, err := ds.QueryDrainHistory(ctx, from, to)
	if err != nil {
		t.Fatalf("ReportDataSource.QueryDrainHistory: %v", err)
	}
	if len(drainPoints) != 1 {
		t.Fatalf("got %d drain points, want 1", len(drainPoints))
	}
	if drainPoints[0].Watts != 8.5 {
		t.Errorf("DrainPoint.Watts = %f, want 8.5", drainPoints[0].Watts)
	}
	if !drainPoints[0].Timestamp.Equal(now) {
		t.Errorf("DrainPoint.Timestamp = %v, want %v", drainPoints[0].Timestamp, now)
	}

	// QueryTopApps.
	topApps, err := ds.QueryTopApps(ctx, from, to, 10)
	if err != nil {
		t.Fatalf("ReportDataSource.QueryTopApps: %v", err)
	}
	if len(topApps) != 2 {
		t.Fatalf("got %d top apps, want 2", len(topApps))
	}
	// Safari has higher est_watts (2.5) than Terminal (0.3).
	if topApps[0].AppName != "Safari" {
		t.Errorf("top app = %q, want Safari", topApps[0].AppName)
	}

	// QueryHealthTrend.
	healthTrend, err := ds.QueryHealthTrend(ctx, from, to)
	if err != nil {
		t.Fatalf("ReportDataSource.QueryHealthTrend: %v", err)
	}
	if len(healthTrend) != 1 {
		t.Fatalf("got %d health points, want 1", len(healthTrend))
	}
	if healthTrend[0].CycleCount != 42 {
		t.Errorf("HealthTrend.CycleCount = %d, want 42", healthTrend[0].CycleCount)
	}
}

func TestClosePreventsOperations(t *testing.T) {
	s, ctx := newTestStore(t)

	if err := s.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	// All operations should return ErrStoreClosed.
	now := time.Now()
	from := now.Add(-time.Hour)
	to := now

	sample := makeSample(now, 50, false, 5.0)
	if err := s.WriteSample(ctx, sample, nil); err != ErrStoreClosed {
		t.Errorf("WriteSample after close: got %v, want ErrStoreClosed", err)
	}

	_, err := s.QueryDrainHistory(ctx, from, to)
	if err != ErrStoreClosed {
		t.Errorf("QueryDrainHistory after close: got %v, want ErrStoreClosed", err)
	}

	_, err = s.QueryTopApps(ctx, from, to, 10)
	if err != ErrStoreClosed {
		t.Errorf("QueryTopApps after close: got %v, want ErrStoreClosed", err)
	}

	_, err = s.QueryHealthTrend(ctx, from, to)
	if err != ErrStoreClosed {
		t.Errorf("QueryHealthTrend after close: got %v, want ErrStoreClosed", err)
	}

	if err := s.Prune(ctx); err != ErrStoreClosed {
		t.Errorf("Prune after close: got %v, want ErrStoreClosed", err)
	}
}

func TestTimestampsStoredAsUnixSeconds(t *testing.T) {
	s, ctx := newTestStore(t)
	defer s.Close()

	// Use a specific known time.
	ts := time.Date(2025, 6, 15, 10, 30, 0, 0, time.UTC)
	expectedUnix := ts.Unix()

	sample := makeSample(ts, 85, false, 7.0)
	apps := makeApps()
	if err := s.WriteSample(ctx, sample, apps); err != nil {
		t.Fatalf("WriteSample: %v", err)
	}

	// Read raw timestamp from samples table.
	var rawTs int64
	err := s.db.QueryRowContext(ctx,
		"SELECT timestamp FROM samples LIMIT 1",
	).Scan(&rawTs)
	if err != nil {
		t.Fatal(err)
	}
	if rawTs != expectedUnix {
		t.Errorf("samples.timestamp = %d, want %d (Unix seconds)", rawTs, expectedUnix)
	}

	// Read raw timestamp from app_samples table.
	err = s.db.QueryRowContext(ctx,
		"SELECT timestamp FROM app_samples LIMIT 1",
	).Scan(&rawTs)
	if err != nil {
		t.Fatal(err)
	}
	if rawTs != expectedUnix {
		t.Errorf("app_samples.timestamp = %d, want %d (Unix seconds)", rawTs, expectedUnix)
	}
}
