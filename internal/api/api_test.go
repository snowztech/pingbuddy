package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/snowztech/pingbuddy/internal/notify"
	"github.com/snowztech/pingbuddy/internal/store"
)

type client struct {
	t         *testing.T
	base      string
	http      *http.Client
	setupCode string
}

func setupBody(code, email, password string) map[string]string {
	return map[string]string{"code": code, "email": email, "password": password}
}

// do sends a request and decodes the JSON answer into out, when out isn't nil.
func (c client) do(method, path string, body any, out any) int {
	c.t.Helper()
	var r io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		r = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, c.base+path, r)
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer resp.Body.Close()
	if out != nil {
		if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
			c.t.Fatalf("%s %s: decode: %v", method, path, err)
		}
	}
	return resp.StatusCode
}

func newClient(t *testing.T, base string) client {
	jar, _ := cookiejar.New(nil)
	return client{t: t, base: base, http: &http.Client{Jar: jar}}
}

func startServer(t *testing.T) (client, *Server) {
	t.Helper()
	db, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	api := New(db, notify.Mail{}, "test")
	srv := httptest.NewServer(api.Handler())
	t.Cleanup(srv.Close)
	c := newClient(t, srv.URL)
	c.setupCode = api.setupCode
	return c, api
}

func TestFirstRunSetupHappensOnce(t *testing.T) {
	c, _ := startServer(t)

	var setup map[string]bool
	c.do("GET", "/api/setup", nil, &setup)
	if !setup["needed"] {
		t.Fatal("a new install needs setup")
	}
	if code := c.do("POST", "/api/setup", setupBody("WRONG-CODE0", "Me@Example.com ", "correct horse"), nil); code != 403 {
		t.Fatalf("wrong setup code: got %d, want 403", code)
	}
	if code := c.do("POST", "/api/setup", setupBody(c.setupCode, "Me@Example.com ", "short"), nil); code != 400 {
		t.Fatalf("short password: got %d, want 400", code)
	}
	if code := c.do("POST", "/api/setup", setupBody(c.setupCode, "Me@Example.com ", "correct horse"), nil); code != 200 {
		t.Fatalf("setup: got %d, want 200", code)
	}
	var me map[string]any
	if code := c.do("GET", "/api/me", nil, &me); code != 200 || me["email"] != "me@example.com" {
		t.Fatalf("after setup: got %d %v, want signed in as me@example.com", code, me)
	}

	stranger := newClient(t, c.base)
	if code := stranger.do("POST", "/api/setup", setupBody(c.setupCode, "evil@example.com", "taking over"), nil); code != 409 {
		t.Fatalf("second setup: got %d, want 409", code)
	}
	c.do("GET", "/api/setup", nil, &setup)
	if setup["needed"] {
		t.Fatal("setup is done")
	}
}

func TestLoginAndLogout(t *testing.T) {
	c, _ := startServer(t)
	c.do("POST", "/api/setup", setupBody(c.setupCode, "me@example.com", "correct horse"), nil)

	other := newClient(t, c.base)
	if code := other.do("GET", "/api/monitors", nil, nil); code != 401 {
		t.Fatalf("no session: got %d, want 401", code)
	}
	if code := other.do("POST", "/api/login", credentials{"me@example.com", "wrong horse"}, nil); code != 401 {
		t.Fatalf("wrong password: got %d, want 401", code)
	}
	if code := other.do("POST", "/api/login", credentials{"nobody@example.com", "correct horse"}, nil); code != 401 {
		t.Fatalf("unknown email: got %d, want 401", code)
	}
	if code := other.do("POST", "/api/login", credentials{"ME@example.com", "correct horse"}, nil); code != 200 {
		t.Fatalf("login: got %d, want 200", code)
	}
	if code := other.do("GET", "/api/monitors", nil, nil); code != 200 {
		t.Fatalf("signed in: got %d, want 200", code)
	}
	other.do("POST", "/api/logout", nil, nil)
	if code := other.do("GET", "/api/monitors", nil, nil); code != 401 {
		t.Fatalf("after logout: got %d, want 401", code)
	}
}

func TestCrossSiteRequestsAreRefused(t *testing.T) {
	c, _ := startServer(t)
	c.do("POST", "/api/setup", setupBody(c.setupCode, "me@example.com", "correct horse"), nil)

	req, _ := http.NewRequest("POST", c.base+"/api/monitors", bytes.NewReader([]byte(`{"url":"https://example.com"}`)))
	req.Header.Set("Sec-Fetch-Site", "cross-site")
	resp, err := c.http.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("cross-site POST: got %d, want 403", resp.StatusCode)
	}
}

func TestMonitors(t *testing.T) {
	c, srv := startServer(t)
	db := srv.store
	c.do("POST", "/api/setup", setupBody(c.setupCode, "me@example.com", "correct horse"), nil)

	if code := c.do("POST", "/api/monitors", map[string]any{"url": "example.com"}, nil); code != 400 {
		t.Fatalf("url without scheme: got %d, want 400", code)
	}
	if code := c.do("POST", "/api/monitors", map[string]any{"url": "https://example.com", "nope": 1}, nil); code != 400 {
		t.Fatalf("unknown field: got %d, want 400", code)
	}

	var m store.Monitor
	if code := c.do("POST", "/api/monitors", map[string]any{"url": " https://example.com/health "}, &m); code != 201 {
		t.Fatalf("create: got %d, want 201", code)
	}
	if m.URL != "https://example.com/health" || m.IntervalMinutes != 5 || m.Status != store.StatusPending || m.LastCheck != nil {
		t.Fatalf("created %+v, want a pending monitor every 5 minutes", m)
	}

	// Two checks, one up and one down, make 50% uptime.
	db.RecordCheck(t.Context(), store.Check{MonitorID: m.ID, At: time.Now(), Up: true})
	db.RecordCheck(t.Context(), store.Check{MonitorID: m.ID, At: time.Now(), Up: false, Error: "status 502"})
	var list []store.Monitor
	c.do("GET", "/api/monitors", nil, &list)
	if len(list) != 1 || list[0].Uptime.Day == nil || *list[0].Uptime.Day != 50 || list[0].LastCheck.Error != "status 502" {
		t.Fatalf("listed %+v, want 50%% uptime and the last error", list)
	}
	var checks []store.Check
	if code := c.do("GET", "/api/monitors/1/checks?days=90", nil, &checks); code != 200 || len(checks) != 2 {
		t.Fatalf("checks: got %d with %d checks, want 2", code, len(checks))
	}
	// Yesterday's check lands on its own day; today's two share one at 50%.
	db.RecordCheck(t.Context(), store.Check{MonitorID: m.ID, At: time.Now().Add(-24 * time.Hour), Up: true, ResponseMS: 100})
	var days []store.Day
	if code := c.do("GET", "/api/monitors/1/days", nil, &days); code != 200 || len(days) != 2 {
		t.Fatalf("days: got %d with %+v, want 2 days", code, days)
	}
	if today := days[1]; today.Uptime != 50 || today.Checks != 2 || today.Down != 1 {
		t.Fatalf("today %+v, want 2 checks, 1 down, 50%%", today)
	}
	if code := c.do("GET", "/api/monitors/1/days?days=91", nil, nil); code != 400 {
		t.Fatalf("days=91: got %d, want 400", code)
	}

	var updated store.Monitor
	c.do("PUT", "/api/monitors/1", map[string]any{"url": "https://example.com/other", "interval_minutes": 1, "paused": true}, &updated)
	if !updated.Paused || updated.IntervalMinutes != 1 || updated.Status != store.StatusPending {
		t.Fatalf("updated %+v, want paused, every minute, pending for its new URL", updated)
	}

	if code := c.do("DELETE", "/api/monitors/1", nil, nil); code != 204 {
		t.Fatalf("delete: got %d, want 204", code)
	}
	if code := c.do("GET", "/api/monitors/1", nil, nil); code != 404 {
		t.Fatalf("deleted: got %d, want 404", code)
	}
}

func TestJobs(t *testing.T) {
	c, _ := startServer(t)
	c.do("POST", "/api/setup", setupBody(c.setupCode, "me@example.com", "correct horse"), nil)

	if code := c.do("POST", "/api/jobs", map[string]any{"url": "https://example.com/cron", "schedule": "every hour"}, nil); code != 400 {
		t.Fatalf("bad schedule: got %d, want 400", code)
	}
	var j store.Job
	if code := c.do("POST", "/api/jobs", map[string]any{"url": "https://example.com/cron", "schedule": "0 3 * * *"}, &j); code != 201 {
		t.Fatalf("create: got %d, want 201", code)
	}
	if !j.Enabled || j.NextRun.Hour() != 3 || j.NextRun.Minute() != 0 {
		t.Fatalf("created %+v, want enabled and next run at 3:00", j)
	}
	off := false
	c.do("PUT", "/api/jobs/1", jobInput{URL: "https://example.com/cron", Schedule: "*/5 * * * *", Enabled: &off}, &j)
	if j.Enabled || j.Schedule != "*/5 * * * *" {
		t.Fatalf("updated %+v, want disabled every 5 minutes", j)
	}
	var runs []store.JobRun
	if code := c.do("POST", "/api/jobs", map[string]any{"url": "https://example.com/cron", "schedule": "0 3 * * *", "method": "DELETE"}, nil); code != 400 {
		t.Fatalf("a DELETE job: got %d, want 400", code)
	}
	var post store.Job
	if code := c.do("POST", "/api/jobs", map[string]any{"url": "https://example.com/cron", "schedule": "0 3 * * *", "method": "post", "body": `{"a":1}`}, &post); code != 201 || post.Method != "POST" || post.Body != `{"a":1}` {
		t.Fatalf("a POST job: got %d and %+v, want 201 with its method and body", code, post)
	}
	if code := c.do("POST", "/api/jobs", map[string]any{"url": "https://example.com/cron", "schedule": "0 3 * * *", "headers": "Bearer abc"}, nil); code != 400 {
		t.Fatalf("a header with no name: got %d, want 400", code)
	}
	var authed store.Job
	c.do("POST", "/api/jobs", map[string]any{"url": "https://example.com/cron", "schedule": "0 3 * * *", "headers": "\n Authorization: Bearer abc \n"}, &authed)
	if authed.Headers != "Authorization: Bearer abc" {
		t.Fatalf("headers: got %q, want them trimmed", authed.Headers)
	}
	var get store.Job
	c.do("POST", "/api/jobs", map[string]any{"url": "https://example.com/cron", "schedule": "0 3 * * *", "body": "dropped"}, &get)
	if get.Method != "GET" || get.Body != "" {
		t.Fatalf("a job with no method: got %q with body %q, want GET with no body", get.Method, get.Body)
	}
	if code := c.do("GET", "/api/jobs/1/runs", nil, &runs); code != 200 || len(runs) != 0 {
		t.Fatalf("runs: got %d %v, want an empty list", code, runs)
	}
	if code := c.do("DELETE", "/api/jobs/1", nil, nil); code != 204 {
		t.Fatalf("delete: got %d, want 204", code)
	}
}

func TestChannels(t *testing.T) {
	c, _ := startServer(t)
	c.do("POST", "/api/setup", setupBody(c.setupCode, "me@example.com", "correct horse"), nil)

	var got map[string]any
	hook := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewDecoder(r.Body).Decode(&got)
	}))
	defer hook.Close()

	if code := c.do("POST", "/api/channels", store.Channel{Kind: "email", Target: "me@example.com"}, nil); code != 400 {
		t.Fatalf("email without SMTP: got %d, want 400", code)
	}
	if code := c.do("POST", "/api/channels", store.Channel{Kind: "pager", Target: hook.URL}, nil); code != 400 {
		t.Fatalf("unknown kind: got %d, want 400", code)
	}
	var ch store.Channel
	if code := c.do("POST", "/api/channels", store.Channel{Kind: "webhook", Target: hook.URL, Name: "  #ops "}, &ch); code != 201 || ch.Name != "#ops" {
		t.Fatalf("create: got %d and name %q, want 201 and #ops", code, ch.Name)
	}
	if code := c.do("PUT", "/api/channels/1", map[string]string{"name": "On-call"}, nil); code != 204 {
		t.Fatalf("rename: got %d, want 204", code)
	}
	if code := c.do("PUT", "/api/channels/1", map[string]string{"name": strings.Repeat("x", 41)}, nil); code != 400 {
		t.Fatalf("rename to a long name: got %d, want 400", code)
	}
	var list []store.Channel
	if c.do("GET", "/api/channels", nil, &list); len(list) != 1 || list[0].Name != "On-call" {
		t.Fatalf("list after rename: got %+v, want one channel named On-call", list)
	}
	if code := c.do("POST", "/api/channels/1/test", nil, nil); code != 204 || got["test"] != true {
		t.Fatalf("test: got %d and %v, want 204 and a test alert at the webhook", code, got)
	}

	hook.Close()
	if code := c.do("POST", "/api/channels/1/test", nil, nil); code != http.StatusBadGateway {
		t.Fatalf("test of a dead webhook: got %d, want 502", code)
	}
	if code := c.do("DELETE", "/api/channels/1", nil, nil); code != 204 {
		t.Fatalf("delete: got %d, want 204", code)
	}
}

func TestPasswordHash(t *testing.T) {
	hash, err := hashPassword("correct horse")
	if err != nil {
		t.Fatal(err)
	}
	if !checkPassword("correct horse", hash) || checkPassword("wrong horse", hash) || checkPassword("correct horse", "") {
		t.Fatal("hash doesn't round-trip")
	}
}

func TestData(t *testing.T) {
	c, _ := startServer(t)
	if code := c.do("GET", "/api/data/backup", nil, nil); code != 401 {
		t.Fatalf("backup signed out: got %d, want 401", code)
	}
	c.do("POST", "/api/setup", setupBody(c.setupCode, "me@example.com", "correct horse"), nil)

	var info struct {
		RetentionDays int    `json:"retention_days"`
		Dir           string `json:"dir"`
		SizeBytes     int64  `json:"size_bytes"`
	}
	if code := c.do("GET", "/api/data", nil, &info); code != 200 || info.RetentionDays != 90 || info.Dir == "" || info.SizeBytes == 0 {
		t.Fatalf("GET /api/data: %d %+v", code, info)
	}
	if code := c.do("PUT", "/api/data", map[string]int{"retention_days": 3}, nil); code != 400 {
		t.Fatalf("3 days: got %d, want 400", code)
	}
	if code := c.do("PUT", "/api/data", map[string]int{"retention_days": 30}, &info); code != 200 || info.RetentionDays != 30 {
		t.Fatalf("30 days: %d %+v", code, info)
	}

	resp, err := c.http.Get(c.base + "/api/data/backup")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	head := make([]byte, 16)
	io.ReadFull(resp.Body, head)
	if resp.StatusCode != 200 || string(head) != "SQLite format 3\x00" {
		t.Fatalf("backup: %d, starts with %q", resp.StatusCode, head)
	}
	if cd := resp.Header.Get("Content-Disposition"); !strings.Contains(cd, "pingbuddy-") {
		t.Fatalf("backup filename header %q", cd)
	}

	if code := c.do("DELETE", "/api/monitors/99/checks", nil, nil); code != 404 {
		t.Fatalf("clear an unknown monitor: got %d, want 404", code)
	}
	if code := c.do("DELETE", "/api/data/history", nil, &info); code != 200 {
		t.Fatalf("clear history: got %d", code)
	}
}

func TestStatusPages(t *testing.T) {
	c, srv := startServer(t)
	db := srv.store
	c.do("POST", "/api/setup", setupBody(c.setupCode, "me@example.com", "correct horse"), nil)
	ctx := context.Background()
	api, _ := db.AddMonitor(ctx, store.Monitor{URL: "https://api.example.com/health?token=secret", IntervalMinutes: 5, AlertAll: true})
	site, _ := db.AddMonitor(ctx, store.Monitor{URL: "https://www.example.com", IntervalMinutes: 5, AlertAll: true})
	db.AddMonitor(ctx, store.Monitor{URL: "https://internal.example", IntervalMinutes: 5, AlertAll: true})
	hour := time.Now().Add(-5 * time.Hour)
	for i, up := range []bool{true, false, false, true, true, false} {
		db.RecordCheck(ctx, store.Check{MonitorID: api, At: hour.Add(time.Duration(i) * time.Hour), Up: up, Error: "connection refused"})
	}

	anon := newClient(t, c.base)
	if code := anon.do("GET", "/api/status", nil, nil); code != 404 {
		t.Fatalf("no pages yet: got %d, want 404", code)
	}
	if code := anon.do("POST", "/api/status-pages", map[string]any{"title": "Acme"}, nil); code != 401 {
		t.Fatalf("signed-out create: got %d, want 401", code)
	}
	if code := c.do("POST", "/api/status-pages", map[string]any{"title": " "}, nil); code != 400 {
		t.Fatalf("no title: got %d, want 400", code)
	}
	if code := c.do("POST", "/api/status-pages", map[string]any{"title": "Acme", "slug": "Not OK"}, nil); code != 400 {
		t.Fatalf("bad address: got %d, want 400", code)
	}

	var acme store.StatusPageConfig
	monitors := []map[string]any{{"monitor_id": site}, {"monitor_id": api, "name": "API"}}
	if code := c.do("POST", "/api/status-pages", map[string]any{"title": "Acme Status!", "monitors": monitors}, &acme); code != 201 || acme.Slug != "acme-status" {
		t.Fatalf("create: %d %+v, want the address made from the title", code, acme)
	}
	if code := c.do("POST", "/api/status-pages", map[string]any{"title": "Other", "slug": "acme-status"}, nil); code != 400 {
		t.Fatalf("taken address: got %d, want 400", code)
	}
	var solo store.StatusPageConfig
	c.do("POST", "/api/status-pages", map[string]any{"title": "API only", "monitors": []map[string]any{{"monitor_id": api}}}, &solo)

	resp, err := anon.http.Get(c.base + "/api/status/acme-status")
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	for _, private := range []string{"secret", "internal", "refused", "https://"} {
		if strings.Contains(string(raw), private) {
			t.Errorf("public status page leaks %q: %s", private, raw)
		}
	}
	var page store.StatusPage
	json.Unmarshal(raw, &page)
	if page.Title != "Acme Status!" || len(page.Monitors) != 2 || page.Monitors[0].Name != "www.example.com" || page.Monitors[1].Name != "API" || page.Monitors[1].Status != "down" {
		t.Fatalf("status page %+v, want the site then API, in that order", page)
	}

	if in := page.Incidents; len(in) != 2 || in[0].End != nil || in[1].End == nil || in[1].End.Sub(in[1].Start) != 2*time.Hour || in[1].Name != "API" {
		t.Fatalf("incidents %+v, want one still going and one that lasted two hours", in)
	}

	resp, err = anon.http.Get(c.base + "/api/status/acme-status/badge.svg")
	if err != nil {
		t.Fatal(err)
	}
	raw, _ = io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.Header.Get("Content-Type") != "image/svg+xml" || !strings.Contains(string(raw), ">1 down<") {
		t.Fatalf("badge: %s %s, want an SVG saying 1 down", resp.Header.Get("Content-Type"), raw)
	}
	if code := anon.do("GET", "/api/status/nope/badge.svg", nil, nil); code != 404 {
		t.Fatalf("badge of a missing page: got %d, want 404", code)
	}

	if code := anon.do("GET", "/api/status", nil, &page); code != 200 || page.Title != "Acme Status!" {
		t.Fatalf("plain /status: %d %q, want the first page", code, page.Title)
	}
	if code := c.do("PUT", fmt.Sprintf("/api/status-pages/%d", solo.ID), map[string]any{"title": "API", "logo_url": "javascript:alert(1)"}, nil); code != 400 {
		t.Fatalf("script logo: got %d, want 400", code)
	}
	if code := c.do("PUT", fmt.Sprintf("/api/status-pages/%d", solo.ID), map[string]any{"title": "API", "slug": "api", "logo_url": "https://acme.com/logo.svg", "site_url": "https://acme.com"}, nil); code != 200 {
		t.Fatalf("update: got %d", code)
	}
	if code := anon.do("GET", "/api/status/api", nil, &page); code != 200 || len(page.Monitors) != 0 || page.LogoURL != "https://acme.com/logo.svg" || page.SiteURL != "https://acme.com" {
		t.Fatalf("after update: %d %+v, want the new address and no monitors", code, page)
	}
	if code := c.do("DELETE", fmt.Sprintf("/api/status-pages/%d", solo.ID), nil, nil); code != 204 {
		t.Fatalf("delete: got %d", code)
	}
	if code := anon.do("GET", "/api/status/api", nil, nil); code != 404 {
		t.Fatalf("deleted page: got %d, want 404", code)
	}
}

func TestChangePassword(t *testing.T) {
	c, _ := startServer(t)
	c.do("POST", "/api/setup", setupBody(c.setupCode, "me@example.com", "correct horse"), nil)
	other := newClient(t, c.base)
	other.do("POST", "/api/login", credentials{"me@example.com", "correct horse"}, nil)

	var me map[string]any
	if c.do("GET", "/api/me", nil, &me); me["version"] != "test" {
		t.Fatalf("me: %v, want the version", me)
	}
	if code := c.do("PUT", "/api/me/password", map[string]string{"current": "wrong", "new": "battery staple"}, nil); code != 400 {
		t.Fatalf("wrong current password: got %d, want 400", code)
	}
	if code := c.do("PUT", "/api/me/password", map[string]string{"current": "correct horse", "new": "short"}, nil); code != 400 {
		t.Fatalf("short new password: got %d, want 400", code)
	}
	if code := c.do("PUT", "/api/me/password", map[string]string{"current": "correct horse", "new": "battery staple"}, nil); code != 204 {
		t.Fatalf("change: got %d, want 204", code)
	}
	if code := c.do("GET", "/api/me", nil, nil); code != 200 {
		t.Fatalf("this session after the change: got %d, want it kept", code)
	}
	if code := other.do("GET", "/api/me", nil, nil); code != 401 {
		t.Fatalf("other session after the change: got %d, want it signed out", code)
	}
	if code := newClient(t, c.base).do("POST", "/api/login", credentials{"me@example.com", "battery staple"}, nil); code != 200 {
		t.Fatalf("login with the new password: got %d", code)
	}
}

func TestResetPassword(t *testing.T) {
	c, srv := startServer(t)
	db := srv.store
	if _, _, err := ResetPassword(context.Background(), db); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("before setup: err = %v, want ErrNotFound", err)
	}
	c.do("POST", "/api/setup", setupBody(c.setupCode, "me@example.com", "correct horse"), nil)

	email, password, err := ResetPassword(context.Background(), db)
	if err != nil || email != "me@example.com" || len(password) < 20 {
		t.Fatalf("reset: %q %q %v", email, password, err)
	}
	if code := c.do("GET", "/api/me", nil, nil); code != 401 {
		t.Fatalf("old session after reset: got %d, want 401", code)
	}
	if code := c.do("POST", "/api/login", credentials{"me@example.com", "correct horse"}, nil); code != 401 {
		t.Fatalf("old password: got %d, want 401", code)
	}
	if code := c.do("POST", "/api/login", credentials{"me@example.com", password}, nil); code != 200 {
		t.Fatalf("new password: got %d, want 200", code)
	}
}

func TestResetPasswordFromTheSignInPage(t *testing.T) {
	c, _ := startServer(t)
	c.do("POST", "/api/setup", setupBody(c.setupCode, "me@example.com", "correct horse"), nil)
	var logs bytes.Buffer
	log.SetOutput(&logs)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })

	if code := c.do("POST", "/api/password-reset", map[string]string{"email": "nobody@example.com"}, nil); code != 204 || logs.Len() != 0 {
		t.Fatalf("unknown email: got %d and logged %q, want 204 and nothing", code, logs.String())
	}
	if code := c.do("POST", "/api/password-reset", map[string]string{"email": "Me@example.com"}, nil); code != 204 {
		t.Fatalf("request: got %d, want 204", code)
	}
	m := regexp.MustCompile(`code for me@example.com: (\w{5}-\w{5})`).FindStringSubmatch(logs.String())
	if m == nil {
		t.Fatalf("no code in the log: %q", logs.String())
	}
	reset := newClient(t, c.base)
	if code := reset.do("POST", "/api/password-reset/confirm", map[string]string{"code": "AAAAA-AAAAA", "password": "battery staple"}, nil); code != 400 {
		t.Fatalf("wrong code: got %d, want 400", code)
	}
	if code := reset.do("POST", "/api/password-reset/confirm", map[string]string{"code": strings.ToLower(m[1]), "password": "battery staple"}, nil); code != 200 {
		t.Fatalf("right code: got %d, want 200", code)
	}
	if code := reset.do("GET", "/api/me", nil, nil); code != 200 {
		t.Fatalf("after reset: got %d, want signed in", code)
	}
	if code := c.do("GET", "/api/me", nil, nil); code != 401 {
		t.Fatalf("old session: got %d, want signed out", code)
	}
	if code := reset.do("POST", "/api/password-reset/confirm", map[string]string{"code": m[1], "password": "another one"}, nil); code != 400 {
		t.Fatalf("code used twice: got %d, want 400", code)
	}
}

func TestHealthzReadsTheDatabase(t *testing.T) {
	c, srv := startServer(t)
	db := srv.store
	if code := c.do("GET", "/healthz", nil, nil); code != 200 {
		t.Fatalf("healthy: got %d, want 200", code)
	}
	db.Close()
	if code := c.do("GET", "/healthz", nil, nil); code != 503 {
		t.Fatalf("database closed: got %d, want 503", code)
	}
}

func TestCheckURL(t *testing.T) {
	for raw, ok := range map[string]bool{
		"https://example.com":      true,
		" http://localhost:3000 ":  true,
		"https://ftp://nope":       false,
		"ftp://example.com":        false,
		"https://":                 false,
		"https://exa mple.com":     false,
		"https://example.com:8443": true,
	} {
		if _, err := checkURL(raw); (err == nil) != ok {
			t.Errorf("checkURL(%q): err = %v, want ok = %v", raw, err, ok)
		}
	}
}

func TestHeartbeatKeepsItsToken(t *testing.T) {
	c, _ := startServer(t)
	c.do("POST", "/api/setup", setupBody(c.setupCode, "me@example.com", "correct horse"), nil)

	var j store.Job
	in := map[string]any{"kind": "heartbeat", "name": "Backups", "schedule": "0 3 * * *", "grace_minutes": 60}
	if code := c.do("POST", "/api/jobs", in, &j); code != 201 || len(j.Token) < 20 || j.URL != "" {
		t.Fatalf("create: got %d %+v, want a heartbeat with a token", code, j)
	}
	token := j.Token
	in["name"], in["enabled"] = "DB backups", false
	if code := c.do("PUT", fmt.Sprintf("/api/jobs/%d", j.ID), in, &j); code != 200 || j.Token != token || j.Name != "DB backups" || j.Enabled {
		t.Fatalf("update: got %d %+v, want the same token and the new name", code, j)
	}
	if code := c.do("POST", "/api/jobs", map[string]any{"kind": "heartbeat", "schedule": "0 3 * * *", "grace_minutes": 60}, nil); code != 400 {
		t.Fatalf("no name: got %d, want 400", code)
	}
	if code := c.do("POST", "/api/jobs", map[string]any{"kind": "push", "url": "example.com", "schedule": "0 3 * * *"}, nil); code != 400 {
		t.Fatalf("bad kind: got %d, want 400", code)
	}
}

func TestStatusPageDomain(t *testing.T) {
	c, srv := startServer(t)
	db := srv.store
	c.do("POST", "/api/setup", setupBody(c.setupCode, "me@example.com", "correct horse"), nil)

	var first, p store.StatusPageConfig
	c.do("POST", "/api/status-pages", map[string]any{"title": "Main"}, &first)
	if code := c.do("POST", "/api/status-pages", map[string]any{"title": "Acme", "domain": " https://Status.Acme.com/ "}, &p); code != 201 || p.Domain != "status.acme.com" {
		t.Fatalf("create: got %d, domain %q, want status.acme.com", code, p.Domain)
	}
	if code := c.do("POST", "/api/status-pages", map[string]any{"title": "Copy", "domain": "status.acme.com"}, nil); code != 400 {
		t.Fatalf("same domain twice: got %d, want 400", code)
	}
	if code := c.do("POST", "/api/status-pages", map[string]any{"title": "Bad", "domain": "acme"}, nil); code != 400 {
		t.Fatalf("domain without a dot: got %d, want 400", code)
	}

	srv = New(db, notify.Mail{}, "test")
	site := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("site")) })
	app := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("app")) })
	h := srv.StatusSite(site, app)
	get := func(host, fwd string) string {
		r := httptest.NewRequest("GET", "/", nil)
		r.Host = host
		if fwd != "" {
			r.Header.Set("X-Forwarded-Host", fwd)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Body.String()
	}
	if got := get("status.acme.com:443", ""); got != "site" {
		t.Errorf("status domain: got %s, want site", got)
	}
	if got := get("localhost:8080", "Status.Acme.com"); got != "site" {
		t.Errorf("forwarded status domain: got %s, want site", got)
	}
	if got := get("pingbuddy.example.com", ""); got != "app" {
		t.Errorf("dashboard domain: got %s, want app", got)
	}

	page, err := db.PublicStatusPage(context.Background(), "", "status.acme.com", time.Now())
	if err != nil || page.Title != "Acme" {
		t.Fatalf("page for the domain: got %q, %v, want Acme", page.Title, err)
	}
	if page, _ := db.PublicStatusPage(context.Background(), "", "pingbuddy.example.com", time.Now()); page.Title != first.Title {
		t.Fatalf("plain /status: got %q, want the first page", page.Title)
	}
}

func TestFirstHealthy(t *testing.T) {
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/health", "/status":
			w.Write([]byte("ok"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer site.Close()
	if got := firstHealthy(t.Context(), site.URL); got != site.URL+"/health" {
		t.Fatalf("got %q, want the first healthy path in order, /health", got)
	}
	bare := httptest.NewServer(http.NotFoundHandler())
	defer bare.Close()
	if got := firstHealthy(t.Context(), bare.URL); got != "" {
		t.Fatalf("no health page: got %q", got)
	}
}
