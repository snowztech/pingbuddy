package notify

import "context"

type Slack struct{ URL string }

func (s Slack) Send(ctx context.Context, a Alert) error {
	color := "good"
	switch {
	case a.IsCert():
		color = "warning"
	case !a.Up:
		color = "danger"
	}
	return postJSON(ctx, s.URL, map[string]any{
		"text": a.Title(),
		"attachments": []map[string]any{{
			"text":  a.Detail(),
			"color": color,
			"ts":    a.At.Unix(),
		}},
	})
}
