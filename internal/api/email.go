package api

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"net/textproto"
	"strings"
	"time"

	"github.com/snowztech/pingbuddy/internal/notify"
	"github.com/snowztech/pingbuddy/internal/reason"
)

// Mail is how PingBuddy sends email: from the settings file when it sets
// RESEND_API_KEY or SMTP_HOST, so a server set up that way keeps working,
// and otherwise from what was saved in the dashboard.
func (s *Server) Mail(ctx context.Context) notify.Mail {
	if s.mail.Ready() {
		return s.mail
	}
	var m notify.Mail
	raw, err := s.store.EmailSetup(ctx)
	if err != nil {
		log.Printf("email: %v", err)
	}
	if raw != "" {
		json.Unmarshal([]byte(raw), &m)
	}
	return m
}

// emailSetup is what the dashboard sees. Keys and passwords never leave the server.
type emailSetup struct {
	Source       string `json:"source"`   // "file", "dashboard", or empty when email isn't set up
	Provider     string `json:"provider"` // "resend" or "smtp"
	From         string `json:"from"`
	SMTPHost     string `json:"smtp_host"`
	SMTPPort     int    `json:"smtp_port"`
	SMTPUsername string `json:"smtp_username"`
}

func (s *Server) getEmail(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.describeMail(r.Context()))
}

func (s *Server) describeMail(ctx context.Context) emailSetup {
	m := s.Mail(ctx)
	if !m.Ready() {
		return emailSetup{}
	}
	e := emailSetup{Source: "dashboard", Provider: "smtp", From: m.From, SMTPHost: m.SMTPHost, SMTPPort: m.SMTPPort, SMTPUsername: m.SMTPUsername}
	if s.mail.Ready() {
		e.Source = "file"
	}
	if m.ResendAPIKey != "" {
		e.Provider, e.SMTPHost, e.SMTPPort, e.SMTPUsername = "resend", "", 0, ""
	}
	return e
}

// setEmail sends a test email with the new setup and saves it only if that
// worked, so a typo in a key shows up now, not when something goes down.
func (s *Server) setEmail(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Provider     string `json:"provider"`
		From         string `json:"from"`
		ResendAPIKey string `json:"resend_api_key"`
		SMTPHost     string `json:"smtp_host"`
		SMTPPort     int    `json:"smtp_port"`
		SMTPUsername string `json:"smtp_username"`
		SMTPPassword string `json:"smtp_password"`
		TestTo       string `json:"test_to"`
	}
	if err := readJSON(w, r, &in); err != nil {
		writeError(w, err)
		return
	}
	if s.mail.Ready() {
		writeError(w, errBadInput("email is set in PingBuddy's settings file on the server, change it there"))
		return
	}
	old := s.Mail(r.Context())
	m, err := mailFrom(in.Provider, in.From, in.ResendAPIKey, in.SMTPHost, in.SMTPPort, in.SMTPUsername, in.SMTPPassword, old)
	if err != nil {
		writeError(w, err)
		return
	}
	to := in.TestTo
	if to == "" {
		to = userFrom(r.Context()).Email
	}
	if to, err = cleanEmail(to); err != nil {
		writeError(w, err)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	if err := m.Send(ctx, to, "PingBuddy can send email", "Email from PingBuddy works. Alerts and password reset codes will come from this address.\r\n", time.Now()); err != nil {
		writeError(w, errBadInput("couldn't send a test email: "+mailError(err)))
		return
	}
	raw, _ := json.Marshal(m)
	if err := s.store.SetEmailSetup(r.Context(), string(raw)); err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, s.describeMail(r.Context()))
}

// mailFrom checks a setup from the dashboard. A key or password left empty
// keeps the saved one, since the dashboard never gets them back to show.
func mailFrom(provider, from, key, host string, port int, user, password string, old notify.Mail) (notify.Mail, error) {
	from, err := cleanEmail(from)
	if err != nil {
		return notify.Mail{}, errBadInput("the From address doesn't look like an email address")
	}
	switch provider {
	case "resend":
		key = strings.TrimSpace(key)
		if key == "" {
			key = old.ResendAPIKey
		}
		if key == "" {
			return notify.Mail{}, errBadInput("add your Resend API key")
		}
		return notify.Mail{From: from, ResendAPIKey: key}, nil
	case "smtp":
		host = strings.TrimSpace(host)
		if host == "" {
			return notify.Mail{}, errBadInput("add the SMTP server, like smtp.example.com")
		}
		if port == 0 {
			port = 587
		}
		if port < 1 || port > 65535 {
			return notify.Mail{}, errBadInput("the port goes from 1 to 65535")
		}
		if password == "" && host == old.SMTPHost {
			password = old.SMTPPassword
		}
		return notify.Mail{From: from, SMTPHost: host, SMTPPort: port, SMTPUsername: strings.TrimSpace(user), SMTPPassword: password}, nil
	}
	return notify.Mail{}, errBadInput("provider is resend or smtp")
}

// mailError says why sending failed in words a person can act on.
func mailError(err error) string {
	var refused *notify.ResendError
	var smtpErr *textproto.Error
	switch {
	case errors.As(err, &refused):
		return "Resend said: " + refused.Message
	case errors.As(err, &smtpErr):
		return "the mail server said: " + smtpErr.Msg
	}
	return reason.Of(err)
}
