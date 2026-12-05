package store

import (
	"context"
	"database/sql"
	"errors"
	"net/url"
	"strings"
	"time"
)

// ErrTaken means another status page already uses that address.
var ErrTaken = errors.New("taken")

// StatusPageConfig is a status page as you set it up in Settings.
type StatusPageConfig struct {
	ID          int64         `json:"id"`
	Slug        string        `json:"slug"`
	Title       string        `json:"title"`
	Description string        `json:"description"`
	Monitors    []PageMonitor `json:"monitors"` // in the order they show
}

type PageMonitor struct {
	MonitorID int64  `json:"monitor_id"`
	Name      string `json:"name"` // empty shows the site's name
}

func (s *Store) StatusPages(ctx context.Context) ([]StatusPageConfig, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT p.id, p.slug, p.title, p.description, pm.monitor_id, pm.name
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
		if err := rows.Scan(&p.ID, &p.Slug, &p.Title, &p.Description, &monitorID, &name); err != nil {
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
	res, err := tx.ExecContext(ctx, `INSERT INTO status_pages (slug, title, description) VALUES (?, ?, ?)`, p.Slug, p.Title, p.Description)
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
	res, err := tx.ExecContext(ctx, `UPDATE status_pages SET slug = ?, title = ?, description = ? WHERE id = ?`, p.Slug, p.Title, p.Description, p.ID)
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
	if err != nil && strings.Contains(err.Error(), "UNIQUE constraint failed: status_pages.slug") {
		return ErrTaken
	}
	return err
}

// StatusPage is what a visitor sees. It holds no URLs, errors or ids.
type StatusPage struct {
	Title       string          `json:"title"`
	Description string          `json:"description"`
	Monitors    []StatusMonitor `json:"monitors"`
}

type StatusMonitor struct {
	Name   string `json:"name"`
	Status string `json:"status"` // up, down, pending or paused
	Days   []Day  `json:"days"`   // the last 90 days
}

// PublicStatusPage finds a page by its address. An empty slug means the
// first page, so a lone page can live at plain /status.
func (s *Store) PublicStatusPage(ctx context.Context, slug string, now time.Time) (StatusPage, error) {
	pages, err := s.StatusPages(ctx)
	if err != nil {
		return StatusPage{}, err
	}
	var cfg *StatusPageConfig
	for i := range pages {
		if slug == "" || pages[i].Slug == slug {
			cfg = &pages[i]
			break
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

	page := StatusPage{Title: cfg.Title, Description: cfg.Description, Monitors: []StatusMonitor{}}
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
	}
	return page, nil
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
