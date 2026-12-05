package store

import "context"

// A Channel is where alerts go. Every monitor alerts every channel.
type Channel struct {
	ID     int64
	Kind   string // discord, slack, webhook or email
	Target string // a webhook URL or an email address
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

	var channels []Channel
	for rows.Next() {
		var c Channel
		if err := rows.Scan(&c.ID, &c.Kind, &c.Target); err != nil {
			return nil, err
		}
		channels = append(channels, c)
	}
	return channels, rows.Err()
}
