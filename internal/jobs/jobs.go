// Package jobs calls URLs on a cron schedule and keeps the history of each run.
package jobs

import (
	"context"
	"fmt"
	"github.com/snowztech/pingbuddy/internal/reason"
	"io"
	"log"
	"net/http"
	"sync"
	"time"

	"github.com/robfig/cron/v3"

	"github.com/snowztech/pingbuddy/internal/store"
)

const (
	tick       = 15 * time.Second
	runTimeout = 30 * time.Second
)

var parser = cron.NewParser(cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow)

// Next returns when a schedule like "*/5 * * * *" runs next after t.
// It also validates a schedule before it's saved.
func Next(schedule string, t time.Time) (time.Time, error) {
	s, err := parser.Parse(schedule)
	if err != nil {
		return time.Time{}, err
	}
	return s.Next(t), nil
}

type Runner struct {
	store     *store.Store
	userAgent string
	client    *http.Client
}

func New(s *store.Store, userAgent string) *Runner {
	return &Runner{store: s, userAgent: userAgent, client: &http.Client{Timeout: runTimeout}}
}

// Run starts due jobs until ctx is done, then waits for runs in flight.
func (r *Runner) Run(ctx context.Context) {
	var wg sync.WaitGroup
	ticker := time.NewTicker(tick)
	defer ticker.Stop()

	for {
		now := time.Now()
		due, err := r.store.DueJobs(ctx, now)
		if err != nil && ctx.Err() == nil {
			log.Printf("jobs: %v", err)
		}
		for _, job := range due {
			// Move the next run first, so a job slower than its schedule isn't started twice.
			next, err := Next(job.Schedule, now)
			if err != nil {
				log.Printf("jobs: job %d has a bad schedule %q: %v", job.ID, job.Schedule, err)
				next = now.Add(24 * time.Hour)
			}
			if err := r.store.SetNextRun(ctx, job.ID, next); err != nil {
				log.Printf("jobs: %v", err)
				continue
			}
			wg.Add(1)
			go func() {
				defer wg.Done()
				r.runAndRecord(ctx, job)
			}()
		}

		select {
		case <-ctx.Done():
			wg.Wait()
			return
		case <-ticker.C:
		}
	}
}

func (r *Runner) runAndRecord(ctx context.Context, job store.Job) {
	run := r.run(ctx, job)
	if ctx.Err() != nil {
		return
	}
	if err := r.store.RecordRun(ctx, run); err != nil {
		log.Printf("jobs: record %s: %v", job.URL, err)
	}
}

func (r *Runner) run(ctx context.Context, job store.Job) store.JobRun {
	run := store.JobRun{JobID: job.ID, At: time.Now()}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, job.URL, nil)
	if err != nil {
		run.Error = err.Error()
		return run
	}
	req.Header.Set("User-Agent", r.userAgent)

	resp, err := r.client.Do(req)
	run.ResponseMS = time.Since(run.At).Milliseconds()
	if err != nil {
		run.Error = reason.Of(err)
		return run
	}
	io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<20))
	resp.Body.Close()

	run.StatusCode = resp.StatusCode
	run.OK = resp.StatusCode < 400
	if !run.OK {
		run.Error = fmt.Sprintf("status %d", resp.StatusCode)
	}
	return run
}
