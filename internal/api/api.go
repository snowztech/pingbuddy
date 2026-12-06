// Package api is the JSON API the dashboard uses. Everything under /api needs
// a session, except first-run setup and login.
package api

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strconv"
	"sync"
	"sync/atomic"

	"github.com/snowztech/pingbuddy/internal/notify"
	"github.com/snowztech/pingbuddy/internal/store"
)

type Server struct {
	store   *store.Store
	mail    notify.Mail
	version string
	resetMu sync.Mutex
	reset   resetCode

	// Domain is the dashboard's domain when PingBuddy handles HTTPS itself,
	// set with DOMAIN. Empty when a proxy does it.
	Domain string

	// DataDir is where the dashboard leaves an update request for the
	// install script's helper, and where the helper leaves its answer.
	DataDir string

	install string       // how it was installed, for the update command
	latest  atomic.Value // the latest release's tag, a string

	// instance tells this PingBuddy apart from any other server, so a domain
	// check knows the domain really reaches it.
	instance string

	// setupCode guards the first account, so whoever finds a fresh install
	// on the internet before its owner can't claim it. Empty once there is one.
	setupCode string
}

func New(s *store.Store, mail notify.Mail, version string) *Server {
	srv := &Server{store: s, mail: mail, version: version, instance: rand.Text(), install: installKind()}
	userAgent = "PingBuddy/" + version + " (+https://github.com/snowztech/pingbuddy)"
	if has, err := s.HasUser(context.Background()); err == nil && !has {
		srv.setupCode = newCode()
		log.Printf("no account yet, create it in the dashboard with setup code: %s", srv.setupCode)
	}
	return srv
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", s.healthz)
	mux.HandleFunc("GET /.well-known/pingbuddy", s.whoami)

	mux.HandleFunc("GET /api/setup", s.setupNeeded)
	mux.HandleFunc("POST /api/setup", s.setup)
	mux.HandleFunc("POST /api/login", s.login)
	mux.HandleFunc("POST /api/logout", s.logout)
	mux.HandleFunc("POST /api/password-reset", s.requestReset)
	mux.HandleFunc("POST /api/password-reset/confirm", s.confirmReset)
	mux.HandleFunc("GET /api/status", s.statusPage)
	mux.HandleFunc("GET /api/status/{slug}", s.statusPage)
	mux.HandleFunc("GET /api/status/badge.svg", s.statusBadge)
	mux.HandleFunc("GET /api/status/{slug}/badge.svg", s.statusBadge)

	auth := func(pattern string, h http.HandlerFunc) { mux.Handle(pattern, s.requireUser(h)) }
	auth("GET /api/me", s.me)
	auth("PUT /api/me/password", s.changePassword)
	auth("PUT /api/me/update-check", s.setUpdateCheck)
	auth("POST /api/me/update-check", s.checkNow)
	auth("POST /api/me/update", s.startUpdate)
	auth("GET /api/logs", s.logs)
	auth("GET /api/email", s.getEmail)
	auth("PUT /api/email", s.setEmail)

	auth("GET /api/monitors", s.listMonitors)
	auth("POST /api/monitors", s.createMonitor)
	auth("GET /api/monitors/{id}", s.getMonitor)
	auth("PUT /api/monitors/{id}", s.updateMonitor)
	auth("DELETE /api/monitors/{id}", s.deleteMonitor)
	auth("GET /api/monitors/{id}/checks", s.listChecks)
	auth("GET /api/monitors/{id}/days", s.listDays)
	auth("GET /api/monitors/{id}/health-path", s.healthPath)
	auth("GET /api/icons/{host}", s.siteIcon)

	auth("GET /api/jobs", s.listJobs)
	auth("POST /api/jobs", s.createJob)
	auth("GET /api/jobs/{id}", s.getJob)
	auth("PUT /api/jobs/{id}", s.updateJob)
	auth("DELETE /api/jobs/{id}", s.deleteJob)
	auth("GET /api/jobs/{id}/runs", s.listRuns)

	auth("GET /api/channels", s.listChannels)
	auth("POST /api/channels", s.createChannel)
	auth("PUT /api/channels/{id}", s.renameChannel)
	auth("DELETE /api/channels/{id}", s.deleteChannel)
	auth("POST /api/channels/{id}/test", s.testChannel)

	auth("GET /api/data", s.getData)
	auth("PUT /api/data", s.updateData)
	auth("GET /api/data/backup", s.backup)
	auth("DELETE /api/data/history", s.clearHistory)
	auth("DELETE /api/monitors/{id}/checks", s.clearChecks)

	auth("GET /api/status-pages", s.listStatusPages)
	auth("POST /api/status-pages", s.createStatusPage)
	auth("PUT /api/status-pages/{id}", s.updateStatusPage)
	auth("DELETE /api/status-pages/{id}", s.deleteStatusPage)
	auth("POST /api/status-pages/{id}/check", s.checkDomain)

	// Refuses cross-site requests that change something, so another site
	// can't use your session.
	return http.NewCrossOriginProtection().Handler(mux)
}

// errBadInput is an error the client can fix, sent back as a 400 with its message.
type errBadInput string

func (e errBadInput) Error() string { return string(e) }

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, err error) {
	var bad errBadInput
	switch {
	case errors.As(err, &bad):
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": bad.Error()})
	case errors.Is(err, store.ErrNotFound):
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
	default:
		log.Printf("api: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "something went wrong, Settings → Logs says what"})
	}
}

func readJSON(w http.ResponseWriter, r *http.Request, v any) error {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return errBadInput("invalid JSON: " + err.Error())
	}
	return nil
}

func pathID(r *http.Request) (int64, error) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id < 1 {
		return 0, store.ErrNotFound
	}
	return id, nil
}

// StatusSite sends a request for a status page's own domain to site, and
// everything else to app.
func (s *Server) StatusSite(site, app http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ok, err := s.store.IsStatusDomain(r.Context(), Host(r))
		if err != nil {
			log.Printf("api: %v", err)
		}
		if ok {
			site.ServeHTTP(w, r)
			return
		}
		app.ServeHTTP(w, r)
	})
}

// healthz reads the database, so Docker and outside monitors see a broken
// disk or a locked file, not just a process that still answers.
func (s *Server) healthz(w http.ResponseWriter, r *http.Request) {
	if _, err := s.store.HasUser(r.Context()); err != nil {
		http.Error(w, "database unavailable", http.StatusServiceUnavailable)
		return
	}
	w.Write([]byte("ok"))
}
