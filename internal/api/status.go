package api

import (
	"errors"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/snowztech/pingbuddy/internal/store"
)

// statusPage is public: anyone with the link sees the page.
func (s *Server) statusPage(w http.ResponseWriter, r *http.Request) {
	page, err := s.store.PublicStatusPage(r.Context(), r.PathValue("slug"), Host(r), time.Now())
	if err != nil {
		writeError(w, err)
		return
	}
	w.Header().Set("Cache-Control", "public, max-age=30")
	writeJSON(w, http.StatusOK, page)
}

func (s *Server) listStatusPages(w http.ResponseWriter, r *http.Request) {
	list, err := s.store.StatusPages(r.Context())
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) createStatusPage(w http.ResponseWriter, r *http.Request) {
	p, err := readStatusPage(w, r)
	if err == nil {
		p.ID, err = s.store.AddStatusPage(r.Context(), p)
	}
	if err != nil {
		writeError(w, statusPageError(err))
		return
	}
	writeJSON(w, http.StatusCreated, p)
}

func (s *Server) updateStatusPage(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeError(w, err)
		return
	}
	p, err := readStatusPage(w, r)
	if err == nil {
		p.ID = id
		err = s.store.UpdateStatusPage(r.Context(), p)
	}
	if err != nil {
		writeError(w, statusPageError(err))
		return
	}
	writeJSON(w, http.StatusOK, p)
}

func (s *Server) deleteStatusPage(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err == nil {
		err = s.store.DeleteStatusPage(r.Context(), id)
	}
	if err != nil {
		writeError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func statusPageError(err error) error {
	if errors.Is(err, store.ErrTaken) {
		return errBadInput("another status page uses that address")
	}
	if errors.Is(err, store.ErrDomainTaken) {
		return errBadInput("another status page uses that domain")
	}
	return err
}

var (
	slugPattern   = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
	domainPattern = regexp.MustCompile(`^([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z][a-z0-9-]{0,61}[a-z0-9]$`)
)

// cleanDomain forgives what people paste, like https://Status.Acme.com/.
func cleanDomain(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.TrimPrefix(strings.TrimPrefix(s, "https://"), "http://")
	s, _, _ = strings.Cut(s, "/")
	return strings.TrimSuffix(s, ".")
}

// Host is the domain a request was sent to, without the port. A proxy that
// rewrites Host, like nginx by default, often keeps it in X-Forwarded-Host.
func Host(r *http.Request) string {
	host := r.Host
	if fwd := r.Header.Get("X-Forwarded-Host"); fwd != "" {
		host, _, _ = strings.Cut(fwd, ",")
	}
	host = strings.ToLower(strings.TrimSpace(host))
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	return host
}

func readStatusPage(w http.ResponseWriter, r *http.Request) (store.StatusPageConfig, error) {
	var p store.StatusPageConfig
	if err := readJSON(w, r, &p); err != nil {
		return p, err
	}
	p.Title = strings.TrimSpace(p.Title)
	p.Description = strings.TrimSpace(p.Description)
	p.Slug = strings.TrimSpace(p.Slug)
	p.LogoURL = strings.TrimSpace(p.LogoURL)
	p.SiteURL = strings.TrimSpace(p.SiteURL)
	p.Domain = cleanDomain(p.Domain)
	if p.Slug == "" {
		p.Slug = slugify(p.Title)
	}
	switch {
	case p.Title == "":
		return p, errBadInput("give the page a title")
	case utf8.RuneCountInString(p.Title) > 60:
		return p, errBadInput("keep the title under 60 characters")
	case utf8.RuneCountInString(p.Description) > 200:
		return p, errBadInput("keep the description under 200 characters")
	case len(p.Slug) > 40 || !slugPattern.MatchString(p.Slug):
		return p, errBadInput("use lowercase letters, numbers and dashes for the address, like acme-api")
	case !webURL(p.LogoURL):
		return p, errBadInput("the logo needs a link to an image, like https://acme.com/logo.svg")
	case !webURL(p.SiteURL):
		return p, errBadInput("the website needs a full link, like https://acme.com")
	case p.Domain != "" && (len(p.Domain) > 253 || !domainPattern.MatchString(p.Domain)):
		return p, errBadInput("write the domain on its own, like status.acme.com")
	}
	if p.Monitors == nil {
		p.Monitors = []store.PageMonitor{}
	}
	for i := range p.Monitors {
		p.Monitors[i].Name = strings.TrimSpace(p.Monitors[i].Name)
		if utf8.RuneCountInString(p.Monitors[i].Name) > 40 {
			return p, errBadInput("keep monitor names under 40 characters")
		}
	}
	return p, nil
}

// slugify turns "Acme API status" into "acme-api-status".
func slugify(s string) string {
	var b strings.Builder
	dash := false
	for _, c := range strings.ToLower(s) {
		if c >= 'a' && c <= 'z' || c >= '0' && c <= '9' {
			if dash && b.Len() > 0 {
				b.WriteByte('-')
			}
			b.WriteRune(c)
			dash = false
		} else {
			dash = true
		}
	}
	out := b.String()
	if len(out) > 40 {
		out = strings.TrimRight(out[:40], "-")
	}
	if out == "" {
		out = "status"
	}
	return out
}

// webURL allows an empty value or a plain http(s) link, so a page can't be
// made to run a javascript: link.
func webURL(s string) bool {
	if s == "" {
		return true
	}
	u, err := url.Parse(s)
	return err == nil && (u.Scheme == "https" || u.Scheme == "http") && u.Host != "" && len(s) <= 500
}
