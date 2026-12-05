package notify

import "context"

type Slack struct{ URL string }

func (s Slack) Send(ctx context.Context, a Alert) error {
	color := "good"
	if !a.Up {
		color = "danger"
	}
	return postJSON(ctx, s.URL, map[string]any{
		"text": a.Title(),
		"attachments": []map[string]any{{
			"text":  a.Error,
			"color": color,
			"ts":    a.At.Unix(),
		}},
	})
}
