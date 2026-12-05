// Package jobs calls URLs on a cron schedule and keeps the history of each run.
// It also watches heartbeats: jobs that run elsewhere and ping PingBuddy.
package jobs

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"strings"
	"sync"
	"time"

	"encoding/json"
	"github.com/robfig/cron/v3"
	"github.com/snowztech/pingbuddy/internal/notify"
	"github.com/snowztech/pingbuddy/internal/reason"
	"github.com/snowztech/pingbuddy/internal/store"
	"net/http"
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
	alert     func(context.Context, notify.Alert)
	userAgent string
	client    *http.Client
}

func New(s *store.Store, alert func(context.Context, notify.Alert), userAgent string) *Runner {
	return &Runner{store: s, alert: alert, userAgent: userAgent, client: &http.Client{Timeout: runTimeout}}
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
			next := deadline(job, now)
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

// deadline is when a job runs next after t. For a heartbeat it's when its next
// ping is late: the next scheduled run plus the grace time.
func deadline(job store.Job, t time.Time) time.Time {
	next, err := Next(job.Schedule, t)
	if err != nil {
		log.Printf("jobs: job %d has a bad schedule %q: %v", job.ID, job.Schedule, err)
		return t.Add(24 * time.Hour)
	}
	return next.Add(time.Duration(job.GraceMinutes) * time.Minute)
}

func (r *Runner) runAndRecord(ctx context.Context, job store.Job) {
	run := r.run(ctx, job)
	if ctx.Err() != nil {
		return
	}
	r.record(ctx, job, run)
}

func (r *Runner) record(ctx context.Context, job store.Job, run store.JobRun) {
	wasOK, ran, lastErr := r.store.LastRunOK(ctx, job.ID)
	if err := r.store.RecordRun(ctx, run); err != nil {
		log.Printf("jobs: record job %d: %v", job.ID, err)
		return
	}
	if lastErr != nil {
		log.Printf("jobs: %v", lastErr)
		return
	}
	// One alert when a job starts failing, one when it works again. A first
	// run that fails counts: nobody has seen this job work yet.
	if run.OK != (wasOK || !ran) {
		what := job.URL
		if job.Token != "" {
			what = job.Name
		}
		r.alert(ctx, notify.Alert{Job: true, URL: what, Up: run.OK, Error: run.Error, At: run.At})
	}
}

// Ping is where heartbeats check in, at /ping/{token}. An unknown token gets a
// 404, so curl -f in a crontab fails loudly on a typo.
func (r *Runner) Ping(w http.ResponseWriter, req *http.Request) {
	ctx := context.WithoutCancel(req.Context())
	job, err := r.store.HeartbeatByToken(ctx, req.PathValue("token"))
	if errors.Is(err, store.ErrNotFound) {
		http.Error(w, "no heartbeat with this URL, check it in PingBuddy", http.StatusNotFound)
		return
	}
	if err != nil {
		log.Printf("jobs: ping: %v", err)
		http.Error(w, "something went wrong, see PingBuddy's log", http.StatusInternalServerError)
		return
	}
	if job.Enabled {
		now := time.Now()
		// A minute ahead, so a ping that lands just before its scheduled time,
		// from a clock running a bit fast, still counts for that run.
		if err := r.store.SetNextRun(ctx, job.ID, deadline(job, now.Add(time.Minute))); err != nil {
			log.Printf("jobs: ping: %v", err)
		}
		r.record(ctx, job, store.JobRun{JobID: job.ID, At: now, OK: true})
	}
	w.Write([]byte("ok\n"))
}

func (r *Runner) run(ctx context.Context, job store.Job) store.JobRun {
	run := store.JobRun{JobID: job.ID, At: time.Now()}
	if job.Token != "" {
		// A heartbeat is only due when its ping didn't come.
		run.Error = "no ping in time"
		return run
	}

	method := job.Method
	if method == "" {
		method = http.MethodGet
	}
	var body io.Reader
	if method == http.MethodPost {
		body = strings.NewReader(job.Body)
	}
	req, err := http.NewRequestWithContext(ctx, method, job.URL, body)
	if err != nil {
		run.Error = err.Error()
		return run
	}
	req.Header.Set("User-Agent", r.userAgent)
	if method == http.MethodPost {
		req.Header.Set("Content-Type", contentType(job.Body))
	}
	// Saved headers go last, so a job can set its own Content-Type.
	headers, _ := Headers(job.Headers)
	for name, values := range headers {
		req.Header[name] = values
	}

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

// contentType picks JSON when the body is JSON, so most endpoints read it
// without anyone setting a header.
func contentType(body string) string {
	if body != "" && json.Valid([]byte(body)) {
		return "application/json"
	}
	return "text/plain; charset=utf-8"
}

// Headers reads one "Name: value" per line, the way curl -H and most docs
// write them. Blank lines are skipped.
func Headers(text string) (http.Header, error) {
	h := http.Header{}
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		name, value, ok := strings.Cut(line, ":")
		name, value = strings.TrimSpace(name), strings.TrimSpace(value)
		if !ok || name == "" || strings.ContainsAny(name, " \t") {
			return nil, fmt.Errorf("%q is not a header, write it as Name: value", line)
		}
		h.Add(name, value)
	}
	return h, nil
}
