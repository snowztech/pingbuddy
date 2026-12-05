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
		n, err := New(store.Channel{Kind: kind, Target: hook.URL}, Mail{})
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
	if _, err := New(store.Channel{Kind: "email", Target: "me@example.com"}, Mail{}); err == nil {
		t.Fatal("want an error for an email channel without email set up")
	}
}

func TestEmailThroughResend(t *testing.T) {
	var auth string
	var got map[string]any
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth = r.Header.Get("Authorization")
		json.NewDecoder(r.Body).Decode(&got)
	}))
	defer api.Close()
	defer func(old string) { resendURL = old }(resendURL)
	resendURL = api.URL

	mail := Mail{From: "alerts@example.com", ResendAPIKey: "re_test"}
	n, err := New(store.Channel{Kind: "email", Target: "me@example.com"}, mail)
	if err != nil {
		t.Fatal(err)
	}
	if err := n.Send(context.Background(), Alert{URL: "https://example.com", Error: "status 500", At: time.Now()}); err != nil {
		t.Fatal(err)
	}
	if auth != "Bearer re_test" || got["from"] != "PingBuddy <alerts@example.com>" || got["subject"] != "https://example.com is down" {
		t.Fatalf("got %q and %v", auth, got)
	}
	if to, _ := got["to"].([]any); len(to) != 1 || to[0] != "me@example.com" {
		t.Fatalf("to = %v", got["to"])
	}
}
