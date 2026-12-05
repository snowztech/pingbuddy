package api

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/snowztech/pingbuddy/internal/store"
)

type monitorInput struct {
	URL             string  `json:"url"`
	Name            string  `json:"name"`
	IntervalMinutes int     `json:"interval_minutes"` // 5 when left out
	ExpectStatus    int     `json:"expect_status"`
	ExpectBody      string  `json:"expect_body"`
	Paused          bool    `json:"paused"`
	AlertAll        *bool   `json:"alert_all"` // true when left out
	Channels        []int64 `json:"channels"`  // used when alert_all is false
}

func (in monitorInput) toMonitor() (store.Monitor, error) {
	u, err := checkURL(in.URL)
	if err != nil {
		return store.Monitor{}, err
	}
	if in.IntervalMinutes == 0 {
		in.IntervalMinutes = 5
	}
	if in.IntervalMinutes < 1 || in.IntervalMinutes > 24*60 {
		return store.Monitor{}, errBadInput("interval_minutes goes from 1 to 1440")
	}
	in.Name = strings.TrimSpace(in.Name)
	if utf8.RuneCountInString(in.Name) > 80 {
		return store.Monitor{}, errBadInput("keep the name under 80 characters")
	}
	if in.ExpectStatus != 0 && (in.ExpectStatus < 100 || in.ExpectStatus > 599) {
		return store.Monitor{}, errBadInput("expect_status is an HTTP status like 200, or 0 for the default")
	}
	return store.Monitor{
		URL:             u,
		Name:            in.Name,
		IntervalMinutes: in.IntervalMinutes,
		ExpectStatus:    in.ExpectStatus,
		ExpectBody:      in.ExpectBody,
		Paused:          in.Paused,
		AlertAll:        in.AlertAll == nil || *in.AlertAll,
		Channels:        in.Channels,
	}, nil
}

func (s *Server) listMonitors(w http.ResponseWriter, r *http.Request) {
	list, err := s.store.Monitors(r.Context(), time.Now())
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) createMonitor(w http.ResponseWriter, r *http.Request) {
	var in monitorInput
	if err := readJSON(w, r, &in); err != nil {
		writeError(w, err)
		return
	}
	m, err := in.toMonitor()
	if err != nil {
		writeError(w, err)
		return
	}
	id, err := s.store.AddMonitor(r.Context(), m)
	if err != nil {
		writeError(w, err)
		return
	}
	s.respondMonitor(w, r, id, http.StatusCreated)
}

func (s *Server) getMonitor(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeError(w, err)
		return
	}
	s.respondMonitor(w, r, id, http.StatusOK)
}

func (s *Server) updateMonitor(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeError(w, err)
		return
	}
	var in monitorInput
	if err := readJSON(w, r, &in); err != nil {
		writeError(w, err)
		return
	}
	m, err := in.toMonitor()
	if err != nil {
		writeError(w, err)
		return
	}
	m.ID = id
	if err := s.store.UpdateMonitor(r.Context(), m); err != nil {
		writeError(w, err)
		return
	}
	s.respondMonitor(w, r, id, http.StatusOK)
}

func (s *Server) deleteMonitor(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err == nil {
		err = s.store.DeleteMonitor(r.Context(), id)
	}
	if err != nil {
		writeError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// listChecks returns the checks of the last ?days (1 by default, 90 at most), newest first.
func (s *Server) listChecks(w http.ResponseWriter, r *http.Request) {
	id, days, err := s.monitorRange(r, 1)
	if err != nil {
		writeError(w, err)
		return
	}
	// ponytail: capped at 5000 rows, about 3 days of one-minute checks. Longer
	// ranges read /days instead.
	checks, err := s.store.Checks(r.Context(), id, time.Now().AddDate(0, 0, -days), 5000)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, checks)
}

// listDays returns uptime per day for the last ?days (90 by default), oldest first.
func (s *Server) listDays(w http.ResponseWriter, r *http.Request) {
	id, days, err := s.monitorRange(r, 90)
	if err != nil {
		writeError(w, err)
		return
	}
	list, err := s.store.Days(r.Context(), id, time.Now().AddDate(0, 0, -days))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

// monitorRange reads the monitor id and ?days (1 to 90) and checks the monitor exists.
func (s *Server) monitorRange(r *http.Request, defaultDays int) (int64, int, error) {
	id, err := pathID(r)
	if err != nil {
		return 0, 0, err
	}
	days := defaultDays
	if v := r.URL.Query().Get("days"); v != "" {
		days, err = strconv.Atoi(v)
		if err != nil || days < 1 || days > 90 {
			return 0, 0, errBadInput("days goes from 1 to 90")
		}
	}
	if _, err := s.store.GetMonitor(r.Context(), id, time.Now()); err != nil {
		return 0, 0, err
	}
	return id, days, nil
}

func (s *Server) respondMonitor(w http.ResponseWriter, r *http.Request, id int64, status int) {
	m, err := s.store.GetMonitor(r.Context(), id, time.Now())
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, status, m)
}

// checkURL accepts http and https URLs with a host, and trims spaces around them.
func checkURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" || strings.HasSuffix(u.Host, ":") || strings.ContainsAny(raw, " \t") {
		return "", errBadInput("that isn't a valid URL, try something like example.com")
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return "", errBadInput("only http:// and https:// URLs can be checked")
	}
	return raw, nil
}

// healthPaths are where apps without a homepage, like an API or a relay,
// usually say they're fine.
var healthPaths = []string{"/healthz", "/health", "/api/health", "/status", "/ping"}

var healthClient = &http.Client{Timeout: 5 * time.Second}

// healthPath looks for a health page when a monitor's homepage answers 404,
// so the dashboard can offer to watch that instead. It answers an empty url
// when there's none, or when the monitor isn't on a homepage.
func (s *Server) healthPath(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeError(w, err)
		return
	}
	m, err := s.store.GetMonitor(r.Context(), id, time.Now())
	if err != nil {
		writeError(w, err)
		return
	}
	found := ""
	if u, err := url.Parse(m.URL); err == nil && (u.Path == "" || u.Path == "/") && u.RawQuery == "" {
		found = firstHealthy(r.Context(), u.Scheme+"://"+u.Host)
	}
	writeJSON(w, http.StatusOK, map[string]string{"url": found})
}

// firstHealthy tries every path at once and returns the first in the list
// that answers 2xx, so a slow miss doesn't hold up the answer much.
func firstHealthy(ctx context.Context, base string) string {
	ok := make([]bool, len(healthPaths))
	var wg sync.WaitGroup
	for i, p := range healthPaths {
		wg.Go(func() {
			resp, err := get(ctx, base+p)
			if err != nil {
				return
			}
			resp.Body.Close()
			ok[i] = resp.StatusCode >= 200 && resp.StatusCode < 300
		})
	}
	wg.Wait()
	for i, p := range healthPaths {
		if ok[i] {
			return base + p
		}
	}
	return ""
}
