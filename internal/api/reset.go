package api

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/snowztech/pingbuddy/internal/store"
)

const (
	resetLifetime = 15 * time.Minute
	resetTries    = 5
	resetEvery    = time.Minute // at most one code a minute, so nobody can flood the inbox
)

// resetCode is the one password reset in progress. It lives in memory: a
// restart cancels it, and you ask for a new one.
type resetCode struct {
	hash    string
	issued  time.Time
	expires time.Time
	tries   int
}

// requestReset makes a code and sends it by email when email is set up. It always
// goes to the log too, which Docker, Coolify and systemd all show. The answer is
// the same whether or not the email matched, so it doesn't tell who has an account.
func (s *Server) requestReset(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Email string `json:"email"`
	}
	if err := readJSON(w, r, &in); err != nil {
		writeError(w, err)
		return
	}
	user, err := s.store.UserByEmail(r.Context(), strings.ToLower(strings.TrimSpace(in.Email)))
	if errors.Is(err, store.ErrNotFound) {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if err != nil {
		writeError(w, err)
		return
	}

	s.resetMu.Lock()
	defer s.resetMu.Unlock()
	now := time.Now()
	if now.Sub(s.reset.issued) < resetEvery {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	code := newCode()
	s.reset = resetCode{hash: hashToken(cleanCode(code)), issued: now, expires: now.Add(resetLifetime)}

	log.Printf("password reset code for %s: %s (works for 15 minutes)", user.Email, code)
	if m := s.Mail(r.Context()); m.Ready() {
		go func() {
			body := fmt.Sprintf("Your PingBuddy reset code is %s\r\n\r\nIt works for 15 minutes. If you didn't ask for it, ignore this email.\r\n", code)
			if err := m.Send(context.Background(), user.Email, "Your PingBuddy reset code", body, now); err != nil {
				log.Printf("password reset: email: %v", err)
			}
		}()
	}
	w.WriteHeader(http.StatusNoContent)
}

// confirmReset takes the code and a new password, signs out every browser and
// signs this one in.
func (s *Server) confirmReset(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Code     string `json:"code"`
		Password string `json:"password"`
	}
	if err := readJSON(w, r, &in); err != nil {
		writeError(w, err)
		return
	}
	if len(in.Password) < 8 {
		writeError(w, errBadInput("the password needs at least 8 characters"))
		return
	}

	s.resetMu.Lock()
	c := &s.reset
	ok := c.hash != "" && time.Now().Before(c.expires) && c.tries < resetTries
	if ok {
		c.tries++
		ok = subtle.ConstantTimeCompare([]byte(hashToken(cleanCode(in.Code))), []byte(c.hash)) == 1
	}
	if ok {
		*c = resetCode{issued: c.issued}
	}
	s.resetMu.Unlock()
	if !ok {
		writeError(w, errBadInput("that code is wrong or expired, ask for a new one"))
		return
	}

	hash, err := hashPassword(in.Password)
	if err != nil {
		writeError(w, err)
		return
	}
	email, err := s.store.ResetPassword(r.Context(), hash)
	if err != nil {
		writeError(w, err)
		return
	}
	user, err := s.store.UserByEmail(r.Context(), email)
	if err != nil {
		writeError(w, err)
		return
	}
	s.startSession(w, r, user)
}

// cleanCode forgives the ways people paste a code: lower case, spaces, no dash.
func cleanCode(code string) string {
	return strings.ToUpper(strings.NewReplacer("-", "", " ", "").Replace(code))
}

// newCode is a one-time code people copy from an email or a log, like ABCDE-FGHIJ.
func newCode() string {
	raw := rand.Text()
	return raw[:5] + "-" + raw[5:10]
}
