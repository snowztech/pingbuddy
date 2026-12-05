package api

import (
	"net/http"
	"strings"
	"time"

	"github.com/snowztech/pingbuddy/internal/notify"
	"github.com/snowztech/pingbuddy/internal/store"
)

func (s *Server) listChannels(w http.ResponseWriter, r *http.Request) {
	list, err := s.store.Channels(r.Context())
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) createChannel(w http.ResponseWriter, r *http.Request) {
	var c store.Channel
	if err := readJSON(w, r, &c); err != nil {
		writeError(w, err)
		return
	}
	c.ID = 0
	c.Target = strings.TrimSpace(c.Target)
	switch c.Kind {
	case "discord", "slack", "webhook":
		u, err := checkURL(c.Target)
		if err != nil {
			writeError(w, err)
			return
		}
		c.Target = u
	case "email":
		email, err := cleanEmail(c.Target)
		if err != nil {
			writeError(w, err)
			return
		}
		if s.smtp.Host == "" {
			writeError(w, errBadInput("email alerts need SMTP_HOST set on the server"))
			return
		}
		c.Target = email
	default:
		writeError(w, errBadInput("kind is discord, slack, webhook or email"))
		return
	}

	id, err := s.store.AddChannel(r.Context(), c)
	if err != nil {
		writeError(w, err)
		return
	}
	c.ID = id
	writeJSON(w, http.StatusCreated, c)
}

func (s *Server) deleteChannel(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err == nil {
		err = s.store.DeleteChannel(r.Context(), id)
	}
	if err != nil {
		writeError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// testChannel sends a test alert, so you know a channel works before something goes down.
func (s *Server) testChannel(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeError(w, err)
		return
	}
	c, err := s.store.GetChannel(r.Context(), id)
	if err != nil {
		writeError(w, err)
		return
	}
	n, err := notify.New(c, s.smtp)
	if err == nil {
		err = n.Send(r.Context(), notify.Alert{Test: true, Up: true, At: time.Now()})
	}
	if err != nil {
		// The channel itself refused, which the user can fix, so it's not a server error.
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
