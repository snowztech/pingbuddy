package api

import (
	"net/http/httptest"
	"testing"

	"github.com/snowztech/pingbuddy/internal/notify"
	"github.com/snowztech/pingbuddy/internal/store"
)

func TestMailFromKeepsSavedSecrets(t *testing.T) {
	old := notify.Mail{From: "a@example.com", ResendAPIKey: "re_old", SMTPHost: "smtp.example.com", SMTPPassword: "secret"}

	m, err := mailFrom("resend", "alerts@example.com", "", "", 0, "", "", old)
	if err != nil || m.ResendAPIKey != "re_old" {
		t.Fatalf("empty key: got %+v, %v, want the saved key", m, err)
	}
	m, _ = mailFrom("resend", "alerts@example.com", " re_new ", "", 0, "", "", old)
	if m.ResendAPIKey != "re_new" {
		t.Fatalf("new key: got %q", m.ResendAPIKey)
	}
	m, _ = mailFrom("smtp", "alerts@example.com", "", "smtp.example.com", 0, "me", "", old)
	if m.SMTPPassword != "secret" || m.SMTPPort != 587 || m.ResendAPIKey != "" {
		t.Fatalf("same SMTP host: got %+v, want the saved password and port 587", m)
	}
	m, _ = mailFrom("smtp", "alerts@example.com", "", "smtp.other.com", 465, "me", "", old)
	if m.SMTPPassword != "" {
		t.Fatal("another SMTP host must not get the old password")
	}
	for _, bad := range [][2]string{{"resend", "not an address"}, {"carrier-pigeon", "alerts@example.com"}} {
		if _, err := mailFrom(bad[0], bad[1], "re_x", "", 0, "", "", notify.Mail{}); err == nil {
			t.Errorf("%v: want an error", bad)
		}
	}
	if _, err := mailFrom("resend", "alerts@example.com", "", "", 0, "", "", notify.Mail{}); err == nil {
		t.Error("no key at all: want an error")
	}
}

func TestEmailFromSettingsFileWins(t *testing.T) {
	db, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	srv := New(db, notify.Mail{From: "file@example.com", ResendAPIKey: "re_file"}, "test")
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)
	c := newClient(t, ts.URL)
	c.do("POST", "/api/setup", setupBody(srv.setupCode, "me@example.com", "correct horse"), nil)

	var e emailSetup
	c.do("GET", "/api/email", nil, &e)
	if e.Source != "file" || e.Provider != "resend" || e.From != "file@example.com" {
		t.Fatalf("got %+v, want the settings file's Resend setup", e)
	}
	if code := c.do("PUT", "/api/email", map[string]any{"provider": "resend", "from": "x@example.com", "resend_api_key": "re_x"}, nil); code != 400 {
		t.Fatalf("saving over the settings file: got %d, want 400", code)
	}
}

func TestEmailNotSetUp(t *testing.T) {
	c, _ := startServer(t)
	c.do("POST", "/api/setup", setupBody(c.setupCode, "me@example.com", "correct horse"), nil)
	var e emailSetup
	c.do("GET", "/api/email", nil, &e)
	if e.Source != "" {
		t.Fatalf("got %+v, want nothing set up", e)
	}
	if code := c.do("POST", "/api/channels", map[string]string{"kind": "email", "target": "me@example.com"}, nil); code != 400 {
		t.Fatalf("email channel without sending: got %d, want 400", code)
	}
}
