// Package notify sends alerts to the channels people set up: Discord, Slack,
// any webhook, or email.
//
// To add a channel, write a type with a Send method in its own file and add
// its kind to New.
package notify

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/snowztech/pingbuddy/internal/store"
)

type Alert struct {
	MonitorID int64  // which monitor, to pick its channels
	Job       bool   // a scheduled job, which alerts every channel
	URL       string // what went down or came back
	Name      string // what people call it, used instead of the URL when set
	Up        bool
	Error     string // why the check failed, empty when it's back up
	At        time.Time
	Test      bool // sent from the dashboard to try a channel

	// CertExpires is set for a warning that the TLS certificate expires soon.
	CertExpires time.Time
}

func (a Alert) Title() string {
	what := cmp.Or(a.Name, a.URL)
	if a.Test {
		return "Test alert from PingBuddy, this channel works"
	}
	if a.IsCert() {
		return "The certificate of " + what + " expires " + inDays(a.CertExpires.Sub(a.At))
	}
	if a.Job && a.Up {
		return "Job " + what + " works again"
	}
	if a.Job {
		return "Job " + what + " failed"
	}
	if a.Up {
		return what + " is back up"
	}
	return what + " is down"
}

func (a Alert) IsCert() bool { return !a.CertExpires.IsZero() }

// Detail is the line under the title: why it failed, or when the certificate expires.
func (a Alert) Detail() string {
	if a.IsCert() {
		return "It expires on " + a.CertExpires.UTC().Format("Mon 2 Jan 2006 at 15:04 UTC") +
			". Certificates usually renew a month ahead, so its renewal looks stuck."
	}
	return a.Error
}

func inDays(d time.Duration) string {
	switch days := int(d.Hours() / 24); days {
	case 0:
		return "today"
	case 1:
		return "tomorrow"
	default:
		return fmt.Sprintf("in %d days", days)
	}
}

type Notifier interface {
	Send(ctx context.Context, a Alert) error
}

// New returns the notifier for a channel. mail is only used by email channels.
func New(c store.Channel, mail Mail) (Notifier, error) {
	switch c.Kind {
	case "discord":
		return Discord{URL: c.Target}, nil
	case "slack":
		return Slack{URL: c.Target}, nil
	case "webhook":
		return Webhook{URL: c.Target}, nil
	case "email":
		if !mail.Ready() {
			return nil, fmt.Errorf("email channel %s needs RESEND_API_KEY or SMTP_HOST", c.Target)
		}
		return Email{To: c.Target, Mail: mail}, nil
	}
	return nil, fmt.Errorf("unknown channel kind %q", c.Kind)
}

var client = &http.Client{Timeout: 10 * time.Second}

func postJSON(ctx context.Context, url string, payload any) error {
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return fmt.Errorf("webhook answered %d: %s", resp.StatusCode, msg)
	}
	return nil
}
