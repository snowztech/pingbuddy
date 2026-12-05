package api

import (
	"crypto/rand"
	"net/http"
	"strings"
	"time"

	"github.com/snowztech/pingbuddy/internal/jobs"
	"github.com/snowztech/pingbuddy/internal/store"
)

const (
	maxJobBody    = 64 << 10
	maxJobHeaders = 8 << 10
)

type jobInput struct {
	Kind     string `json:"kind"` // "call" when left out, or "heartbeat"
	URL      string `json:"url"`
	Method   string `json:"method"` // GET when left out
	Body     string `json:"body"`
	Headers  string `json:"headers"`
	Schedule string `json:"schedule"`
	Enabled  *bool  `json:"enabled"` // true when left out

	// For a heartbeat.
	Name         string `json:"name"`
	GraceMinutes int    `json:"grace_minutes"`
}

func (in jobInput) toJob(now time.Time, heartbeat bool) (store.Job, error) {
	schedule := strings.TrimSpace(in.Schedule)
	next, err := jobs.Next(schedule, now)
	if err != nil {
		return store.Job{}, errBadInput(`schedule needs five cron fields, like "*/5 * * * *"`)
	}
	enabled := in.Enabled == nil || *in.Enabled
	if heartbeat {
		name := strings.TrimSpace(in.Name)
		if name == "" || len(name) > 60 {
			return store.Job{}, errBadInput("give it a name of up to 60 characters")
		}
		if in.GraceMinutes < 1 || in.GraceMinutes > 7*24*60 {
			return store.Job{}, errBadInput("grace time is between 1 minute and 7 days")
		}
		next = next.Add(time.Duration(in.GraceMinutes) * time.Minute)
		return store.Job{Name: name, Schedule: schedule, GraceMinutes: in.GraceMinutes, Enabled: enabled, NextRun: next}, nil
	}
	u, err := checkURL(in.URL)
	if err != nil {
		return store.Job{}, err
	}
	method := strings.ToUpper(strings.TrimSpace(in.Method))
	switch method {
	case "", http.MethodGet:
		method, in.Body = http.MethodGet, ""
	case http.MethodPost:
		if len(in.Body) > maxJobBody {
			return store.Job{}, errBadInput("keep the body under 64 KB")
		}
	default:
		return store.Job{}, errBadInput("method is GET or POST")
	}
	if len(in.Headers) > maxJobHeaders {
		return store.Job{}, errBadInput("keep the headers under 8 KB")
	}
	if _, err := jobs.Headers(in.Headers); err != nil {
		return store.Job{}, errBadInput("write each header on its own line, like Authorization: Bearer …")
	}
	return store.Job{URL: u, Method: method, Body: in.Body, Headers: strings.TrimSpace(in.Headers), Schedule: schedule, Enabled: enabled, NextRun: next}, nil
}

func (s *Server) listJobs(w http.ResponseWriter, r *http.Request) {
	list, err := s.store.Jobs(r.Context())
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) createJob(w http.ResponseWriter, r *http.Request) {
	var in jobInput
	if err := readJSON(w, r, &in); err != nil {
		writeError(w, err)
		return
	}
	if in.Kind != "" && in.Kind != "call" && in.Kind != "heartbeat" {
		writeError(w, errBadInput(`kind is "call" or "heartbeat"`))
		return
	}
	j, err := in.toJob(time.Now(), in.Kind == "heartbeat")
	if err != nil {
		writeError(w, err)
		return
	}
	if in.Kind == "heartbeat" {
		j.Token = strings.ToLower(rand.Text())
	}
	id, err := s.store.AddJob(r.Context(), j)
	if err != nil {
		writeError(w, err)
		return
	}
	s.respondJob(w, r, id, http.StatusCreated)
}

func (s *Server) getJob(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeError(w, err)
		return
	}
	s.respondJob(w, r, id, http.StatusOK)
}

func (s *Server) updateJob(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeError(w, err)
		return
	}
	var in jobInput
	if err := readJSON(w, r, &in); err != nil {
		writeError(w, err)
		return
	}
	// A job stays what it was made as, so a heartbeat keeps its ping URL.
	old, err := s.store.GetJob(r.Context(), id)
	if err != nil {
		writeError(w, err)
		return
	}
	j, err := in.toJob(time.Now(), old.Token != "")
	if err != nil {
		writeError(w, err)
		return
	}
	j.ID = id
	if err := s.store.UpdateJob(r.Context(), j); err != nil {
		writeError(w, err)
		return
	}
	s.respondJob(w, r, id, http.StatusOK)
}

func (s *Server) deleteJob(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err == nil {
		err = s.store.DeleteJob(r.Context(), id)
	}
	if err != nil {
		writeError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) listRuns(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err == nil {
		_, err = s.store.GetJob(r.Context(), id)
	}
	if err != nil {
		writeError(w, err)
		return
	}
	runs, err := s.store.Runs(r.Context(), id)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, runs)
}

func (s *Server) respondJob(w http.ResponseWriter, r *http.Request, id int64, status int) {
	j, err := s.store.GetJob(r.Context(), id)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, status, j)
}
