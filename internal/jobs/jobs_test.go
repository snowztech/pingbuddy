package jobs

import (
	"context"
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
