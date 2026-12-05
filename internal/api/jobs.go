package api

import (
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
	URL      string `json:"url"`
	Method   string `json:"method"` // GET when left out
	Body     string `json:"body"`
	Headers  string `json:"headers"`
	Schedule string `json:"schedule"`
	Enabled  *bool  `json:"enabled"` // true when left out
}

func (in jobInput) toJob(now time.Time) (store.Job, error) {
	u, err := checkURL(in.URL)
	if err != nil {
		return store.Job{}, err
	}
	schedule := strings.TrimSpace(in.Schedule)
	next, err := jobs.Next(schedule, now)
	if err != nil {
		return store.Job{}, errBadInput(`schedule needs five cron fields, like "*/5 * * * *"`)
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
	return store.Job{URL: u, Method: method, Body: in.Body, Headers: strings.TrimSpace(in.Headers), Schedule: schedule, Enabled: in.Enabled == nil || *in.Enabled, NextRun: next}, nil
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
	j, err := in.toJob(time.Now())
	if err != nil {
		writeError(w, err)
		return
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
	j, err := in.toJob(time.Now())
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
