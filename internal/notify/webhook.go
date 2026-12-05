package notify

import "context"

// Webhook posts the alert as plain JSON, for anything that isn't Discord or Slack.
type Webhook struct{ URL string }

func (w Webhook) Send(ctx context.Context, a Alert) error {
	status := "down"
	if a.Up {
		status = "up"
	}
	kind := "monitor"
	if a.Job {
		kind = "job"
	}
	return postJSON(ctx, w.URL, map[string]any{
		"kind":    kind,
		"url":     a.URL,
		"name":    a.Name,
		"status":  status,
		"error":   a.Error,
		"at":      a.At.UTC().Format("2006-01-02T15:04:05Z"),
		"message": a.Title(),
		"test":    a.Test,
	})
}
