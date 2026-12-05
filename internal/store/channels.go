package store

import (
	"context"
	"database/sql"
	"errors"
)

// A Channel is where alerts go. Every monitor alerts every channel.
type Channel struct {
	ID     int64  `json:"id"`
	Kind   string `json:"kind"`   // discord, slack, webhook or email
	Target string `json:"target"` // a webhook URL or an email address
}

func (s *Store) AddChannel(ctx context.Context, c Channel) (int64, error) {
	res, err := s.db.ExecContext(ctx, `INSERT INTO channels (kind, target) VALUES (?, ?)`, c.Kind, c.Target)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (s *Store) Channels(ctx context.Context) ([]Channel, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, kind, target FROM channels ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	channels := []Channel{}
	for rows.Next() {
		var c Channel
		if err := rows.Scan(&c.ID, &c.Kind, &c.Target); err != nil {
			return nil, err
		}
		channels = append(channels, c)
	}
	return channels, rows.Err()
}

func (s *Store) GetChannel(ctx context.Context, id int64) (Channel, error) {
	c := Channel{ID: id}
	err := s.db.QueryRowContext(ctx, `SELECT kind, target FROM channels WHERE id = ?`, id).Scan(&c.Kind, &c.Target)
	if errors.Is(err, sql.ErrNoRows) {
		return c, ErrNotFound
	}
	return c, err
}

func (s *Store) DeleteChannel(ctx context.Context, id int64) error {
	return oneRow(s.db.ExecContext(ctx, `DELETE FROM channels WHERE id = ?`, id))
}
