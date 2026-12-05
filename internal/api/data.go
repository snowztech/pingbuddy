package api

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/snowztech/pingbuddy/internal/store"
)

type dataInfo struct {
	store.DataStats
	RetentionDays int `json:"retention_days"`
}

func (s *Server) getData(w http.ResponseWriter, r *http.Request) {
	stats, err := s.store.Stats(r.Context())
	if err != nil {
		writeError(w, err)
		return
	}
	days, err := s.store.RetentionDays(r.Context())
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, dataInfo{stats, days})
}

func (s *Server) updateData(w http.ResponseWriter, r *http.Request) {
	var in struct {
		RetentionDays int `json:"retention_days"`
	}
	if err := readJSON(w, r, &in); err != nil {
		writeError(w, err)
		return
	}
	if in.RetentionDays < 7 || in.RetentionDays > 3650 {
		writeError(w, errBadInput("retention_days goes from 7 to 3650"))
		return
	}
	if err := s.store.SetRetentionDays(r.Context(), in.RetentionDays); err != nil {
		writeError(w, err)
		return
	}
	s.getData(w, r)
}

// backup streams a fresh copy of the database. It holds the password hash and
// sessions too, which is what makes it a full restore, so it stays behind sign-in.
func (s *Server) backup(w http.ResponseWriter, r *http.Request) {
	dir, err := os.MkdirTemp("", "pingbuddy-backup-")
	if err != nil {
		writeError(w, err)
		return
	}
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, "pingbuddy.db")
	if err := s.store.Backup(r.Context(), path); err != nil {
		writeError(w, err)
		return
	}
	f, err := os.Open(path)
	if err != nil {
		writeError(w, err)
		return
	}
	defer f.Close()
	w.Header().Set("Content-Type", "application/vnd.sqlite3")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="pingbuddy-%s.db"`, time.Now().Format("2006-01-02")))
	io.Copy(w, f)
}

// clearHistory deletes every check and job run, keeping what's set up.
func (s *Server) clearHistory(w http.ResponseWriter, r *http.Request) {
	if err := s.store.ClearHistory(r.Context(), 0); err != nil {
		writeError(w, err)
		return
	}
	s.getData(w, r)
}

func (s *Server) clearChecks(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err == nil {
		_, err = s.store.GetMonitor(r.Context(), id, time.Now())
	}
	if err == nil {
		err = s.store.ClearHistory(r.Context(), id)
	}
	if err != nil {
		writeError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
