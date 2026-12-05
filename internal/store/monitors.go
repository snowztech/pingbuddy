package store

import (
	"context"
	"time"
)

const (
	StatusPending = "pending"
	StatusUp      = "up"
	StatusDown    = "down"
)

type Monitor struct {
	ID              int64
	URL             string
	IntervalMinutes int
	ExpectStatus    int    // the only status that counts as up, like 200. Zero keeps the default set
	ExpectBody      string // text the page must contain to count as up, like "ok"
	Paused          bool
	Status          string
	NextCheck       time.Time
}

type Check struct {
	MonitorID  int64
	At         time.Time
	Up         bool
	ResponseMS int64
	Error      string
}

func (s *Store) AddMonitor(ctx context.Context, m Monitor) (int64, error) {
	res, err := s.db.ExecContext(ctx,
		`INSERT INTO monitors (url, interval_minutes, expect_status, expect_body) VALUES (?, ?, ?, ?)`,
		m.URL, m.IntervalMinutes, m.ExpectStatus, m.ExpectBody)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// ClaimDueMonitors returns the monitors whose check is due and moves their next
// check one interval ahead, so a check that is still running isn't picked twice.
func (s *Store) ClaimDueMonitors(ctx context.Context, now time.Time) ([]Monitor, error) {
	rows, err := s.db.QueryContext(ctx,
		`UPDATE monitors SET next_check = ? + interval_minutes * 60
		 WHERE paused = 0 AND next_check <= ?
		 RETURNING id, url, interval_minutes, expect_status, expect_body, status`,
		now.Unix(), now.Unix())
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var due []Monitor
	for rows.Next() {
		var m Monitor
		if err := rows.Scan(&m.ID, &m.URL, &m.IntervalMinutes, &m.ExpectStatus, &m.ExpectBody, &m.Status); err != nil {
			return nil, err
		}
		due = append(due, m)
	}
	return due, rows.Err()
}

// RecordCheck saves a check and the monitor's new status in one go.
func (s *Store) RecordCheck(ctx context.Context, c Check) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	status := StatusDown
	if c.Up {
		status = StatusUp
	}
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO checks (monitor_id, at, up, response_ms, error) VALUES (?, ?, ?, ?, ?)`,
		c.MonitorID, c.At.Unix(), c.Up, c.ResponseMS, c.Error); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE monitors SET status = ? WHERE id = ?`, status, c.MonitorID); err != nil {
		return err
	}
	return tx.Commit()
}
