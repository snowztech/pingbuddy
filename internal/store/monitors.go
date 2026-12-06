package store

import (
	"context"
	"database/sql"
	"strconv"
	"strings"
	"time"
)

const (
	StatusPending = "pending"
	StatusUp      = "up"
	StatusDown    = "down"
)

type Monitor struct {
	ID              int64      `json:"id"`
	URL             string     `json:"url"`
	Name            string     `json:"name"` // what people call it, empty to show the URL
	IntervalMinutes int        `json:"interval_minutes"`
	ExpectStatus    int        `json:"expect_status"` // the only status that counts as up, like 200. Zero keeps the default set
	ExpectBody      string     `json:"expect_body"`   // text the page must contain to count as up, like "ok"
	Paused          bool       `json:"paused"`
	AlertAll        bool       `json:"alert_all"` // alert every channel, including ones added later
	Channels        []int64    `json:"channels"`  // the channels it alerts when AlertAll is off
	Status          string     `json:"status"`
	NextCheck       time.Time  `json:"next_check"`
	CertExpires     *time.Time `json:"cert_expires"` // when its TLS certificate expires, nil over plain http or before the first check
	CertWarned      int        `json:"-"`            // the last expiry warning sent, in days before: 14, 3, or 0 for none

	// Filled by Monitors and GetMonitor, from the checks.
	LastCheck *Check `json:"last_check"`
	Uptime    Uptime `json:"uptime"`
}

// Uptime is the share of checks that were up, in percent. Nil means no checks in that window.
type Uptime struct {
	Day   *float64 `json:"day"`
	Week  *float64 `json:"week"`
	Month *float64 `json:"month"`
}

type Check struct {
	MonitorID  int64     `json:"-"`
	At         time.Time `json:"at"`
	Up         bool      `json:"up"`
	ResponseMS int64     `json:"response_ms"`
	Error      string    `json:"error"`
}

func (s *Store) AddMonitor(ctx context.Context, m Monitor) (int64, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx,
		`INSERT INTO monitors (url, name, interval_minutes, expect_status, expect_body, paused, alert_all, next_check) VALUES (?, ?, ?, ?, ?, ?, ?, unixepoch())`,
		m.URL, m.Name, m.IntervalMinutes, m.ExpectStatus, m.ExpectBody, m.Paused, m.AlertAll)
	if err != nil {
		return 0, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, err
	}
	if err := setChannels(ctx, tx, id, m.Channels); err != nil {
		return 0, err
	}
	return id, tx.Commit()
}

// setChannels replaces the channels a monitor picked. Ids of channels that
// don't exist are skipped.
func setChannels(ctx context.Context, tx *sql.Tx, monitorID int64, channels []int64) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM monitor_channels WHERE monitor_id = ?`, monitorID); err != nil {
		return err
	}
	for _, c := range channels {
		if _, err := tx.ExecContext(ctx,
			`INSERT OR IGNORE INTO monitor_channels (monitor_id, channel_id) SELECT ?, id FROM channels WHERE id = ?`,
			monitorID, c); err != nil {
			return err
		}
	}
	return nil
}

// ClaimDueMonitors returns the monitors whose check is due and moves their next
// check one interval ahead, so a check that is still running isn't picked twice.
func (s *Store) ClaimDueMonitors(ctx context.Context, now time.Time) ([]Monitor, error) {
	rows, err := s.db.QueryContext(ctx,
		`UPDATE monitors SET next_check = ? + interval_minutes * 60
		 WHERE paused = 0 AND next_check <= ?
		 RETURNING id, url, name, interval_minutes, expect_status, expect_body, status, cert_expires, cert_warned`,
		now.Unix(), now.Unix())
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var due []Monitor
	for rows.Next() {
		var m Monitor
		var cert int64
		if err := rows.Scan(&m.ID, &m.URL, &m.Name, &m.IntervalMinutes, &m.ExpectStatus, &m.ExpectBody, &m.Status, &cert, &m.CertWarned); err != nil {
			return nil, err
		}
		m.CertExpires = unixOrNil(cert)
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

// Monitors returns every monitor with its last check and uptime, oldest first.
func (s *Store) Monitors(ctx context.Context, now time.Time) ([]Monitor, error) {
	return s.monitors(ctx, now, 0)
}

func (s *Store) GetMonitor(ctx context.Context, id int64, now time.Time) (Monitor, error) {
	list, err := s.monitors(ctx, now, id)
	if err != nil {
		return Monitor{}, err
	}
	if len(list) == 0 {
		return Monitor{}, ErrNotFound
	}
	return list[0], nil
}

// monitors lists one monitor when id is set, or all of them when it's 0.
func (s *Store) monitors(ctx context.Context, now time.Time, id int64) ([]Monitor, error) {
	day, week, month := now.Add(-24*time.Hour).Unix(), now.Add(-7*24*time.Hour).Unix(), now.Add(-30*24*time.Hour).Unix()
	rows, err := s.db.QueryContext(ctx, `
		SELECT m.id, m.url, m.name, m.interval_minutes, m.expect_status, m.expect_body, m.paused, m.status, m.next_check, m.cert_expires,
		       m.alert_all, (SELECT group_concat(channel_id) FROM monitor_channels WHERE monitor_id = m.id),
		       l.at, l.up, l.response_ms, l.error,
		       (SELECT avg(up) * 100 FROM checks WHERE monitor_id = m.id AND at >= ?1),
		       (SELECT avg(up) * 100 FROM checks WHERE monitor_id = m.id AND at >= ?2),
		       (SELECT avg(up) * 100 FROM checks WHERE monitor_id = m.id AND at >= ?3)
		FROM monitors m
		LEFT JOIN checks l ON l.id = (SELECT max(id) FROM checks WHERE monitor_id = m.id)
		WHERE ?4 = 0 OR m.id = ?4
		ORDER BY m.id`, day, week, month, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := []Monitor{}
	for rows.Next() {
		var m Monitor
		var next, cert int64
		var at, responseMS sql.NullInt64
		var up sql.NullBool
		var lastErr sql.NullString
		var d, w, mo sql.NullFloat64
		var channels sql.NullString
		if err := rows.Scan(&m.ID, &m.URL, &m.Name, &m.IntervalMinutes, &m.ExpectStatus, &m.ExpectBody, &m.Paused, &m.Status, &next, &cert,
			&m.AlertAll, &channels,
			&at, &up, &responseMS, &lastErr, &d, &w, &mo); err != nil {
			return nil, err
		}
		m.NextCheck = time.Unix(next, 0)
		m.CertExpires = unixOrNil(cert)
		m.Channels = []int64{}
		for _, id := range strings.Split(channels.String, ",") {
			if n, err := strconv.ParseInt(id, 10, 64); err == nil {
				m.Channels = append(m.Channels, n)
			}
		}
		if at.Valid {
			m.LastCheck = &Check{MonitorID: m.ID, At: time.Unix(at.Int64, 0), Up: up.Bool, ResponseMS: responseMS.Int64, Error: lastErr.String}
		}
		m.Uptime = Uptime{Day: ptr(d), Week: ptr(w), Month: ptr(mo)}
		list = append(list, m)
	}
	return list, rows.Err()
}

// SetCert saves when a monitor's certificate expires and the last warning sent for it.
func (s *Store) SetCert(ctx context.Context, id int64, expires time.Time, warned int) error {
	_, err := s.db.ExecContext(ctx, `UPDATE monitors SET cert_expires = ?, cert_warned = ? WHERE id = ?`, expires.Unix(), warned, id)
	return err
}

func unixOrNil(sec int64) *time.Time {
	if sec == 0 {
		return nil
	}
	t := time.Unix(sec, 0)
	return &t
}

// UpdateMonitor saves the settings of a monitor and checks it again soon.
// A new URL starts over as pending, so the first check of it doesn't alert.
func (s *Store) UpdateMonitor(ctx context.Context, m Monitor) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `
		UPDATE monitors SET
			status = CASE WHEN url = ?1 THEN status ELSE 'pending' END,
			cert_expires = CASE WHEN url = ?1 THEN cert_expires ELSE 0 END,
			cert_warned = CASE WHEN url = ?1 THEN cert_warned ELSE 0 END,
			url = ?1, interval_minutes = ?2, expect_status = ?3, expect_body = ?4, paused = ?5, alert_all = ?6, next_check = unixepoch(), name = ?8
		WHERE id = ?7`,
		m.URL, m.IntervalMinutes, m.ExpectStatus, m.ExpectBody, m.Paused, m.AlertAll, m.ID, m.Name)
	if err := oneRow(res, err); err != nil {
		return err
	}
	if err := setChannels(ctx, tx, m.ID, m.Channels); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) DeleteMonitor(ctx context.Context, id int64) error {
	return oneRow(s.db.ExecContext(ctx, `DELETE FROM monitors WHERE id = ?`, id))
}

// Checks returns the checks of a monitor since a time, newest first, at most limit of them.
func (s *Store) Checks(ctx context.Context, monitorID int64, since time.Time, limit int) ([]Check, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT at, up, response_ms, error FROM checks WHERE monitor_id = ? AND at >= ? ORDER BY at DESC LIMIT ?`,
		monitorID, since.Unix(), limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := []Check{}
	for rows.Next() {
		c := Check{MonitorID: monitorID}
		var at int64
		if err := rows.Scan(&at, &c.Up, &c.ResponseMS, &c.Error); err != nil {
			return nil, err
		}
		c.At = time.Unix(at, 0)
		list = append(list, c)
	}
	return list, rows.Err()
}

func ptr(f sql.NullFloat64) *float64 {
	if !f.Valid {
		return nil
	}
	return &f.Float64
}

// oneRow turns an update or delete that touched nothing into ErrNotFound.
func oneRow(res sql.Result, err error) error {
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err == nil && n == 0 {
		err = ErrNotFound
	}
	return err
}

// Day sums up one day of checks, for the 90-day history bars.
type Day struct {
	Date   string  `json:"date"` // 2026-12-05, in UTC
	Uptime float64 `json:"uptime"`
	Checks int     `json:"checks"`
	Down   int     `json:"down"`
	AvgMS  int64   `json:"avg_ms"`
}

// Days returns one entry per day that has checks, oldest first.
// ponytail: days are UTC, so a bar can split someone's evening in two. Pass
// the browser's offset in if anyone notices.
func (s *Store) Days(ctx context.Context, monitorID int64, since time.Time) ([]Day, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT date(at, 'unixepoch') AS d, avg(up) * 100, count(*), count(*) - sum(up), CAST(avg(response_ms) AS INTEGER)
		FROM checks WHERE monitor_id = ? AND at >= ?
		GROUP BY d ORDER BY d`, monitorID, since.Unix())
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := []Day{}
	for rows.Next() {
		var d Day
		if err := rows.Scan(&d.Date, &d.Uptime, &d.Checks, &d.Down, &d.AvgMS); err != nil {
			return nil, err
		}
		list = append(list, d)
	}
	return list, rows.Err()
}
