package store

import (
	"context"
	"net/url"
	"strings"
	"time"
)

const DefaultStatusTitle = "Status"

// StatusPage is everything the public status page shows. It holds no URLs,
// errors or ids, only what a visitor may see.
type StatusPage struct {
	Title    string          `json:"title"`
	Monitors []StatusMonitor `json:"monitors"`
}

type StatusMonitor struct {
	Name   string `json:"name"`   // host and path, like example.com/api
	Status string `json:"status"` // up, down, pending or paused
	Days   []Day  `json:"days"`   // the last 90 days
}

func (s *Store) StatusPage(ctx context.Context, now time.Time) (StatusPage, error) {
	title, err := s.setting(ctx, "status_title", DefaultStatusTitle)
	if err != nil {
		return StatusPage{}, err
	}
	page := StatusPage{Title: title, Monitors: []StatusMonitor{}}
	list, err := s.Monitors(ctx, now)
	if err != nil {
		return page, err
	}
	for _, m := range list {
		if !m.Public {
			continue
		}
		days, err := s.Days(ctx, m.ID, now.AddDate(0, 0, -90))
		if err != nil {
			return page, err
		}
		status := m.Status
		if m.Paused {
			status = "paused"
		}
		page.Monitors = append(page.Monitors, StatusMonitor{Name: publicName(m.URL), Status: status, Days: days})
	}
	return page, nil
}

// SetStatusPage saves the title and shows exactly the given monitors.
func (s *Store) SetStatusPage(ctx context.Context, title string, monitorIDs []int64) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := setSetting(ctx, tx, "status_title", title); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE monitors SET public = 0`); err != nil {
		return err
	}
	for _, id := range monitorIDs {
		if _, err := tx.ExecContext(ctx, `UPDATE monitors SET public = 1 WHERE id = ?`, id); err != nil {
			return err
		}
	}
	return tx.Commit()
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
