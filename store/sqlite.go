package store

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"batteye/model"

	_ "modernc.org/sqlite"
)

// SQLiteStore implements the Store interface using modernc.org/sqlite.
type SQLiteStore struct {
	dbPath string
	db     *sql.DB
	policy RetentionPolicy
	closed bool
}

// NewSQLiteStore creates a new SQLiteStore for the given database path.
// Call Init to open the database and create tables.
func NewSQLiteStore(dbPath string) *SQLiteStore {
	return &SQLiteStore{dbPath: dbPath}
}

// Init opens the SQLite database, creates tables/indexes, and validates schema version.
func (s *SQLiteStore) Init(ctx context.Context, policy RetentionPolicy) error {
	s.policy = policy

	db, err := sql.Open("sqlite", s.dbPath)
	if err != nil {
		return fmt.Errorf("open database: %w", err)
	}
	s.db = db

	// Enable WAL mode for better concurrent read performance.
	if _, err := db.ExecContext(ctx, "PRAGMA journal_mode=WAL"); err != nil {
		return fmt.Errorf("set journal mode: %w", err)
	}

	// Create tables.
	if err := s.createTables(ctx); err != nil {
		return fmt.Errorf("create tables: %w", err)
	}

	// Check or set schema version.
	if err := s.ensureSchemaVersion(ctx); err != nil {
		return err
	}

	return nil
}

func (s *SQLiteStore) createTables(ctx context.Context) error {
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS meta (
			key   TEXT PRIMARY KEY,
			value TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS samples (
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
		)`,
		`CREATE TABLE IF NOT EXISTS app_samples (
			timestamp   INTEGER NOT NULL,
			app_name    TEXT NOT NULL,
			coalition   TEXT NOT NULL,
			cpu_pct     REAL NOT NULL,
			est_watts   REAL NOT NULL,
			pid_count   INTEGER NOT NULL,
			PRIMARY KEY (timestamp, app_name, coalition)
		)`,
		`CREATE INDEX IF NOT EXISTS idx_samples_time ON samples(timestamp)`,
		`CREATE INDEX IF NOT EXISTS idx_app_samples_time ON app_samples(timestamp)`,
	}

	for _, stmt := range stmts {
		if _, err := s.db.ExecContext(ctx, stmt); err != nil {
			return fmt.Errorf("exec %q: %w", stmt[:40], err)
		}
	}
	return nil
}

func (s *SQLiteStore) ensureSchemaVersion(ctx context.Context) error {
	var version string
	err := s.db.QueryRowContext(ctx,
		"SELECT value FROM meta WHERE key = ?",
		string(MetaKeySchemaVersion),
	).Scan(&version)

	if err == sql.ErrNoRows {
		// First creation: write schema_version and created_at.
		now := time.Now().UTC().Format(time.RFC3339)
		if _, err := s.db.ExecContext(ctx,
			"INSERT INTO meta (key, value) VALUES (?, ?)",
			string(MetaKeySchemaVersion), SchemaVersion,
		); err != nil {
			return fmt.Errorf("insert schema_version: %w", err)
		}
		if _, err := s.db.ExecContext(ctx,
			"INSERT INTO meta (key, value) VALUES (?, ?)",
			string(MetaKeyCreatedAt), now,
		); err != nil {
			return fmt.Errorf("insert created_at: %w", err)
		}
		return nil
	}
	if err != nil {
		return fmt.Errorf("query schema_version: %w", err)
	}

	if version != SchemaVersion {
		return ErrSchemaMismatch
	}
	return nil
}

// WriteSample inserts a sample and its associated app groups atomically.
func (s *SQLiteStore) WriteSample(ctx context.Context, sample model.Sample, apps []model.AppGroup) error {
	if s.closed {
		return ErrStoreClosed
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback()

	ts := sample.Timestamp.Unix()
	charging := 0
	if sample.Battery.IsCharging {
		charging = 1
	}

	_, err = tx.ExecContext(ctx,
		`INSERT INTO samples (timestamp, battery_pct, is_charging, watts_total,
			cpu_w, gpu_w, temp_c, voltage_mv, amperage_ma, cycle_count, max_cap_pct)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		ts,
		sample.Battery.CurrentPercent,
		charging,
		sample.Battery.WattsDrain,
		sample.Power.CPUW,
		sample.Power.GPUW,
		sample.Battery.TemperatureC,
		sample.Battery.VoltageMV,
		sample.Battery.AmperageMA,
		sample.Battery.CycleCount,
		sample.Battery.HealthPct,
	)
	if err != nil {
		return fmt.Errorf("insert sample: %w", err)
	}

	for _, app := range apps {
		_, err = tx.ExecContext(ctx,
			`INSERT INTO app_samples (timestamp, app_name, coalition, cpu_pct, est_watts, pid_count)
			 VALUES (?, ?, ?, ?, ?, ?)`,
			ts,
			app.Name,
			app.Coalition,
			app.TotalCPUPct,
			app.EstWatts,
			len(app.Instances),
		)
		if err != nil {
			return fmt.Errorf("insert app_sample %q: %w", app.Name, err)
		}
	}

	return tx.Commit()
}

// QueryDrainHistory returns stored samples within the given time range.
func (s *SQLiteStore) QueryDrainHistory(ctx context.Context, from, to time.Time) ([]StoredSample, error) {
	if s.closed {
		return nil, ErrStoreClosed
	}
	if !from.Before(to) {
		return nil, ErrInvalidTimeRange
	}

	rows, err := s.db.QueryContext(ctx,
		`SELECT timestamp, battery_pct, is_charging, watts_total,
			cpu_w, gpu_w, temp_c, voltage_mv, amperage_ma, cycle_count, max_cap_pct
		 FROM samples
		 WHERE timestamp BETWEEN ? AND ?
		 ORDER BY timestamp ASC`,
		from.Unix(), to.Unix(),
	)
	if err != nil {
		return nil, fmt.Errorf("query drain history: %w", err)
	}
	defer rows.Close()

	var result []StoredSample
	for rows.Next() {
		var (
			ts         int64
			isCharging int
			ss         StoredSample
		)
		if err := rows.Scan(
			&ts, &ss.BatteryPct, &isCharging, &ss.WattsTotal,
			&ss.CPUW, &ss.GPUW, &ss.TempC, &ss.VoltageMV, &ss.AmperageMA,
			&ss.CycleCount, &ss.MaxCapPct,
		); err != nil {
			return nil, fmt.Errorf("scan row: %w", err)
		}
		ss.Timestamp = time.Unix(ts, 0)
		ss.IsCharging = isCharging != 0
		result = append(result, ss)
	}
	return result, rows.Err()
}

// QueryTopApps returns the top energy-consuming apps within the time range.
func (s *SQLiteStore) QueryTopApps(ctx context.Context, from, to time.Time, limit int) ([]model.AppEnergyPoint, error) {
	if s.closed {
		return nil, ErrStoreClosed
	}
	if !from.Before(to) {
		return nil, ErrInvalidTimeRange
	}

	rows, err := s.db.QueryContext(ctx,
		`SELECT app_name, coalition,
			SUM(est_watts) as total_energy,
			AVG(est_watts) as avg_watts,
			COUNT(*) as sample_count
		 FROM app_samples
		 WHERE timestamp BETWEEN ? AND ?
		 GROUP BY app_name, coalition
		 ORDER BY total_energy DESC
		 LIMIT ?`,
		from.Unix(), to.Unix(), limit,
	)
	if err != nil {
		return nil, fmt.Errorf("query top apps: %w", err)
	}
	defer rows.Close()

	var result []model.AppEnergyPoint
	for rows.Next() {
		var p model.AppEnergyPoint
		if err := rows.Scan(&p.AppName, &p.Coalition, &p.TotalWh, &p.AvgWatts, &p.SampleCount); err != nil {
			return nil, fmt.Errorf("scan row: %w", err)
		}
		result = append(result, p)
	}
	return result, rows.Err()
}

// QueryHealthTrend returns health trend points within the time range.
func (s *SQLiteStore) QueryHealthTrend(ctx context.Context, from, to time.Time) ([]model.HealthTrendPoint, error) {
	if s.closed {
		return nil, ErrStoreClosed
	}
	if !from.Before(to) {
		return nil, ErrInvalidTimeRange
	}

	rows, err := s.db.QueryContext(ctx,
		`SELECT timestamp, cycle_count, max_cap_pct
		 FROM samples
		 WHERE timestamp BETWEEN ? AND ?
		 ORDER BY timestamp ASC`,
		from.Unix(), to.Unix(),
	)
	if err != nil {
		return nil, fmt.Errorf("query health trend: %w", err)
	}
	defer rows.Close()

	var result []model.HealthTrendPoint
	for rows.Next() {
		var (
			ts  int64
			htp model.HealthTrendPoint
		)
		if err := rows.Scan(&ts, &htp.CycleCount, &htp.HealthPct); err != nil {
			return nil, fmt.Errorf("scan row: %w", err)
		}
		htp.Timestamp = time.Unix(ts, 0)
		result = append(result, htp)
	}
	return result, rows.Err()
}

// Prune deletes samples and app_samples older than the retention policy MaxAge.
func (s *SQLiteStore) Prune(ctx context.Context) error {
	if s.closed {
		return ErrStoreClosed
	}

	cutoff := time.Now().Add(-s.policy.MaxAge).Unix()

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback()

	if _, err := tx.ExecContext(ctx, "DELETE FROM app_samples WHERE timestamp < ?", cutoff); err != nil {
		return fmt.Errorf("prune app_samples: %w", err)
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM samples WHERE timestamp < ?", cutoff); err != nil {
		return fmt.Errorf("prune samples: %w", err)
	}

	return tx.Commit()
}

// Close closes the database connection.
func (s *SQLiteStore) Close() error {
	if s.closed {
		return nil
	}
	s.closed = true
	if s.db != nil {
		return s.db.Close()
	}
	return nil
}

// AsReportDataSource returns an adapter implementing model.ReportDataSource.
func (s *SQLiteStore) AsReportDataSource() model.ReportDataSource {
	return &reportDataSourceAdapter{store: s}
}

// reportDataSourceAdapter adapts SQLiteStore to model.ReportDataSource.
type reportDataSourceAdapter struct {
	store *SQLiteStore
}

func (a *reportDataSourceAdapter) QueryDrainHistory(ctx context.Context, from, to time.Time) ([]model.DrainPoint, error) {
	samples, err := a.store.QueryDrainHistory(ctx, from, to)
	if err != nil {
		return nil, err
	}

	points := make([]model.DrainPoint, len(samples))
	for i, s := range samples {
		points[i] = model.DrainPoint{
			Timestamp: s.Timestamp,
			Watts:     s.WattsTotal,
		}
	}
	return points, nil
}

func (a *reportDataSourceAdapter) QueryTopApps(ctx context.Context, from, to time.Time, limit int) ([]model.AppEnergyPoint, error) {
	return a.store.QueryTopApps(ctx, from, to, limit)
}

func (a *reportDataSourceAdapter) QueryHealthTrend(ctx context.Context, from, to time.Time) ([]model.HealthTrendPoint, error) {
	return a.store.QueryHealthTrend(ctx, from, to)
}
