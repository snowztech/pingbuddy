package api

import (
	"context"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/mail"
	"strconv"
	"strings"
	"time"

	"github.com/snowztech/pingbuddy/internal/store"
)

const (
	cookieName      = "pingbuddy_session"
	sessionLifetime = 30 * 24 * time.Hour
	// OWASP's 2023 recommendation for PBKDF2-SHA256.
	hashIterations = 600_000
)

type credentials struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

func (s *Server) setupNeeded(w http.ResponseWriter, r *http.Request) {
	has, err := s.store.HasUser(r.Context())
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"needed": !has})
}

// setup creates the admin account on first launch and signs it in.
func (s *Server) setup(w http.ResponseWriter, r *http.Request) {
	var c struct {
		credentials
		Code string `json:"code"`
	}
	if err := readJSON(w, r, &c); err != nil {
		writeError(w, err)
		return
	}
	if s.setupCode == "" || subtle.ConstantTimeCompare([]byte(cleanCode(c.Code)), []byte(cleanCode(s.setupCode))) != 1 {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "wrong setup code, it's in PingBuddy's log"})
		return
	}
	email, err := cleanEmail(c.Email)
	if err != nil {
		writeError(w, err)
		return
	}
	if len(c.Password) < 8 {
		writeError(w, errBadInput("the password needs at least 8 characters"))
		return
	}
	hash, err := hashPassword(c.Password)
	if err != nil {
		writeError(w, err)
		return
	}
	created, err := s.store.CreateFirstUser(r.Context(), email, hash)
	if err != nil {
		writeError(w, err)
		return
	}
	if !created {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "setup is already done, sign in instead"})
		return
	}
	user, err := s.store.UserByEmail(r.Context(), email)
	if err != nil {
		writeError(w, err)
		return
	}
	s.startSession(w, r, user)
}

// ponytail: no rate limit on login. PBKDF2 makes each guess slow; add a
// per-IP limit if PingBuddy ever runs with many users.
func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	var c credentials
	if err := readJSON(w, r, &c); err != nil {
		writeError(w, err)
		return
	}
	user, err := s.store.UserByEmail(r.Context(), strings.ToLower(strings.TrimSpace(c.Email)))
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		writeError(w, err)
		return
	}
	// Check a password even for an unknown email, so timing doesn't tell which emails exist.
	if !checkPassword(c.Password, user.PasswordHash) || user.ID == 0 {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "wrong email or password"})
		return
	}
	s.startSession(w, r, user)
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(cookieName); err == nil {
		if err := s.store.DeleteSession(r.Context(), hashToken(c.Value)); err != nil {
			writeError(w, err)
			return
		}
	}
	http.SetCookie(w, &http.Cookie{Name: cookieName, Value: "", Path: "/", MaxAge: -1, HttpOnly: true, SameSite: http.SameSiteLaxMode})
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) me(w http.ResponseWriter, r *http.Request) {
	check, err := s.store.UpdateCheck(r.Context())
	if err != nil {
		writeError(w, err)
		return
	}
	update := ""
	if check {
		update = s.update()
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"email":        userFrom(r.Context()).Email,
		"version":      s.version,
		"domain":       s.Domain,
		"update":       update,
		"update_check": check,
		"install":      s.install,
		"updater":      s.hasUpdater(),
		"update_error": s.updateError(),
	})
}

// changePassword asks for the current password, so a session left open on
// someone else's laptop can't lock you out. Other sessions are signed out.
func (s *Server) changePassword(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Current string `json:"current"`
		New     string `json:"new"`
	}
	if err := readJSON(w, r, &in); err != nil {
		writeError(w, err)
		return
	}
	user, err := s.store.UserByEmail(r.Context(), userFrom(r.Context()).Email)
	if err != nil {
		writeError(w, err)
		return
	}
	if !checkPassword(in.Current, user.PasswordHash) {
		writeError(w, errBadInput("the current password is wrong"))
		return
	}
	if len(in.New) < 8 {
		writeError(w, errBadInput("the new password needs at least 8 characters"))
		return
	}
	hash, err := hashPassword(in.New)
	if err != nil {
		writeError(w, err)
		return
	}
	c, _ := r.Cookie(cookieName)
	if err := s.store.SetPassword(r.Context(), user.ID, hash, hashToken(c.Value)); err != nil {
		writeError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) startSession(w http.ResponseWriter, r *http.Request, user store.User) {
	raw := make([]byte, 32)
	rand.Read(raw)
	token := base64.RawURLEncoding.EncodeToString(raw)
	expires := time.Now().Add(sessionLifetime)
	if err := s.store.CreateSession(r.Context(), hashToken(token), user.ID, expires); err != nil {
		writeError(w, err)
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name:     cookieName,
		Value:    token,
		Path:     "/",
		Expires:  expires,
		HttpOnly: true,
		Secure:   r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https",
		SameSite: http.SameSiteLaxMode,
	})
	writeJSON(w, http.StatusOK, map[string]string{"email": user.Email})
}

type userKey struct{}

func (s *Server) requireUser(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := r.Cookie(cookieName)
		if err != nil {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "sign in first"})
			return
		}
		user, err := s.store.SessionUser(r.Context(), hashToken(c.Value), time.Now())
		if errors.Is(err, store.ErrNotFound) {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "sign in first"})
			return
		}
		if err != nil {
			writeError(w, err)
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), userKey{}, user)))
	})
}

func userFrom(ctx context.Context) store.User {
	u, _ := ctx.Value(userKey{}).(store.User)
	return u
}

func cleanEmail(s string) (string, error) {
	s = strings.ToLower(strings.TrimSpace(s))
	if a, err := mail.ParseAddress(s); err != nil || a.Address != s {
		return "", errBadInput("that doesn't look like an email address")
	}
	return s, nil
}

func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// hashPassword returns "pbkdf2-sha256$iterations$salt$hash", so the cost can go up later
// without breaking existing passwords.
func hashPassword(password string) (string, error) {
	salt := make([]byte, 16)
	rand.Read(salt)
	key, err := pbkdf2.Key(sha256.New, password, salt, hashIterations, 32)
	if err != nil {
		return "", err
	}
	b64 := base64.RawStdEncoding
	return fmt.Sprintf("pbkdf2-sha256$%d$%s$%s", hashIterations, b64.EncodeToString(salt), b64.EncodeToString(key)), nil
}

// dummyHash stands in for an unknown user, so a failed login costs the same either way.
var dummyHash, _ = hashPassword("pingbuddy-dummy-password")

func checkPassword(password, encoded string) bool {
	if encoded == "" {
		encoded = dummyHash
	}
	parts := strings.Split(encoded, "$")
	if len(parts) != 4 || parts[0] != "pbkdf2-sha256" {
		return false
	}
	iterations, err := strconv.Atoi(parts[1])
	if err != nil {
		return false
	}
	b64 := base64.RawStdEncoding
	salt, err1 := b64.DecodeString(parts[2])
	want, err2 := b64.DecodeString(parts[3])
	if err1 != nil || err2 != nil {
		return false
	}
	got, err := pbkdf2.Key(sha256.New, password, salt, iterations, len(want))
	return err == nil && subtle.ConstantTimeCompare(got, want) == 1
}

// ResetPassword is for whoever forgot their password: it sets a random one,
// signs out every browser and returns the email and the new password.
func ResetPassword(ctx context.Context, db *store.Store) (email, password string, err error) {
	password = rand.Text()
	hash, err := hashPassword(password)
	if err != nil {
		return "", "", err
	}
	email, err = db.ResetPassword(ctx, hash)
	return email, password, err
}
