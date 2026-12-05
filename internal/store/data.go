package store

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"time"
)

// DefaultRetentionDays matches the 90-day history bars, so a fresh install
// never shows a bar it already deleted.
const DefaultRetentionDays = 90

func (s *Store) RetentionDays(ctx context.Context) (int, error) {
	v, err := s.setting(ctx, "retention_days", strconv.Itoa(DefaultRetentionDays))
	if err != nil {
		return 0, err
	}
	return strconv.Atoi(v)
}

func (s *Store) SetRetentionDays(ctx context.Context, days int) error {
	return s.setSetting(ctx, "retention_days", strconv.Itoa(days))
}

// UpdateCheck says whether PingBuddy may ask GitHub for new versions. On by default.
func (s *Store) UpdateCheck(ctx context.Context) (bool, error) {
	v, err := s.setting(ctx, "update_check", "on")
	return v == "on", err
}

func (s *Store) SetUpdateCheck(ctx context.Context, on bool) error {
	v := "off"
	if on {
		v = "on"
	}
	return s.setSetting(ctx, "update_check", v)
}

// EmailSetup is how to send email when it's set up in the dashboard, as JSON,
// or empty.
func (s *Store) EmailSetup(ctx context.Context) (string, error) {
	return s.setting(ctx, "email", "")
}

func (s *Store) SetEmailSetup(ctx context.Context, raw string) error {
	return s.setSetting(ctx, "email", raw)
}

func (s *Store) setSetting(ctx context.Context, key, value string) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO settings (key, value) VALUES (?, ?) ON CONFLICT (key) DO UPDATE SET value = excluded.value`, key, value)
	return err
}

func (s *Store) setting(ctx context.Context, key, fallback string) (string, error) {
	var v string
	err := s.db.QueryRowContext(ctx, `SELECT value FROM settings WHERE key = ?`, key).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return fallback, nil
	}
	return v, err
}

// Prune deletes checks and job runs older than before and says how many went.
// ponytail: deleting by time scans the tables, since the indexes lead with the
// monitor or job. Fine hourly up to millions of rows; add an index on at if not.
func (s *Store) Prune(ctx context.Context, before time.Time) (int64, error) {
	var total int64
	for _, q := range []string{`DELETE FROM checks WHERE at < ?`, `DELETE FROM job_runs WHERE at < ?`} {
		res, err := s.db.ExecContext(ctx, q, before.Unix())
		if err != nil {
			return total, err
		}
		n, _ := res.RowsAffected()
		total += n
	}
	return total, nil
}

// ClearHistory deletes the checks of one monitor, or every check and job run
// when monitorID is 0. Monitors, jobs, channels and the account stay, so it's
// a fresh start after testing rather than a reset.
func (s *Store) ClearHistory(ctx context.Context, monitorID int64) error {
	if monitorID != 0 {
		_, err := s.db.ExecContext(ctx, `DELETE FROM checks WHERE monitor_id = ?`, monitorID)
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, q := range []string{`DELETE FROM checks`, `DELETE FROM job_runs`} {
		if _, err := tx.ExecContext(ctx, q); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// DataStats describes what's on disk, for the Data section in Settings.
type DataStats struct {
	Dir         string     `json:"dir"`
	SizeBytes   int64      `json:"size_bytes"`
	Checks      int64      `json:"checks"`
	JobRuns     int64      `json:"job_runs"`
	OldestCheck *time.Time `json:"oldest_check"`
}

func (s *Store) Stats(ctx context.Context) (DataStats, error) {
	st := DataStats{Dir: s.dir}
	if abs, err := filepath.Abs(s.dir); err == nil {
		st.Dir = abs
	}
	var oldest sql.NullInt64
	err := s.db.QueryRowContext(ctx,
		`SELECT (SELECT count(*) FROM checks), (SELECT count(*) FROM job_runs), (SELECT min(at) FROM checks)`).
		Scan(&st.Checks, &st.JobRuns, &oldest)
	if err != nil {
		return st, err
	}
	if oldest.Valid {
		t := time.Unix(oldest.Int64, 0)
		st.OldestCheck = &t
	}
	// The WAL holds recent writes until a checkpoint, so it counts too.
	for _, name := range []string{"pingbuddy.db", "pingbuddy.db-wal"} {
		if fi, err := os.Stat(filepath.Join(s.dir, name)); err == nil {
			st.SizeBytes += fi.Size()
		}
	}
	return st, nil
}

// Backup writes a consistent copy of the database to path, which must not
// exist yet. PingBuddy keeps running while it copies.
func (s *Store) Backup(ctx context.Context, path string) error {
	_, err := s.db.ExecContext(ctx, `VACUUM INTO ?`, path)
	return err
}
