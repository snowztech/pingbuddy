package store

import (
	"context"
	"time"
)

// Runs kept per job. A job that runs every minute fills this in under two hours,
// which is enough to see a pattern without the table growing forever.
const keepRuns = 100

type Job struct {
	ID       int64
	URL      string
	Schedule string // a five-field cron expression, like "*/5 * * * *"
	Enabled  bool
	NextRun  time.Time
}

type JobRun struct {
	JobID      int64
	At         time.Time
	OK         bool
	StatusCode int
	ResponseMS int64
	Error      string
}

func (s *Store) AddJob(ctx context.Context, j Job) (int64, error) {
	res, err := s.db.ExecContext(ctx,
		`INSERT INTO jobs (url, schedule, next_run) VALUES (?, ?, ?)`,
		j.URL, j.Schedule, j.NextRun.Unix())
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (s *Store) DueJobs(ctx context.Context, now time.Time) ([]Job, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, url, schedule FROM jobs WHERE enabled = 1 AND next_run <= ?`, now.Unix())
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var due []Job
	for rows.Next() {
		j := Job{Enabled: true}
		if err := rows.Scan(&j.ID, &j.URL, &j.Schedule); err != nil {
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

	var runs []JobRun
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
