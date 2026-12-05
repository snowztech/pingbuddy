package notify

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/snowztech/pingbuddy/internal/store"
)

func TestWebhooksPostTheAlert(t *testing.T) {
	var got map[string]any
	hook := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewDecoder(r.Body).Decode(&got)
	}))
	defer hook.Close()

	alert := Alert{URL: "https://example.com", Error: "status 502", At: time.Now()}
	for _, kind := range []string{"discord", "slack", "webhook"} {
		got = nil
		n, err := New(store.Channel{Kind: kind, Target: hook.URL}, SMTP{})
		if err != nil {
			t.Fatal(err)
		}
		if err := n.Send(context.Background(), alert); err != nil {
			t.Fatalf("%s: %v", kind, err)
		}
		if got == nil {
			t.Fatalf("%s: the webhook got no JSON", kind)
		}
	}
}

func TestAWebhookThatRefusesIsAnError(t *testing.T) {
	hook := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "unknown webhook", http.StatusNotFound)
	}))
	defer hook.Close()

	if err := (Discord{URL: hook.URL}).Send(context.Background(), Alert{}); err == nil {
		t.Fatal("want an error when the webhook answers 404")
	}
}

func TestEmailNeedsSMTP(t *testing.T) {
	if _, err := New(store.Channel{Kind: "email", Target: "me@example.com"}, SMTP{}); err == nil {
		t.Fatal("want an error for an email channel without SMTP_HOST")
	}
}
