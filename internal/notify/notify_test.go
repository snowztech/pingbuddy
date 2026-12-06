package notify

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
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

func TestResendRefusal(t *testing.T) {
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		fmt.Fprint(w, `{"statusCode":403,"message":"The example.com domain is not verified.","name":"validation_error"}`)
	}))
	defer api.Close()
	defer func(old string) { resendURL = old }(resendURL)
	resendURL = api.URL

	err := Mail{From: "alerts@example.com", ResendAPIKey: "re_test"}.Send(context.Background(), "me@example.com", "hi", "hi", time.Now())
	var refused *ResendError
	if !errors.As(err, &refused) || refused.Message != "The example.com domain is not verified." {
		t.Fatalf("err = %v, want Resend's message", err)
	}
}

func TestAlertTitleUsesTheName(t *testing.T) {
	a := Alert{URL: "https://relay.farol.sh/healthz", Name: "Farol relay"}
	if got := a.Title(); got != "Farol relay is down" {
		t.Fatalf("got %q", got)
	}
	a.Name = ""
	if got := a.Title(); got != "https://relay.farol.sh/healthz is down" {
		t.Fatalf("got %q", got)
	}
}

func TestCertificateAlert(t *testing.T) {
	at := time.Date(2026, 12, 6, 9, 0, 0, 0, time.UTC)
	a := Alert{URL: "https://api.acme.com", Name: "API", Up: true, At: at, CertExpires: at.Add(14*24*time.Hour + time.Hour)}
	if got := a.Title(); got != "The certificate of API expires in 14 days" {
		t.Errorf("title %q", got)
	}
	if got := a.Detail(); !strings.Contains(got, "Sun 20 Dec 2026 at 10:00 UTC") {
		t.Errorf("detail %q, want the date it expires", got)
	}
	a.CertExpires = at.Add(5 * time.Hour)
	if got := a.Title(); got != "The certificate of API expires today" {
		t.Errorf("same day: %q", got)
	}

	var got map[string]any
	hook := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewDecoder(r.Body).Decode(&got)
	}))
	defer hook.Close()
	if err := (Webhook{URL: hook.URL}).Send(context.Background(), a); err != nil {
		t.Fatal(err)
	}
	if got["kind"] != "certificate" || got["status"] != "expiring" || got["expires_at"] != "2026-12-06T14:00:00Z" {
		t.Fatalf("webhook payload %v", got)
	}
}
