package store

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// Runs kept per job. A job that runs every minute fills this in under two hours,
// which is enough to see a pattern without the table growing forever.
const keepRuns = 100

type Job struct {
	ID       int64     `json:"id"`
	URL      string    `json:"url"`
	Method   string    `json:"method"`   // GET or POST
	Body     string    `json:"body"`     // sent with POST, as JSON when it parses as JSON
	Headers  string    `json:"headers"`  // one "Name: value" per line
	Schedule string    `json:"schedule"` // a five-field cron expression, like "*/5 * * * *"
	Enabled  bool      `json:"enabled"`
	NextRun  time.Time `json:"next_run"` // for a heartbeat, when a missing ping counts as missed

	// A heartbeat has a token instead of a URL: the job pings /ping/<token>.
	Name         string  `json:"name"`
	Token        string  `json:"token"`
	GraceMinutes int     `json:"grace_minutes"` // how late a ping can be
	LastRun      *JobRun `json:"last_run"`      // filled by Jobs and GetJob
}

type JobRun struct {
	JobID      int64     `json:"-"`
	At         time.Time `json:"at"`
	OK         bool      `json:"ok"`
	StatusCode int       `json:"status_code"`
	ResponseMS int64     `json:"response_ms"`
	Error      string    `json:"error"`
}

func (s *Store) AddJob(ctx context.Context, j Job) (int64, error) {
	res, err := s.db.ExecContext(ctx,
		`INSERT INTO jobs (url, method, body, headers, schedule, enabled, next_run, name, token, grace_minutes) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		j.URL, j.Method, j.Body, j.Headers, j.Schedule, j.Enabled, j.NextRun.Unix(), j.Name, j.Token, j.GraceMinutes)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (s *Store) DueJobs(ctx context.Context, now time.Time) ([]Job, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, url, method, body, headers, schedule, name, token, grace_minutes FROM jobs WHERE enabled = 1 AND next_run <= ?`, now.Unix())
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var due []Job
	for rows.Next() {
		j := Job{Enabled: true}
		if err := rows.Scan(&j.ID, &j.URL, &j.Method, &j.Body, &j.Headers, &j.Schedule, &j.Name, &j.Token, &j.GraceMinutes); err != nil {
			return nil, err
		}
		due = append(due, j)
	}
	return due, rows.Err()
}

func (s *Store) SetNextRun(ctx context.Context, jobID int64, next time.Time) error {
	_, err := s.db.ExecContext(ctx, `UPDATE jobs SET next_run = ? WHERE id = ?`, next.Unix(), jobID)
	return err
}

func (s *Store) RecordRun(ctx context.Context, r JobRun) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if _, err := tx.ExecContext(ctx,
		`INSERT INTO job_runs (job_id, at, ok, status_code, response_ms, error) VALUES (?, ?, ?, ?, ?, ?)`,
		r.JobID, r.At.Unix(), r.OK, r.StatusCode, r.ResponseMS, r.Error); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx,
		`DELETE FROM job_runs WHERE job_id = ? AND id NOT IN
		 (SELECT id FROM job_runs WHERE job_id = ? ORDER BY id DESC LIMIT ?)`,
		r.JobID, r.JobID, keepRuns); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) Runs(ctx context.Context, jobID int64) ([]JobRun, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT at, ok, status_code, response_ms, error FROM job_runs WHERE job_id = ? ORDER BY id DESC`, jobID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	runs := []JobRun{}
	for rows.Next() {
		r := JobRun{JobID: jobID}
		var at int64
		if err := rows.Scan(&at, &r.OK, &r.StatusCode, &r.ResponseMS, &r.Error); err != nil {
			return nil, err
		}
		r.At = time.Unix(at, 0)
		runs = append(runs, r)
	}
	return runs, rows.Err()
}

// Jobs returns every job with its last run, oldest first.
func (s *Store) Jobs(ctx context.Context) ([]Job, error) {
	return s.jobs(ctx, 0, "")
}

func (s *Store) GetJob(ctx context.Context, id int64) (Job, error) {
	return oneJob(s.jobs(ctx, id, ""))
}

// HeartbeatByToken finds the heartbeat a ping is for.
func (s *Store) HeartbeatByToken(ctx context.Context, token string) (Job, error) {
	if token == "" {
		return Job{}, ErrNotFound
	}
	return oneJob(s.jobs(ctx, 0, token))
}

func oneJob(list []Job, err error) (Job, error) {
	if err != nil {
		return Job{}, err
	}
	if len(list) == 0 {
		return Job{}, ErrNotFound
	}
	return list[0], nil
}

// jobs lists the job with this id or token, or all of them when neither is set.
func (s *Store) jobs(ctx context.Context, id int64, token string) ([]Job, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT j.id, j.url, j.method, j.body, j.headers, j.schedule, j.enabled, j.next_run, j.name, j.token, j.grace_minutes,
		       r.at, r.ok, r.status_code, r.response_ms, r.error
		FROM jobs j
		LEFT JOIN job_runs r ON r.id = (SELECT max(id) FROM job_runs WHERE job_id = j.id)
		WHERE (?1 = 0 AND ?2 = '') OR j.id = ?1 OR (?2 != '' AND j.token = ?2)
		ORDER BY j.id`, id, token)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := []Job{}
	for rows.Next() {
		var j Job
		var next int64
		var at, status, responseMS sql.NullInt64
		var ok sql.NullBool
		var runErr sql.NullString
		if err := rows.Scan(&j.ID, &j.URL, &j.Method, &j.Body, &j.Headers, &j.Schedule, &j.Enabled, &next, &j.Name, &j.Token, &j.GraceMinutes,
			&at, &ok, &status, &responseMS, &runErr); err != nil {
			return nil, err
		}
		j.NextRun = time.Unix(next, 0)
		if at.Valid {
			j.LastRun = &JobRun{JobID: j.ID, At: time.Unix(at.Int64, 0), OK: ok.Bool, StatusCode: int(status.Int64), ResponseMS: responseMS.Int64, Error: runErr.String}
		}
		list = append(list, j)
	}
	return list, rows.Err()
}

func (s *Store) UpdateJob(ctx context.Context, j Job) error {
	return oneRow(s.db.ExecContext(ctx,
		`UPDATE jobs SET url = ?, method = ?, body = ?, headers = ?, schedule = ?, enabled = ?, next_run = ?, name = ?, grace_minutes = ? WHERE id = ?`,
		j.URL, j.Method, j.Body, j.Headers, j.Schedule, j.Enabled, j.NextRun.Unix(), j.Name, j.GraceMinutes, j.ID))
}

func (s *Store) DeleteJob(ctx context.Context, id int64) error {
	return oneRow(s.db.ExecContext(ctx, `DELETE FROM jobs WHERE id = ?`, id))
}

// LastRunOK reports how a job's latest run went, and ran is false before its first run.
func (s *Store) LastRunOK(ctx context.Context, jobID int64) (ok, ran bool, err error) {
	err = s.db.QueryRowContext(ctx, `SELECT ok FROM job_runs WHERE job_id = ? ORDER BY id DESC LIMIT 1`, jobID).Scan(&ok)
	if errors.Is(err, sql.ErrNoRows) {
		return false, false, nil
	}
	return ok, err == nil, err
}
