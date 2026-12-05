package jobs

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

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
	r := New(nil, "test")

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
	r := New(nil, "test")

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
