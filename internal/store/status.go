package store

import (
	"context"
	"database/sql"
	"errors"
	"net/url"
	"slices"
	"strings"
	"time"
)

// ErrTaken means another status page already uses that address.
var (
	ErrTaken       = errors.New("taken")
	ErrDomainTaken = errors.New("domain taken")
)

// StatusPageConfig is a status page as you set it up in Settings.
type StatusPageConfig struct {
	ID          int64         `json:"id"`
	Slug        string        `json:"slug"`
	Title       string        `json:"title"`
	Description string        `json:"description"`
	LogoURL     string        `json:"logo_url"`
	SiteURL     string        `json:"site_url"`
	Domain      string        `json:"domain"`   // its own domain, like status.acme.com, or empty
	Monitors    []PageMonitor `json:"monitors"` // in the order they show
}

type PageMonitor struct {
	MonitorID int64  `json:"monitor_id"`
	Name      string `json:"name"` // empty shows the site's name
}

func (s *Store) StatusPages(ctx context.Context) ([]StatusPageConfig, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT p.id, p.slug, p.title, p.description, p.logo_url, p.site_url, p.domain, pm.monitor_id, pm.name
		FROM status_pages p LEFT JOIN status_page_monitors pm ON pm.page_id = p.id
		ORDER BY p.id, pm.position`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := []StatusPageConfig{}
	for rows.Next() {
		var p StatusPageConfig
		var monitorID sql.NullInt64
		var name sql.NullString
		if err := rows.Scan(&p.ID, &p.Slug, &p.Title, &p.Description, &p.LogoURL, &p.SiteURL, &p.Domain, &monitorID, &name); err != nil {
			return nil, err
		}
		if n := len(list); n == 0 || list[n-1].ID != p.ID {
			p.Monitors = []PageMonitor{}
			list = append(list, p)
		}
		if monitorID.Valid {
			last := &list[len(list)-1]
			last.Monitors = append(last.Monitors, PageMonitor{MonitorID: monitorID.Int64, Name: name.String})
		}
	}
	return list, rows.Err()
}

func (s *Store) AddStatusPage(ctx context.Context, p StatusPageConfig) (int64, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `INSERT INTO status_pages (slug, title, description, logo_url, site_url, domain) VALUES (?, ?, ?, ?, ?, ?)`,
		p.Slug, p.Title, p.Description, p.LogoURL, p.SiteURL, p.Domain)
	if err != nil {
		return 0, taken(err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, err
	}
	if err := setPageMonitors(ctx, tx, id, p.Monitors); err != nil {
		return 0, err
	}
	return id, tx.Commit()
}

func (s *Store) UpdateStatusPage(ctx context.Context, p StatusPageConfig) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `UPDATE status_pages SET slug = ?, title = ?, description = ?, logo_url = ?, site_url = ?, domain = ? WHERE id = ?`,
		p.Slug, p.Title, p.Description, p.LogoURL, p.SiteURL, p.Domain, p.ID)
	if err := oneRow(res, taken(err)); err != nil {
		return err
	}
	if err := setPageMonitors(ctx, tx, p.ID, p.Monitors); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) DeleteStatusPage(ctx context.Context, id int64) error {
	return oneRow(s.db.ExecContext(ctx, `DELETE FROM status_pages WHERE id = ?`, id))
}

// setPageMonitors replaces a page's monitors. Ids of monitors that don't
// exist are skipped.
func setPageMonitors(ctx context.Context, tx *sql.Tx, pageID int64, monitors []PageMonitor) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM status_page_monitors WHERE page_id = ?`, pageID); err != nil {
		return err
	}
	for i, m := range monitors {
		if _, err := tx.ExecContext(ctx,
			`INSERT OR IGNORE INTO status_page_monitors (page_id, monitor_id, name, position) SELECT ?, id, ?, ? FROM monitors WHERE id = ?`,
			pageID, m.Name, i, m.MonitorID); err != nil {
			return err
		}
	}
	return nil
}

func taken(err error) error {
	switch {
	case err == nil:
		return nil
	case strings.Contains(err.Error(), "UNIQUE constraint failed: status_pages.slug"):
		return ErrTaken
	case strings.Contains(err.Error(), "UNIQUE constraint failed: status_pages.domain"):
		return ErrDomainTaken
	}
	return err
}

// IsStatusDomain reports whether a host is a status page's own domain.
func (s *Store) IsStatusDomain(ctx context.Context, host string) (bool, error) {
	if host == "" {
		return false, nil
	}
	var n int
	err := s.db.QueryRowContext(ctx, `SELECT count(*) FROM status_pages WHERE domain = ?`, host).Scan(&n)
	return n > 0, err
}

// StatusPage is what a visitor sees. It holds no monitor URLs, errors or ids.
type StatusPage struct {
	Title       string          `json:"title"`
	Description string          `json:"description"`
	LogoURL     string          `json:"logo_url"`
	SiteURL     string          `json:"site_url"`
	Monitors    []StatusMonitor `json:"monitors"`
	Incidents   []Incident      `json:"incidents"` // newest first
}

// Incident is a stretch of failed checks in a row.
type Incident struct {
	Name  string     `json:"name"`
	Start time.Time  `json:"start"`
	End   *time.Time `json:"end"` // nil while it's still down
}

// IncidentDays is how far back a status page lists incidents.
const IncidentDays = 14

type StatusMonitor struct {
	Name   string `json:"name"`
	Status string `json:"status"` // up, down, pending or paused
	Days   []Day  `json:"days"`   // the last 90 days
}

// PublicStatusPage finds a page by its address. With no slug it's the page
// whose domain is host, or else the first page, so a lone page can live at
// plain /status.
func (s *Store) PublicStatusPage(ctx context.Context, slug, host string, now time.Time) (StatusPage, error) {
	pages, err := s.StatusPages(ctx)
	if err != nil {
		return StatusPage{}, err
	}
	var cfg *StatusPageConfig
	for i := range pages {
		if slug == "" && host != "" && pages[i].Domain == host {
			cfg = &pages[i]
			break
		}
	}
	for i := range pages {
		if cfg == nil && (slug == "" || pages[i].Slug == slug) {
			cfg = &pages[i]
		}
	}
	if cfg == nil {
		return StatusPage{}, ErrNotFound
	}

	monitors, err := s.Monitors(ctx, now)
	if err != nil {
		return StatusPage{}, err
	}
	byID := make(map[int64]Monitor, len(monitors))
	for _, m := range monitors {
		byID[m.ID] = m
	}

	page := StatusPage{Title: cfg.Title, Description: cfg.Description, LogoURL: cfg.LogoURL, SiteURL: cfg.SiteURL, Monitors: []StatusMonitor{}, Incidents: []Incident{}}
	for _, pm := range cfg.Monitors {
		m := byID[pm.MonitorID]
		days, err := s.Days(ctx, m.ID, now.AddDate(0, 0, -90))
		if err != nil {
			return page, err
		}
		status := m.Status
		if m.Paused {
			status = "paused"
		}
		name := pm.Name
		if name == "" {
			name = publicName(m.URL)
		}
		page.Monitors = append(page.Monitors, StatusMonitor{Name: name, Status: status, Days: days})

		incidents, err := s.incidents(ctx, m.ID, name, now.AddDate(0, 0, -IncidentDays))
		if err != nil {
			return page, err
		}
		page.Incidents = append(page.Incidents, incidents...)
	}
	slices.SortFunc(page.Incidents, func(a, b Incident) int { return b.Start.Compare(a.Start) })
	if len(page.Incidents) > 10 {
		page.Incidents = page.Incidents[:10]
	}
	return page, nil
}

// incidents finds the outages of one monitor since a time. It only reads the
// checks where up flipped, so a quiet monitor costs next to nothing.
func (s *Store) incidents(ctx context.Context, monitorID int64, name string, since time.Time) ([]Incident, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT at, up FROM (
			SELECT at, up, lag(up) OVER (ORDER BY at, id) AS prev FROM checks WHERE monitor_id = ? AND at >= ?
		) WHERE prev IS NULL OR up != prev ORDER BY at`, monitorID, since.Unix())
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var list []Incident
	for rows.Next() {
		var at int64
		var up bool
		if err := rows.Scan(&at, &up); err != nil {
			return nil, err
		}
		t := time.Unix(at, 0)
		switch {
		case !up:
			list = append(list, Incident{Name: name, Start: t})
		case len(list) > 0:
			list[len(list)-1].End = &t
		}
	}
	return list, rows.Err()
}

// publicName is the dashboard's name for a site, minus the query, which can
// carry tokens.
func publicName(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	return strings.TrimSuffix(u.Host+u.EscapedPath(), "/")
}
