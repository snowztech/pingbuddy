package api

import (
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/snowztech/pingbuddy/internal/store"
)

// statusPage is public: anyone with the link sees the monitors you picked.
func (s *Server) statusPage(w http.ResponseWriter, r *http.Request) {
	page, err := s.store.StatusPage(r.Context(), time.Now())
	if err != nil {
		writeError(w, err)
		return
	}
	w.Header().Set("Cache-Control", "public, max-age=30")
	writeJSON(w, http.StatusOK, page)
}

func (s *Server) updateStatusPage(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Title    string  `json:"title"`
		Monitors []int64 `json:"monitors"`
	}
	if err := readJSON(w, r, &in); err != nil {
		writeError(w, err)
		return
	}
	in.Title = strings.TrimSpace(in.Title)
	if in.Title == "" {
		in.Title = store.DefaultStatusTitle
	}
	if utf8.RuneCountInString(in.Title) > 60 {
		writeError(w, errBadInput("keep the title under 60 characters"))
		return
	}
	if err := s.store.SetStatusPage(r.Context(), in.Title, in.Monitors); err != nil {
		writeError(w, err)
		return
	}
	s.statusPage(w, r)
}
