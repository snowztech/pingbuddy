package jobs

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/snowztech/pingbuddy/internal/notify"
	"github.com/snowztech/pingbuddy/internal/store"
)

func TestNext(t *testing.T) {
	at := time.Date(2026, 12, 5, 8, 2, 30, 0, time.UTC)
	next, err := Next("*/5 * * * *", at)
	if err != nil || !next.Equal(time.Date(2026, 12, 5, 8, 5, 0, 0, time.UTC)) {
		t.Fatalf("next = %v, err = %v", next, err)
	}
	if _, err := Next("every five minutes", at); err == nil {
		t.Fatal("want an error for a schedule that isn't cron")
	}
}

func TestRunRecordsSuccessAndFailure(t *testing.T) {
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/broken" {
			w.WriteHeader(http.StatusInternalServerError)
		}
	}))
	defer site.Close()
	r := New(nil, nil, "test")

	ok := r.run(context.Background(), store.Job{URL: site.URL + "/backup"})
	if !ok.OK || ok.StatusCode != 200 || ok.Error != "" {
		t.Fatalf("got %+v, want a successful run", ok)
	}
	failed := r.run(context.Background(), store.Job{URL: site.URL + "/broken"})
	if failed.OK || failed.StatusCode != 500 || failed.Error != "status 500" {
		t.Fatalf("got %+v, want a failed run with its status", failed)
	}
}

func TestRunPostsBody(t *testing.T) {
	var method, kind, body string
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		method, kind, body = r.Method, r.Header.Get("Content-Type"), string(b)
	}))
	defer site.Close()
	r := New(nil, nil, "test")

	r.run(context.Background(), store.Job{URL: site.URL, Method: "POST", Body: `{"task":"digest"}`})
	if method != "POST" || kind != "application/json" || body != `{"task":"digest"}` {
		t.Fatalf("got %s %q %q, want a JSON POST with the body", method, kind, body)
	}
	r.run(context.Background(), store.Job{URL: site.URL, Method: "POST", Body: "run"})
	if kind != "text/plain; charset=utf-8" || body != "run" {
		t.Fatalf("got %q %q, want a plain text POST", kind, body)
	}
	var auth string
	site.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth, kind = r.Header.Get("Authorization"), r.Header.Get("Content-Type")
	})
	r.run(context.Background(), store.Job{URL: site.URL, Method: "POST", Body: "{}", Headers: "Authorization: Bearer s3cret\nContent-Type: application/vnd.api+json"})
	if auth != "Bearer s3cret" || kind != "application/vnd.api+json" {
		t.Fatalf("got %q %q, want the saved headers to win", auth, kind)
	}
}

func TestAlertsOncePerFailingStreak(t *testing.T) {
	db, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	status := http.StatusInternalServerError
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(status) }))
	defer site.Close()
	id, err := db.AddJob(context.Background(), store.Job{URL: site.URL, Method: "GET", Schedule: "* * * * *", Enabled: true, NextRun: time.Now()})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	r := New(db, func(_ context.Context, a notify.Alert) { got = append(got, a.Title()) }, "test")
	job := store.Job{ID: id, URL: site.URL}

	r.runAndRecord(context.Background(), job) // first run fails: alert
	r.runAndRecord(context.Background(), job) // still failing: quiet
	status = http.StatusOK
	r.runAndRecord(context.Background(), job) // works again: alert
	r.runAndRecord(context.Background(), job) // still fine: quiet
	want := []string{"Job " + site.URL + " failed", "Job " + site.URL + " works again"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("alerts = %q, want %q", got, want)
	}
}

func TestHeartbeat(t *testing.T) {
	db, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx := context.Background()
	id, err := db.AddJob(ctx, store.Job{Name: "Nightly backup", Token: "abc123", Schedule: "0 3 * * *", GraceMinutes: 60, Enabled: true, NextRun: time.Now()})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	r := New(db, func(_ context.Context, a notify.Alert) { got = append(got, a.Title()) }, "test")
	mux := http.NewServeMux()
	mux.HandleFunc("GET /ping/{token}", r.Ping)
	ping := func(token string) int {
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest("GET", "/ping/"+token, nil))
		return w.Code
	}

	if code := ping("nope"); code != 404 {
		t.Fatalf("unknown token: got %d, want 404", code)
	}
	job, _ := db.GetJob(ctx, id)
	r.runAndRecord(ctx, job) // the deadline passed without a ping: alert
	r.runAndRecord(ctx, job) // still no ping: quiet
	if code := ping("abc123"); code != 200 {
		t.Fatalf("ping: got %d, want 200", code)
	}
	job, _ = db.GetJob(ctx, id)
	if !job.LastRun.OK || job.NextRun.Before(time.Now().Add(time.Hour)) {
		t.Fatalf("after a ping: last run %+v, next %v, want ok and the next deadline an hour past 3:00", job.LastRun, job.NextRun)
	}
	want := []string{"Job Nightly backup failed", "Job Nightly backup works again"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("alerts = %q, want %q", got, want)
	}
}
