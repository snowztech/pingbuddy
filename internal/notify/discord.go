package notify

import "context"

type Discord struct{ URL string }

func (d Discord) Send(ctx context.Context, a Alert) error {
	color := 0x2ecc71
	if !a.Up {
		color = 0xe74c3c
	}
	return postJSON(ctx, d.URL, map[string]any{
		"embeds": []map[string]any{{
			"title":       a.Title(),
			"description": a.Error,
			"color":       color,
			"timestamp":   a.At.UTC().Format("2006-01-02T15:04:05Z"),
		}},
	})
}
