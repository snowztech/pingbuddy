package store

import (
	"context"
	"database/sql"
	"errors"
)

// A Channel is where alerts go. A monitor alerts all of them, or the ones it picked.
type Channel struct {
	ID     int64  `json:"id"`
	Kind   string `json:"kind"`   // discord, slack, webhook or email
	Target string `json:"target"` // a webhook URL or an email address
	Name   string `json:"name"`   // optional, like #ops. Empty shows the kind
}

func (s *Store) AddChannel(ctx context.Context, c Channel) (int64, error) {
	res, err := s.db.ExecContext(ctx, `INSERT INTO channels (kind, target, name) VALUES (?, ?, ?)`, c.Kind, c.Target, c.Name)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (s *Store) Channels(ctx context.Context) ([]Channel, error) {
	return s.channels(ctx, `SELECT id, kind, target, name FROM channels ORDER BY id`)
}

// AlertChannels returns the channels a monitor's alerts go to.
func (s *Store) AlertChannels(ctx context.Context, monitorID int64) ([]Channel, error) {
	return s.channels(ctx, `
		SELECT c.id, c.kind, c.target, c.name FROM channels c JOIN monitors m ON m.id = ?1
		WHERE m.alert_all = 1 OR c.id IN (SELECT channel_id FROM monitor_channels WHERE monitor_id = ?1)
		ORDER BY c.id`, monitorID)
}

func (s *Store) channels(ctx context.Context, query string, args ...any) ([]Channel, error) {
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	channels := []Channel{}
	for rows.Next() {
		var c Channel
		if err := rows.Scan(&c.ID, &c.Kind, &c.Target, &c.Name); err != nil {
			return nil, err
		}
		channels = append(channels, c)
	}
	return channels, rows.Err()
}

func (s *Store) GetChannel(ctx context.Context, id int64) (Channel, error) {
	c := Channel{ID: id}
	err := s.db.QueryRowContext(ctx, `SELECT kind, target, name FROM channels WHERE id = ?`, id).Scan(&c.Kind, &c.Target, &c.Name)
	if errors.Is(err, sql.ErrNoRows) {
		return c, ErrNotFound
	}
	return c, err
}

func (s *Store) RenameChannel(ctx context.Context, id int64, name string) error {
	return oneRow(s.db.ExecContext(ctx, `UPDATE channels SET name = ? WHERE id = ?`, name, id))
}

func (s *Store) DeleteChannel(ctx context.Context, id int64) error {
	return oneRow(s.db.ExecContext(ctx, `DELETE FROM channels WHERE id = ?`, id))
}
